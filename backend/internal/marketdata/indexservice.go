// Package marketdata provides clients and services for market data.
package marketdata

import (
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/abdonasmane/etfs-simulator/backend/sdk/errors"
)

// IndexInfo contains metadata and statistics for a market index.
type IndexInfo struct {
	Symbol            string  `json:"symbol"`
	Name              string  `json:"name"`
	Description       string  `json:"description"`
	MedianReturn      float64 `json:"medianReturn"`      // 50th percentile
	PessimisticReturn float64 `json:"pessimisticReturn"` // 5th percentile
	OptimisticReturn  float64 `json:"optimisticReturn"`  // 95th percentile
	StandardDeviation float64 `json:"standardDeviation"`
	DataYears         float64 `json:"dataYears"`
	DataStartDate     string  `json:"dataStartDate"`
	// DataStartYear / DataStartMonth expose the first available month in a
	// machine-readable form so the historical-simulation handler and the
	// frontend year picker can validate user-supplied start dates without
	// re-parsing the formatted DataStartDate string.
	DataStartYear      int `json:"dataStartYear"`
	DataStartMonth     int `json:"dataStartMonth"`
	RollingPeriodYears int `json:"rollingPeriodYears"` // 20, 10, or 5 — the window actually used
	// LimitedHistory is true when we had to fall back below the standard 10y
	// rolling window (i.e., the symbol launched recently). Statistical
	// projections for these are weaker — the frontend can de-emphasize them
	// or tag them as "best for What If" to set expectations.
	LimitedHistory bool `json:"limitedHistory"`
	// MonthlyReturns is the completed-month EUR return history that range
	// projections bootstrap from. Kept server-side: it is large and the
	// frontend only needs the summary statistics above.
	MonthlyReturns []MonthlyReturn `json:"-"`
}

// MonthlyReturn is one calendar month's total return, in EUR.
type MonthlyReturn struct {
	Year   int
	Month  int
	Return float64 // 0.02 means +2%
}

// SupportedIndex defines a supported index with its ETF symbol.
type SupportedIndex struct {
	Symbol      string
	Name        string
	Description string
}

// DefaultSupportedIndexes are the indexes we support out of the box.
// Non-US ETFs use Yahoo Finance exchange suffixes (e.g. .L for LSE, .DE for XETRA).
var DefaultSupportedIndexes = []SupportedIndex{
	// US-listed
	{Symbol: "SPY", Name: "S&P 500", Description: "500 largest US companies"},
	{Symbol: "QQQ", Name: "NASDAQ 100", Description: "100 largest non-financial NASDAQ companies"},
	{Symbol: "EFA", Name: "MSCI EAFE", Description: "Developed markets excluding US & Canada"},
	{Symbol: "VTI", Name: "US Total Market", Description: "Entire US stock market (Vanguard)"},
	{Symbol: "IEMG", Name: "Emerging Markets", Description: "Core MSCI Emerging Markets (iShares)"},
	{Symbol: "GLD", Name: "Gold", Description: "Physical gold bullion (SPDR)"},
	{Symbol: "TLT", Name: "US Bonds 20yr+", Description: "20+ year US Treasury bonds (iShares)"},
	// Europe-listed UCITS
	{Symbol: "CSPX.L", Name: "S&P 500 UCITS", Description: "iShares Core S&P 500 UCITS ETF (LSE)"},
	{Symbol: "VWCE.DE", Name: "FTSE All-World UCITS", Description: "Vanguard FTSE All-World UCITS ETF (XETRA)"},
	// Shariah-compliant
	{Symbol: "ISDU.L", Name: "MSCI USA Islamic", Description: "iShares MSCI USA Islamic UCITS ETF (Shariah)"},
	{Symbol: "IGDA.L", Name: "Global Developed Islamic", Description: "Invesco Dow Jones Islamic Global Developed Markets UCITS ETF (Shariah)"},
}

// IndexService provides cached access to index statistics.
type IndexService struct {
	client     *YahooClient
	fredClient *FREDClient
	cache      map[string]*IndexInfo
	fx         *fxRates        // guarded by cacheMutex
	inflation  map[int]float64 // euro-area HICP by monthKey, guarded by cacheMutex
	cacheMutex sync.RWMutex
	lastUpdate time.Time // guarded by cacheMutex
	cacheTTL   time.Duration
	refreshing atomic.Bool
}

// NewIndexService creates a new index service.
func NewIndexService() *IndexService {
	return &IndexService{
		client:     NewYahooClient(),
		fredClient: NewFREDClient(),
		cache:      make(map[string]*IndexInfo),
		cacheTTL:   24 * time.Hour, // Refresh daily
	}
}

// Initialize loads all supported indexes into cache.
// This should be called on application startup.
func (s *IndexService) Initialize() error {
	slog.Info("initializing index service, fetching historical data...")

	now := time.Now()
	if fx, err := loadFXRates(s.fredClient, s.client, now); errors.Check(err) {
		// A previous refresh's rates are kept; without any, USD-priced
		// indexes fail to load below
		slog.Error("failed to fetch exchange rates", slog.String("error", err.Error()))
	} else {
		s.cacheMutex.Lock()
		s.fx = fx
		s.cacheMutex.Unlock()

		slog.Info("loaded exchange rates",
			slog.String("from", fx.dates[0]),
			slog.String("to", fx.dates[len(fx.dates)-1]),
		)
	}

	if inflation, err := loadEuroInflation(s.fredClient); errors.Check(err) {
		// A previous refresh's figures are kept; without any, FIRE plans are refused
		slog.Error("failed to fetch euro-area inflation", slog.String("error", err.Error()))
	} else {
		s.cacheMutex.Lock()
		s.inflation = inflation
		s.cacheMutex.Unlock()

		slog.Info("loaded euro-area inflation", slog.Int("months", len(inflation)))
	}

	s.cacheMutex.RLock()
	fx := s.fx
	s.cacheMutex.RUnlock()

	for _, idx := range DefaultSupportedIndexes {
		info, err := s.fetchAndCalculate(idx, fx, now)
		if errors.Check(err) {
			slog.Error("failed to fetch index data",
				slog.String("symbol", idx.Symbol),
				slog.String("error", err.Error()),
			)
			// Continue with other indexes, don't fail completely
			continue
		}

		s.cacheMutex.Lock()
		s.cache[idx.Symbol] = info
		s.cacheMutex.Unlock()

		slog.Info("loaded index data",
			slog.String("symbol", idx.Symbol),
			slog.String("name", idx.Name),
			slog.Float64("medianReturn", info.MedianReturn),
			slog.Float64("pessimistic", info.PessimisticReturn),
			slog.Float64("optimistic", info.OptimisticReturn),
			slog.Float64("dataYears", info.DataYears),
		)
	}

	s.cacheMutex.Lock()
	s.lastUpdate = time.Now()
	loaded := len(s.cache)
	s.cacheMutex.Unlock()

	if loaded == 0 {
		return errors.Errorf("failed to load any index data")
	}

	slog.Info("index service initialized", slog.Int("indexesLoaded", loaded))
	return nil
}

// fetchAndCalculate fetches data from Yahoo and calculates statistics.
//
// Rolling-window fallback ladder: 20y → 10y → 5y → 3y. Below 3y we still
// cache the symbol's metadata (so the What If date picker can constrain the
// start date) but with RollingPeriodYears=0 — a sentinel meaning "no
// statistical projection possible". The years/target handlers reject these
// with a friendly "use What If instead" message; the historical handler
// uses live Yahoo prices and works regardless.
//
// 3y is the minimum we'll trust because IGDA-class symbols (recent UCITS
// launches) need to be usable; the percentile bands are wide and explicitly
// flagged as LimitedHistory so the UI can warn users.
//
// Prices are converted to EUR first, so every statistic, the data start date,
// and the monthly return history all include exchange-rate moves.
func (s *IndexService) fetchAndCalculate(idx SupportedIndex, fx *fxRates, now time.Time) (*IndexInfo, error) {
	data, err := s.client.FetchHistoricalData(idx.Symbol, "1mo", "max")
	if errors.Check(err) {
		return nil, errors.Wrap(err, "fetching historical data")
	}
	if len(data.DataPoints) == 0 {
		return nil, errors.Errorf("no data points returned for %s", idx.Symbol)
	}
	data, err = convertToEUR(data, fx, now)
	if errors.Check(err) {
		return nil, errors.Wrap(err, "converting to EUR")
	}

	first := data.DataPoints[0].Date
	last := data.DataPoints[len(data.DataPoints)-1].Date
	totalYears := last.Sub(first).Hours() / (24 * 365.25)

	info := &IndexInfo{
		Symbol:         idx.Symbol,
		Name:           idx.Name,
		Description:    idx.Description,
		DataYears:      roundTo1Decimal(totalYears),
		DataStartDate:  first.Format("Jan 2006"),
		DataStartYear:  first.Year(),
		DataStartMonth: int(first.Month()),
		MonthlyReturns: monthlyReturns(data, now),
	}

	for _, candidate := range []int{20, 10, 5, 3} {
		stats, statsErr := s.client.CalculateStats(data, candidate)
		if statsErr != nil {
			continue
		}
		info.MedianReturn = roundTo2Decimals(stats.AnnualizedReturn)
		info.PessimisticReturn = roundTo2Decimals(stats.Percentile5Return)
		info.OptimisticReturn = roundTo2Decimals(stats.Percentile95Return)
		info.StandardDeviation = roundTo2Decimals(stats.StandardDeviation)
		info.DataYears = roundTo1Decimal(stats.TotalYears) // refine using stats span
		info.RollingPeriodYears = candidate
		info.LimitedHistory = candidate < 10
		return info, nil
	}

	// Cached without stats — picker still works, statistical projections refused.
	info.LimitedHistory = true
	return info, nil
}

// GetIndex returns cached index info for a symbol.
func (s *IndexService) GetIndex(symbol string) (*IndexInfo, bool) {
	s.cacheMutex.RLock()
	defer s.cacheMutex.RUnlock()

	info, ok := s.cache[symbol]
	return info, ok
}

// GetAllIndexes returns all cached index info.
func (s *IndexService) GetAllIndexes() []*IndexInfo {
	s.cacheMutex.RLock()
	defer s.cacheMutex.RUnlock()

	result := make([]*IndexInfo, 0, len(s.cache))
	for _, info := range s.cache {
		result = append(result, info)
	}
	return result
}

// FetchHistoricalPrices fetches actual daily price data for a symbol over a specific date range, in EUR.
// This is used for "what if" simulations with real historical data instead of statistical projections.
func (s *IndexService) FetchHistoricalPrices(symbol string, startTime, endTime time.Time) (*HistoricalData, error) {
	data, err := s.client.FetchHistoricalDataByPeriod(symbol, startTime, endTime)
	if errors.Check(err) {
		return nil, err
	}

	s.cacheMutex.RLock()
	fx := s.fx
	s.cacheMutex.RUnlock()

	return convertToEUR(data, fx, time.Now())
}

// monthlyReturns derives completed calendar-month returns from a price
// series. Each month is valued at its last close, grouped by valuation date
// so weekly bars land in the right month. The month in progress is dropped,
// since its partial return would count as a full month, and so is any return
// across a gap in the data, which would span several months.
func monthlyReturns(data *HistoricalData, now time.Time) []MonthlyReturn {
	type monthClose struct {
		year, month int
		price       float64
	}

	var closes []monthClose
	for i, p := range data.DataPoints {
		if p.AdjClose <= 0 {
			continue
		}
		date := valuationDate(data.DataPoints, i, data.Interval, now)
		year, month := date.Year(), int(date.Month())
		if year == now.Year() && month == int(now.Month()) {
			continue
		}
		if n := len(closes); n > 0 && closes[n-1].year == year && closes[n-1].month == month {
			closes[n-1].price = p.AdjClose
			continue
		}
		closes = append(closes, monthClose{year: year, month: month, price: p.AdjClose})
	}

	returns := make([]MonthlyReturn, 0, len(closes))
	for i := 1; i < len(closes); i++ {
		prev, cur := closes[i-1], closes[i]
		if (cur.year*12+cur.month)-(prev.year*12+prev.month) != 1 {
			continue
		}
		r := cur.price/prev.price - 1
		// Filter out unrealistic returns (data errors)
		if r <= -0.5 || r >= 1 {
			continue
		}
		returns = append(returns, MonthlyReturn{Year: cur.year, Month: cur.month, Return: r})
	}
	return returns
}

// RefreshIfNeeded refreshes the cache if TTL has expired.
func (s *IndexService) RefreshIfNeeded() {
	s.cacheMutex.RLock()
	stale := time.Since(s.lastUpdate) >= s.cacheTTL
	s.cacheMutex.RUnlock()

	// lastUpdate only moves once a refresh finishes, so without this guard
	// every request in the meantime would start another full refetch
	if !stale || !s.refreshing.CompareAndSwap(false, true) {
		return
	}

	go func() {
		defer s.refreshing.Store(false)

		slog.Info("refreshing index cache...")
		if err := s.Initialize(); errors.Check(err) {
			slog.Error("failed to refresh index cache", slog.String("error", err.Error()))
		}
	}()
}

// roundTo2Decimals rounds a float to 2 decimal places.
func roundTo2Decimals(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

// roundTo1Decimal rounds a float to 1 decimal place.
func roundTo1Decimal(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}
