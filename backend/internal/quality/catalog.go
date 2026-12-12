package quality

import (
	"fmt"
	"slices"
)

// Hasil satu aturan untuk satu record.
const (
	ResultPassed       = "passed"
	ResultWarned       = "warned"        // aturan peringatan terpicu (status warn)
	ResultFailed       = "failed"        // aturan penolakan terpicu (status rejected)
	ResultNotEvaluated = "not_evaluated" // tidak dijalankan, mis. karena aturan sebelumnya menolak
)

// Rule menjelaskan satu aturan validasi, sesuai urutan di Evaluate.
type Rule struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Threshold   string `json:"threshold"`
	Severity    string `json:"severity"` // rejected | warn
	// blocking: bila terpicu sebagai alasan pertama, aturan sesudahnya tidak dijalankan.
	blocking bool
}

// RuleResult adalah Rule ditambah hasilnya untuk satu record.
type RuleResult struct {
	Rule
	Result string `json:"result"`
}

// Rules mengembalikan katalog aturan versi ini untuk satu parameter, berurutan seperti Evaluate.
func Rules(parameter string) []Rule {
	l, known := limits[parameter]
	unit, rng := "-", "-"
	if known {
		unit = l.unit
		rng = fmt.Sprintf("0 – %g %s", l.max, l.unit)
	}
	spike := fmt.Sprintf("|nilai − median %s| > max(%g×IQR, %g); minimal %d titik", spikeWindow, spikeIQRFactor, l.spikeStep, spikeMinPoints)
	return []Rule{
		{ReasonUnknownParameter, "Parameter dikenal oleh aturan kualitas", "pm25, pm10, o3, no2, so2, co, aqi, aqi_*", StatusRejected, true},
		{ReasonUnitMismatch, "Satuan sesuai dengan parameter", unit, StatusRejected, true},
		{ReasonOutOfRange, "Nilai dalam rentang fisik yang masuk akal", rng, StatusRejected, true},
		{ReasonFutureTimestamp, "Timestamp tidak jauh di depan waktu ingest", fmt.Sprintf("ts ≤ mulai run + %s", futureLimit), StatusRejected, true},
		{ReasonDuplicate, "Bukan duplikat nilai yang sudah diterima untuk jam yang sama", "nilai sama dengan record diterima", StatusRejected, true},
		{ReasonSuperseded, "Tidak digantikan nilai dari run yang lebih baru", "run lebih baru untuk jam yang sama", StatusRejected, true},
		{ReasonRevised, "Sumber tidak mengubah nilai yang pernah dikirim", "nilai berbeda dari record diterima", StatusWarn, false},
		{ReasonSpike, "Tidak ada lonjakan dibanding 24 jam sebelumnya", spike, StatusWarn, false},
		{ReasonStale, "Data terbaru di run tidak basi", fmt.Sprintf("mulai run − ts terbaru ≤ %s", staleAfter), StatusWarn, false},
	}
}

// EvaluateRuleResults merekonstruksi hasil tiap aturan dari status dan reasons yang tersimpan.
// Record pending belum dinilai sama sekali. Bila alasan pertama adalah aturan penolakan,
// aturan sesudahnya tidak dijalankan (kecuali muncul di reasons, mis. superseded yang
// ditambahkan setelah record sempat diterima).
func EvaluateRuleResults(parameter, status string, reasons []string) []RuleResult {
	rules := Rules(parameter)
	out := make([]RuleResult, 0, len(rules))
	evaluated := status == StatusPass || status == StatusWarn || status == StatusRejected
	stopped := !evaluated
	for _, r := range rules {
		hit := slices.Contains(reasons, r.ID)
		res := ResultPassed
		switch {
		case hit && r.Severity == StatusRejected:
			res = ResultFailed
		case hit:
			res = ResultWarned
		case stopped:
			res = ResultNotEvaluated
		}
		if hit && r.blocking && len(reasons) > 0 && reasons[0] == r.ID {
			stopped = true
		}
		out = append(out, RuleResult{Rule: r, Result: res})
	}
	return out
}
