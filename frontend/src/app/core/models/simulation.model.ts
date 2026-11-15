/**
 * Models for the simulation API endpoints.
 * These types match the backend Go structs exactly.
 */

// --- Portfolio Types ---

/**
 * Represents an ETF allocation in a portfolio.
 */
export interface PortfolioAllocation {
  /** ETF symbol (e.g., "SPY", "QQQ", "EFA") */
  symbol: string;

  /** Allocation percentage (0-100). All weights must sum to 100. */
  weight: number;
}

/**
 * Portfolio breakdown showing allocation and expected return for each ETF.
 */
export interface PortfolioBreakdown {
  /** ETF symbol */
  symbol: string;

  /** ETF name (e.g., "S&P 500") */
  name: string;

  /** Allocation percentage */
  weight: number;

  /** Median return for this ETF */
  medianReturn: number;
}

// --- Request Types ---

/**
 * Request for simulating by number of years.
 * POST /api/v1/simulate/years
 */
export interface SimulateByYearsRequest {
  /** Starting investment amount */
  initialInvestment: number;

  /** Starting monthly contribution amount */
  monthlyContribution: number;

  /** Number of years to simulate (1-50) */
  years: number;

  /** Portfolio allocations. If provided, calculates blended returns with range. */
  portfolio?: PortfolioAllocation[];

  /** Index symbol (e.g., "SPY", "QQQ"). If provided, returns range projections. Ignored if portfolio is provided. */
  indexSymbol?: string;

  /** Expected annual return percentage (default: 7.0). Ignored if indexSymbol or portfolio is provided. */
  annualReturnRate?: number;

  /** Annual percentage increase in contributions (default: 0). Mutually exclusive with contributionGrowthAmount. */
  contributionGrowthRate?: number;

  /** Fixed annual euro increase to monthly contribution (default: 0). Mutually exclusive with contributionGrowthRate. */
  contributionGrowthAmount?: number;
}

/**
 * Request for simulating until a target date.
 * POST /api/v1/simulate/target
 */
export interface SimulateByTargetRequest {
  /** Starting investment amount */
  initialInvestment: number;

  /** Starting monthly contribution amount */
  monthlyContribution: number;

  /** Target year (e.g., 2035) */
  targetYear: number;

  /** Target month (1-12), defaults to December */
  targetMonth?: number;

  /** Portfolio allocations. If provided, calculates blended returns with range. */
  portfolio?: PortfolioAllocation[];

  /** Index symbol (e.g., "SPY", "QQQ"). If provided, returns range projections. Ignored if portfolio is provided. */
  indexSymbol?: string;

  /** Expected annual return percentage (default: 7.0). Ignored if indexSymbol or portfolio is provided. */
  annualReturnRate?: number;

  /** Annual percentage increase in contributions (default: 0). Mutually exclusive with contributionGrowthAmount. */
  contributionGrowthRate?: number;

  /** Fixed annual euro increase to monthly contribution (default: 0). Mutually exclusive with contributionGrowthRate. */
  contributionGrowthAmount?: number;
}

// --- Response Types ---

/**
 * Portfolio state at the end of a month.
 */
export interface MonthProjection {
  /** Year (e.g., 2025) */
  year: number;

  /** Month (1-12) */
  month: number;

  /** Monthly contribution for this month */
  monthlyContribution: number;

  /** Total amount contributed so far */
  totalContributed: number;

  /** Current portfolio value (median) */
  portfolioValue: number;

  /** Pessimistic portfolio value (5th percentile) - only present when indexSymbol is used */
  pessimisticValue?: number;

  /** Optimistic portfolio value (95th percentile) - only present when indexSymbol is used */
  optimisticValue?: number;
}

/**
 * Contribution milestone showing the monthly contribution at key years.
 */
export interface ContributionMilestone {
  /** The year */
  year: number;

  /** Years from now */
  yearsFromNow: number;

  /** Monthly contribution at this point */
  monthlyContribution: number;
}

/**
 * Summary of simulation results.
 */
export interface SimulateSummary {
  /** Human-readable target date (e.g., "December 2035") */
  targetDate: string;

  /** Final portfolio value (median) */
  finalValue: number;

  /** Total amount contributed */
  totalContributed: number;

  /** Total gain (median) */
  totalGain: number;

  /** Percentage gain (median) */
  percentageGain: number;

  /** Total number of months simulated */
  totalMonths: number;

  /** Final monthly contribution amount */
  finalMonthlyContribution: number;

  /** Contribution milestones showing how contributions grow over time */
  contributionMilestones: ContributionMilestone[];

  /** Whether range data is available (true when indexSymbol or portfolio was provided) */
  hasRange: boolean;

  /** Pessimistic final value (5th percentile) */
  pessimisticValue?: number;

  /** Optimistic final value (95th percentile) */
  optimisticValue?: number;

  /** Pessimistic gain */
  pessimisticGain?: number;

  /** Optimistic gain */
  optimisticGain?: number;

  /** Pessimistic percentage gain */
  pessimisticPercent?: number;

  /** Optimistic percentage gain */
  optimisticPercent?: number;

  /** Portfolio breakdown (only present when portfolio was provided) */
  portfolio?: PortfolioBreakdown[];

  /** Blended median return for portfolio */
  blendedMedianReturn?: number;

  // --- Historical simulation fields (only present when isHistorical is true) ---

  /** True when this summary represents a historical "what if" simulation */
  isHistorical?: boolean;

  /** Human-readable start date of the historical period (e.g., "January 2010") */
  historicalStartDate?: string;

  /** Money-weighted annualized return (XIRR) over the historical period; 0 when under a year */
  annualizedReturn?: number;
}

/**
 * Response for years-based simulation.
 */
export interface SimulateByYearsResponse {
  inputs: SimulateByYearsRequest;
  projections: MonthProjection[];
  summary: SimulateSummary;
}

/**
 * Response for target-date simulation.
 */
export interface SimulateByTargetResponse {
  inputs: SimulateByTargetRequest;
  projections: MonthProjection[];
  summary: SimulateSummary;
}

// --- Historical Simulation Types ---

/**
 * Request for a "what if" historical simulation.
 * POST /api/v1/simulate/historical
 */
export interface SimulateHistoricalRequest {
  /** Starting investment amount */
  initialInvestment: number;

  /** Starting monthly contribution amount */
  monthlyContribution: number;

  /** Year when the hypothetical investment started (>= 1993) */
  startYear: number;

  /** Month when the hypothetical investment started (1-12) */
  startMonth: number;

  /** Portfolio allocations. Takes precedence over indexSymbol. */
  portfolio?: PortfolioAllocation[];

  /** Index symbol (e.g., "SPY"). Used when portfolio is not provided. */
  indexSymbol?: string;

  /** Annual percentage increase in contributions (default: 0). Mutually exclusive with contributionGrowthAmount. */
  contributionGrowthRate?: number;

  /** Fixed annual euro increase to monthly contribution (default: 0). Mutually exclusive with contributionGrowthRate. */
  contributionGrowthAmount?: number;
}

/**
 * Summary of a historical simulation — real data, no ranges.
 */
export interface HistoricalSimulateSummary {
  startDate: string;
  endDate: string;
  finalValue: number;
  totalContributed: number;
  totalGain: number;
  percentageGain: number;
  totalMonths: number;
  annualizedReturn: number;
  finalMonthlyContribution: number;
  contributionMilestones: ContributionMilestone[];
  portfolio?: PortfolioBreakdown[];
}

/**
 * Single trading-day portfolio snapshot for high-resolution chart rendering.
 * Cheap shape — date + portfolio value + cumulative contribution. Complements
 * MonthProjection (which the table/comparison views still use).
 */
export interface DailyPoint {
  /** YYYY-MM-DD trading date. */
  date: string;
  portfolioValue: number;
  totalContributed: number;
}

/**
 * Response for a historical simulation.
 */
export interface SimulateHistoricalResponse {
  inputs: SimulateHistoricalRequest;
  projections: MonthProjection[];
  dailyPoints: DailyPoint[];
  summary: HistoricalSimulateSummary;
}

// --- FIRE Plan Types ---

/**
 * Request for a FIRE (financial independence) plan. All amounts are in today's euros.
 * POST /api/v1/simulate/fire
 */
export interface FireRequest {
  /** What you need per month once retired */
  monthlySpending: number;

  /** What you have invested today */
  currentSavings: number;

  /** Your age today (16-80) */
  currentAge: number;

  /** The age you want to stop working at (after currentAge, at most 90) */
  retirementAge: number;

  /** The age the money must last until (default: 90, at most 110) */
  endAge?: number;

  /** Share of simulated markets the plan must survive, in percent (50-99, default: 95) */
  successRate?: number;

  /** Portfolio allocations. Takes precedence over indexSymbol. */
  portfolio?: PortfolioAllocation[];

  /** Index symbol (e.g., "SPY"). Used when portfolio is not provided. */
  indexSymbol?: string;
}

/**
 * Monthly saving needed to retire at a given age.
 */
export interface FireLadderStep {
  retirementAge: number;
  monthlySaving: number;
}

/**
 * The plan's portfolio at the end of a month, in today's euros.
 */
export interface FireProjection {
  year: number;
  month: number;
  age: number;
  retired: boolean;
  /** Median portfolio value */
  portfolioValue: number;
  /** 5th percentile portfolio value */
  pessimisticValue: number;
  /** 95th percentile portfolio value */
  optimisticValue: number;
}

/**
 * Headline numbers of a FIRE plan.
 */
export interface FireSummary {
  /** What you need invested on the day you retire */
  fireNumber: number;

  /** Yearly spending as a percent of the FIRE number */
  safeWithdrawalRate: number;

  /** Monthly investment until retirement for the whole plan to succeed at successRate; 0 when savings suffice */
  monthlySaving: number;

  successRate: number;
  retirementAge: number;
  endAge: number;

  /** First month of the real-return history used (e.g., "Feb 1999") */
  dataStartDate: string;

  /** Last month of the real-return history used */
  dataEndDate: string;

  /** Portfolio breakdown (only present when portfolio was provided) */
  portfolio?: PortfolioBreakdown[];
}

/**
 * Response for a FIRE plan.
 */
export interface FireResponse {
  inputs: FireRequest;
  summary: FireSummary;
  ladder: FireLadderStep[];
  projections: FireProjection[];
}

// --- Comparison (What If: ETF A vs ETF B) ---

/**
 * Per-side state of an ETF-vs-ETF historical comparison. Keeps results
 * structured so we can render partial state (one side errored) without
 * losing the side that succeeded.
 */
export interface ComparisonSide {
  /** ETF symbol for this side (e.g., "SPY"). */
  symbol: string;

  /** Human-readable name when known (e.g., "S&P 500 (SPY)"). */
  name: string;

  /** Successful summary, or undefined when the fetch failed. */
  summary?: SimulateSummary;

  /** Successful projections, or undefined when the fetch failed. */
  projections?: MonthProjection[];

  /** High-resolution daily portfolio points for the chart. Optional. */
  dailyPoints?: DailyPoint[];

  /** Backend error message when the fetch failed for this side. */
  error?: string;
}

/**
 * Side-by-side ETF comparison results. The simulation page emits this when
 * the user enabled "Compare with another ETF" in What If mode.
 */
export interface ComparisonResult {
  primary: ComparisonSide;
  secondary: ComparisonSide;
}

// --- Error Response ---

/**
 * Standard API error response.
 */
export interface ApiError {
  error: string;
}
