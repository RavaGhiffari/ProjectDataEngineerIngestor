package ingest

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Transformations menjelaskan langkah raw → normalized yang dilakukan adapter tiap sumber.
// Teks ini ditampilkan di panel lineage; perbarui bila Normalize berubah.
func Transformations(source, parameter string) []string {
	switch source {
	case "openaq":
		return []string{
			"Sensor dipetakan ke lokasi (stasiun) lewat respons /locations",
			"Parameter " + parameter + " diambil apa adanya (pm25, pm10, o3, no2, so2, co)",
			"Satuan µg/m³ dinormalisasi menjadi ug/m3; satuan lain dibuang",
			"ts = period.datetimeFrom.utc (awal jam rata-rata), disimpan dalam UTC",
			"Nilai null dan timestamp tidak valid dicatat sebagai rejected_records",
		}
	case "openmeteo":
		return []string{
			"Stasiun = satu sel grid model CAMS di titik tengah area",
			fmt.Sprintf("Nama parameter API %s dipetakan menjadi %s", openMeteoAPIName(parameter), parameter),
			"hourly.time (GMT, tanpa zona) dibaca sebagai UTC",
			"Jam prakiraan (setelah waktu ingest) dibuang",
			"Satuan µg/m³ dicatat sebagai ug/m3; nilai null dicatat sebagai rejected_records",
		}
	case "waqi":
		t := []string{
			"Token di URL disensor (REDACTED) sebelum endpoint disimpan",
			"Hanya respons /feed/ yang dinormalisasi; daftar stasiun /map/bounds hanya untuk penemuan",
		}
		if parameter == "aqi" {
			t = append(t, "data.aqi (indeks keseluruhan) menjadi parameter aqi")
		} else {
			t = append(t, fmt.Sprintf("data.iaqi.%s.v menjadi %s", strings.TrimPrefix(parameter, "aqi_"), parameter))
		}
		return append(t,
			"Satuan = index (sub-indeks AQI, bukan konsentrasi)",
			"time.iso (RFC3339 dengan offset lokal) dikonversi ke UTC",
		)
	}
	return []string{}
}

func openMeteoAPIName(parameter string) string {
	for api, p := range openMeteoParams {
		if p == parameter {
			return api
		}
	}
	return parameter
}

var redactRe = regexp.MustCompile(`(?i)((?:token|api_key|apikey|key)=)[^&\s"]+`)

// Redact menyensor nilai token/api_key di URL. Endpoint WAQI sudah disensor saat ingest;
// ini lapis kedua sebelum endpoint dikirim ke klien.
func Redact(s string) string { return redactRe.ReplaceAllString(s, "${1}REDACTED") }

// ExtractFragment mengambil bagian payload raw yang menjadi sumber satu observasi.
// Hasilnya nil bila bagian itu tidak ditemukan.
func ExtractFragment(source, endpoint string, body []byte, parameter string, ts time.Time) (any, error) {
	ts = ts.UTC()
	switch source {
	case "openaq":
		return openAQFragment(body, parameter, ts)
	case "openmeteo":
		return openMeteoFragment(body, parameter, ts)
	case "waqi":
		if !strings.Contains(endpoint, "/feed/") {
			return nil, nil
		}
		return waqiFragment(body, parameter)
	}
	return nil, fmt.Errorf("sumber tidak dikenal: %s", source)
}

func openAQFragment(body []byte, parameter string, ts time.Time) (any, error) {
	var doc struct {
		Results []json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	for _, raw := range doc.Results {
		var r struct {
			Parameter struct {
				Name string `json:"name"`
			} `json:"parameter"`
			Period struct {
				From struct {
					UTC time.Time `json:"utc"`
				} `json:"datetimeFrom"`
			} `json:"period"`
		}
		if json.Unmarshal(raw, &r) != nil {
			continue
		}
		if r.Parameter.Name == parameter && r.Period.From.UTC.Equal(ts) {
			return raw, nil
		}
	}
	return nil, nil
}

func openMeteoFragment(body []byte, parameter string, ts time.Time) (any, error) {
	var doc struct {
		Latitude    float64                    `json:"latitude"`
		Longitude   float64                    `json:"longitude"`
		Hourly      map[string]json.RawMessage `json:"hourly"`
		HourlyUnits map[string]string          `json:"hourly_units"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	var times []string
	if err := json.Unmarshal(doc.Hourly["time"], &times); err != nil {
		return nil, err
	}
	api := openMeteoAPIName(parameter)
	var vals []json.RawMessage
	if err := json.Unmarshal(doc.Hourly[api], &vals); err != nil {
		return nil, nil
	}
	want := ts.Format("2006-01-02T15:04")
	for j, t := range times {
		if t != want || j >= len(vals) {
			continue
		}
		frag := map[string]any{
			"latitude":  doc.Latitude,
			"longitude": doc.Longitude,
			"index":     j,
			"time":      t,
			api:         vals[j],
		}
		if u, ok := doc.HourlyUnits[api]; ok {
			frag["unit"] = u
		}
		return frag, nil
	}
	return nil, nil
}

func waqiFragment(body []byte, parameter string) (any, error) {
	var doc struct {
		Data struct {
			IDX  json.RawMessage            `json:"idx"`
			AQI  json.RawMessage            `json:"aqi"`
			City json.RawMessage            `json:"city"`
			Time json.RawMessage            `json:"time"`
			IAQI map[string]json.RawMessage `json:"iaqi"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	d := doc.Data
	frag := map[string]any{"idx": d.IDX, "city": d.City, "time": d.Time}
	if parameter == "aqi" {
		if d.AQI == nil {
			return nil, nil
		}
		frag["aqi"] = d.AQI
		return frag, nil
	}
	key := strings.TrimPrefix(parameter, "aqi_")
	v, ok := d.IAQI[key]
	if !ok {
		return nil, nil
	}
	frag["iaqi"] = map[string]json.RawMessage{key: v}
	return frag, nil
}
