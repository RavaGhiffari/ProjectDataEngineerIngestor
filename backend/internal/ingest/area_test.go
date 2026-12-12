package ingest

import "testing"

func TestParseBBox(t *testing.T) {
	a, err := ParseBBox("Jakarta", "-6.38, 106.68, -6.08, 106.98")
	if err != nil {
		t.Fatal(err)
	}
	if a != DefaultArea {
		t.Fatalf("dapat %+v", a)
	}
	if got := a.openAQBBox(); got != "106.6800,-6.3800,106.9800,-6.0800" {
		t.Fatalf("openAQBBox = %s", got)
	}
	if got := a.waqiLatLng(); got != "-6.3800,106.6800,-6.0800,106.9800" {
		t.Fatalf("waqiLatLng = %s", got)
	}
	for _, bad := range []string{"", "1,2,3", "a,b,c,d", "-6.08,106.68,-6.38,106.98", "-95,0,0,1"} {
		if _, err := ParseBBox("x", bad); err == nil {
			t.Errorf("%q seharusnya ditolak", bad)
		}
	}
}
