package config

import "os"

type Config struct {
	HTTPAddr    string
	DatabaseURL string
	AdminUser   string
	AdminPass   string
	OpenAQKey   string
	WAQIToken   string
	IngestToken string // dipakai Airflow untuk memanggil POST /api/ingest/{source}
}

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func Load() Config {
	return Config{
		HTTPAddr:    get("HTTP_ADDR", ":8056"),
		DatabaseURL: get("DATABASE_URL", "postgres://atmosfera:atmosfera_dev@localhost:5467/atmosfera?sslmode=disable"),
		AdminUser:   get("ADMIN_USER", "admin"),
		AdminPass:   get("ADMIN_PASSWORD", ""),
		OpenAQKey:   get("OPENAQ_API_KEY", ""),
		WAQIToken:   get("WAQI_TOKEN", ""),
		IngestToken: get("INGEST_TOKEN", ""),
	}
}
