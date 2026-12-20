package planner

import (
	"errors"
	"math"
	"math/rand"
	"sort"

	"eat-together/backend/internal/domain"
)

const (
	Samples              = 20000
	Seed           int64 = 598762
	Confidence           = .75
	MinImprovement       = .05
	MaxOffset            = 20
)

type Input struct {
	ID     string
	Median float64
	Sigma  float64
}

func Optimize(inputs []Input, limits domain.Limits) (domain.Plan, error) {
	p := domain.Plan{Samples: Samples, Seed: Seed, Source: "synthetic correlated lognormal ETA model", Limits: limits}
	if len(inputs) != 2 || inputs[0].ID == inputs[1].ID {
		return p, errors.New("two distinct restaurants required")
	}
	if limits.GapMinutes < 5 || limits.GapMinutes > 20 || limits.MaxExtraMinutes < 0 || limits.MaxExtraMinutes > 15 {
		return p, errors.New("gap must be 5–20 minutes and extra wait 0–15 minutes")
	}
	for _, in := range inputs {
		if !(in.Median > 0 && in.Median <= 180 && in.Sigma > 0 && in.Sigma <= 1) {
			return p, errors.New("missing or invalid ETA distribution")
		}
	}
	rng := rand.New(rand.NewSource(Seed))
	var durations [2][]float64
	for i := range durations {
		durations[i] = make([]float64, Samples)
	}
	for j := 0; j < Samples; j++ {
		shared := rng.NormFloat64()
		for i, in := range inputs {
			z := math.Sqrt(.30)*shared + math.Sqrt(.70)*rng.NormFloat64()
			durations[i][j] = in.Median * math.Exp(in.Sigma*z)
		}
	}
	base := evaluate(inputs, durations, [2]int{}, limits.GapMinutes)
	p.Baseline = base
	if base.Probability >= Confidence {
		p.Reason = "Regular delivery already meets your arrival goal."
		return p, nil
	}
	fast := 0
	if inputs[1].Median < inputs[0].Median {
		fast = 1
	}
	var best *domain.Metrics
	for delay := 1; delay <= MaxOffset; delay++ {
		var offsets [2]int
		offsets[fast] = delay
		candidate := evaluate(inputs, durations, offsets, limits.GapMinutes)
		if candidate.P90Last > base.P90Last+float64(limits.MaxExtraMinutes)+1e-9 {
			continue
		}
		if best == nil || candidate.Probability > best.Probability || (candidate.Probability == best.Probability && candidate.P90Last < best.P90Last) {
			best = &candidate
		}
	}
	p.BestAttempt = best
	if best == nil {
		p.Reason = "No delayed release fits the maximum extra wait you selected."
	} else if best.Probability < Confidence {
		p.Reason = "The kitchens are too uncertain to recommend a coordinated arrival with confidence."
	} else if best.Probability-base.Probability < MinImprovement {
		p.Reason = "There is too little improvement to justify delaying an order."
	} else {
		p.Candidate = best
		p.Reason = "A later start for the faster basket improves the chance of a shared arrival within your wait limit."
	}
	return p, nil
}

func evaluate(inputs []Input, durations [2][]float64, offsets [2]int, target int) domain.Metrics {
	var arrivals [2][]float64
	for i := range arrivals {
		arrivals[i] = make([]float64, Samples)
	}
	gaps, last := make([]float64, Samples), make([]float64, Samples)
	within := 0
	for j := 0; j < Samples; j++ {
		a, b := durations[0][j]+float64(offsets[0]), durations[1][j]+float64(offsets[1])
		arrivals[0][j], arrivals[1][j] = a, b
		gaps[j], last[j] = math.Abs(a-b), math.Max(a, b)
		if gaps[j] <= float64(target) {
			within++
		}
	}
	sort.Float64s(gaps)
	sort.Float64s(last)
	m := domain.Metrics{Probability: float64(within) / Samples, MedianGap: quantile(gaps, .50), P90Gap: quantile(gaps, .90), P90Last: quantile(last, .90)}
	for i, in := range inputs {
		sort.Float64s(arrivals[i])
		m.Legs = append(m.Legs, domain.LegForecast{RestaurantID: in.ID, Offset: offsets[i], P10: quantile(arrivals[i], .10), P50: quantile(arrivals[i], .50), P90: quantile(arrivals[i], .90)})
	}
	return m
}

func quantile(sorted []float64, p float64) float64 {
	index := p * float64(len(sorted)-1)
	lower := int(index)
	if lower == len(sorted)-1 {
		return sorted[lower]
	}
	return sorted[lower] + (index-float64(lower))*(sorted[lower+1]-sorted[lower])
}
