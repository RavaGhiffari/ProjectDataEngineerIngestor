package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseLine(t *testing.T) {
	cases := []struct {
		in       string
		key, val string
		ok       bool
	}{
		{`WAQI_TOKEN="abc123"`, "WAQI_TOKEN", "abc123", true},
		{`OPENAQ_API_KEY='xyz'`, "OPENAQ_API_KEY", "xyz", true},
		{`HTTP_ADDR=:8056`, "HTTP_ADDR", ":8056", true},
		{`export A = b `, "A", "b", true},
		{"B=c\r", "B", "c", true},
		{`URL=postgres://u:p@h/db?x=1`, "URL", "postgres://u:p@h/db?x=1", true},
		{`EMPTY=`, "EMPTY", "", true},
		{`HALF="abc`, "HALF", `"abc`, true},
		{`# komentar`, "", "", false},
		{``, "", "", false},
		{`tanpa-sama-dengan`, "", "", false},
	}
	for _, c := range cases {
		k, v, ok := parseLine(c.in)
		if k != c.key || v != c.val || ok != c.ok {
			t.Errorf("parseLine(%q) = %q, %q, %v; mau %q, %q, %v", c.in, k, v, ok, c.key, c.val, c.ok)
		}
	}
}

func TestLoadDotEnvTidakMenimpaEnvironment(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	os.WriteFile(path, []byte("ATM_TEST_A=\"dari-file\"\nATM_TEST_B=dari-file\n"), 0o600)
	t.Setenv("ATM_TEST_B", "dari-env")
	os.Unsetenv("ATM_TEST_A")
	t.Cleanup(func() { os.Unsetenv("ATM_TEST_A") })

	if err := loadDotEnv(path); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("ATM_TEST_A"); got != "dari-file" {
		t.Errorf("ATM_TEST_A = %q", got)
	}
	if got := os.Getenv("ATM_TEST_B"); got != "dari-env" {
		t.Errorf("ATM_TEST_B = %q, environment harus menang", got)
	}
}

func TestValidate(t *testing.T) {
	ok := Config{IngestToken: "t", OpenAQKey: "k", WAQIToken: "w", AdminPass: "p", DatabaseURL: "postgres://x"}
	if w, err := ok.Validate(); err != nil || len(w) != 0 {
		t.Fatalf("config lengkap: warnings=%v err=%v", w, err)
	}

	quoted := ok
	quoted.WAQIToken = `"rahasia"`
	_, err := quoted.Validate()
	if err == nil || !strings.Contains(err.Error(), "WAQI_TOKEN") {
		t.Fatalf("token berkutip harus error, dapat %v", err)
	}
	if strings.Contains(err.Error(), "rahasia") {
		t.Fatal("pesan error tidak boleh memuat nilai rahasia")
	}

	noIngest := ok
	noIngest.IngestToken = ""
	if _, err := noIngest.Validate(); err == nil {
		t.Fatal("INGEST_TOKEN kosong harus error")
	}

	noKeys := ok
	noKeys.OpenAQKey, noKeys.WAQIToken = "", ""
	w, err := noKeys.Validate()
	if err != nil || len(w) != 2 {
		t.Fatalf("key sumber kosong cukup peringatan: warnings=%v err=%v", w, err)
	}
}
