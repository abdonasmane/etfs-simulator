package handler

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
)

// TestContributionSchedule tests both contribution-growth modes.
func TestContributionSchedule(t *testing.T) {
	t.Run("fixed amount steps up at each anniversary", func(t *testing.T) {
		schedule := contributionSchedule(500, 36, 0, 500)
		for month, want := range map[int]float64{0: 500, 11: 500, 12: 1000, 23: 1000, 24: 1500, 35: 1500} {
			if schedule[month] != want {
				t.Errorf("month %d contribution = %v; want %v", month, schedule[month], want)
			}
		}
	})

	t.Run("percentage compounds to the yearly rate", func(t *testing.T) {
		schedule := contributionSchedule(500, 13, 12, 0)
		if math.Abs(schedule[12]-560) > 1e-9 {
			t.Errorf("month 12 contribution = %v; want 560 (500 grown 12%%)", schedule[12])
		}
	})
}

// TestSimulateMonthly tests that projections start in the current month and
// invest each contribution at the start of its month.
func TestSimulateMonthly(t *testing.T) {
	projections := simulateMonthly(1000, 100, 2026, 11, 3, 12, 0, 0)

	monthlyRate := math.Pow(1.12, 1.0/12.0) - 1
	balance := 1000.0
	wantMonths := [][2]int{{2026, 11}, {2026, 12}, {2027, 1}}

	for i, p := range projections {
		balance = (balance + 100) * (1 + monthlyRate)
		if p.Year != wantMonths[i][0] || p.Month != wantMonths[i][1] {
			t.Errorf("projection %d is %d-%02d; want %d-%02d", i, p.Year, p.Month, wantMonths[i][0], wantMonths[i][1])
		}
		if p.PortfolioValue != round2(balance) {
			t.Errorf("projection %d value = %v; want %v", i, p.PortfolioValue, round2(balance))
		}
		if want := 1000 + 100*float64(i+1); p.TotalContributed != want {
			t.Errorf("projection %d contributed = %v; want %v", i, p.TotalContributed, want)
		}
	}
}

// TestBuildSummaryTargetDate tests that the summary is dated by its final projection.
func TestBuildSummaryTargetDate(t *testing.T) {
	// Ten years from November 2026 is the 120 months up to October 2036
	projections := simulateMonthly(0, 100, 2026, 11, 120, 7, 0, 0)
	summary := buildSummary(projections, 120, 2026)

	if summary.TargetDate != "October 2036" {
		t.Errorf("TargetDate = %q; want %q", summary.TargetDate, "October 2036")
	}
}

// TestSimulateBootstrap tests the range projection's guarantees.
func TestSimulateBootstrap(t *testing.T) {
	t.Run("constant returns match simulateMonthly", func(t *testing.T) {
		returns := make([]float64, 60)
		for i := range returns {
			returns[i] = math.Pow(1.07, 1.0/12.0) - 1
		}

		got, _ := simulateBootstrap(1000, 100, 2026, 11, 120, returns, 0, 0)
		want := simulateMonthly(1000, 100, 2026, 11, 120, 7, 0, 0)

		for i := range want {
			if got[i].PortfolioValue != want[i].PortfolioValue ||
				*got[i].PessimisticValue != want[i].PortfolioValue ||
				*got[i].OptimisticValue != want[i].PortfolioValue {
				t.Fatalf("month %d: bootstrap %v [%v, %v]; want %v with no spread",
					i, got[i].PortfolioValue, *got[i].PessimisticValue, *got[i].OptimisticValue, want[i].PortfolioValue)
			}
		}
	})

	returns := syntheticReturns(240)

	t.Run("identical requests give identical results", func(t *testing.T) {
		first, firstSummary := simulateBootstrap(1000, 500, 2026, 11, 240, returns, 0, 0)
		second, secondSummary := simulateBootstrap(1000, 500, 2026, 11, 240, returns, 0, 0)
		if !reflect.DeepEqual(first, second) || !reflect.DeepEqual(firstSummary, secondSummary) {
			t.Error("two identical bootstrap runs differ")
		}
	})

	t.Run("band is ordered and widens with the horizon", func(t *testing.T) {
		projections, summary := simulateBootstrap(10000, 0, 2026, 11, 360, returns, 0, 0)

		for i, p := range projections {
			if *p.PessimisticValue > p.PortfolioValue || p.PortfolioValue > *p.OptimisticValue {
				t.Fatalf("month %d out of order: %v ≤ %v ≤ %v",
					i, *p.PessimisticValue, p.PortfolioValue, *p.OptimisticValue)
			}
		}

		spreadAt := func(month int) float64 {
			return *projections[month].OptimisticValue / *projections[month].PessimisticValue
		}
		t.Logf("Optimistic/pessimistic spread: 10y %.2f, 20y %.2f, 30y %.2f", spreadAt(119), spreadAt(239), spreadAt(359))
		if !(spreadAt(119) < spreadAt(239) && spreadAt(239) < spreadAt(359)) {
			t.Error("spread does not widen with the horizon")
		}

		if !summary.HasRange || *summary.PessimisticValue != *projections[359].PessimisticValue {
			t.Errorf("summary range %v does not match the final month", summary.PessimisticValue)
		}
	})
}

// syntheticReturns generates a fixed, volatile monthly return history.
func syntheticReturns(months int) []float64 {
	rng := rand.New(rand.NewPCG(1, 2))
	returns := make([]float64, months)
	for i := range returns {
		returns[i] = 0.006 + 0.045*rng.NormFloat64()
	}
	return returns
}
