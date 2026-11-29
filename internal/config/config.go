package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// AuthMode menentukan mekanisme autentikasi pada middleware gateway.
type AuthMode string

const (
	AuthModeOff      AuthMode = "off"
	AuthModeAPIKey   AuthMode = "api_key"
	AuthModeFirebase AuthMode = "firebase"
	AuthModeAny      AuthMode = "any"
	AuthModeBoth     AuthMode = "both"
)

// Config menyimpan seluruh konfigurasi runtime gateway.
type Config struct {
	Port           string
	ReadTimeout    time.Duration
	WriteTimeout   time.Duration
	IdleTimeout    time.Duration
	RequestTimeout time.Duration
	MaxBodyBytes   int64

	AuthMode AuthMode
	APIKeys  []string

	CORSEnabled        bool
	CORSAllowedOrigins []string
	CORSAllowedMethods string
	CORSAllowedHeaders string

	RateLimitEnabled bool
	RateLimitRPS     float64
	RateLimitBurst   int

	FirebaseProjectID     string
	FirebaseDatabaseURL   string
	GoogleCredentialsFile string

	NeonDatabaseURL string
	NeonMaxConns    int32
	NeonAllowRawSQL bool

	RTDBAllowedPrefixes         []string
	FirestoreAllowedCollections []string
	NeonAllowedTables           []string

	CacheEnabled    bool
	CacheTTL        time.Duration
	CacheMaxEntries int
}

// Load membaca file .env (jika ada) lalu memuat konfigurasi dari environment variables.
func Load(envFile string) (Config, error) {
	if envFile != "" {
		if err := loadDotEnvFile(envFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("load env file %s: %w", envFile, err)
		}
	}
	return loadFromLookup(os.Getenv)
}

// FromEnvText mem-parsing teks .env (tanpa mengubah environment proses) dan memvalidasi Config.
func FromEnvText(text string) (Config, map[string]string, []int, error) {
	vars, invalidLines, err := ParseDotEnv(strings.NewReader(text))
	if err != nil {
		return Config{}, nil, invalidLines, err
	}
	cfg, err := loadFromLookup(func(key string) string {
		return vars[key]
	})
	return cfg, vars, invalidLines, err
}

// ParseDotEnv mem-parsing isi .env menjadi map key->value beserta daftar nomor baris yang tidak valid.
func ParseDotEnv(r io.Reader) (map[string]string, []int, error) {
	vars := make(map[string]string)
	var invalidLines []int

	scanner := bufio.NewScanner(r)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			invalidLines = append(invalidLines, lineNum)
			continue
		}
		key := strings.TrimSpace(k)
		if key == "" {
			invalidLines = append(invalidLines, lineNum)
			continue
		}
		val := strings.TrimSpace(v)
		val = strings.Trim(val, `"'`)
		vars[key] = val
	}
	return vars, invalidLines, scanner.Err()
}

func loadFromLookup(lookup func(string) string) (Config, error) {
	apiKeys := splitCSV(firstNonEmpty(lookup("GATEWAY_API_KEYS"), lookup("GATEWAY_API_KEY")))

	authModeRaw := strings.ToLower(strings.TrimSpace(lookup("AUTH_MODE")))
	var authMode AuthMode
	if authModeRaw == "" {
		if len(apiKeys) > 0 {
			authMode = AuthModeAPIKey
		} else {
			authMode = AuthModeOff
		}
	} else {
		authMode = AuthMode(authModeRaw)
	}

	cfg := Config{
		Port:           lookupOrDefault(lookup, "PORT", "8080"),
		ReadTimeout:    lookupDuration(lookup, "HTTP_READ_TIMEOUT", 15*time.Second),
		WriteTimeout:   lookupDuration(lookup, "HTTP_WRITE_TIMEOUT", 30*time.Second),
		IdleTimeout:    lookupDuration(lookup, "HTTP_IDLE_TIMEOUT", 60*time.Second),
		RequestTimeout: lookupDuration(lookup, "GATEWAY_REQUEST_TIMEOUT", 15*time.Second),
		MaxBodyBytes:   lookupInt64(lookup, "GATEWAY_MAX_BODY_BYTES", 1<<20), // 1 MiB

		AuthMode: authMode,
		APIKeys:  apiKeys,

		CORSEnabled:        lookupBool(lookup, "CORS_ENABLED", true),
		CORSAllowedOrigins: splitCSV(lookupOrDefault(lookup, "CORS_ALLOWED_ORIGINS", "*")),
		CORSAllowedMethods: lookupOrDefault(lookup, "CORS_ALLOWED_METHODS", "GET,POST,PUT,PATCH,DELETE,OPTIONS"),
		CORSAllowedHeaders: lookupOrDefault(lookup, "CORS_ALLOWED_HEADERS", "Accept,Authorization,Content-Type,X-API-Key,X-Request-ID"),

		RateLimitEnabled: lookupBool(lookup, "RATE_LIMIT_ENABLED", true),
		RateLimitRPS:     lookupFloat64(lookup, "RATE_LIMIT_RPS", 20),
		RateLimitBurst:   lookupInt(lookup, "RATE_LIMIT_BURST", 40),

		FirebaseProjectID:     strings.TrimSpace(lookup("FIREBASE_PROJECT_ID")),
		FirebaseDatabaseURL:   strings.TrimSpace(lookup("FIREBASE_DATABASE_URL")),
		GoogleCredentialsFile: strings.TrimSpace(lookup("GOOGLE_APPLICATION_CREDENTIALS")),

		NeonDatabaseURL: firstNonEmpty(lookup("NEON_DATABASE_URL"), lookup("DATABASE_URL")),
		NeonMaxConns:    int32(lookupInt(lookup, "NEON_MAX_CONNS", 10)),
		NeonAllowRawSQL: lookupBool(lookup, "NEON_ALLOW_RAW_SQL", false),

		RTDBAllowedPrefixes:         splitCSV(lookup("RTDB_ALLOWED_PREFIXES")),
		FirestoreAllowedCollections: splitCSV(lookup("FIRESTORE_ALLOWED_COLLECTIONS")),
		NeonAllowedTables:           splitCSV(lookup("NEON_ALLOWED_TABLES")),

		CacheEnabled:    lookupBool(lookup, "CACHE_ENABLED", false),
		CacheTTL:        lookupDuration(lookup, "CACHE_TTL", 10*time.Second),
		CacheMaxEntries: lookupInt(lookup, "CACHE_MAX_ENTRIES", 500),
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate memastikan nilai konfigurasi valid sebelum server dijalankan.
func (c Config) Validate() error {
	switch c.AuthMode {
	case AuthModeOff, AuthModeAPIKey, AuthModeFirebase, AuthModeAny, AuthModeBoth:
	default:
		return fmt.Errorf("AUTH_MODE tidak valid: %q (pilihan: off, api_key, firebase, any, both)", c.AuthMode)
	}

	if (c.AuthMode == AuthModeAPIKey || c.AuthMode == AuthModeBoth) && len(c.APIKeys) == 0 {
		return fmt.Errorf("AUTH_MODE=%s membutuhkan GATEWAY_API_KEY atau GATEWAY_API_KEYS", c.AuthMode)
	}
	if c.AuthMode == AuthModeAny && len(c.APIKeys) == 0 && c.FirebaseProjectID == "" {
		return fmt.Errorf("AUTH_MODE=any membutuhkan GATEWAY_API_KEY atau FIREBASE_PROJECT_ID")
	}
	if (c.AuthMode == AuthModeFirebase || c.AuthMode == AuthModeBoth) && c.FirebaseProjectID == "" && c.GoogleCredentialsFile == "" {
		return fmt.Errorf("AUTH_MODE=%s membutuhkan FIREBASE_PROJECT_ID atau GOOGLE_APPLICATION_CREDENTIALS", c.AuthMode)
	}

	if c.RateLimitEnabled && (c.RateLimitRPS <= 0 || c.RateLimitBurst <= 0) {
		return fmt.Errorf("RATE_LIMIT_RPS dan RATE_LIMIT_BURST harus > 0")
	}
	if c.MaxBodyBytes <= 0 {
		return fmt.Errorf("GATEWAY_MAX_BODY_BYTES harus > 0")
	}
	if c.CacheEnabled && (c.CacheTTL <= 0 || c.CacheMaxEntries <= 0) {
		return fmt.Errorf("CACHE_TTL dan CACHE_MAX_ENTRIES harus > 0 saat CACHE_ENABLED=true")
	}
	return nil
}

func loadDotEnvFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	vars, _, err := ParseDotEnv(f)
	if err != nil {
		return err
	}
	for k, v := range vars {
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
	return nil
}

func lookupOrDefault(lookup func(string) string, key, def string) string {
	if v := strings.TrimSpace(lookup(key)); v != "" {
		return v
	}
	return def
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func lookupBool(lookup func(string) string, key string, def bool) bool {
	v := strings.TrimSpace(lookup(key))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func lookupInt(lookup func(string) string, key string, def int) int {
	v := strings.TrimSpace(lookup(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func lookupInt64(lookup func(string) string, key string, def int64) int64 {
	v := strings.TrimSpace(lookup(key))
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return def
	}
	return n
}

func lookupFloat64(lookup func(string) string, key string, def float64) float64 {
	v := strings.TrimSpace(lookup(key))
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}

func lookupDuration(lookup func(string) string, key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(lookup(key))
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
