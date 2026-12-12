package ingest

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var fragTS = time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestExtractFragmentOpenAQ(t *testing.T) {
	body := `{"results":[
		{"value":10,"parameter":{"name":"pm25","units":"µg/m³"},"period":{"datetimeFrom":{"utc":"2026-12-01T02:00:00Z"}}},
		{"value":12.5,"parameter":{"name":"pm25","units":"µg/m³"},"period":{"datetimeFrom":{"utc":"2026-12-01T03:00:00Z"}}}]}`
	f, err := ExtractFragment("openaq", "/v3/sensors/7/hours", []byte(body), "pm25", fragTS)
	if err != nil || f == nil {
		t.Fatalf("fragmen tidak ditemukan: %v", err)
	}
	if s := asJSON(t, f); !strings.Contains(s, `"value":12.5`) {
		t.Errorf("fragmen salah: %s", s)
	}
	if f, _ := ExtractFragment("openaq", "", []byte(body), "pm10", fragTS); f != nil {
		t.Errorf("parameter lain tidak boleh cocok: %v", f)
	}
}

func TestExtractFragmentOpenMeteo(t *testing.T) {
	body := `{"latitude":-6.2,"longitude":106.8,"hourly_units":{"pm2_5":"μg/m³"},
		"hourly":{"time":["2026-12-01T02:00","2026-12-01T03:00"],"pm2_5":[30.1,null],"ozone":[40,41]}}`
	f, err := ExtractFragment("openmeteo", "", []byte(body), "o3", fragTS)
	if err != nil {
		t.Fatal(err)
	}
	if s := asJSON(t, f); !strings.Contains(s, `"ozone":41`) || !strings.Contains(s, `"time":"2026-12-01T03:00"`) {
		t.Errorf("fragmen salah: %s", s)
	}
	if f, _ := ExtractFragment("openmeteo", "", []byte(body), "pm25", fragTS.Add(-time.Hour)); !strings.Contains(asJSON(t, f), `"unit":"μg/m³"`) {
		t.Errorf("satuan tidak ikut: %v", f)
	}
	if f, _ := ExtractFragment("openmeteo", "", []byte(body), "pm25", fragTS.Add(time.Hour)); f != nil {
		t.Errorf("jam di luar data harus nil: %v", f)
	}
}

func TestExtractFragmentWAQI(t *testing.T) {
	body := `{"status":"ok","data":{"idx":42,"aqi":87,"city":{"name":"X"},"time":{"iso":"2026-12-01T10:00:00+07:00"},
		"iaqi":{"pm25":{"v":87},"o3":{"v":12}}}}`
	f, _ := ExtractFragment("waqi", "/feed/@42/?token=REDACTED", []byte(body), "aqi_o3", fragTS)
	if s := asJSON(t, f); !strings.Contains(s, `"iaqi":{"o3":{"v":12}}`) || strings.Contains(s, "pm25") {
		t.Errorf("fragmen salah: %s", s)
	}
	f, _ = ExtractFragment("waqi", "/feed/@42/", []byte(body), "aqi", fragTS)
	if s := asJSON(t, f); !strings.Contains(s, `"aqi":87`) {
		t.Errorf("fragmen aqi salah: %s", s)
	}
	if f, _ := ExtractFragment("waqi", "/map/bounds/", []byte(body), "aqi", fragTS); f != nil {
		t.Errorf("endpoint non-feed harus nil")
	}
}

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		"https://api.waqi.info/feed/@1/?token=abc123":       "https://api.waqi.info/feed/@1/?token=REDACTED",
		"https://x/?a=1&api_key=s3cr3t&b=2":                 "https://x/?a=1&api_key=REDACTED&b=2",
		"https://api.waqi.info/feed/@1/?token=REDACTED":     "https://api.waqi.info/feed/@1/?token=REDACTED",
		"https://api.openaq.org/v3/sensors/1/hours?limit=5": "https://api.openaq.org/v3/sensors/1/hours?limit=5",
	} {
		if got := Redact(in); got != want {
			t.Errorf("Redact(%q) = %q, mau %q", in, got, want)
		}
	}
}

func TestTransformationsPerSource(t *testing.T) {
	for _, s := range []string{"openaq", "openmeteo", "waqi"} {
		if len(Transformations(s, "pm25")) == 0 {
			t.Errorf("%s: transformasi kosong", s)
		}
	}
	if got := strings.Join(Transformations("openmeteo", "pm25"), "|"); !strings.Contains(got, "pm2_5") {
		t.Errorf("nama API open-meteo tidak disebut: %s", got)
	}
}
