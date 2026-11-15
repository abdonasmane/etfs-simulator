package handler

import (
	"encoding/json"
	"log/slog"
	"math"
	"math/rand/v2"
	"net/http"
	"sort"
	"time"

	"github.com/abdonasmane/etfs-simulator/backend/internal/marketdata"
	"github.com/abdonasmane/etfs-simulator/backend/sdk/errors"
)

// --- Request Types ---

// PortfolioAllocation represents an ETF and its weight in a portfolio.
type PortfolioAllocation struct {
	// Symbol is the ETF symbol (e.g., "SPY", "QQQ", "EFA").
	Symbol string `json:"symbol" example:"SPY"`

	// Weight is the allocation percentage (0-100). All weights must sum to 100.
	Weight float64 `json:"weight" example:"60"`
}

// SimulateByYearsRequest is the input for simulating by number of years.
type SimulateByYearsRequest struct {
	// InitialInvestment is the starting amount.
	InitialInvestment float64 `json:"initialInvestment" example:"1000"`

	// MonthlyContribution is the starting monthly contribution amount.
	MonthlyContribution float64 `json:"monthlyContribution" example:"500"`

	// Years is the number of years to simulate (1-50).
	Years int `json:"years" example:"10"`

	// Portfolio is a list of ETF allocations. If provided, calculates blended returns with range.
	Portfolio []PortfolioAllocation `json:"portfolio,omitempty"`

	// IndexSymbol is the market index symbol (e.g., "SPY", "QQQ"). If provided, returns range projections.
	// Ignored if Portfolio is provided.
	IndexSymbol *string `json:"indexSymbol,omitempty" example:"SPY"`

	// AnnualReturnRate is the expected annual return percentage (default: 7.0). Ignored if IndexSymbol or Portfolio is provided.
	AnnualReturnRate *float64 `json:"annualReturnRate,omitempty" example:"7.0"`

	// ContributionGrowthRate is the annual percentage increase in contributions (default: 0).
	// Mutually exclusive with ContributionGrowthAmount.
	ContributionGrowthRate *float64 `json:"contributionGrowthRate,omitempty" example:"3.0"`

	// ContributionGrowthAmount is a fixed yearly euro increase applied stepwise
	// at each anniversary: the monthly contribution stays flat for 12 months,
	// then jumps by this amount on month 13 / 25 / 37 … (e.g., 500 with a
	// €500/mo base → year 1 is €500/mo, year 2 is €1000/mo, year 3 is €1500/mo).
	// Mutually exclusive with ContributionGrowthRate.
	ContributionGrowthAmount *float64 `json:"contributionGrowthAmount,omitempty" example:"500"`
}

// SimulateByTargetRequest is the input for simulating until a target date.
type SimulateByTargetRequest struct {
	// InitialInvestment is the starting amount.
	InitialInvestment float64 `json:"initialInvestment" example:"1000"`

	// MonthlyContribution is the starting monthly contribution amount.
	MonthlyContribution float64 `json:"monthlyContribution" example:"500"`

	// TargetYear is the target year (e.g., 2035).
	TargetYear int `json:"targetYear" example:"2035"`

	// TargetMonth is the target month (1-12). Defaults to 12 (December).
	TargetMonth *int `json:"targetMonth,omitempty" example:"6"`

	// Portfolio is a list of ETF allocations. If provided, calculates blended returns with range.
	Portfolio []PortfolioAllocation `json:"portfolio,omitempty"`

	// IndexSymbol is the market index symbol (e.g., "SPY", "QQQ"). If provided, returns range projections.
	// Ignored if Portfolio is provided.
	IndexSymbol *string `json:"indexSymbol,omitempty" example:"SPY"`

	// AnnualReturnRate is the expected annual return percentage (default: 7.0). Ignored if IndexSymbol or Portfolio is provided.
	AnnualReturnRate *float64 `json:"annualReturnRate,omitempty" example:"7.0"`

	// ContributionGrowthRate is the annual percentage increase in contributions (default: 0).
	// Mutually exclusive with ContributionGrowthAmount.
	ContributionGrowthRate *float64 `json:"contributionGrowthRate,omitempty" example:"3.0"`

	// ContributionGrowthAmount is a fixed yearly euro increase applied stepwise
	// at each anniversary: the monthly contribution stays flat for 12 months,
	// then jumps by this amount on month 13 / 25 / 37 … (e.g., 500 with a
	// €500/mo base → year 1 is €500/mo, year 2 is €1000/mo, year 3 is €1500/mo).
	// Mutually exclusive with ContributionGrowthRate.
	ContributionGrowthAmount *float64 `json:"contributionGrowthAmount,omitempty" example:"500"`
}

// --- Response Types ---

// MonthProjection represents the portfolio state at the end of a month.
type MonthProjection struct {
	Year                int     `json:"year" example:"2025"`
	Month               int     `json:"month" example:"6"`
	MonthlyContribution float64 `json:"monthlyContribution" example:"515.00"`
	TotalContributed    float64 `json:"totalContributed" example:"4000"`
	PortfolioValue      float64 `json:"portfolioValue" example:"4150.25"`

	// Range values (only present when IndexSymbol is provided)
	PessimisticValue *float64 `json:"pessimisticValue,omitempty" example:"3950.00"`
	OptimisticValue  *float64 `json:"optimisticValue,omitempty" example:"4400.00"`
}

// ContributionMilestone shows the monthly contribution at key years.
type ContributionMilestone struct {
	Year                int     `json:"year" example:"2030"`
	YearsFromNow        int     `json:"yearsFromNow" example:"5"`
	MonthlyContribution float64 `json:"monthlyContribution" example:"608.33"`
}

// PortfolioBreakdown shows the allocation and expected return for each ETF.
type PortfolioBreakdown struct {
	Symbol       string  `json:"symbol" example:"SPY"`
	Name         string  `json:"name" example:"S&P 500"`
	Weight       float64 `json:"weight" example:"60"`
	MedianReturn float64 `json:"medianReturn" example:"8.7"`
}

// SimulateSummary contains the final simulation results.
type SimulateSummary struct {
	TargetDate               string  `json:"targetDate" example:"December 2035"`
	FinalValue               float64 `json:"finalValue" example:"102601.08"`
	TotalContributed         float64 `json:"totalContributed" example:"61000"`
	TotalGain                float64 `json:"totalGain" example:"41601.08"`
	PercentageGain           float64 `json:"percentageGain" example:"68.2"`
	TotalMonths              int     `json:"totalMonths" example:"120"`
	FinalMonthlyContribution float64 `json:"finalMonthlyContribution" example:"672.75"`

	// ContributionMilestones shows how contributions grow over time.
	ContributionMilestones []ContributionMilestone `json:"contributionMilestones"`

	// Range values (only present when IndexSymbol or Portfolio is provided)
	HasRange           bool     `json:"hasRange"`
	PessimisticValue   *float64 `json:"pessimisticValue,omitempty" example:"85000.00"`
	OptimisticValue    *float64 `json:"optimisticValue,omitempty" example:"125000.00"`
	PessimisticGain    *float64 `json:"pessimisticGain,omitempty" example:"24000.00"`
	OptimisticGain     *float64 `json:"optimisticGain,omitempty" example:"64000.00"`
	PessimisticPercent *float64 `json:"pessimisticPercent,omitempty" example:"39.3"`
	OptimisticPercent  *float64 `json:"optimisticPercent,omitempty" example:"104.9"`

	// Portfolio breakdown (only present when Portfolio is provided)
	Portfolio           []PortfolioBreakdown `json:"portfolio,omitempty"`
	BlendedMedianReturn *float64             `json:"blendedMedianReturn,omitempty" example:"9.2"`
}

// SimulateByYearsResponse is the output for years-based simulation.
type SimulateByYearsResponse struct {
	Inputs      SimulateByYearsRequest `json:"inputs"`
	Projections []MonthProjection      `json:"projections"`
	Summary     SimulateSummary        `json:"summary"`
}

// SimulateByTargetResponse is the output for target-date simulation.
type SimulateByTargetResponse struct {
	Inputs      SimulateByTargetRequest `json:"inputs"`
	Projections []MonthProjection       `json:"projections"`
	Summary     SimulateSummary         `json:"summary"`
}

// --- Handlers ---

// handleSimulateByYears runs a simulation for a specified number of years.
//
//	@Summary		Simulate by years
//	@Description	Calculates projected portfolio value for a given number of years
//	@Tags			simulation
//	@Accept			json
//	@Produce		json
//	@Param			request	body		SimulateByYearsRequest	true	"Simulation parameters"
//	@Success		200		{object}	SimulateByYearsResponse
//	@Failure		400		{object}	ErrorResponse
//	@Router			/api/v1/simulate/years [post]
func (h *Handler) handleSimulateByYears(w http.ResponseWriter, r *http.Request) {
	var req SimulateByYearsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); errors.Check(err) {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate inputs
	if req.InitialInvestment < 0 {
		respondError(w, http.StatusBadRequest, "initialInvestment must be >= 0")
		return
	}
	if req.MonthlyContribution < 0 {
		respondError(w, http.StatusBadRequest, "monthlyContribution must be >= 0")
		return
	}
	if req.Years < 1 || req.Years > 50 {
		respondError(w, http.StatusBadRequest, "years must be between 1 and 50")
		return
	}

	// Determine return source: Portfolio > IndexSymbol > AnnualReturnRate
	ranges, err := h.resolveRangeInputs(req.Portfolio, req.IndexSymbol)
	if errors.Check(err) {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Apply defaults
	var annualRate float64
	if ranges != nil {
		annualRate = ranges.medianReturn
	} else {
		annualRate = applyDefault(req.AnnualReturnRate, 7.0)
	}
	contributionGrowth, contributionGrowthAmount, growthErr := resolveContributionGrowth(
		req.ContributionGrowthRate, req.ContributionGrowthAmount,
	)
	if errors.Check(growthErr) {
		respondError(w, http.StatusBadRequest, growthErr.Error())
		return
	}
	req.AnnualReturnRate = &annualRate
	req.ContributionGrowthRate = &contributionGrowth
	req.ContributionGrowthAmount = &contributionGrowthAmount

	// Calculate dates
	now := time.Now()
	startYear := now.Year()
	startMonth := int(now.Month())
	totalMonths := req.Years * 12

	// Run simulation(s)
	var projections []MonthProjection
	var summary SimulateSummary

	if ranges != nil {
		// Bootstrap the return history for the range
		projections, summary = simulateBootstrap(
			req.InitialInvestment,
			req.MonthlyContribution,
			startYear, startMonth,
			totalMonths,
			returnValues(ranges.monthlyReturns),
			contributionGrowth, contributionGrowthAmount,
		)
		// Add portfolio info if applicable
		if ranges.breakdown != nil {
			summary.Portfolio = ranges.breakdown
			summary.BlendedMedianReturn = ranges.blendedMedian
		}
	} else {
		// Single simulation
		projections = simulateMonthly(
			req.InitialInvestment,
			req.MonthlyContribution,
			startYear, startMonth,
			totalMonths,
			annualRate,
			contributionGrowth, contributionGrowthAmount,
		)
		summary = buildSummary(projections, totalMonths, startYear)
	}

	slog.Debug("simulation by years completed",
		slog.Float64("initial", req.InitialInvestment),
		slog.Float64("monthly", req.MonthlyContribution),
		slog.Int("years", req.Years),
		slog.Float64("contribution_growth", contributionGrowth),
		slog.Float64("contribution_growth_amount", contributionGrowthAmount),
		slog.Float64("final_value", summary.FinalValue),
		slog.Bool("has_range", summary.HasRange),
	)

	respondJSON(w, http.StatusOK, SimulateByYearsResponse{
		Inputs:      req,
		Projections: projections,
		Summary:     summary,
	})
}

// handleSimulateByTarget runs a simulation until a target date.
//
//	@Summary		Simulate by target date
//	@Description	Calculates projected portfolio value until a specific month and year
//	@Tags			simulation
//	@Accept			json
//	@Produce		json
//	@Param			request	body		SimulateByTargetRequest	true	"Simulation parameters"
//	@Success		200		{object}	SimulateByTargetResponse
//	@Failure		400		{object}	ErrorResponse
//	@Router			/api/v1/simulate/target [post]
func (h *Handler) handleSimulateByTarget(w http.ResponseWriter, r *http.Request) {
	var req SimulateByTargetRequest
	if err := json.NewDecoder(r.Body).Decode(&req); errors.Check(err) {
		respondError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate inputs
	if req.InitialInvestment < 0 {
		respondError(w, http.StatusBadRequest, "initialInvestment must be >= 0")
		return
	}
	if req.MonthlyContribution < 0 {
		respondError(w, http.StatusBadRequest, "monthlyContribution must be >= 0")
		return
	}

	// Default target month to December
	endMonth := 12
	if req.TargetMonth != nil {
		endMonth = *req.TargetMonth
	}
	req.TargetMonth = &endMonth

	if endMonth < 1 || endMonth > 12 {
		respondError(w, http.StatusBadRequest, "targetMonth must be between 1 and 12")
		return
	}

	// Validate target date is in the future
	now := time.Now()
	startYear := now.Year()
	startMonth := int(now.Month())

	if req.TargetYear < startYear || (req.TargetYear == startYear && endMonth <= startMonth) {
		respondError(w, http.StatusBadRequest, "target date must be in the future")
		return
	}

	// Calculate total months, counting both the current and the target month:
	// contributions start this month, as in What If mode
	totalMonths := (req.TargetYear-startYear)*12 + (endMonth - startMonth) + 1
	if totalMonths > 600 {
		respondError(w, http.StatusBadRequest, "simulation period cannot exceed 50 years")
		return
	}

	// Determine return source: Portfolio > IndexSymbol > AnnualReturnRate
	ranges, err := h.resolveRangeInputs(req.Portfolio, req.IndexSymbol)
	if errors.Check(err) {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	// Apply defaults
	var annualRate float64
	if ranges != nil {
		annualRate = ranges.medianReturn
	} else {
		annualRate = applyDefault(req.AnnualReturnRate, 7.0)
	}
	contributionGrowth, contributionGrowthAmount, growthErr := resolveContributionGrowth(
		req.ContributionGrowthRate, req.ContributionGrowthAmount,
	)
	if errors.Check(growthErr) {
		respondError(w, http.StatusBadRequest, growthErr.Error())
		return
	}
	req.AnnualReturnRate = &annualRate
	req.ContributionGrowthRate = &contributionGrowth
	req.ContributionGrowthAmount = &contributionGrowthAmount

	// Run simulation(s)
	var projections []MonthProjection
	var summary SimulateSummary

	if ranges != nil {
		// Bootstrap the return history for the range
		projections, summary = simulateBootstrap(
			req.InitialInvestment,
			req.MonthlyContribution,
			startYear, startMonth,
			totalMonths,
			returnValues(ranges.monthlyReturns),
			contributionGrowth, contributionGrowthAmount,
		)
		// Add portfolio info if applicable
		if ranges.breakdown != nil {
			summary.Portfolio = ranges.breakdown
			summary.BlendedMedianReturn = ranges.blendedMedian
		}
	} else {
		// Single simulation
		projections = simulateMonthly(
			req.InitialInvestment,
			req.MonthlyContribution,
			startYear, startMonth,
			totalMonths,
			annualRate,
			contributionGrowth, contributionGrowthAmount,
		)
		summary = buildSummary(projections, totalMonths, startYear)
	}

	slog.Debug("simulation by target completed",
		slog.Float64("initial", req.InitialInvestment),
		slog.Float64("monthly", req.MonthlyContribution),
		slog.String("target", summary.TargetDate),
		slog.Float64("contribution_growth", contributionGrowth),
		slog.Float64("contribution_growth_amount", contributionGrowthAmount),
		slog.Float64("final_value", summary.FinalValue),
		slog.Bool("has_range", summary.HasRange),
	)

	respondJSON(w, http.StatusOK, SimulateByTargetResponse{
		Inputs:      req,
		Projections: projections,
		Summary:     summary,
	})
}

// --- Shared Logic ---

// applyDefault returns the pointer value or a default.
func applyDefault(ptr *float64, defaultVal float64) float64 {
	if ptr != nil {
		return *ptr
	}
	return defaultVal
}

// resolveContributionGrowth normalizes the two contribution-growth inputs.
// Callers may supply at most one of them — supplying both is rejected so
// requests are unambiguous (the underlying simulator can apply both, but the
// UI/UX contract is "pick one mode"). Returns rate, amount, and a validation
// error if anything is out of bounds.
func resolveContributionGrowth(rate, amount *float64) (float64, float64, error) {
	r := applyDefault(rate, 0.0)
	a := applyDefault(amount, 0.0)
	if rate != nil && amount != nil && *rate > 0 && *amount > 0 {
		return 0, 0, errors.New(
			"specify either contributionGrowthRate or contributionGrowthAmount, not both",
		)
	}
	if r < 0 || r > 20 {
		return 0, 0, errors.New("contributionGrowthRate must be between 0 and 20")
	}
	if a < 0 || a > 10000 {
		return 0, 0, errors.New("contributionGrowthAmount must be between 0 and 10000")
	}
	return r, a, nil
}

// contributionSchedule returns the amount contributed in each month.
//
// Two contribution-growth modes are supported (handlers reject requests that
// set both):
//   - contributionGrowth is an annual percentage compounded monthly — i.e. the
//     monthly contribution grows smoothly each month so the year-over-year
//     change matches the configured percentage.
//   - contributionGrowthAmount is a flat annual euro increase applied
//     STEPWISE at year anniversaries: the monthly contribution stays flat for
//     12 months, then jumps by the configured amount on month 13, 25, 37, …
//
// Both default to 0.
func contributionSchedule(
	monthlyBase float64,
	totalMonths int,
	contributionGrowth, contributionGrowthAmount float64,
) []float64 {
	monthlyContributionGrowth := math.Pow(1+contributionGrowth/100, 1.0/12.0) - 1

	schedule := make([]float64, totalMonths)
	currentContribution := monthlyBase

	for i := range schedule {
		// At each year anniversary (i = 12, 24, 36, …) bump the monthly
		// contribution by the fixed yearly amount BEFORE recording this
		// month, so the new value applies to all 12 months of the new year.
		if i > 0 && i%12 == 0 {
			currentContribution += contributionGrowthAmount
		}

		schedule[i] = currentContribution

		// Smooth percentage compounding for next month (no-op when rate is 0).
		currentContribution *= (1 + monthlyContributionGrowth)
	}

	return schedule
}

// monthAt returns the calendar year and month that lies i months after the start month.
func monthAt(startYear, startMonth, i int) (int, int) {
	offset := startMonth - 1 + i
	return startYear + offset/12, offset%12 + 1
}

// simulateMonthly calculates month-by-month portfolio growth with growing contributions.
//
// The first projected month is the current one. Each contribution is invested
// at the START of its month and grows with it — the same convention as What If
// mode, which invests on the first trading day of each month.
func simulateMonthly(
	initial, monthlyBase float64,
	startYear, startMonth, totalMonths int,
	annualRate, contributionGrowth, contributionGrowthAmount float64,
) []MonthProjection {
	monthlyReturnRate := math.Pow(1+annualRate/100, 1.0/12.0) - 1

	projections := make([]MonthProjection, 0, totalMonths)
	balance := initial
	totalContributed := initial

	for i, contribution := range contributionSchedule(monthlyBase, totalMonths, contributionGrowth, contributionGrowthAmount) {
		balance = (balance + contribution) * (1 + monthlyReturnRate)
		totalContributed += contribution

		year, month := monthAt(startYear, startMonth, i)
		projections = append(projections, MonthProjection{
			Year:                year,
			Month:               month,
			MonthlyContribution: round2(contribution),
			TotalContributed:    round2(totalContributed),
			PortfolioValue:      round2(balance),
		})
	}

	return projections
}

// buildSummary creates the summary from projections.
func buildSummary(projections []MonthProjection, totalMonths, startYear int) SimulateSummary {
	finalProjection := projections[len(projections)-1]
	totalContributed := finalProjection.TotalContributed
	totalGain := finalProjection.PortfolioValue - totalContributed

	percentageGain := 0.0
	if totalContributed > 0 {
		percentageGain = round1((totalGain / totalContributed) * 100)
	}

	targetDate := time.Month(finalProjection.Month).String() + " " + time.Date(finalProjection.Year, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006")

	// Build contribution milestones
	milestones := buildContributionMilestones(projections, startYear)

	return SimulateSummary{
		TargetDate:               targetDate,
		FinalValue:               round2(finalProjection.PortfolioValue),
		TotalContributed:         round2(totalContributed),
		TotalGain:                round2(totalGain),
		PercentageGain:           percentageGain,
		TotalMonths:              totalMonths,
		FinalMonthlyContribution: finalProjection.MonthlyContribution,
		ContributionMilestones:   milestones,
	}
}

// buildContributionMilestones extracts contribution values at key years (now, 5, 10, 15, 20, etc.).
func buildContributionMilestones(projections []MonthProjection, startYear int) []ContributionMilestone {
	milestones := []ContributionMilestone{}

	// Find milestones at specific intervals
	milestoneYears := map[int]bool{}
	totalYears := projections[len(projections)-1].Year - startYear

	// Add milestones at 5-year intervals, plus the final year
	for y := 5; y <= totalYears; y += 5 {
		milestoneYears[startYear+y] = true
	}
	// Always include final year
	milestoneYears[projections[len(projections)-1].Year] = true

	// Track which years we've added
	addedYears := map[int]bool{}

	for _, p := range projections {
		// Only add January projections (or first occurrence of a milestone year)
		if milestoneYears[p.Year] && !addedYears[p.Year] && p.Month == 1 {
			milestones = append(milestones, ContributionMilestone{
				Year:                p.Year,
				YearsFromNow:        p.Year - startYear,
				MonthlyContribution: p.MonthlyContribution,
			})
			addedYears[p.Year] = true
		}
	}

	// If final year wasn't January, add the final projection
	finalProj := projections[len(projections)-1]
	if !addedYears[finalProj.Year] {
		milestones = append(milestones, ContributionMilestone{
			Year:                finalProj.Year,
			YearsFromNow:        finalProj.Year - startYear,
			MonthlyContribution: finalProj.MonthlyContribution,
		})
	}

	return milestones
}

// round2 rounds to 2 decimal places.
func round2(val float64) float64 {
	return math.Round(val*100) / 100
}

// round1 rounds to 1 decimal place.
func round1(val float64) float64 {
	return math.Round(val*10) / 10
}

// --- Range Projections ---

// Range projections bootstrap the real monthly return history: each path
// chains random 12-month blocks of it (keeping crashes and recoveries within a
// year intact), and the band is the 5th/50th/95th percentile across paths per
// month. Unlike replaying fixed historical windows, this keeps working when the
// horizon outgrows the available history, without the band collapsing. The
// fixed seed makes identical requests return identical results.
const (
	bootstrapPaths       = 2000
	bootstrapBlockMonths = 12
	bootstrapSeed        = 42

	// minBootstrapMonths matches the 3-year minimum history the index service
	// requires before offering statistical projections.
	minBootstrapMonths = 36
)

// rangeInputs holds what a range projection needs: the monthly return history
// to bootstrap from, plus the portfolio details echoed in the summary.
type rangeInputs struct {
	monthlyReturns []marketdata.MonthlyReturn
	medianReturn   float64
	breakdown      []PortfolioBreakdown
	blendedMedian  *float64
}

// resolveRangeInputs picks the return source by precedence: Portfolio >
// IndexSymbol. It returns nil inputs when neither is set, meaning the caller
// simulates a fixed annual rate instead.
func (h *Handler) resolveRangeInputs(portfolio []PortfolioAllocation, indexSymbol *string) (*rangeInputs, error) {
	var inputs *rangeInputs

	if len(portfolio) > 0 {
		// Portfolio takes precedence
		result, err := h.calculatePortfolioRates(portfolio)
		if errors.Check(err) {
			return nil, err
		}
		median := round1(result.medianReturn)
		inputs = &rangeInputs{
			monthlyReturns: result.monthlyReturns,
			medianReturn:   result.medianReturn,
			breakdown:      result.breakdown,
			blendedMedian:  &median,
		}
	} else if indexSymbol != nil && *indexSymbol != "" {
		// Single index
		info, ok := h.indexService.GetIndex(*indexSymbol)
		if !ok {
			return nil, errors.New("unknown index symbol: " + *indexSymbol)
		}
		if info.RollingPeriodYears == 0 {
			return nil, errors.New(*indexSymbol + " has too little history (" + info.DataStartDate +
				" — under 3 years) for statistical projections. " +
				"Use What If mode to replay its actual price history.")
		}
		inputs = &rangeInputs{
			monthlyReturns: info.MonthlyReturns,
			medianReturn:   info.MedianReturn,
		}
	} else {
		return nil, nil
	}

	if len(inputs.monthlyReturns) < minBootstrapMonths {
		return nil, errors.Errorf(
			"only %d months of shared history (need %d) for statistical projections. "+
				"Use What If mode to replay the actual price history.",
			len(inputs.monthlyReturns), minBootstrapMonths,
		)
	}

	return inputs, nil
}

// portfolioResult holds the blended returns and breakdown for a portfolio.
type portfolioResult struct {
	medianReturn   float64
	monthlyReturns []marketdata.MonthlyReturn
	breakdown      []PortfolioBreakdown
}

// calculatePortfolioRates calculates weighted average returns for a portfolio.
// Monthly returns are blended only over the months every member has data for,
// which amounts to rebalancing back to the target weights each month.
func (h *Handler) calculatePortfolioRates(allocations []PortfolioAllocation) (*portfolioResult, error) {
	if len(allocations) == 0 {
		return nil, errors.New("portfolio cannot be empty")
	}

	// Validate weights sum to 100
	var totalWeight float64
	for _, a := range allocations {
		if a.Weight <= 0 {
			return nil, errors.New("weight must be positive for symbol: " + a.Symbol)
		}
		totalWeight += a.Weight
	}
	if math.Abs(totalWeight-100) > 0.01 {
		return nil, errors.New("portfolio weights must sum to 100")
	}

	// Calculate weighted average returns, keyed by month for alignment
	var medianSum float64
	blended := make(map[int]float64)
	members := make(map[int]int)
	breakdown := make([]PortfolioBreakdown, 0, len(allocations))

	for _, a := range allocations {
		info, ok := h.indexService.GetIndex(a.Symbol)
		if !ok {
			return nil, errors.New("unknown index symbol: " + a.Symbol)
		}

		weight := a.Weight / 100.0 // Convert to decimal
		medianSum += info.MedianReturn * weight
		for _, r := range info.MonthlyReturns {
			key := r.Year*12 + r.Month - 1
			blended[key] += r.Return * weight
			members[key]++
		}

		breakdown = append(breakdown, PortfolioBreakdown{
			Symbol:       a.Symbol,
			Name:         info.Name,
			Weight:       a.Weight,
			MedianReturn: round1(info.MedianReturn),
		})
	}

	months := make([]int, 0, len(blended))
	for key := range blended {
		if members[key] == len(allocations) {
			months = append(months, key)
		}
	}
	sort.Ints(months)

	monthlyReturns := make([]marketdata.MonthlyReturn, len(months))
	for i, key := range months {
		monthlyReturns[i] = marketdata.MonthlyReturn{Year: key / 12, Month: key%12 + 1, Return: blended[key]}
	}

	return &portfolioResult{
		medianReturn:   medianSum,
		monthlyReturns: monthlyReturns,
		breakdown:      breakdown,
	}, nil
}

// returnValues extracts the return series a bootstrap draws from.
func returnValues(returns []marketdata.MonthlyReturn) []float64 {
	values := make([]float64, len(returns))
	for i, r := range returns {
		values[i] = r.Return
	}
	return values
}

// drawPaths draws bootstrapPaths return paths of the given length from the
// history (see Range Projections above). Draws go month by month across all
// paths, so every caller gets the same paths for the same inputs.
func drawPaths(monthlyReturns []float64, months int) [][]float64 {
	rng := rand.New(rand.NewPCG(bootstrapSeed, bootstrapSeed))

	paths := make([][]float64, bootstrapPaths)
	for p := range paths {
		paths[p] = make([]float64, months)
	}
	blockStarts := make([]int, bootstrapPaths)

	for i := range months {
		offset := i % bootstrapBlockMonths
		for p := range paths {
			if offset == 0 {
				blockStarts[p] = rng.IntN(len(monthlyReturns))
			}
			// Blocks starting near the end wrap to the start of the history,
			// so every month is equally likely to be drawn
			paths[p][i] = monthlyReturns[(blockStarts[p]+offset)%len(monthlyReturns)]
		}
	}
	return paths
}

// simulateBootstrap projects the 5th, 50th, and 95th percentile portfolio
// value of every month across bootstrapped return paths, using the same
// contribution timing as simulateMonthly.
func simulateBootstrap(
	initial, monthlyBase float64,
	startYear, startMonth, totalMonths int,
	monthlyReturns []float64,
	contributionGrowth, contributionGrowthAmount float64,
) ([]MonthProjection, SimulateSummary) {
	paths := drawPaths(monthlyReturns, totalMonths)

	balances := make([]float64, bootstrapPaths)
	for p := range balances {
		balances[p] = initial
	}
	sorted := make([]float64, bootstrapPaths)

	projections := make([]MonthProjection, 0, totalMonths)
	totalContributed := initial

	for i, contribution := range contributionSchedule(monthlyBase, totalMonths, contributionGrowth, contributionGrowthAmount) {
		for p := range balances {
			balances[p] = (balances[p] + contribution) * (1 + paths[p][i])
		}
		totalContributed += contribution

		copy(sorted, balances)
		sort.Float64s(sorted)
		pessVal := round2(marketdata.Percentile(sorted, 5))
		optVal := round2(marketdata.Percentile(sorted, 95))

		year, month := monthAt(startYear, startMonth, i)
		projections = append(projections, MonthProjection{
			Year:                year,
			Month:               month,
			MonthlyContribution: round2(contribution),
			TotalContributed:    round2(totalContributed),
			PortfolioValue:      round2(marketdata.Percentile(sorted, 50)),
			PessimisticValue:    &pessVal,
			OptimisticValue:     &optVal,
		})
	}

	// Build summary with range
	summary := buildSummary(projections, totalMonths, startYear)

	// Add range values to summary
	final := projections[len(projections)-1]
	totalContributed = summary.TotalContributed

	pessGain := *final.PessimisticValue - totalContributed
	optGain := *final.OptimisticValue - totalContributed

	var pessPercent, optPercent float64
	if totalContributed > 0 {
		pessPercent = round1((pessGain / totalContributed) * 100)
		optPercent = round1((optGain / totalContributed) * 100)
	}

	pessValue := *final.PessimisticValue
	optValue := *final.OptimisticValue
	pessGainRounded := round2(pessGain)
	optGainRounded := round2(optGain)

	summary.HasRange = true
	summary.PessimisticValue = &pessValue
	summary.OptimisticValue = &optValue
	summary.PessimisticGain = &pessGainRounded
	summary.OptimisticGain = &optGainRounded
	summary.PessimisticPercent = &pessPercent
	summary.OptimisticPercent = &optPercent

	return projections, summary
}
