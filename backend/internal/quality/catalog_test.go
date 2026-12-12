package quality

import (
	"slices"
	"testing"
)

func results(rs []RuleResult) map[string]string {
	m := map[string]string{}
	for _, r := range rs {
		m[r.ID] = r.Result
	}
	return m
}

func TestRulesOrderMatchesEvaluate(t *testing.T) {
	var ids []string
	for _, r := range Rules("pm25") {
		ids = append(ids, r.ID)
	}
	want := []string{ReasonUnknownParameter, ReasonUnitMismatch, ReasonOutOfRange, ReasonFutureTimestamp,
		ReasonDuplicate, ReasonSuperseded, ReasonRevised, ReasonSpike, ReasonStale}
	if !slices.Equal(ids, want) {
		t.Errorf("urutan aturan %v, mau %v", ids, want)
	}
}

func TestEvaluateRuleResults(t *testing.T) {
	for _, c := range []struct {
		name    string
		status  string
		reasons []string
		want    map[string]string
	}{
		{"pass", StatusPass, nil, map[string]string{ReasonOutOfRange: ResultPassed, ReasonStale: ResultPassed}},
		{"pending", "pending", nil, map[string]string{ReasonUnknownParameter: ResultNotEvaluated, ReasonStale: ResultNotEvaluated}},
		{"out of range", StatusRejected, []string{ReasonOutOfRange}, map[string]string{
			ReasonUnitMismatch: ResultPassed, ReasonOutOfRange: ResultFailed, ReasonFutureTimestamp: ResultNotEvaluated, ReasonSpike: ResultNotEvaluated}},
		{"warn spike", StatusWarn, []string{ReasonSpike}, map[string]string{
			ReasonDuplicate: ResultPassed, ReasonSpike: ResultWarned, ReasonStale: ResultPassed}},
		{"superseded setelah diterima", StatusRejected, []string{ReasonRevised, ReasonSuperseded}, map[string]string{
			ReasonDuplicate: ResultPassed, ReasonSuperseded: ResultFailed, ReasonRevised: ResultWarned, ReasonSpike: ResultPassed}},
	} {
		got := results(EvaluateRuleResults("pm25", c.status, c.reasons))
		for id, w := range c.want {
			if got[id] != w {
				t.Errorf("%s: %s = %s, mau %s", c.name, id, got[id], w)
			}
		}
	}
}
