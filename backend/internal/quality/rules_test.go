package quality

import (
	"slices"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// rec membuat record pada jam ke-hour yang di-ingest satu jam kemudian.
func rec(hour int, run int64, v float64) Record {
	ts := t0.Add(time.Duration(hour) * time.Hour)
	return Record{TS: ts, RunID: run, RunStarted: ts.Add(time.Hour), Value: v, Unit: "ug/m3"}
}

func check(t *testing.T, r Record, status string, reasons ...string) {
	t.Helper()
	if r.Status != status || !slices.Equal(r.Reasons, reasons) {
		t.Errorf("run %d ts %s: dapat %s %v, mau %s %v", r.RunID, r.TS.Format("15:04"), r.Status, r.Reasons, status, reasons)
	}
}

func TestInvalid(t *testing.T) {
	badUnit := rec(0, 1, 10)
	badUnit.Unit = "ppm"
	future := rec(5, 1, 10)
	future.RunStarted = t0

	for _, c := range []struct {
		param  string
		r      Record
		reason string
	}{
		{"pm25", rec(0, 1, -999), ReasonOutOfRange},
		{"pm25", rec(0, 1, 1001), ReasonOutOfRange},
		{"pm25", badUnit, ReasonUnitMismatch},
		{"pm25", future, ReasonFutureTimestamp},
		{"xyz", rec(0, 1, 1), ReasonUnknownParameter},
	} {
		check(t, Evaluate(c.param, nil, []Record{c.r})[0], StatusRejected, c.reason)
	}
	check(t, Evaluate("pm25", nil, []Record{rec(0, 1, 0)})[0], StatusPass)
}

func TestDuplicateAndRevision(t *testing.T) {
	// dalam satu batch: asli, duplikat, lalu revisi
	out := Evaluate("pm25", nil, []Record{rec(0, 3, 12), rec(0, 1, 10), rec(0, 2, 10)})
	check(t, out[0], StatusRejected, ReasonSuperseded)
	check(t, out[1], StatusRejected, ReasonDuplicate)
	check(t, out[2], StatusWarn, ReasonRevised)

	// revisi terhadap record yang sudah diterima sebelumnya
	old := rec(0, 1, 10)
	old.Status = StatusPass
	out = Evaluate("pm25", []Record{old}, []Record{rec(0, 2, 12)})
	check(t, out[0], StatusWarn, ReasonRevised)
	check(t, out[1], StatusRejected, ReasonSuperseded)

	// run lama yang divalidasi belakangan tidak boleh menimpa yang baru
	newer := rec(0, 5, 10)
	newer.Status = StatusPass
	check(t, Evaluate("pm25", []Record{newer}, []Record{rec(0, 4, 9)})[0], StatusRejected, ReasonSuperseded)
}

func TestSpike(t *testing.T) {
	var in []Record
	for h := range 8 {
		in = append(in, rec(h, 1, 20+float64(h%2)))
		in[h].RunStarted = t0.Add(9 * time.Hour)
	}
	spike := rec(8, 1, 200)
	out := Evaluate("pm25", nil, append(in, spike))
	check(t, out[7], StatusPass)
	check(t, out[8], StatusWarn, ReasonSpike)

	// riwayat terlalu sedikit: tidak dinilai
	check(t, Evaluate("pm25", nil, []Record{rec(0, 1, 5), rec(1, 1, 500)})[1], StatusPass)
}

func TestStaleOnlyNewestPerRun(t *testing.T) {
	a, b := rec(0, 1, 10), rec(1, 1, 11)
	a.RunStarted, b.RunStarted = t0.Add(10*time.Hour), t0.Add(10*time.Hour)
	out := Evaluate("pm25", nil, []Record{a, b})
	check(t, out[0], StatusPass)
	check(t, out[1], StatusWarn, ReasonStale)
}
