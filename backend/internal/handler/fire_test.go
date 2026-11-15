package handler

import (
	"math"
	"reflect"
	"testing"
)

// constantReturns returns a history where every month earns the same return.
func constantReturns(r float64) []float64 {
	returns := make([]float64, 60)
	for i := range returns {
		returns[i] = r
	}
	return returns
}

// baseFireInputs is a 30-year-old retiring at 50 with the money lasting to 90.
func baseFireInputs(returns []float64) fireInputs {
	return fireInputs{
		monthlyReturns:  returns,
		monthlySpending: 2000,
		currentSavings:  10000,
		currentAge:      30,
		retirementAge:   50,
		endAge:          90,
		successRate:     95,
		startYear:       2026,
		startMonth:      11,
	}
}

// TestPlanFireClosedForms tests the plan against exact answers when every month earns the same return.
func TestPlanFireClosedForms(t *testing.T) {
	t.Run("zero real return", func(t *testing.T) {
		plan := planFire(baseFireInputs(constantReturns(0)))

		// 40 years of €2,000 a month, nothing earned
		assertClose(t, "fireNumber", plan.fireNumber, 2000*480)
		// Saving 240 months from €10,000 to €960,000
		assertClose(t, "monthlySaving", plan.monthlySaving, (960000-10000)/240.0)
	})

	t.Run("constant real return", func(t *testing.T) {
		r := math.Pow(1.04, 1.0/12.0) - 1
		plan := planFire(baseFireInputs(constantReturns(r)))

		// Withdrawals at the start of each month: an annuity-due over 480 months
		v := 1 / (1 + r)
		fireNumber := 2000 * (1 - math.Pow(v, 480)) / (1 - v)
		assertClose(t, "fireNumber", plan.fireNumber, fireNumber)

		// Contributions at the start of each month for 240 months
		growth := math.Pow(1+r, 240)
		contributionGrowth := (1 + r) * (growth - 1) / r
		assertClose(t, "monthlySaving", plan.monthlySaving, (fireNumber-10000*growth)/contributionGrowth)

		// Following the plan, the money runs out exactly at the end age
		final := plan.projections[len(plan.projections)-1]
		if math.Abs(final.PortfolioValue) > 0.01 {
			t.Errorf("final portfolio = %v; want 0", final.PortfolioValue)
		}
	})
}

// TestPlanFireMeetsSuccessRate re-simulates every path at the required saving
// and checks that the requested share of them last until the end age.
func TestPlanFireMeetsSuccessRate(t *testing.T) {
	in := baseFireInputs(syntheticReturns(240))
	plan := planFire(in)
	paths := drawPaths(in.monthlyReturns, (in.endAge-in.currentAge)*12)
	retireMonth := (in.retirementAge - in.currentAge) * 12

	lasted := 0
	for _, path := range paths {
		balance, ok := in.currentSavings, true
		for k, r := range path {
			if k < retireMonth {
				balance = (balance + plan.monthlySaving) * (1 + r)
				continue
			}
			if balance < in.monthlySpending-1e-6 {
				ok = false
				break
			}
			balance = (balance - in.monthlySpending) * (1 + r)
		}
		if ok {
			lasted++
		}
	}

	share := float64(lasted) / float64(len(paths)) * 100
	t.Logf("FIRE number €%.0f, saving €%.0f/month, %.1f%% of paths last", plan.fireNumber, plan.monthlySaving, share)
	if share < in.successRate {
		t.Errorf("%.1f%% of paths last; want at least %v%%", share, in.successRate)
	}
}

// TestPlanFireProperties tests how the plan responds to its inputs.
func TestPlanFireProperties(t *testing.T) {
	returns := syntheticReturns(240)

	t.Run("a safer plan needs more", func(t *testing.T) {
		var previous firePlan
		for i, rate := range []float64{50, 95, 99} {
			in := baseFireInputs(returns)
			in.successRate = rate
			plan := planFire(in)
			if i > 0 && (plan.fireNumber <= previous.fireNumber || plan.monthlySaving <= previous.monthlySaving) {
				t.Errorf("successRate %v: number %v / saving %v not above the previous %v / %v",
					rate, plan.fireNumber, plan.monthlySaving, previous.fireNumber, previous.monthlySaving)
			}
			previous = plan
		}
	})

	t.Run("retiring later needs less saving", func(t *testing.T) {
		plan := planFire(baseFireInputs(returns))
		if len(plan.ladder) != 59 || plan.ladder[0].RetirementAge != 31 || plan.ladder[58].RetirementAge != 89 {
			t.Fatalf("ladder spans %d ages; want 31 to 89", len(plan.ladder))
		}
		for i := 1; i < len(plan.ladder); i++ {
			if plan.ladder[i].MonthlySaving > plan.ladder[i-1].MonthlySaving {
				t.Errorf("retiring at %d needs %v, more than at %d (%v)",
					plan.ladder[i].RetirementAge, plan.ladder[i].MonthlySaving,
					plan.ladder[i-1].RetirementAge, plan.ladder[i-1].MonthlySaving)
			}
		}
		if plan.ladder[19].MonthlySaving != round2(plan.monthlySaving) {
			t.Errorf("ladder at 50 = %v; want the plan's saving %v", plan.ladder[19].MonthlySaving, round2(plan.monthlySaving))
		}
	})

	t.Run("enough savings need no saving", func(t *testing.T) {
		in := baseFireInputs(returns)
		in.currentSavings = 10_000_000
		if plan := planFire(in); plan.monthlySaving != 0 {
			t.Errorf("monthlySaving = %v; want 0", plan.monthlySaving)
		}
	})

	t.Run("projections follow the plan", func(t *testing.T) {
		plan := planFire(baseFireInputs(returns))
		if len(plan.projections) != 720 {
			t.Fatalf("got %d projections; want 720", len(plan.projections))
		}
		first, retired := plan.projections[0], plan.projections[240]
		if first.Age != 30 || first.Retired || first.Year != 2026 || first.Month != 11 {
			t.Errorf("first projection = %+v; want age 30, saving, Nov 2026", first)
		}
		if retired.Age != 50 || !retired.Retired || plan.projections[239].Retired {
			t.Errorf("retirement starts at %+v; want month 240 at age 50", retired)
		}
		for i, p := range plan.projections {
			if p.PessimisticValue > p.PortfolioValue || p.PortfolioValue > p.OptimisticValue {
				t.Fatalf("month %d out of order: %+v", i, p)
			}
		}
	})

	t.Run("identical requests give identical plans", func(t *testing.T) {
		if !reflect.DeepEqual(planFire(baseFireInputs(returns)), planFire(baseFireInputs(returns))) {
			t.Error("two identical plans differ")
		}
	})
}

// assertClose checks a value against an expected one, relative to its size.
func assertClose(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9*math.Max(1, math.Abs(want)) {
		t.Errorf("%s = %v; want %v", name, got, want)
	}
}
