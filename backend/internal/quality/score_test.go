package quality

import (
	"testing"
	"time"
)

func TestScoreStation(t *testing.T) {
	full := scoreStation(24, 24, 0, time.Hour)
	if full.Score != 100 || full.Consistency != nil {
		t.Errorf("data lengkap: %+v", full)
	}

	// setengah terisi, 1 dari 4 buruk, umur di tengah 3..24 jam
	got := rounded(scoreStation(12, 24, 4, 13*time.Hour+30*time.Minute))
	if got.Completeness != 50 || got.Freshness != 50 || *got.Validity != 75 || got.Score != 59.4 {
		t.Errorf("sebagian: %+v validity %v", got, *got.Validity)
	}

	// stasiun mati: validitas tidak dinilai, bukan dianggap 100
	dead := scoreStation(0, 24, 0, 48*time.Hour)
	if dead.Score != 0 || dead.Validity != nil {
		t.Errorf("mati: %+v", dead)
	}
}
