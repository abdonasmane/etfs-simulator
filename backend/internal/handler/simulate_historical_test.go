package handler

import (
	"math"
	"testing"
	"time"

	"github.com/abdonasmane/etfs-simulator/backend/sdk/errors"
)

// xirrYear is the average calendar year XIRR measures time in.
const xirrYear = time.Duration(365.25 * 24 * float64(time.Hour))

// TestMoneyWeightedReturn tests the XIRR solver against known rates.
func TestMoneyWeightedReturn(t *testing.T) {
	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("single investment", func(t *testing.T) {
		rate, ok := moneyWeightedReturn([]cashFlow{
			{date: start, amount: -1000},
			{date: start.Add(xirrYear), amount: 1100},
		})
		assertRate(t, rate, ok, 0.10)
	})

	t.Run("loss", func(t *testing.T) {
		rate, ok := moneyWeightedReturn([]cashFlow{
			{date: start, amount: -1000},
			{date: start.Add(xirrYear), amount: 900},
		})
		assertRate(t, rate, ok, -0.10)
	})

	t.Run("monthly contributions at a constant rate", func(t *testing.T) {
		var flows []cashFlow
		end := start.Add(10 * xirrYear)
		final := 0.0
		for i := range 120 {
			date := start.Add(time.Duration(i) * xirrYear / 12)
			flows = append(flows, cashFlow{date: date, amount: -100})
			final += 100 * math.Pow(1.08, end.Sub(date).Hours()/(24*365.25))
		}
		rate, ok := moneyWeightedReturn(append(flows, cashFlow{date: end, amount: final}))
		assertRate(t, rate, ok, 0.08)
	})

	t.Run("everything lost has no rate", func(t *testing.T) {
		if _, ok := moneyWeightedReturn([]cashFlow{
			{date: start, amount: -1000},
			{date: start.Add(xirrYear), amount: 0},
		}); ok {
			t.Error("moneyWeightedReturn found a rate for a total loss")
		}
	})
}

// TestHistoricalAnnualizedReturn tests that a steady 10% market reports 10% a
// year even with monthly contributions, which the old CAGR of final value
// over total contributed understated.
func TestHistoricalAnnualizedReturn(t *testing.T) {
	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	prices := make(map[string]float64)
	for d := start.AddDate(0, -1, 0); !d.After(end); d = d.AddDate(0, 0, 1) {
		prices[d.Format("2006-01-02")] = 100 * math.Pow(1.10, d.Sub(start).Hours()/(24*365.25))
	}

	_, _, summary, err := runHistoricalSimulation(
		1000, 500, start, end,
		[]string{"TEST"}, []float64{1},
		map[string]map[string]float64{"TEST": prices},
		0, 0,
	)
	if errors.Check(err) {
		t.Fatalf("Simulation failed: %v", err)
	}

	cagr := (math.Pow(summary.FinalValue/summary.TotalContributed, 12.0/float64(summary.TotalMonths)) - 1) * 100
	t.Logf("Money-weighted: %.1f%%, old CAGR formula: %.1f%%", summary.AnnualizedReturn, cagr)
	if summary.AnnualizedReturn != 10.0 {
		t.Errorf("AnnualizedReturn = %v; want 10.0", summary.AnnualizedReturn)
	}
}

// assertRate checks a solved rate against the expected one.
func assertRate(t *testing.T, rate float64, ok bool, want float64) {
	t.Helper()
	if !ok || math.Abs(rate-want) > 1e-6 {
		t.Errorf("moneyWeightedReturn = %v, %v; want %v, true", rate, ok, want)
	}
}
