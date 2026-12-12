package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

var openMeteoParams = map[string]string{
	"pm2_5":            "pm25",
	"pm10":             "pm10",
	"ozone":            "o3",
	"nitrogen_dioxide": "no2",
	"sulphur_dioxide":  "so2",
	"carbon_monoxide":  "co",
}

// OpenMeteo mengambil titik tengah Area. Model CAMS global 0,4 derajat, jadi
// untuk area seukuran kota ini mewakili satu sel grid.
type OpenMeteo struct {
	BaseURL string
	Area    Area
}

func NewOpenMeteo(area Area) *OpenMeteo {
	return &OpenMeteo{BaseURL: "https://air-quality-api.open-meteo.com/v1/air-quality", Area: area}
}

func (o *OpenMeteo) ID() string { return "openmeteo" }

func (o *OpenMeteo) Fetch(ctx context.Context, c *http.Client, pastDays int) ([]Response, error) {
	if pastDays < 0 || pastDays > 92 {
		return nil, fmt.Errorf("past_days harus 0..92, dapat %d", pastDays)
	}
	hourly := ""
	for k := range openMeteoParams {
		if hourly != "" {
			hourly += ","
		}
		hourly += k
	}
	lat, lon := o.Area.Center()
	url := fmt.Sprintf("%s?latitude=%.4f&longitude=%.4f&hourly=%s&past_days=%d&forecast_days=1&timezone=GMT",
		o.BaseURL, lat, lon, hourly, pastDays)
	r, err := get(ctx, c, url, nil)
	if err != nil {
		return nil, err
	}
	return []Response{r}, nil
}

func (o *OpenMeteo) Normalize(resps []Response) ([]Observation, []Reject, error) {
	var obs []Observation
	var rejects []Reject
	now := time.Now().UTC()
	for i, rp := range resps {
		var doc struct {
			Latitude  float64                    `json:"latitude"`
			Longitude float64                    `json:"longitude"`
			Hourly    map[string]json.RawMessage `json:"hourly"`
		}
		if err := json.Unmarshal(rp.Body, &doc); err != nil {
			return nil, rejects, fmt.Errorf("skema tidak valid: %w", err)
		}
		var times []string
		if err := json.Unmarshal(doc.Hourly["time"], &times); err != nil || len(times) == 0 {
			return nil, rejects, fmt.Errorf("hourly.time hilang atau kosong")
		}
		st := Station{
			ExternalID: fmt.Sprintf("grid_%.2f_%.2f", doc.Latitude, doc.Longitude),
			Name:       "Open-Meteo CAMS grid " + o.Area.Name,
			Lat:        doc.Latitude, Lon: doc.Longitude,
		}
		for apiName, param := range openMeteoParams {
			raw, ok := doc.Hourly[apiName]
			if !ok {
				continue
			}
			var vals []*float64
			if err := json.Unmarshal(raw, &vals); err != nil {
				return nil, rejects, fmt.Errorf("hourly.%s: %w", apiName, err)
			}
			for j, t := range times {
				if j >= len(vals) {
					break
				}
				ts, err := time.Parse("2006-01-02T15:04", t)
				if err != nil {
					rejects = append(rejects, Reject{RawIndex: i, StationID: st.ExternalID, Parameter: param, Reason: "invalid_timestamp"})
					continue
				}
				if ts.After(now) { // lewati jam prakiraan
					continue
				}
				if vals[j] == nil {
					rejects = append(rejects, Reject{RawIndex: i, StationID: st.ExternalID, Parameter: param, TS: ts.UTC(), Reason: "null_value"})
					continue
				}
				obs = append(obs, Observation{TS: ts.UTC(), Station: st, Parameter: param, Value: *vals[j], Unit: "ug/m3", RawIndex: i})
			}
		}
	}
	return obs, rejects, nil
}
