// Package quality memvalidasi observasi dan memberi status pass, warn, atau rejected.
package quality

import (
	"math"
	"slices"
	"sort"
	"time"
)

// Version dicatat di setiap record. Naikkan bila aturan atau ambang berubah.
const Version = "v1"

const (
	StatusPass     = "pass"
	StatusWarn     = "warn"
	StatusRejected = "rejected"
)

const (
	ReasonUnknownParameter = "unknown_parameter"
	ReasonUnitMismatch     = "unit_mismatch"
	ReasonOutOfRange       = "out_of_range"
	ReasonFutureTimestamp  = "future_timestamp"
	ReasonDuplicate        = "duplicate"  // nilai sama dengan yang sudah diterima
	ReasonSuperseded       = "superseded" // digantikan nilai dari run yang lebih baru
	ReasonRevised          = "revised"    // sumber mengubah nilai yang pernah dikirim
	ReasonSpike            = "spike"
	ReasonStale            = "stale"
)

// Ambang di bawah ini adalah nilai awal (di PRD masih asumsi); kalibrasi dengan data nyata.
const (
	staleAfter     = 3 * time.Hour
	futureLimit    = time.Hour
	spikeWindow    = 24 * time.Hour
	spikeMinPoints = 6
	spikeIQRFactor = 3.0
)

type limit struct {
	unit      string
	max       float64 // minimum selalu 0
	spikeStep float64 // selisih minimum dari median agar dianggap lonjakan
}

var limits = map[string]limit{
	"pm25": {"ug/m3", 1000, 50},
	"pm10": {"ug/m3", 2000, 80},
	"o3":   {"ug/m3", 1000, 80},
	"no2":  {"ug/m3", 2000, 80},
	"so2":  {"ug/m3", 2000, 50},
	"co":   {"ug/m3", 50000, 2000},

	"aqi":      {"index", 999, 50},
	"aqi_pm25": {"index", 999, 50},
	"aqi_pm10": {"index", 999, 50},
	"aqi_o3":   {"index", 999, 50},
	"aqi_no2":  {"index", 999, 50},
	"aqi_so2":  {"index", 999, 50},
	"aqi_co":   {"index", 999, 50},
}

// Record adalah satu observasi dalam satu deret (stasiun + parameter).
type Record struct {
	TS         time.Time
	RunID      int64
	RunStarted time.Time
	Value      float64
	Unit       string
	Status     string
	Reasons    []string
}

// Evaluate menilai record pending dari satu deret. accepted adalah record deret yang sama
// yang sudah pass/warn. Hasilnya semua record pending, ditambah record accepted yang
// harus diubah karena digantikan nilai yang lebih baru.
func Evaluate(parameter string, accepted, pending []Record) []Record {
	current := map[int64]Record{} // ts (unix) -> record yang diterima
	for _, r := range accepted {
		current[r.TS.Unix()] = r
	}

	pending = slices.Clone(pending)
	sort.Slice(pending, func(i, j int) bool {
		if !pending[i].TS.Equal(pending[j].TS) {
			return pending[i].TS.Before(pending[j].TS)
		}
		return pending[i].RunID < pending[j].RunID
	})

	// jam terbaru yang dibawa tiap run, untuk cek freshness
	latest := map[int64]time.Time{}
	for _, r := range pending {
		if r.TS.After(latest[r.RunID]) {
			latest[r.RunID] = r.TS
		}
	}

	var out, replaced []Record
	for _, r := range pending {
		r.Reasons = []string{}
		if reason := invalid(parameter, r); reason != "" {
			r.Status, r.Reasons = StatusRejected, []string{reason}
			out = append(out, r)
			continue
		}

		prev, seen := current[r.TS.Unix()]
		switch {
		case seen && prev.Value == r.Value:
			r.Status, r.Reasons = StatusRejected, []string{ReasonDuplicate}
			out = append(out, r)
			continue
		case seen && prev.RunID > r.RunID:
			r.Status, r.Reasons = StatusRejected, []string{ReasonSuperseded}
			out = append(out, r)
			continue
		case seen:
			r.Reasons = append(r.Reasons, ReasonRevised)
			prev.Status = StatusRejected
			prev.Reasons = append(slices.Clone(prev.Reasons), ReasonSuperseded)
			replaced = append(replaced, prev)
		}

		if isSpike(limits[parameter], r, current) {
			r.Reasons = append(r.Reasons, ReasonSpike)
		}
		if r.TS.Equal(latest[r.RunID]) && r.RunStarted.Sub(r.TS) > staleAfter {
			r.Reasons = append(r.Reasons, ReasonStale)
		}
		r.Status = StatusPass
		if len(r.Reasons) > 0 {
			r.Status = StatusWarn
		}
		current[r.TS.Unix()] = r
		out = append(out, r)
	}

	// record pending yang kemudian digantikan: timpa hasil sebelumnya
	for _, p := range replaced {
		i := slices.IndexFunc(out, func(o Record) bool { return o.RunID == p.RunID && o.TS.Equal(p.TS) })
		if i >= 0 {
			out[i] = p
		} else {
			out = append(out, p)
		}
	}
	return out
}

func invalid(parameter string, r Record) string {
	l, ok := limits[parameter]
	switch {
	case !ok:
		return ReasonUnknownParameter
	case r.Unit != l.unit:
		return ReasonUnitMismatch
	case math.IsNaN(r.Value) || r.Value < 0 || r.Value > l.max:
		return ReasonOutOfRange
	case r.TS.After(r.RunStarted.Add(futureLimit)):
		return ReasonFutureTimestamp
	}
	return ""
}

// isSpike membandingkan nilai dengan median 24 jam sebelumnya (tahan terhadap outlier).
func isSpike(l limit, r Record, current map[int64]Record) bool {
	var window []float64
	for h := time.Hour; h <= spikeWindow; h += time.Hour {
		if p, ok := current[r.TS.Add(-h).Unix()]; ok {
			window = append(window, p.Value)
		}
	}
	if len(window) < spikeMinPoints {
		return false
	}
	sort.Float64s(window)
	iqr := quantile(window, 0.75) - quantile(window, 0.25)
	return math.Abs(r.Value-quantile(window, 0.5)) > math.Max(spikeIQRFactor*iqr, l.spikeStep)
}

// quantile dengan interpolasi linear; s harus terurut dan tidak kosong.
func quantile(s []float64, q float64) float64 {
	pos := q * float64(len(s)-1)
	lo := int(pos)
	if lo+1 >= len(s) {
		return s[lo]
	}
	return s[lo] + (pos-float64(lo))*(s[lo+1]-s[lo])
}
