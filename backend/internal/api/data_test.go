package api

import (
	"net/url"
	"testing"
	"time"
)

func TestParseSeriesQuery(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	s, err := parseSeriesQuery(url.Values{"station_id": {"3"}, "parameter": {"pm25"}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if s.StationID != 3 || !s.To.Equal(now) || !s.From.Equal(now.Add(-7*24*time.Hour)) {
		t.Errorf("default salah: %+v", s)
	}
	for name, q := range map[string]url.Values{
		"tanpa station":   {"parameter": {"pm25"}},
		"station negatif": {"station_id": {"-1"}, "parameter": {"pm25"}},
		"tanpa parameter": {"station_id": {"1"}},
		"from rusak":      {"station_id": {"1"}, "parameter": {"pm25"}, "from": {"kemarin"}},
		"from ≥ to":       {"station_id": {"1"}, "parameter": {"pm25"}, "from": {"2026-12-10T00:00:00Z"}, "to": {"2026-12-09T00:00:00Z"}},
		"lebih 31 hari":   {"station_id": {"1"}, "parameter": {"pm25"}, "from": {"2026-10-01T00:00:00Z"}, "to": {"2026-12-01T00:00:00Z"}},
	} {
		if _, err := parseSeriesQuery(q, now); err == nil {
			t.Errorf("%s: mau error", name)
		}
	}
}

func TestParseLineageQuery(t *testing.T) {
	l, err := parseLineageQuery(url.Values{"station_id": {"2"}, "parameter": {"aqi"}, "ts": {"2026-12-01T03:00:00Z"}, "run_id": {"9"}})
	if err != nil || l.RunID != 9 || l.TS.Hour() != 3 {
		t.Fatalf("got %+v, %v", l, err)
	}
	for name, q := range map[string]url.Values{
		"tanpa ts":   {"station_id": {"2"}, "parameter": {"aqi"}},
		"run_id nol": {"station_id": {"2"}, "parameter": {"aqi"}, "ts": {"2026-12-01T03:00:00Z"}, "run_id": {"0"}},
	} {
		if _, err := parseLineageQuery(q); err == nil {
			t.Errorf("%s: mau error", name)
		}
	}
}
