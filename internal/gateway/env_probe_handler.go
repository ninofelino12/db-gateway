package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	firebase "firebase.google.com/go/v4"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"

	"db-gateway/internal/config"
	"db-gateway/internal/middleware"
	"db-gateway/internal/response"
)

var knownEnvKeys = []string{
	"PORT",
	"HTTP_READ_TIMEOUT",
	"HTTP_WRITE_TIMEOUT",
	"HTTP_IDLE_TIMEOUT",
	"GATEWAY_REQUEST_TIMEOUT",
	"GATEWAY_MAX_BODY_BYTES",
	"AUTH_MODE",
	"GATEWAY_API_KEY",
	"GATEWAY_API_KEYS",
	"CORS_ALLOWED_ORIGINS",
	"CORS_ALLOWED_METHODS",
	"CORS_ALLOWED_HEADERS",
	"RATE_LIMIT_ENABLED",
	"RATE_LIMIT_RPS",
	"RATE_LIMIT_BURST",
	"FIREBASE_PROJECT_ID",
	"FIREBASE_DATABASE_URL",
	"GOOGLE_APPLICATION_CREDENTIALS",
	"NEON_DATABASE_URL",
	"DATABASE_URL",
	"NEON_MAX_CONNS",
	"NEON_ALLOW_RAW_SQL",
	"RTDB_ALLOWED_PREFIXES",
	"FIRESTORE_ALLOWED_COLLECTIONS",
	"NEON_ALLOWED_TABLES",
	"CACHE_ENABLED",
	"CACHE_TTL",
	"CACHE_MAX_ENTRIES",
}

type envTestRequest struct {
	EnvText         string `json:"env_text"`
	TestConnections *bool  `json:"test_connections"`
}

type envVarSummary struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Masked bool   `json:"masked"`
	Known  bool   `json:"known"`
}

type probeResult struct {
	Configured bool   `json:"configured"`
	OK         bool   `json:"ok"`
	Status     string `json:"status"`
	Target     string `json:"target,omitempty"`
	Detail     string `json:"detail,omitempty"`
	LatencyMS  int64  `json:"latency_ms,omitempty"`
}

type credentialsCheck struct {
	Configured  bool   `json:"configured"`
	OK          bool   `json:"ok"`
	Path        string `json:"path,omitempty"`
	Type        string `json:"type,omitempty"`
	ProjectID   string `json:"project_id,omitempty"`
	ClientEmail string `json:"client_email,omitempty"`
	Error       string `json:"error,omitempty"`
}

func (g *Gateway) handleEnvTest(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())

	var req envTestRequest
	if err := response.DecodeJSON(w, r, g.cfg.MaxBodyBytes, &req); err != nil {
		response.Fail(w, http.StatusBadRequest, reqID, "invalid_json", err.Error())
		return
	}
	if strings.TrimSpace(req.EnvText) == "" {
		response.Fail(w, http.StatusBadRequest, reqID, "empty_env", "teks .env tidak boleh kosong")
		return
	}

	testConn := true
	if req.TestConnections != nil {
		testConn = *req.TestConnections
	}

	parsedCfg, rawVars, invalidLines, valErr := config.FromEnvText(req.EnvText)

	summaries, unknownKeys := summarizeEnvVars(rawVars)
	credCheck := inspectCredentialsFile(parsedCfg.GoogleCredentialsFile)

	var probes map[string]probeResult
	if testConn {
		probeCtx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		probes = map[string]probeResult{
			"rtdb":      probeRTDB(probeCtx, parsedCfg),
			"firestore": probeFirestore(probeCtx, parsedCfg),
			"neon":      probeNeon(probeCtx, parsedCfg),
		}
	}

	validationError := ""
	if valErr != nil {
		validationError = valErr.Error()
	}

	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"valid_config":      valErr == nil && len(invalidLines) == 0,
		"validation_error":  validationError,
		"invalid_lines":     invalidLines,
		"unknown_keys":      unknownKeys,
		"parsed_vars":       summaries,
		"credentials_check": credCheck,
		"tested":            testConn,
		"probes":            probes,
	})
}

func summarizeEnvVars(vars map[string]string) ([]envVarSummary, []string) {
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	summaries := make([]envVarSummary, 0, len(keys))
	unknown := make([]string, 0)
	for _, k := range keys {
		known := slices.Contains(knownEnvKeys, k)
		if !known {
			unknown = append(unknown, k)
		}
		display, masked := formatSafeEnvValue(k, vars[k])
		summaries = append(summaries, envVarSummary{
			Key:    k,
			Value:  display,
			Masked: masked,
			Known:  known,
		})
	}
	return summaries, unknown
}

func formatSafeEnvValue(key, val string) (string, bool) {
	upper := strings.ToUpper(key)
	switch {
	case strings.Contains(upper, "DATABASE_URL") && !strings.Contains(upper, "FIREBASE"):
		return sanitizeDSN(val), true
	case upper == "FIREBASE_DATABASE_URL":
		return sanitizeURLHost(val), false
	case strings.Contains(upper, "KEY") || strings.Contains(upper, "SECRET") || strings.Contains(upper, "TOKEN") || strings.Contains(upper, "PASS"):
		return maskSecret(val), true
	default:
		return val, false
	}
}

func maskSecret(v string) string {
	if v == "" {
		return ""
	}
	if len(v) <= 6 {
		return "******"
	}
	return v[:2] + "****" + v[len(v)-2:]
}

func sanitizeDSN(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "(format URL tidak valid)"
	}
	dbName := strings.TrimPrefix(u.Path, "/")
	if dbName == "" {
		return u.Host
	}
	return u.Host + "/" + dbName
}

func sanitizeURLHost(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "(format URL tidak valid)"
	}
	if u.Scheme == "" || u.Host == "" {
		return raw
	}
	return u.Scheme + "://" + u.Host
}

func inspectCredentialsFile(path string) credentialsCheck {
	if path == "" {
		return credentialsCheck{Configured: false}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return credentialsCheck{
			Configured: true,
			OK:         false,
			Path:       path,
			Error:      err.Error(),
		}
	}
	var meta struct {
		Type        string `json:"type"`
		ProjectID   string `json:"project_id"`
		ClientEmail string `json:"client_email"`
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return credentialsCheck{
			Configured: true,
			OK:         false,
			Path:       path,
			Error:      "file bukan JSON valid: " + err.Error(),
		}
	}
	if meta.ProjectID == "" && meta.ClientEmail == "" {
		return credentialsCheck{
			Configured: true,
			OK:         false,
			Path:       path,
			Error:      "file JSON tidak memiliki project_id atau client_email service account",
		}
	}
	return credentialsCheck{
		Configured:  true,
		OK:          true,
		Path:        path,
		Type:        meta.Type,
		ProjectID:   meta.ProjectID,
		ClientEmail: meta.ClientEmail,
	}
}

func firebaseOptionsFromConfig(cfg config.Config) (*firebase.Config, []option.ClientOption) {
	fbCfg := &firebase.Config{
		ProjectID:   cfg.FirebaseProjectID,
		DatabaseURL: cfg.FirebaseDatabaseURL,
	}
	var opts []option.ClientOption
	if cfg.GoogleCredentialsFile != "" {
		opts = append(opts, option.WithCredentialsFile(cfg.GoogleCredentialsFile))
	}
	return fbCfg, opts
}

func probeRTDB(ctx context.Context, cfg config.Config) probeResult {
	if cfg.FirebaseDatabaseURL == "" {
		return probeResult{Configured: false, Status: "disabled", Detail: "FIREBASE_DATABASE_URL belum diisi"}
	}
	start := time.Now()
	fbCfg, opts := firebaseOptionsFromConfig(cfg)
	app, err := firebase.NewApp(ctx, fbCfg, opts...)
	if err != nil {
		return probeResult{Configured: true, Status: "error", Target: sanitizeURLHost(cfg.FirebaseDatabaseURL), Detail: err.Error()}
	}
	client, err := app.Database(ctx)
	if err != nil {
		return probeResult{Configured: true, Status: "error", Target: sanitizeURLHost(cfg.FirebaseDatabaseURL), Detail: err.Error()}
	}
	var shallow any
	if err := client.NewRef("/").GetShallow(ctx, &shallow); err != nil {
		return probeResult{
			Configured: true,
			Status:     "error",
			Target:     sanitizeURLHost(cfg.FirebaseDatabaseURL),
			Detail:     err.Error(),
			LatencyMS:  time.Since(start).Milliseconds(),
		}
	}
	return probeResult{
		Configured: true,
		OK:         true,
		Status:     "connected",
		Target:     sanitizeURLHost(cfg.FirebaseDatabaseURL),
		Detail:     "shallow read root berhasil",
		LatencyMS:  time.Since(start).Milliseconds(),
	}
}

func probeFirestore(ctx context.Context, cfg config.Config) probeResult {
	if cfg.FirebaseProjectID == "" && cfg.GoogleCredentialsFile == "" {
		return probeResult{Configured: false, Status: "disabled", Detail: "FIREBASE_PROJECT_ID / GOOGLE_APPLICATION_CREDENTIALS belum diisi"}
	}
	start := time.Now()
	fbCfg, opts := firebaseOptionsFromConfig(cfg)
	app, err := firebase.NewApp(ctx, fbCfg, opts...)
	if err != nil {
		return probeResult{Configured: true, Status: "error", Target: cfg.FirebaseProjectID, Detail: err.Error()}
	}
	client, err := app.Firestore(ctx)
	if err != nil {
		return probeResult{Configured: true, Status: "error", Target: cfg.FirebaseProjectID, Detail: err.Error()}
	}
	defer func() { _ = client.Close() }()

	iter := client.Collections(ctx)
	count := 0
	for count < 20 {
		_, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return probeResult{
				Configured: true,
				Status:     "error",
				Target:     cfg.FirebaseProjectID,
				Detail:     err.Error(),
				LatencyMS:  time.Since(start).Milliseconds(),
			}
		}
		count++
	}
	return probeResult{
		Configured: true,
		OK:         true,
		Status:     "connected",
		Target:     cfg.FirebaseProjectID,
		Detail:     "koneksi Firestore berhasil",
		LatencyMS:  time.Since(start).Milliseconds(),
	}
}

func probeNeon(ctx context.Context, cfg config.Config) probeResult {
	if cfg.NeonDatabaseURL == "" {
		return probeResult{Configured: false, Status: "disabled", Detail: "NEON_DATABASE_URL / DATABASE_URL belum diisi"}
	}
	start := time.Now()
	target := sanitizeDSN(cfg.NeonDatabaseURL)
	poolCfg, err := pgxpool.ParseConfig(cfg.NeonDatabaseURL)
	if err != nil {
		return probeResult{Configured: true, Status: "error", Target: target, Detail: err.Error()}
	}
	poolCfg.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return probeResult{Configured: true, Status: "error", Target: target, Detail: err.Error()}
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return probeResult{
			Configured: true,
			Status:     "error",
			Target:     target,
			Detail:     err.Error(),
			LatencyMS:  time.Since(start).Milliseconds(),
		}
	}

	var dbName string
	var tableCount int
	_ = pool.QueryRow(ctx, `
		SELECT current_database(),
		       (SELECT count(*) FROM information_schema.tables WHERE table_schema NOT IN ('pg_catalog', 'information_schema'))
	`).Scan(&dbName, &tableCount)

	return probeResult{
		Configured: true,
		OK:         true,
		Status:     "connected",
		Target:     target,
		Detail:     "PostgreSQL siap (" + dbName + ")",
		LatencyMS:  time.Since(start).Milliseconds(),
	}
}
