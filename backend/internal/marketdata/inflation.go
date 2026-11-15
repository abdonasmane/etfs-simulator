package marketdata

import (
	"time"

	"github.com/abdonasmane/etfs-simulator/backend/sdk/errors"
)

// fredEuroInflationSeries is the euro-area HICP price index (2015 = 100),
// monthly since Dec 1996 and published with a lag of one to two months.
const fredEuroInflationSeries = "CP0000EZ19M086NEST"

// monthKey numbers calendar months consecutively, so adjacent months differ by one.
func monthKey(year, month int) int {
	return year*12 + month - 1
}

// loadEuroInflation fetches the euro-area HICP index, keyed by monthKey.
func loadEuroInflation(fred *FREDClient) (map[int]float64, error) {
	values, err := fred.FetchSeries(fredEuroInflationSeries)
	if errors.Check(err) {
		return nil, errors.Wrap(err, "fetching euro-area inflation")
	}

	index := make(map[int]float64, len(values))
	for date, value := range values {
		t, parseErr := time.Parse("2006-01-02", date)
		if errors.Check(parseErr) {
			continue
		}
		index[monthKey(t.Year(), int(t.Month()))] = value
	}
	return index, nil
}

// RealReturns converts EUR monthly returns into returns after euro-area
// inflation — the terms a FIRE plan is set in, where spending stays fixed in
// today's euros. Months without a published HICP figure (the latest one or
// two) are dropped.
func (s *IndexService) RealReturns(returns []MonthlyReturn) ([]MonthlyReturn, error) {
	s.cacheMutex.RLock()
	hicp := s.inflation
	s.cacheMutex.RUnlock()

	if len(hicp) == 0 {
		return nil, errors.New("euro-area inflation data is unavailable")
	}

	realReturns := make([]MonthlyReturn, 0, len(returns))
	for _, r := range returns {
		key := monthKey(r.Year, r.Month)
		current, hasCurrent := hicp[key]
		previous, hasPrevious := hicp[key-1]
		if !hasCurrent || !hasPrevious {
			continue
		}
		realReturns = append(realReturns, MonthlyReturn{
			Year:   r.Year,
			Month:  r.Month,
			Return: (1+r.Return)/(current/previous) - 1,
		})
	}
	return realReturns, nil
}
