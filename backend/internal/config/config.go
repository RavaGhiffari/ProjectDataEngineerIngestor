package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string
	AdminUser   string
	AdminPass   string
	OpenAQKey   string
	WAQIToken   string
	IngestToken string // dipakai Airflow untuk memanggil POST /api/ingest/{source}
	// Wilayah ingestion. Kosong = default Jakarta (lihat ingest.DefaultArea).
	AreaName string // INGEST_AREA_NAME
	AreaBBox string // INGEST_BBOX: minLat,minLon,maxLat,maxLon
}

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// Load membaca file .env (kalau ada) lalu environment variable.
// Variabel yang sudah di-set di environment selalu menang atas isi .env,
// sehingga di Docker nilai dari compose tidak tertimpa.
func Load() Config {
	for _, p := range []string{".env", filepath.Join("..", ".env")} {
		if err := loadDotEnv(p); err == nil {
			break
		}
	}
	return Config{
		HTTPAddr:    get("HTTP_ADDR", ":8056"),
		DatabaseURL: get("DATABASE_URL", "postgres://atmosfera:atmosfera_dev@localhost:5467/atmosfera?sslmode=disable"),
		AdminUser:   get("ADMIN_USER", "admin"),
		AdminPass:   get("ADMIN_PASSWORD", ""),
		OpenAQKey:   get("OPENAQ_API_KEY", ""),
		WAQIToken:   get("WAQI_TOKEN", ""),
		IngestToken: get("INGEST_TOKEN", ""),
		AreaName:    get("INGEST_AREA_NAME", ""),
		AreaBBox:    get("INGEST_BBOX", ""),
	}
}

// loadDotEnv mengisi environment dari file KEY=VALUE. Baris kosong dan
// komentar (#) dilewati, awalan "export " diterima, dan tanda kutip
// pembungkus nilai dibuang. Key yang sudah ada di environment tidak diubah.
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := parseLine(sc.Text())
		if !ok {
			continue
		}
		if _, exists := os.LookupEnv(k); !exists {
			os.Setenv(k, v)
		}
	}
	return sc.Err()
}

func parseLine(line string) (key, val string, ok bool) {
	line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	line = strings.TrimPrefix(line, "export ")
	key, val, ok = strings.Cut(line, "=")
	if !ok {
		return "", "", false
	}
	key = strings.TrimSpace(key)
	val = strings.TrimSpace(val)
	if n := len(val); n >= 2 && (val[0] == '"' || val[0] == '\'') && val[n-1] == val[0] {
		val = val[1 : n-1]
	}
	return key, val, key != ""
}

// Validate mengembalikan error untuk konfigurasi yang pasti membuat server
// tidak berguna, dan daftar peringatan untuk yang hanya mematikan sebagian fitur.
// Nilai rahasia tidak pernah ikut dicetak.
func (c Config) Validate() (warnings []string, err error) {
	var errs []error

	secrets := []struct{ name, val string }{
		{"INGEST_TOKEN", c.IngestToken},
		{"OPENAQ_API_KEY", c.OpenAQKey},
		{"WAQI_TOKEN", c.WAQIToken},
		{"ADMIN_PASSWORD", c.AdminPass},
		{"DATABASE_URL", c.DatabaseURL},
	}
	for _, s := range secrets {
		if strings.ContainsAny(s.val, `"'`) {
			errs = append(errs, fmt.Errorf("%s mengandung tanda kutip; hapus kutipnya atau perbaiki cara memuat .env", s.name))
		}
		if s.val != strings.TrimSpace(s.val) {
			errs = append(errs, fmt.Errorf("%s diawali/diakhiri spasi", s.name))
		}
	}

	if c.IngestToken == "" {
		errs = append(errs, errors.New("INGEST_TOKEN kosong; semua panggilan POST /api/ingest akan ditolak"))
	}
	if c.OpenAQKey == "" {
		warnings = append(warnings, "OPENAQ_API_KEY kosong; ingestion openaq akan gagal (401)")
	}
	if c.WAQIToken == "" {
		warnings = append(warnings, "WAQI_TOKEN kosong; ingestion waqi akan gagal")
	}
	if c.AdminPass == "" {
		warnings = append(warnings, "ADMIN_PASSWORD kosong; login admin tidak bisa dipakai")
	}

	return warnings, errors.Join(errs...)
}
