package marketdata

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/abdonasmane/etfs-simulator/backend/sdk/errors"
)

// FREDClient fetches economic time series from the St. Louis Fed (FRED).
type FREDClient struct {
	httpClient *http.Client
	baseURL    string
}

// NewFREDClient creates a new FRED client.
func NewFREDClient() *FREDClient {
	return &FREDClient{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		baseURL: "https://fred.stlouisfed.org/graph/fredgraph.csv",
	}
}

// FetchSeries fetches a FRED series as a map of "2006-01-02" date keys to
// values (monthly series are dated on the 1st). The public CSV export needs
// no API key. Dates without an observation (market holidays) are omitted.
func (c *FREDClient) FetchSeries(seriesID string) (map[string]float64, error) {
	resp, err := c.httpClient.Get(fmt.Sprintf("%s?id=%s", c.baseURL, seriesID))
	if errors.Check(err) {
		return nil, errors.Wrap(err, "fetching data")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, errors.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	rows, err := csv.NewReader(resp.Body).ReadAll()
	if errors.Check(err) {
		return nil, errors.Wrap(err, "decoding response")
	}

	values := make(map[string]float64, len(rows))
	// Skip the "observation_date,<SERIES>" header row
	for _, row := range rows[min(1, len(rows)):] {
		if len(row) != 2 {
			continue
		}
		if _, dateErr := time.Parse("2006-01-02", row[0]); errors.Check(dateErr) {
			continue
		}
		// Missing observations are exported as "" or "."
		value, parseErr := strconv.ParseFloat(row[1], 64)
		if errors.Check(parseErr) || value <= 0 {
			continue
		}
		values[row[0]] = value
	}

	if len(values) == 0 {
		return nil, errors.Errorf("no observations returned for series %s", seriesID)
	}

	return values, nil
}
