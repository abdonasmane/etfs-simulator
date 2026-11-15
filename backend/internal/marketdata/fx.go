package marketdata

import (
	"log/slog"
	"sort"
	"time"

	"github.com/abdonasmane/etfs-simulator/backend/sdk/errors"
)

const (
	// fredUSDPerEURSeries is the official noon USD/EUR rate, published daily
	// since the euro launched (Jan 1999) with a lag of about a week.
	fredUSDPerEURSeries = "DEXUSEU"

	// yahooEURUSDSymbol fills the days FRED has not published yet.
	yahooEURUSDSymbol = "EURUSD=X"

	// maxRateAgeDays bounds how long a rate carries forward. It covers
	// weekends, holidays, and FRED's publication lag when Yahoo is down, but
	// stops a long run of failed refreshes from silently converting new prices
	// at an old rate.
	maxRateAgeDays = 14
)

// fxRates holds daily USD-per-EUR exchange rates.
type fxRates struct {
	dates []string // sorted "2006-01-02" keys
	rates map[string]float64
}

// newFXRates indexes a date-keyed rate map for lookups.
func newFXRates(rates map[string]float64) *fxRates {
	dates := make([]string, 0, len(rates))
	for date := range rates {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	return &fxRates{dates: dates, rates: rates}
}

// usdPerEURAt returns the most recent rate on or before t's calendar date,
// read in t's own location. FX markets close on weekends and holidays, so the
// last published rate carries forward, for at most maxRateAgeDays.
func (f *fxRates) usdPerEURAt(t time.Time) (float64, bool) {
	key := t.Format("2006-01-02")
	i := sort.Search(len(f.dates), func(j int) bool { return f.dates[j] > key })
	if i == 0 {
		return 0, false
	}
	if f.dates[i-1] < t.AddDate(0, 0, -maxRateAgeDays).Format("2006-01-02") {
		return 0, false
	}
	return f.rates[f.dates[i-1]], true
}

// loadFXRates merges FRED's official history with Yahoo quotes for the days
// FRED has not published yet. Either source alone keeps the service running;
// losing FRED only shortens the history to Yahoo's, which starts in Dec 2003.
func loadFXRates(fred *FREDClient, yahoo *YahooClient, now time.Time) (*fxRates, error) {
	rates, fredErr := fred.FetchSeries(fredUSDPerEURSeries)
	if errors.Check(fredErr) {
		slog.Warn("failed to fetch FRED exchange rates, falling back to Yahoo only",
			slog.String("error", fredErr.Error()),
		)
		rates = make(map[string]float64)
	}

	lastFRED := ""
	for date := range rates {
		lastFRED = max(lastFRED, date)
	}
	yahooStart := time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC)
	if lastFRED != "" {
		if parsed, err := time.Parse("2006-01-02", lastFRED); !errors.Check(err) {
			yahooStart = parsed
		}
	}

	quotes, yahooErr := yahoo.FetchHistoricalDataByPeriod(yahooEURUSDSymbol, yahooStart, now)
	if errors.Check(yahooErr) {
		slog.Warn("failed to fetch Yahoo exchange rates",
			slog.String("error", yahooErr.Error()),
		)
	} else {
		for _, p := range quotes.DataPoints {
			date := p.Date.Format("2006-01-02")
			// FRED stays authoritative wherever it has published
			if date > lastFRED && p.Close > 0 {
				rates[date] = p.Close
			}
		}
	}

	if len(rates) == 0 {
		if err := errors.Combine(fredErr, yahooErr); errors.Check(err) {
			return nil, errors.Wrap(err, "fetching exchange rates")
		}
		return nil, errors.New("no exchange rates returned")
	}

	return newFXRates(rates), nil
}

// valuationDate returns the date point i's close was observed on. Daily bars
// are stamped with their own trading day. Coarser bars (monthly, or the weekly
// bars Yahoo silently returns for some symbols) are stamped with the period's
// START but carry its LAST close, so their value dates from the day before the
// next bar starts — or from now, for the bar still in progress. No bar spans
// more than a month, which keeps a bar before a gap in the data from being
// valued at the end of the gap.
func valuationDate(points []PricePoint, i int, interval string, now time.Time) time.Time {
	if interval == "1d" {
		return points[i].Date
	}
	end := points[i].Date.AddDate(0, 1, -1)
	periodEnd := now
	if i+1 < len(points) {
		periodEnd = points[i+1].Date.AddDate(0, 0, -1)
	}
	if periodEnd.Before(end) {
		end = periodEnd
	}

	// The last close is a trading day: a weekly bar's "day before the next bar"
	// is a Sunday, which would push a week closing Friday the 30th into the
	// following month
	switch end.Weekday() {
	case time.Saturday:
		end = end.AddDate(0, 0, -1)
	case time.Sunday:
		end = end.AddDate(0, 0, -2)
	}
	return end
}

// convertToEUR converts a price series to euros. Every amount the simulator
// reports is in €, so returns must include exchange-rate moves: a USD fund
// that gains 10% while the dollar loses 10% against the euro made a euro
// investor nothing. Points older than the exchange-rate history are dropped.
func convertToEUR(data *HistoricalData, fx *fxRates, now time.Time) (*HistoricalData, error) {
	if data.Currency == "EUR" {
		return data, nil
	}
	if data.Currency != "USD" {
		return nil, errors.Errorf("unsupported currency %q for %s", data.Currency, data.Symbol)
	}
	if fx == nil {
		return nil, errors.Errorf("exchange rates unavailable to convert %s from USD", data.Symbol)
	}

	converted := &HistoricalData{
		Symbol:     data.Symbol,
		Currency:   "EUR",
		Interval:   data.Interval,
		DataPoints: make([]PricePoint, 0, len(data.DataPoints)),
		FetchedAt:  data.FetchedAt,
	}

	for i, p := range data.DataPoints {
		rate, ok := fx.usdPerEURAt(valuationDate(data.DataPoints, i, data.Interval, now))
		if !ok {
			continue
		}
		converted.DataPoints = append(converted.DataPoints, PricePoint{
			Date:     p.Date,
			Open:     p.Open / rate,
			High:     p.High / rate,
			Low:      p.Low / rate,
			Close:    p.Close / rate,
			AdjClose: p.AdjClose / rate,
			Volume:   p.Volume,
		})
	}

	if len(converted.DataPoints) == 0 {
		return nil, errors.Errorf("no %s data overlaps the exchange-rate history", data.Symbol)
	}

	return converted, nil
}
