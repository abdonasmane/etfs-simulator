package marketdata

import (
	"testing"
	"time"

	"github.com/abdonasmane/etfs-simulator/backend/sdk/errors"
)

// TestFetchFREDSeries tests fetching the USD/EUR series from FRED.
func TestFetchFREDSeries(t *testing.T) {
	client := NewFREDClient()

	rates, err := client.FetchSeries(fredUSDPerEURSeries)
	if errors.Check(err) {
		t.Fatalf("Failed to fetch %s: %v", fredUSDPerEURSeries, err)
	}

	fx := newFXRates(rates)
	t.Logf("Observations: %d", len(fx.dates))
	t.Logf("Date range: %s to %s", fx.dates[0], fx.dates[len(fx.dates)-1])
	t.Logf("First rate: %.4f USD per EUR", rates[fx.dates[0]])

	if fx.dates[0] != "1999-01-04" {
		t.Errorf("First observation = %s; want the euro's first fixing, 1999-01-04", fx.dates[0])
	}
}

// TestLoadFXRates tests merging FRED history with recent Yahoo quotes.
func TestLoadFXRates(t *testing.T) {
	now := time.Now()

	fx, err := loadFXRates(NewFREDClient(), NewYahooClient(), now)
	if errors.Check(err) {
		t.Fatalf("Failed to load exchange rates: %v", err)
	}

	last := fx.dates[len(fx.dates)-1]
	t.Logf("Date range: %s to %s", fx.dates[0], last)

	// Yahoo should close FRED's publication lag to the last few days
	if last < now.AddDate(0, 0, -5).Format("2006-01-02") {
		t.Errorf("Latest rate is from %s; want one from the last few days", last)
	}
}
