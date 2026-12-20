package domain

import "time"

type Restaurant struct {
	ID                  string   `json:"id"`
	Name                string   `json:"name"`
	Cuisines            []string `json:"cuisines"`
	DeliveryTimeMinutes int      `json:"deliveryTimeMinutes"`
	DeliveryTimeRange   string   `json:"deliveryTimeRange"`
	DistanceKm          float64  `json:"distanceKm"`
	AvailabilityStatus  string   `json:"availabilityStatus"`
	ImageKey            string   `json:"imageKey"`
}

type Item struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PricePaise  int    `json:"pricePaise"`
	InStock     bool   `json:"inStock"`
	Veg         bool   `json:"veg"`
}

type Category struct {
	Name  string `json:"name"`
	Items []Item `json:"items"`
}

type Menu struct {
	Restaurant Restaurant `json:"restaurant"`
	Categories []Category `json:"categories"`
}

type Selection struct {
	ItemID   string `json:"itemId"`
	Quantity int    `json:"quantity"`
}

type SelectionBasket struct {
	RestaurantID string      `json:"restaurantId"`
	Items        []Selection `json:"items"`
}

type BasketItem struct {
	Item     Item `json:"item"`
	Quantity int  `json:"quantity"`
}

type Basket struct {
	Restaurant Restaurant   `json:"restaurant"`
	Items      []BasketItem `json:"items"`
	TotalPaise int          `json:"totalPaise"`
	QuoteUntil time.Time    `json:"quoteUntil"`
	Source     string       `json:"source"`
}

type Limits struct {
	GapMinutes      int `json:"gapMinutes"`
	MaxExtraMinutes int `json:"maxExtraMinutes"`
	BudgetPaise     int `json:"budgetPaise"`
}

type LegForecast struct {
	RestaurantID string  `json:"restaurantId"`
	Offset       int     `json:"offset"`
	P10          float64 `json:"p10"`
	P50          float64 `json:"p50"`
	P90          float64 `json:"p90"`
}

type Metrics struct {
	Probability float64       `json:"probability"`
	MedianGap   float64       `json:"medianGap"`
	P90Gap      float64       `json:"p90Gap"`
	P90Last     float64       `json:"p90Last"`
	Legs        []LegForecast `json:"legs"`
}

type Plan struct {
	ID          string    `json:"id"`
	Version     int       `json:"version"`
	ExpiresAt   time.Time `json:"expiresAt"`
	Baseline    Metrics   `json:"baseline"`
	Candidate   *Metrics  `json:"candidate,omitempty"`
	BestAttempt *Metrics  `json:"bestAttempt,omitempty"`
	Reason      string    `json:"reason"`
	Samples     int       `json:"samples"`
	Seed        int64     `json:"seed"`
	Source      string    `json:"source"`
	Limits      Limits    `json:"limits"`
}

type Leg struct {
	RestaurantID string  `json:"restaurantId"`
	Name         string  `json:"name"`
	State        string  `json:"state"`
	ReleaseAt    int     `json:"releaseAt"`
	ETA          float64 `json:"eta"`
	DeliveredAt  *int    `json:"deliveredAt,omitempty"`
	ReleasedAt   *int    `json:"releasedAt,omitempty"`
}

type Execution struct {
	ID       string `json:"id"`
	PlanID   string `json:"planId"`
	Mode     string `json:"mode"`
	Key      string `json:"confirmationKey,omitempty"`
	Clock    int    `json:"clock"`
	State    string `json:"state"`
	Fallback string `json:"fallback,omitempty"`
	Legs     []Leg  `json:"legs"`
}

type Event struct {
	ID           string `json:"id"`
	ExecutionID  string `json:"executionId"`
	Sequence     int    `json:"sequence"`
	Type         string `json:"type"`
	RestaurantID string `json:"restaurantId,omitempty"`
	Minute       int    `json:"minute"`
	Message      string `json:"message"`
}

type Session struct {
	ID        string     `json:"id"`
	Version   int        `json:"version"`
	Baskets   []Basket   `json:"baskets"`
	Limits    Limits     `json:"limits"`
	Plan      *Plan      `json:"plan,omitempty"`
	Execution *Execution `json:"execution,omitempty"`
	Events    []Event    `json:"events"`
}
