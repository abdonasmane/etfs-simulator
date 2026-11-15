package marketdata

import (
	"math"
	"testing"

	"github.com/abdonasmane/etfs-simulator/backend/sdk/errors"
)

// TestRealReturns tests deflating EUR returns by euro-area inflation.
func TestRealReturns(t *testing.T) {
	service := NewIndexService()

	if _, err := service.RealReturns(nil); !errors.Check(err) {
		t.Error("RealReturns without inflation data succeeded; want an error")
	}

	service.inflation = map[int]float64{
		monthKey(2026, 1): 100,
		monthKey(2026, 2): 101,
		monthKey(2026, 3): 101,
	}

	got, err := service.RealReturns([]MonthlyReturn{
		{Year: 2026, Month: 1, Return: 0.03}, // no December figure: dropped
		{Year: 2026, Month: 2, Return: 0.02}, // 1% inflation
		{Year: 2026, Month: 3, Return: 0.02}, // no inflation
		{Year: 2026, Month: 4, Return: 0.05}, // not published yet: dropped
	})
	if errors.Check(err) {
		t.Fatalf("RealReturns failed: %v", err)
	}

	want := []MonthlyReturn{
		{Year: 2026, Month: 2, Return: 1.02/1.01 - 1},
		{Year: 2026, Month: 3, Return: 0.02},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d returns %+v; want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i].Month != want[i].Month || math.Abs(got[i].Return-want[i].Return) > 1e-12 {
			t.Errorf("return %d = %+v; want %+v", i, got[i], want[i])
		}
	}
}
