package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"sort"
	"time"

	"github.com/abdonasmane/etfs-simulator/backend/internal/marketdata"
	"github.com/abdonasmane/etfs-simulator/backend/sdk/errors"
)

// --- Request Types ---

// FireRequest is the input for a FIRE (financial independence) plan. Every
// amount is in today's euros: the plan runs on returns after euro-area
// inflation, so spending and savings keep their purchasing power.
type FireRequest struct {
	// MonthlySpending is what you need per month once retired, in today's euros.
	MonthlySpending float64 `json:"monthlySpending" example:"2200"`

	// CurrentSavings is what you have invested today.
	CurrentSavings float64 `json:"currentSavings" example:"10000"`

	// CurrentAge is your age today (16-80).
	CurrentAge int `json:"currentAge" example:"30"`

	// RetirementAge is the age you want to stop working at (after CurrentAge, at most 90).
	RetirementAge int `json:"retirementAge" example:"50"`

	// EndAge is the age the money must last until (default: 90, at most 110).
	EndAge *int `json:"endAge,omitempty" example:"90"`

	// SuccessRate is the share of simulated markets the plan must survive, in percent (50-99, default: 95).
	SuccessRate *float64 `json:"successRate,omitempty" example:"95"`

	// Portfolio is a list of ETF allocations. Takes precedence over IndexSymbol.
	Portfolio []PortfolioAllocation `json:"portfolio,omitempty"`

	// IndexSymbol is the ETF symbol (e.g., "SPY"). Used when Portfolio is not provided.
	IndexSymbol *string `json:"indexSymbol,omitempty" example:"SPY"`
}

// --- Response Types ---

// FireLadderStep is the monthly saving needed to retire at a given age.
type FireLadderStep struct {
	RetirementAge int     `json:"retirementAge" example:"45"`
	MonthlySaving float64 `json:"monthlySaving" example:"1731"`
}

// FireProjection is the plan's portfolio at the end of a month, in today's euros.
type FireProjection struct {
	Year             int     `json:"year" example:"2045"`
	Month            int     `json:"month" example:"6"`
	Age              int     `json:"age" example:"48"`
	Retired          bool    `json:"retired" example:"false"`
	PortfolioValue   float64 `json:"portfolioValue" example:"610000"`
	PessimisticValue float64 `json:"pessimisticValue" example:"420000"`
	OptimisticValue  float64 `json:"optimisticValue" example:"905000"`
}

// FireSummary contains the plan's headline numbers.
type FireSummary struct {
	// FireNumber is what you need invested on the day you retire.
	FireNumber float64 `json:"fireNumber" example:"821189"`

	// SafeWithdrawalRate is yearly spending as a percent of the FIRE number.
	SafeWithdrawalRate float64 `json:"safeWithdrawalRate" example:"3.2"`

	// MonthlySaving is what to invest each month until retirement for the
	// whole plan, saving and retirement, to succeed at SuccessRate. 0 when
	// current savings already suffice.
	MonthlySaving float64 `json:"monthlySaving" example:"1731"`

	SuccessRate   float64 `json:"successRate" example:"95"`
	RetirementAge int     `json:"retirementAge" example:"50"`
	EndAge        int     `json:"endAge" example:"90"`

	// DataStartDate and DataEndDate bound the real-return history drawn from.
	DataStartDate string `json:"dataStartDate" example:"Feb 1999"`
	DataEndDate   string `json:"dataEndDate" example:"Sep 2026"`

	// Portfolio breakdown (only present when Portfolio is provided)
	Portfolio []PortfolioBreakdown `json:"portfolio,omitempty"`
}

// FireResponse is the output for a FIRE plan.
type FireResponse struct {
	Inputs      FireRequest      `json:"inputs"`
	Summary     FireSummary      `json:"summary"`
	Ladder      []FireLadderStep `json:"ladder"`
	Projections []FireProjection `json:"projections"`
}

// --- Handler ---

// handleFire computes how much is needed to retire and how much to save to get there.
//
//	@Summary		FIRE plan
//	@Description	Computes the FIRE number and the monthly saving needed to retire at a given age, by bootstrapping real (after-inflation) euro returns
//	@Tags			simulation
//	@Accept			json
//	@Produce		json
//	@Param			request	body		FireRequest	true	"FIRE parameters"
//	@Success		200		{object}	FireResponse
//	@Failure		400		{object}	ErrorResponse
//	@Failure		503		{object}	ErrorResponse
//	@Router			/api/v1/simulate/fire [post]
func (h *Handler) handleFire(w http.ResponseWriter, r *http.Request) {
	var req FireRequest
	if err := json.NewDecoder(r.Body).Decode(&req); errors.Check(err) {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate inputs
	endAge := 90
	if req.EndAge != nil {
		endAge = *req.EndAge
	}
	successRate := applyDefault(req.SuccessRate, 95)
	req.EndAge = &endAge
	req.SuccessRate = &successRate

	if req.MonthlySpending <= 0 || req.MonthlySpending > 1_000_000 {
		respondError(w, http.StatusBadRequest, "monthlySpending must be between 0 and 1000000")
		return
	}
	if req.CurrentSavings < 0 {
		respondError(w, http.StatusBadRequest, "currentSavings must be >= 0")
		return
	}
	if req.CurrentAge < 16 || req.CurrentAge > 80 {
		respondError(w, http.StatusBadRequest, "currentAge must be between 16 and 80")
		return
	}
	if req.RetirementAge <= req.CurrentAge || req.RetirementAge > 90 {
		respondError(w, http.StatusBadRequest, "retirementAge must be after currentAge and at most 90")
		return
	}
	if endAge <= req.RetirementAge || endAge > 110 {
		respondError(w, http.StatusBadRequest, "endAge must be after retirementAge and at most 110")
		return
	}
	if successRate < 50 || successRate > 99 {
		respondError(w, http.StatusBadRequest, "successRate must be between 50 and 99")
		return
	}

	ranges, err := h.resolveRangeInputs(req.Portfolio, req.IndexSymbol)
	if errors.Check(err) {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	if ranges == nil {
		respondError(w, http.StatusBadRequest, "either indexSymbol or portfolio must be provided")
		return
	}

	realReturns, err := h.indexService.RealReturns(ranges.monthlyReturns)
	if errors.Check(err) {
		respondError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	if len(realReturns) < minBootstrapMonths {
		respondError(w, http.StatusBadRequest, "not enough inflation-adjusted history for a FIRE plan")
		return
	}

	now := time.Now()
	plan := planFire(fireInputs{
		monthlyReturns:  returnValues(realReturns),
		monthlySpending: req.MonthlySpending,
		currentSavings:  req.CurrentSavings,
		currentAge:      req.CurrentAge,
		retirementAge:   req.RetirementAge,
		endAge:          endAge,
		successRate:     successRate,
		startYear:       now.Year(),
		startMonth:      int(now.Month()),
	})

	first, last := realReturns[0], realReturns[len(realReturns)-1]
	summary := FireSummary{
		FireNumber:         round2(plan.fireNumber),
		SafeWithdrawalRate: round2(12 * req.MonthlySpending / plan.fireNumber * 100),
		MonthlySaving:      round2(plan.monthlySaving),
		SuccessRate:        successRate,
		RetirementAge:      req.RetirementAge,
		EndAge:             endAge,
		DataStartDate:      time.Date(first.Year, time.Month(first.Month), 1, 0, 0, 0, 0, time.UTC).Format("Jan 2006"),
		DataEndDate:        time.Date(last.Year, time.Month(last.Month), 1, 0, 0, 0, 0, time.UTC).Format("Jan 2006"),
		Portfolio:          ranges.breakdown,
	}

	slog.Debug("fire plan completed",
		slog.Float64("spending", req.MonthlySpending),
		slog.Int("retirement_age", req.RetirementAge),
		slog.Float64("fire_number", summary.FireNumber),
		slog.Float64("monthly_saving", summary.MonthlySaving),
	)

	respondJSON(w, http.StatusOK, FireResponse{
		Inputs:      req,
		Summary:     summary,
		Ladder:      plan.ladder,
		Projections: plan.projections,
	})
}

// --- Plan Logic ---

// fireInputs holds a validated FIRE plan request in real terms.
type fireInputs struct {
	monthlyReturns            []float64
	monthlySpending           float64
	currentSavings            float64
	currentAge, retirementAge int
	endAge                    int
	successRate               float64
	startYear, startMonth     int
}

// firePlan holds the computed plan.
type firePlan struct {
	fireNumber    float64
	monthlySaving float64
	ladder        []FireLadderStep
	projections   []FireProjection
}

// planFire runs the plan over bootstrapped paths of real monthly returns, each
// covering both the saving and the retirement phase so sequence risk counts
// in both. Contributions and withdrawals both happen at the start of a month.
//
// Nothing needs a search, because both answers have closed forms per path:
//   - The amount needed at the start of month k to fund withdrawals through
//     the end age is need[k] = spending + need[k+1] / (1 + r[k]), worked
//     backwards from need[end] = 0. The FIRE number is the successRate
//     percentile of need at retirement across paths.
//   - Wealth at retirement is savings·growth + saving·contributionGrowth, which
//     is linear in the monthly saving, so each path's minimum saving is exact.
//     The required saving is the successRate percentile of those minimums;
//     at that saving, successRate% of paths last until the end age.
func planFire(in fireInputs) firePlan {
	totalMonths := (in.endAge - in.currentAge) * 12
	retireMonth := (in.retirementAge - in.currentAge) * 12
	paths := drawPaths(in.monthlyReturns, totalMonths)

	// Retiring at age currentAge+1 … endAge-1, i.e. after 12, 24, … months
	ladderAges := in.endAge - in.currentAge - 1
	savingsByAge := make([][]float64, ladderAges)
	for a := range savingsByAge {
		savingsByAge[a] = make([]float64, bootstrapPaths)
	}
	needsAtRetirement := make([]float64, bootstrapPaths)
	need := make([]float64, totalMonths+1)

	for p, path := range paths {
		need[totalMonths] = 0
		for k := totalMonths - 1; k >= 0; k-- {
			need[k] = in.monthlySpending + need[k+1]/(1+path[k])
		}
		needsAtRetirement[p] = need[retireMonth]

		growth, contributionGrowth := 1.0, 0.0
		for k := range totalMonths - 12 {
			growth *= 1 + path[k]
			contributionGrowth = (contributionGrowth + 1) * (1 + path[k])
			if (k+1)%12 != 0 {
				continue
			}
			saving := (need[k+1] - in.currentSavings*growth) / contributionGrowth
			savingsByAge[(k+1)/12-1][p] = max(0, saving)
		}
	}

	sort.Float64s(needsAtRetirement)
	ladder := make([]FireLadderStep, ladderAges)
	for a, savings := range savingsByAge {
		sort.Float64s(savings)
		ladder[a] = FireLadderStep{
			RetirementAge: in.currentAge + a + 1,
			MonthlySaving: round2(marketdata.Percentile(savings, in.successRate)),
		}
	}
	monthlySaving := marketdata.Percentile(savingsByAge[in.retirementAge-in.currentAge-1], in.successRate)

	return firePlan{
		fireNumber:    marketdata.Percentile(needsAtRetirement, in.successRate),
		monthlySaving: monthlySaving,
		ladder:        ladder,
		projections:   projectFire(in, paths, retireMonth, monthlySaving),
	}
}

// projectFire follows the plan at the required monthly saving and reports the
// 5th/50th/95th percentile portfolio of every month. A path that runs out
// stays at zero.
func projectFire(in fireInputs, paths [][]float64, retireMonth int, monthlySaving float64) []FireProjection {
	totalMonths := len(paths[0])
	balances := make([]float64, len(paths))
	for p := range balances {
		balances[p] = in.currentSavings
	}
	sorted := make([]float64, len(paths))

	projections := make([]FireProjection, 0, totalMonths)
	for k := range totalMonths {
		retired := k >= retireMonth
		for p, path := range paths {
			if retired {
				balances[p] = max(0, balances[p]-in.monthlySpending) * (1 + path[k])
			} else {
				balances[p] = (balances[p] + monthlySaving) * (1 + path[k])
			}
		}

		copy(sorted, balances)
		sort.Float64s(sorted)
		year, month := monthAt(in.startYear, in.startMonth, k)
		projections = append(projections, FireProjection{
			Year:             year,
			Month:            month,
			Age:              in.currentAge + k/12,
			Retired:          retired,
			PortfolioValue:   round2(marketdata.Percentile(sorted, 50)),
			PessimisticValue: round2(marketdata.Percentile(sorted, 5)),
			OptimisticValue:  round2(marketdata.Percentile(sorted, 95)),
		})
	}
	return projections
}
