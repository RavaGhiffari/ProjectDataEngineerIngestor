package quality

import (
	"context"
	"math"
	"time"
)

// Bobot dari PRD (masih asumsi). Konsistensi antar sumber (20%) belum dinilai,
// jadi skor dibagi dengan jumlah bobot komponen yang tersedia saja.
const (
	weightCompleteness = 30.0
	weightFreshness    = 20.0
	weightValidity     = 30.0
)

// freshnessZero adalah umur data yang membuat skor freshness 0. Sampai staleAfter nilainya 100.
const freshnessZero = 24 * time.Hour

// Components adalah skor 0..100. nil berarti tidak dinilai.
type Components struct {
	Score        float64  `json:"score"`
	Completeness float64  `json:"completeness"`
	Freshness    float64  `json:"freshness"`
	Validity     *float64 `json:"validity"`
	Consistency  *float64 `json:"consistency"`
}

type StationScore struct {
	StationID     int64  `json:"station_id"`
	Source        string `json:"source"`
	Name          string `json:"name"`
	SlotsFilled   int    `json:"slots_filled"`   // pasangan parameter + jam yang terisi
	SlotsExpected int    `json:"slots_expected"` // jumlah parameter stasiun x jumlah jam
	Invalid       int    `json:"slots_invalid"`  // pasangan parameter + jam yang hanya punya nilai buruk
	Components
}

type SourceScore struct {
	Source string `json:"source"`
	Components
}

type Report struct {
	Date         string         `json:"date"` // hari UTC
	RulesVersion string         `json:"rules_version"`
	Dataset      *Components    `json:"dataset"`
	Sources      []SourceScore  `json:"sources"`
	Stations     []StationScore `json:"stations"`
}

// scoreStation menghitung komponen satu stasiun. age adalah umur data terbaru.
func scoreStation(filled, expected, invalid int, age time.Duration) Components {
	c := Components{
		Completeness: 100 * float64(filled) / float64(expected),
		Freshness:    100 * min(1, max(0, float64(freshnessZero-age)/float64(freshnessZero-staleAfter))),
	}
	if filled+invalid > 0 {
		v := 100 * float64(filled) / float64(filled+invalid)
		c.Validity = &v
	}
	c.Score = total(c)
	return c
}

func total(c Components) float64 {
	sum := weightCompleteness*c.Completeness + weightFreshness*c.Freshness
	weight := weightCompleteness + weightFreshness
	if c.Validity != nil {
		sum += weightValidity * *c.Validity
		weight += weightValidity
	}
	return sum / weight
}

// average merata-ratakan tiap komponen; items tidak boleh kosong.
func average(items []Components) Components {
	var out Components
	var validity float64
	var n int
	for _, c := range items {
		out.Score += c.Score / float64(len(items))
		out.Completeness += c.Completeness / float64(len(items))
		out.Freshness += c.Freshness / float64(len(items))
		if c.Validity != nil {
			validity += *c.Validity
			n++
		}
	}
	if n > 0 {
		v := validity / float64(n)
		out.Validity = &v
	}
	return out
}

func rounded(c Components) Components {
	round := func(f float64) float64 { return math.Round(f*10) / 10 }
	c.Score, c.Completeness, c.Freshness = round(c.Score), round(c.Completeness), round(c.Freshness)
	if c.Validity != nil {
		v := round(*c.Validity)
		c.Validity = &v
	}
	return c
}

// Stasiun yang pernah punya data tetap muncul walau hari itu kosong.
// "invalid" tidak menghitung duplicate/superseded, karena itu akibat data diambil ulang.
const scoreQuery = `
WITH acc AS (
	SELECT station_id,
		count(DISTINCT parameter) AS params,
		count(DISTINCT (parameter, ts)) FILTER (WHERE ts >= $1 AND ts < $2) AS filled,
		max(ts) AS latest
	FROM curated_observations WHERE ts < $3 GROUP BY station_id
), bad AS (
	SELECT station_id, count(*) AS invalid FROM (
		SELECT station_id, parameter, ts FROM observations
		WHERE ts >= $1 AND ts < $2 AND status = 'rejected' AND NOT reasons && ARRAY['duplicate','superseded']
		UNION
		SELECT s.id, r.parameter, r.ts FROM rejected_records r
		JOIN stations s ON s.source_id = r.source_id AND s.external_id = r.station_external_id
		WHERE r.ts >= $1 AND r.ts < $2 AND r.reason <> 'duplicate_in_run'
	) x
	WHERE NOT EXISTS (SELECT 1 FROM curated_observations c
		WHERE c.station_id = x.station_id AND c.parameter = x.parameter AND c.ts = x.ts)
	GROUP BY station_id
)
SELECT s.id, s.source_id, coalesce(s.name, ''), acc.params, acc.filled, acc.latest, coalesce(bad.invalid, 0)
FROM acc JOIN stations s ON s.id = acc.station_id
LEFT JOIN bad ON bad.station_id = acc.station_id
ORDER BY s.source_id, s.name, s.id`

// Scores menghitung trust score untuk satu hari UTC. day harus pukul 00:00 UTC dan sebelum now.
func (e *Engine) Scores(ctx context.Context, day, now time.Time) (Report, error) {
	end := day.Add(24 * time.Hour)
	hours := 24
	if now.Before(end) { // hari berjalan: hanya jam yang sudah lewat yang diharapkan
		hours = max(1, int(now.Sub(day)/time.Hour))
		end = day.Add(time.Duration(hours) * time.Hour)
	}
	ref := end // acuan umur data; pada hari berjalan mencakup jam yang belum selesai
	if now.Before(day.Add(24 * time.Hour)) {
		ref = now
	}

	rep := Report{Date: day.Format(time.DateOnly), RulesVersion: Version, Sources: []SourceScore{}, Stations: []StationScore{}}
	rows, err := e.Pool.Query(ctx, scoreQuery, day, end, ref)
	if err != nil {
		return rep, err
	}
	defer rows.Close()

	bySource := map[string][]Components{}
	var order []string
	for rows.Next() {
		var s StationScore
		var params int
		var latest time.Time
		if err := rows.Scan(&s.StationID, &s.Source, &s.Name, &params, &s.SlotsFilled, &latest, &s.Invalid); err != nil {
			return rep, err
		}
		s.SlotsExpected = params * hours
		c := scoreStation(s.SlotsFilled, s.SlotsExpected, s.Invalid, ref.Sub(latest))
		if _, ok := bySource[s.Source]; !ok {
			order = append(order, s.Source)
		}
		bySource[s.Source] = append(bySource[s.Source], c)
		s.Components = rounded(c)
		rep.Stations = append(rep.Stations, s)
	}
	if err := rows.Err(); err != nil {
		return rep, err
	}

	// Dataset = rata-rata antar sumber, agar sumber dengan banyak stasiun tidak mendominasi.
	var all []Components
	for _, id := range order {
		c := average(bySource[id])
		all = append(all, c)
		rep.Sources = append(rep.Sources, SourceScore{Source: id, Components: rounded(c)})
	}
	if len(all) > 0 {
		c := rounded(average(all))
		rep.Dataset = &c
	}
	return rep, nil
}
