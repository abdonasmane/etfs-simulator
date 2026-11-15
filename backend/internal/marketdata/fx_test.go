package marketdata

import (
	"math"
	"testing"
	"time"

	"github.com/abdonasmane/etfs-simulator/backend/sdk/errors"
)

// testFX builds rates for a Friday and the following Monday, so lookups over
// the weekend exercise carry-forward.
func testFX() *fxRates {
	return newFXRates(map[string]float64{
		"2026-10-30": 1.10, // Friday
		"2026-11-02": 1.20, // Monday
	})
}

// day returns midnight UTC on the given date.
func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

// TestUSDPerEURAt tests rate lookups, including carry-forward over days without a fixing.
func TestUSDPerEURAt(t *testing.T) {
	fx := testFX()

	tests := []struct {
		name   string
		date   time.Time
		want   float64
		wantOK bool
	}{
		{"before the history", day(2026, 10, 29), 0, false},
		{"exact fixing", day(2026, 10, 30), 1.10, true},
		{"weekend carries Friday", day(2026, 11, 1), 1.10, true},
		{"next fixing", day(2026, 11, 2), 1.20, true},
		{"carried for two weeks", day(2026, 11, 16), 1.20, true},
		{"too stale to use", day(2026, 11, 17), 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := fx.usdPerEURAt(tt.date)
			if ok != tt.wantOK || got != tt.want {
				t.Errorf("usdPerEURAt(%s) = %v, %v; want %v, %v",
					tt.date.Format("2006-01-02"), got, ok, tt.want, tt.wantOK)
			}
		})
	}

	// Midnight Nov 2 in Berlin is still Nov 1 in UTC: the date must be read locally
	berlin, err := time.LoadLocation("Europe/Berlin")
	if errors.Check(err) {
		t.Fatalf("Failed to load location: %v", err)
	}
	if got, _ := fx.usdPerEURAt(time.Date(2026, 11, 2, 0, 0, 0, 0, berlin)); got != 1.20 {
		t.Errorf("usdPerEURAt(Berlin midnight Nov 2) = %v; want 1.20", got)
	}
}

// TestConvertToEUR tests USD-to-EUR conversion of daily and monthly bars.
func TestConvertToEUR(t *testing.T) {
	fx := testFX()
	now := day(2026, 11, 2)

	t.Run("EUR passes through", func(t *testing.T) {
		data := &HistoricalData{Symbol: "VWCE.DE", Currency: "EUR", Interval: "1mo"}
		got, err := convertToEUR(data, fx, now)
		if errors.Check(err) || got != data {
			t.Errorf("convertToEUR(EUR) = %p, %v; want the input unchanged", got, err)
		}
	})

	t.Run("daily bars use their own date", func(t *testing.T) {
		data := &HistoricalData{Symbol: "SPY", Currency: "USD", Interval: "1d", DataPoints: []PricePoint{
			{Date: day(2026, 10, 29), Close: 99, AdjClose: 99}, // before the history: dropped
			{Date: day(2026, 10, 30), Close: 110, AdjClose: 110},
			{Date: day(2026, 11, 2), Close: 120, AdjClose: 120},
		}}
		got, err := convertToEUR(data, fx, now)
		if errors.Check(err) {
			t.Fatalf("convertToEUR failed: %v", err)
		}
		assertAdjCloses(t, got, []float64{100, 100})
		if got.Currency != "EUR" {
			t.Errorf("Currency = %q; want EUR", got.Currency)
		}
	})

	t.Run("monthly bars use the month-end rate", func(t *testing.T) {
		// Yahoo stamps monthly bars on the 1st but they carry the month's last close
		data := &HistoricalData{Symbol: "SPY", Currency: "USD", Interval: "1mo", DataPoints: []PricePoint{
			{Date: day(2026, 10, 1), Close: 110, AdjClose: 110}, // valued Oct 31 → Friday's 1.10
			{Date: day(2026, 11, 1), Close: 120, AdjClose: 120}, // in progress, valued now → 1.20
		}}
		got, err := convertToEUR(data, fx, now)
		if errors.Check(err) {
			t.Fatalf("convertToEUR failed: %v", err)
		}
		assertAdjCloses(t, got, []float64{100, 100})
	})

	t.Run("unsupported currency", func(t *testing.T) {
		data := &HistoricalData{Symbol: "ISF.L", Currency: "GBp", Interval: "1mo"}
		if _, err := convertToEUR(data, fx, now); !errors.Check(err) {
			t.Error("convertToEUR(GBp) succeeded; want an error")
		}
	})

	t.Run("missing exchange rates", func(t *testing.T) {
		data := &HistoricalData{Symbol: "SPY", Currency: "USD", Interval: "1mo"}
		if _, err := convertToEUR(data, nil, now); !errors.Check(err) {
			t.Error("convertToEUR without rates succeeded; want an error")
		}
	})
}

// TestMonthlyReturns tests deriving completed calendar-month returns.
func TestMonthlyReturns(t *testing.T) {
	t.Run("monthly bars drop the month in progress", func(t *testing.T) {
		data := &HistoricalData{Interval: "1mo", DataPoints: []PricePoint{
			{Date: day(2026, 8, 1), AdjClose: 100},
			{Date: day(2026, 9, 1), AdjClose: 110},
			{Date: day(2026, 10, 1), AdjClose: 99},
			{Date: day(2026, 11, 1), AdjClose: 105},  // month in progress
			{Date: day(2026, 11, 13), AdjClose: 106}, // latest quote, same month
		}}
		got := monthlyReturns(data, day(2026, 11, 15))
		assertReturns(t, got, []MonthlyReturn{
			{Year: 2026, Month: 9, Return: 0.10},
			{Year: 2026, Month: 10, Return: -0.10},
		})
	})

	t.Run("returns across a gap are skipped", func(t *testing.T) {
		data := &HistoricalData{Interval: "1mo", DataPoints: []PricePoint{
			{Date: day(2026, 1, 1), AdjClose: 100},
			{Date: day(2026, 2, 1), AdjClose: 110},
			// no March bar
			{Date: day(2026, 4, 1), AdjClose: 121},
			{Date: day(2026, 5, 1), AdjClose: 133.1},
		}}
		got := monthlyReturns(data, day(2026, 6, 15))
		assertReturns(t, got, []MonthlyReturn{
			{Year: 2026, Month: 2, Return: 0.10},
			{Year: 2026, Month: 5, Return: 0.10},
		})
	})

	t.Run("weekly bars land in the month they close in", func(t *testing.T) {
		var points []PricePoint
		for week := range 10 {
			points = append(points, PricePoint{
				Date:     day(2026, 3, 2).AddDate(0, 0, 7*week), // Mondays from Mar 2
				AdjClose: float64(100 + week),
			})
		}
		// The Mar 30 week closes in April, so March ends at the Mar 23 week (103)
		// and April at the Apr 20 week (107); May is still in progress
		got := monthlyReturns(&HistoricalData{Interval: "1mo", DataPoints: points}, day(2026, 5, 20))
		assertReturns(t, got, []MonthlyReturn{
			{Year: 2026, Month: 4, Return: 107.0/103.0 - 1},
		})
	})

	t.Run("a week closing on the month's last Friday stays in that month", func(t *testing.T) {
		var points []PricePoint
		for week := range 9 {
			points = append(points, PricePoint{
				Date:     day(2026, 10, 5).AddDate(0, 0, 7*week), // Mondays from Oct 5
				AdjClose: float64(100 + week),
			})
		}
		// The Oct 26 week closes Fri Oct 30, so October ends at 103, not 102;
		// November ends at the Nov 23 week (107); December is in progress
		got := monthlyReturns(&HistoricalData{Interval: "1mo", DataPoints: points}, day(2026, 12, 15))
		assertReturns(t, got, []MonthlyReturn{
			{Year: 2026, Month: 11, Return: 107.0/103.0 - 1},
		})
	})
}

// assertAdjCloses compares converted adjusted closes against expected values.
func assertAdjCloses(t *testing.T, data *HistoricalData, want []float64) {
	t.Helper()
	if len(data.DataPoints) != len(want) {
		t.Fatalf("got %d points; want %d", len(data.DataPoints), len(want))
	}
	for i, p := range data.DataPoints {
		if math.Abs(p.AdjClose-want[i]) > 1e-9 {
			t.Errorf("point %d AdjClose = %v; want %v", i, p.AdjClose, want[i])
		}
	}
}

// assertReturns compares monthly returns against expected values.
func assertReturns(t *testing.T, got, want []MonthlyReturn) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d returns %+v; want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i].Year != want[i].Year || got[i].Month != want[i].Month ||
			math.Abs(got[i].Return-want[i].Return) > 1e-9 {
			t.Errorf("return %d = %+v; want %+v", i, got[i], want[i])
		}
	}
}
