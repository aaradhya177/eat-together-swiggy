package planner

import (
	"math"
	"testing"

	"eat-together/backend/internal/domain"
)

func TestFavorableAndUncertain(t *testing.T) {
	inputs := []Input{{"pizza", 25, .14}, {"biryani", 43, .16}}
	limits := domain.Limits{GapMinutes: 10, MaxExtraMinutes: 5}
	p, err := Optimize(inputs, limits)
	if err != nil || p.Candidate == nil {
		t.Fatalf("expected recommendation: %v, %s", err, p.Reason)
	}
	if math.Abs(p.Baseline.Probability-.105) > .025 || math.Abs(p.Candidate.Probability-.861) > .025 || p.Candidate.Legs[0].Offset < 17 || p.Candidate.Legs[0].Offset > 19 {
		t.Fatalf("unexpected result baseline=%v candidate=%v", p.Baseline, p.Candidate)
	}
	if p.Candidate.P90Last > p.Baseline.P90Last+5 {
		t.Fatal("wait limit violated")
	}
	inputs[1].Sigma = .35
	p, err = Optimize(inputs, limits)
	if err != nil || p.Candidate != nil || p.BestAttempt == nil || p.BestAttempt.Probability >= Confidence {
		t.Fatalf("uncertain case accepted: %v %v", p, err)
	}
}

func TestSimilarAndInvalid(t *testing.T) {
	limits := domain.Limits{GapMinutes: 10, MaxExtraMinutes: 5}
	p, err := Optimize([]Input{{"a", 25, .10}, {"b", 26, .10}}, limits)
	if err != nil || p.Candidate != nil || p.Baseline.Probability < Confidence {
		t.Fatalf("unexpected similar ETA: %+v %v", p, err)
	}
	if _, err := Optimize([]Input{{"a", 0, .1}, {"b", 26, .1}}, limits); err == nil {
		t.Fatal("accepted invalid duration")
	}
}
