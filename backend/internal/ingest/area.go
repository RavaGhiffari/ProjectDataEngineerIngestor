package ingest

import (
	"fmt"
	"strconv"
	"strings"
)

// Area adalah wilayah yang diambil datanya. Satu bounding box menjadi sumber
// kebenaran untuk semua adapter: WAQI dan OpenAQ mencari stasiun di dalamnya,
// Open-Meteo mengambil titik tengahnya.
type Area struct {
	Name                           string
	MinLat, MinLon, MaxLat, MaxLon float64
}

// DefaultArea adalah Jakarta, nilai yang sebelumnya di-hardcode di tiap adapter.
var DefaultArea = Area{Name: "Jakarta", MinLat: -6.38, MinLon: 106.68, MaxLat: -6.08, MaxLon: 106.98}

// ParseBBox membaca "minLat,minLon,maxLat,maxLon" (urutan yang sama dengan
// parameter latlng WAQI).
func ParseBBox(name, s string) (Area, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 4 {
		return Area{}, fmt.Errorf("bbox harus minLat,minLon,maxLat,maxLon, dapat %q", s)
	}
	var v [4]float64
	for i, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return Area{}, fmt.Errorf("bbox: %q bukan angka", p)
		}
		v[i] = f
	}
	a := Area{Name: name, MinLat: v[0], MinLon: v[1], MaxLat: v[2], MaxLon: v[3]}
	return a, a.Validate()
}

func (a Area) Validate() error {
	switch {
	case a.MinLat < -90 || a.MaxLat > 90 || a.MinLon < -180 || a.MaxLon > 180:
		return fmt.Errorf("bbox di luar rentang koordinat")
	case a.MinLat >= a.MaxLat || a.MinLon >= a.MaxLon:
		return fmt.Errorf("bbox: nilai min harus lebih kecil dari max")
	case strings.TrimSpace(a.Name) == "":
		return fmt.Errorf("nama area kosong")
	}
	return nil
}

func (a Area) Center() (lat, lon float64) {
	return (a.MinLat + a.MaxLat) / 2, (a.MinLon + a.MaxLon) / 2
}

// waqiLatLng: lat1,lng1,lat2,lng2.
func (a Area) waqiLatLng() string {
	return fmt.Sprintf("%.4f,%.4f,%.4f,%.4f", a.MinLat, a.MinLon, a.MaxLat, a.MaxLon)
}

// openAQBBox: minLon,minLat,maxLon,maxLat (urutan x,y seperti GeoJSON).
func (a Area) openAQBBox() string {
	return fmt.Sprintf("%.4f,%.4f,%.4f,%.4f", a.MinLon, a.MinLat, a.MaxLon, a.MaxLat)
}
