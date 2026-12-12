package ingest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

// OpenAQ v3. Free tier: 60 request/menit, 2000/jam, jadi request diberi jeda.
type OpenAQ struct {
	APIKey  string
	BaseURL string
	Gap     time.Duration // jeda antar request
	// stasiun dianggap aktif bila punya data dalam ActiveWithin terakhir
	ActiveWithin time.Duration
	Area         Area
}

func NewOpenAQ(key string, area Area) *OpenAQ {
	return &OpenAQ{APIKey: key, BaseURL: "https://api.openaq.org/v3", Gap: 1100 * time.Millisecond, ActiveWithin: 14 * 24 * time.Hour, Area: area}
}

func (o *OpenAQ) ID() string { return "openaq" }

var openAQParams = map[string]string{"pm25": "pm25", "pm10": "pm10", "o3": "o3", "no2": "no2", "so2": "so2", "co": "co"}

type oaqLocation struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Coordinates struct {
		Lat float64 `json:"latitude"`
		Lon float64 `json:"longitude"`
	} `json:"coordinates"`
	// OpenAQ mengganti nama field locations dari camelCase ke snake_case
	// (Des 2026); keduanya diterima agar adapter tidak diam-diam kosong.
	DatetimeLast      *oaqTime `json:"datetime_last"`
	DatetimeLastCamel *oaqTime `json:"datetimeLast"`
	Sensors           []struct {
		ID        int64 `json:"id"`
		Parameter struct {
			Name  string `json:"name"`
			Units string `json:"units"`
		} `json:"parameter"`
	} `json:"sensors"`
}

type oaqTime struct {
	UTC time.Time `json:"utc"`
}

// lastSeen mengembalikan waktu data terakhir lokasi; nol bila tidak diketahui.
func (l oaqLocation) lastSeen() time.Time {
	for _, t := range []*oaqTime{l.DatetimeLast, l.DatetimeLastCamel} {
		if t != nil && !t.UTC.IsZero() {
			return t.UTC
		}
	}
	return time.Time{}
}

func (o *OpenAQ) hdr() map[string]string { return map[string]string{"X-API-Key": o.APIKey} }

func (o *OpenAQ) wait(ctx context.Context) error {
	select {
	case <-time.After(o.Gap):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (o *OpenAQ) Fetch(ctx context.Context, c *http.Client, pastDays int) ([]Response, error) {
	if o.APIKey == "" {
		return nil, fmt.Errorf("OPENAQ_API_KEY belum diisi")
	}
	locResp, err := get(ctx, c, o.BaseURL+"/locations?bbox="+o.Area.openAQBBox()+"&limit=1000", o.hdr())
	if err != nil {
		return nil, err
	}
	var locs struct {
		Results []oaqLocation `json:"results"`
	}
	if err := json.Unmarshal(locResp.Body, &locs); err != nil {
		return nil, fmt.Errorf("respons locations tidak valid: %w", err)
	}
	out := []Response{locResp}
	from := time.Now().UTC().Add(-time.Duration(pastDays) * 24 * time.Hour).Truncate(time.Hour).Format("2006-01-02T15:04:05Z")
	cutoff := time.Now().Add(-o.ActiveWithin)
	known, sensors := 0, 0
	for _, l := range locs.Results {
		last := l.lastSeen()
		if !last.IsZero() {
			known++
		}
		if last.IsZero() || last.Before(cutoff) {
			continue
		}
		for _, s := range l.Sensors {
			if _, ok := openAQParams[s.Parameter.Name]; !ok || s.Parameter.Units != "µg/m³" {
				continue
			}
			sensors++
			for page := 1; ; page++ {
				if err := o.wait(ctx); err != nil {
					return nil, err
				}
				r, err := get(ctx, c, fmt.Sprintf("%s/sensors/%d/hours?datetime_from=%s&limit=1000&page=%d", o.BaseURL, s.ID, from, page), o.hdr())
				if err != nil {
					return nil, err
				}
				out = append(out, r)
				var pg struct {
					Results []json.RawMessage `json:"results"`
				}
				if json.Unmarshal(r.Body, &pg) != nil || len(pg.Results) < 1000 {
					break
				}
			}
		}
	}
	// Jangan laporkan "success" dengan 0 record bila ada lokasi: itu tanda skema
	// berubah atau semua stasiun mati, dan keduanya perlu dilihat manusia.
	if n := len(locs.Results); n > 0 && known == 0 {
		return nil, permanent(fmt.Errorf("%d lokasi tanpa datetime_last: skema respons locations berubah?", n))
	}
	if n := len(locs.Results); n > 0 && sensors == 0 {
		return nil, permanent(fmt.Errorf("tidak ada sensor aktif (%s terakhir) dari %d lokasi", o.ActiveWithin, n))
	}
	return out, nil
}

var sensorRe = regexp.MustCompile(`/sensors/(\d+)/hours`)

func (o *OpenAQ) Normalize(resps []Response) ([]Observation, []Reject, error) {
	if len(resps) == 0 {
		return nil, nil, fmt.Errorf("tidak ada respons")
	}
	var locs struct {
		Results []oaqLocation `json:"results"`
	}
	if err := json.Unmarshal(resps[0].Body, &locs); err != nil {
		return nil, nil, fmt.Errorf("respons locations tidak valid: %w", err)
	}
	sensorStation := map[int64]Station{}
	for _, l := range locs.Results {
		st := Station{ExternalID: strconv.FormatInt(l.ID, 10), Name: l.Name, Lat: l.Coordinates.Lat, Lon: l.Coordinates.Lon}
		for _, s := range l.Sensors {
			sensorStation[s.ID] = st
		}
	}
	var obs []Observation
	var rejects []Reject
	for i, rp := range resps[1:] {
		m := sensorRe.FindStringSubmatch(rp.Endpoint)
		if m == nil {
			continue
		}
		sid, _ := strconv.ParseInt(m[1], 10, 64)
		st := sensorStation[sid]
		var doc struct {
			Results []struct {
				Value     *float64 `json:"value"`
				Parameter struct {
					Name  string `json:"name"`
					Units string `json:"units"`
				} `json:"parameter"`
				Period struct {
					From struct {
						UTC time.Time `json:"utc"`
					} `json:"datetimeFrom"`
				} `json:"period"`
			} `json:"results"`
		}
		if err := json.Unmarshal(rp.Body, &doc); err != nil {
			return nil, rejects, fmt.Errorf("skema tidak valid: %w", err)
		}
		for _, r := range doc.Results {
			p, ok := openAQParams[r.Parameter.Name]
			if !ok || r.Parameter.Units != "µg/m³" {
				continue
			}
			if r.Value == nil || r.Period.From.UTC.IsZero() {
				reason := "null_value"
				if r.Period.From.UTC.IsZero() {
					reason = "invalid_timestamp"
				}
				rejects = append(rejects, Reject{RawIndex: i + 1, StationID: st.ExternalID, Parameter: p, TS: r.Period.From.UTC, Reason: reason})
				continue
			}
			// ts = awal jam rata-rata (period.datetimeFrom)
			obs = append(obs, Observation{TS: r.Period.From.UTC, Station: st, Parameter: p, Value: *r.Value, Unit: "ug/m3", RawIndex: i + 1})
		}
	}
	return obs, rejects, nil
}
