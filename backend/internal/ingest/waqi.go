package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// WAQI memberi indeks AQI (bukan konsentrasi), jadi disimpan sebagai parameter terpisah: aqi_pm25, dst.
type WAQI struct {
	Token   string
	BaseURL string
	Area    Area
}

func NewWAQI(token string, area Area) *WAQI {
	return &WAQI{Token: token, BaseURL: "https://api.waqi.info", Area: area}
}

func (w *WAQI) ID() string { return "waqi" }

// redact menjaga token tidak ikut tersimpan di raw_payloads.endpoint.
func (w *WAQI) redact(s string) string { return strings.ReplaceAll(s, w.Token, "REDACTED") }

func (w *WAQI) Fetch(ctx context.Context, c *http.Client, _ int) ([]Response, error) {
	if w.Token == "" {
		return nil, fmt.Errorf("WAQI_TOKEN belum diisi")
	}
	// Penemuan stasiun di dalam Area, lalu feed per stasiun.
	list, err := get(ctx, c, fmt.Sprintf("%s/map/bounds/?latlng=%s&networks=all&token=%s", w.BaseURL, w.Area.waqiLatLng(), w.Token), nil)
	if err != nil {
		return nil, fmt.Errorf("%s", w.redact(err.Error()))
	}
	list.Endpoint = w.redact(list.Endpoint)
	var doc struct {
		Status string `json:"status"`
		Data   []struct {
			UID int `json:"uid"`
		} `json:"data"`
	}
	if err := json.Unmarshal(list.Body, &doc); err != nil || doc.Status != "ok" {
		return nil, fmt.Errorf("respons map/bounds tidak valid (status=%q)", doc.Status)
	}
	out := []Response{list}
	for _, s := range doc.Data {
		r, err := get(ctx, c, fmt.Sprintf("%s/feed/@%d/?token=%s", w.BaseURL, s.UID, w.Token), nil)
		if err != nil {
			return nil, fmt.Errorf("%s", w.redact(err.Error()))
		}
		r.Endpoint = w.redact(r.Endpoint)
		out = append(out, r)
	}
	return out, nil
}

var waqiParams = map[string]string{
	"pm25": "aqi_pm25", "pm10": "aqi_pm10", "o3": "aqi_o3",
	"no2": "aqi_no2", "so2": "aqi_so2", "co": "aqi_co",
}

func (w *WAQI) Normalize(resps []Response) ([]Observation, []Reject, error) {
	var obs []Observation
	var rejects []Reject
	for i, rp := range resps {
		if !strings.Contains(rp.Endpoint, "/feed/") {
			continue // daftar stasiun, bukan data
		}
		var doc struct {
			Status string          `json:"status"`
			Data   json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(rp.Body, &doc); err != nil {
			return nil, rejects, fmt.Errorf("skema tidak valid: %w", err)
		}
		if doc.Status != "ok" {
			rejects = append(rejects, Reject{RawIndex: i, Reason: "station_error"}) // jangan gagalkan semua
			continue
		}
		var d struct {
			IDX  int             `json:"idx"`
			AQI  json.RawMessage `json:"aqi"`
			City struct {
				Name string    `json:"name"`
				Geo  []float64 `json:"geo"`
			} `json:"city"`
			Time struct {
				ISO string `json:"iso"`
			} `json:"time"`
			IAQI map[string]struct {
				V float64 `json:"v"`
			} `json:"iaqi"`
		}
		if err := json.Unmarshal(doc.Data, &d); err != nil {
			rejects = append(rejects, Reject{RawIndex: i, Reason: "invalid_schema"})
			continue
		}
		ts, err := time.Parse(time.RFC3339, d.Time.ISO)
		if err != nil || len(d.City.Geo) != 2 {
			rejects = append(rejects, Reject{RawIndex: i, StationID: fmt.Sprint(d.IDX), Reason: "missing_time_or_location"})
			continue
		}
		st := Station{ExternalID: fmt.Sprint(d.IDX), Name: d.City.Name, Lat: d.City.Geo[0], Lon: d.City.Geo[1]}
		for k, p := range waqiParams {
			if v, ok := d.IAQI[k]; ok {
				obs = append(obs, Observation{TS: ts.UTC(), Station: st, Parameter: p, Value: v.V, Unit: "index", RawIndex: i})
			}
		}
		var overall float64
		if json.Unmarshal(d.AQI, &overall) == nil { // "-" saat tidak ada data
			obs = append(obs, Observation{TS: ts.UTC(), Station: st, Parameter: "aqi", Value: overall, Unit: "index", RawIndex: i})
		}
	}
	return obs, rejects, nil
}
