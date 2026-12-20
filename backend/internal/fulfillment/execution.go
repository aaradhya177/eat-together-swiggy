package fulfillment

import (
	"errors"
	"fmt"
	"math"
	"time"

	"eat-together/backend/internal/domain"
	"eat-together/backend/internal/store"
)

func appendEvent(s *domain.Session, typ, restaurant, message string) {
	s.Events = append(s.Events, domain.Event{ID: store.ID(), ExecutionID: s.Execution.ID, Sequence: len(s.Events) + 1, Type: typ, RestaurantID: restaurant, Minute: s.Execution.Clock, Message: message})
}

func Confirm(s *domain.Session, planID string, version int, mode, key string, consent bool) error {
	if key == "" || len(key) > 100 {
		return errors.New("confirmation key required")
	}
	if s.Execution != nil {
		if s.Execution.Key == key && s.Execution.PlanID == planID && s.Execution.Mode == mode {
			return nil
		}
		return errors.New("this session already has a confirmed order")
	}
	if s.Plan == nil || s.Plan.ID != planID || s.Plan.Version != version || s.Version != version || !time.Now().Before(s.Plan.ExpiresAt) {
		return errors.New("plan is stale or expired; calculate again")
	}
	for _, b := range s.Baskets {
		if !time.Now().Before(b.QuoteUntil) {
			return errors.New("basket quote expired; update selections")
		}
	}
	m := s.Plan.Baseline
	switch mode {
	case "regular":
	case "sync":
		if s.Plan.Candidate == nil {
			return errors.New("no eligible coordinated plan")
		}
		if !consent {
			return errors.New("later start consent is required")
		}
		m = *s.Plan.Candidate
	default:
		return errors.New("unknown delivery mode")
	}
	s.Execution = &domain.Execution{ID: store.ID(), PlanID: planID, Mode: mode, Key: key, State: "active", Legs: []domain.Leg{}}
	for i, forecast := range m.Legs {
		s.Execution.Legs = append(s.Execution.Legs, domain.Leg{RestaurantID: forecast.RestaurantID, Name: s.Baskets[i].Restaurant.Name, State: "queued", ReleaseAt: forecast.Offset, ETA: forecast.P50})
	}
	appendEvent(s, "PlanConfirmed", "", fmt.Sprintf("%s delivery confirmed for two baskets (simulation)", mode))
	advance(s, 0)
	return nil
}

const (
	MaxClockMinute = 180
	MaxEvents      = 500
	MaxLegETA      = 180.0
)

func Advance(s *domain.Session, target int) error {
	if s.Execution == nil {
		return errors.New("confirm a plan first")
	}
	if s.Execution.State == "complete" || s.Execution.State == "partial" {
		return nil
	}
	if target < s.Execution.Clock || target > MaxClockMinute {
		return errors.New("clock must move forward to a minute at or below 180")
	}
	advance(s, target)
	return nil
}

func advance(s *domain.Session, target int) {
	e := s.Execution
	for minute := e.Clock; minute <= target; minute++ {
		e.Clock = minute
		for i := range e.Legs {
			leg := &e.Legs[i]
			if leg.State == "queued" && minute >= leg.ReleaseAt {
				leg.State = "preparing"
				released := minute
				leg.ReleasedAt = &released
				appendEvent(s, "LegReleased", leg.RestaurantID, leg.Name+" started preparation")
			}
			if leg.State == "preparing" && minute >= int(math.Ceil(leg.ETA))-8 {
				leg.State = "on_the_way"
				appendEvent(s, "LegPickedUp", leg.RestaurantID, leg.Name+" order picked up")
			}
			if leg.State == "on_the_way" && minute >= int(math.Ceil(leg.ETA)) {
				leg.State = "delivered"
				delivered := minute
				leg.DeliveredAt = &delivered
				appendEvent(s, "LegDelivered", leg.RestaurantID, leg.Name+" arrived")
			}
		}
		updateOverall(e)
		if e.State == "complete" || e.State == "partial" {
			break
		}
	}
}

func updateOverall(e *domain.Execution) {
	terminal, cancelled := 0, 0
	for _, l := range e.Legs {
		if l.State == "delivered" || l.State == "cancelled" {
			terminal++
		}
		if l.State == "cancelled" {
			cancelled++
		}
	}
	if terminal == len(e.Legs) {
		if cancelled > 0 {
			e.State = "partial"
		} else {
			e.State = "complete"
		}
	}
}

func Disrupt(s *domain.Session, kind, id, commandID string) error {
	if s.Execution == nil {
		return errors.New("confirm a plan first")
	}
	if commandID == "" || len(commandID) > 100 {
		return errors.New("command ID required")
	}
	expectedType := ""
	switch kind {
	case "delay":
		expectedType = "LegDelayed"
	case "cancel":
		expectedType = "LegCancelled"
	default:
		return errors.New("unsupported demo event")
	}
	for _, event := range s.Events {
		if event.ID == "command-"+s.Execution.ID+"-"+commandID {
			if event.Type != expectedType || event.RestaurantID != id {
				return errors.New("command ID already used for a different action")
			}
			return nil
		}
	}
	e := s.Execution
	var leg *domain.Leg
	for i := range e.Legs {
		if e.Legs[i].RestaurantID == id {
			leg = &e.Legs[i]
			break
		}
	}
	if leg == nil || leg.State == "cancelled" || leg.State == "delivered" {
		return errors.New("child order is already terminal or unknown")
	}
	if len(s.Events) >= MaxEvents {
		return errors.New("maximum event limit reached for this demo session")
	}
	switch kind {
	case "delay":
		if leg.ETA >= MaxLegETA {
			return errors.New("maximum simulated delay reached for this order")
		}
		leg.ETA = math.Min(MaxLegETA, leg.ETA+20)
		appendEvent(s, "LegDelayed", id, leg.Name+" reported a 20-minute delay")
	case "cancel":
		leg.State = "cancelled"
		appendEvent(s, "LegCancelled", id, leg.Name+" cancelled; sibling continues")
	default:
		return errors.New("unsupported demo event")
	}
	s.Events[len(s.Events)-1].ID = "command-" + e.ID + "-" + commandID
	if e.Mode == "sync" && e.Fallback == "" {
		e.Fallback = "Coordination is no longer reliable. Remaining orders continue independently."
		appendEvent(s, "CoordinationFallback", "", e.Fallback)
		for i := range e.Legs {
			queued := &e.Legs[i]
			if queued.State == "queued" {
				// Release an unreleased leg immediately; no further delay exceeds consent.
				queued.ETA = math.Max(float64(e.Clock+1), queued.ETA-float64(queued.ReleaseAt-e.Clock))
				queued.ReleaseAt = e.Clock
			}
		}
	}
	advance(s, e.Clock)
	updateOverall(e)
	return nil
}
