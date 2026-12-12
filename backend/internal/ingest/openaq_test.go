package ingest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// locationsJSON meniru /v3/locations; key = "datetime_last" (format baru) atau "datetimeLast" (lama).
func locationsJSON(key string, last time.Time) string {
	return fmt.Sprintf(`{"results":[
		{"id":1,"name":"Aktif","coordinates":{"latitude":-6.2,"longitude":106.8},
		 %q:{"utc":%q,"local":"x"},
		 "sensors":[{"id":11,"parameter":{"name":"pm25","units":"µg/m³"}},{"id":12,"parameter":{"name":"temperature","units":"c"}}]},
		{"id":2,"name":"Tanpa data","coordinates":{"latitude":-6.3,"longitude":106.9},
		 "sensors":[{"id":21,"parameter":{"name":"pm25","units":"µg/m³"}}]}
	]}`, key, last.Format("2006-01-02T15:04:05+00:00"))
}

// hoursJSON meniru /v3/sensors/{id}/hours (masih camelCase per Des 2026).
const hoursJSON = `{"results":[
	{"value":67.9,"parameter":{"id":2,"name":"pm25","units":"µg/m³"},
	 "period":{"label":"1hour","datetimeFrom":{"utc":"2026-12-11T00:00:00Z","local":"x"}}},
	{"value":null,"parameter":{"id":2,"name":"pm25","units":"µg/m³"},
	 "period":{"label":"1hour","datetimeFrom":{"utc":"2026-12-11T01:00:00Z","local":"x"}}}
]}`

func newTestOpenAQ(t *testing.T, h http.HandlerFunc) *OpenAQ {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &OpenAQ{APIKey: "k", BaseURL: srv.URL, ActiveWithin: 14 * 24 * time.Hour}
}

func TestOpenAQFetchNormalizeBothSchemas(t *testing.T) {
	for _, key := range []string{"datetime_last", "datetimeLast"} {
		t.Run(key, func(t *testing.T) {
			var sensorCalls []string
			o := newTestOpenAQ(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-API-Key") != "k" {
					t.Errorf("header X-API-Key hilang")
				}
				switch {
				case r.URL.Path == "/locations":
					fmt.Fprint(w, locationsJSON(key, time.Now().UTC().Add(-time.Hour)))
				case strings.HasPrefix(r.URL.Path, "/sensors/"):
					sensorCalls = append(sensorCalls, r.URL.Path)
					fmt.Fprint(w, hoursJSON)
				default:
					http.NotFound(w, r)
				}
			})
			resps, err := o.Fetch(context.Background(), http.DefaultClient, 1)
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			// hanya sensor pm25 dari lokasi aktif; lokasi tanpa datetime_last dilewati
			if len(sensorCalls) != 1 || sensorCalls[0] != "/sensors/11/hours" {
				t.Fatalf("sensor yang diambil = %v, mau [/sensors/11/hours]", sensorCalls)
			}
			obs, rejects, err := o.Normalize(resps)
			if err != nil {
				t.Fatalf("Normalize: %v", err)
			}
			if len(obs) != 1 || obs[0].Value != 67.9 || obs[0].Station.ExternalID != "1" || obs[0].Parameter != "pm25" {
				t.Fatalf("obs = %+v", obs)
			}
			if !obs[0].TS.Equal(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)) {
				t.Errorf("ts = %v", obs[0].TS)
			}
			if len(rejects) != 1 || rejects[0].Reason != "null_value" {
				t.Errorf("rejects = %+v", rejects)
			}
		})
	}
}

func TestOpenAQFetchFailsInsteadOfEmptySuccess(t *testing.T) {
	cases := map[string]string{
		// field waktu tidak dikenali sama sekali -> curigai perubahan skema
		"skema": `{"results":[{"id":1,"name":"a","last_seen":{"utc":"2026-12-12T00:00:00Z"},"sensors":[{"id":11,"parameter":{"name":"pm25","units":"µg/m³"}}]}]}`,
		// semua stasiun basi
		"basi": locationsJSON("datetime_last", time.Now().UTC().Add(-30*24*time.Hour)),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			o := newTestOpenAQ(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
			_, err := o.Fetch(context.Background(), http.DefaultClient, 1)
			if err == nil {
				t.Fatal("mau error, dapat nil")
			}
			if !isPermanent(err) {
				t.Errorf("error harus permanen (tidak diulang): %v", err)
			}
		})
	}
}

func TestOpenAQEmptyLocationsIsNotError(t *testing.T) {
	o := newTestOpenAQ(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"results":[]}`) })
	if _, err := o.Fetch(context.Background(), http.DefaultClient, 1); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
}

func TestRetryPolicy(t *testing.T) {
	for _, tc := range []struct {
		status    int
		wantCalls int32
	}{
		{http.StatusUnauthorized, 1},
		{http.StatusForbidden, 1},
		{http.StatusTooManyRequests, 3},
		{http.StatusBadGateway, 3},
	} {
		t.Run(fmt.Sprint(tc.status), func(t *testing.T) {
			var calls atomic.Int32
			o := newTestOpenAQ(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.WriteHeader(tc.status)
			})
			r := &Runner{Client: http.DefaultClient}
			start := time.Now()
			_, _, err := r.execute(context.Background(), o, 0, 1)
			var he *HTTPError
			if !errors.As(err, &he) || he.Status != tc.status {
				t.Fatalf("err = %v, mau HTTPError %d", err, tc.status)
			}
			if got := calls.Load(); got != tc.wantCalls {
				t.Errorf("percobaan = %d, mau %d", got, tc.wantCalls)
			}
			if tc.wantCalls == 1 && time.Since(start) > 500*time.Millisecond {
				t.Errorf("401/403 tidak boleh menunggu backoff")
			}
		})
	}
}
