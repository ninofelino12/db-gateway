package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"cloud.google.com/go/firestore"
	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	"firebase.google.com/go/v4/db"
	"github.com/jackc/pgx/v5/pgxpool"
	"gorm.io/gorm"

	"db-gateway/internal/config"
	"db-gateway/internal/middleware"
	"db-gateway/internal/response"
)

// Gateway mengelola koneksi dan routing ke Firebase RTDB, Cloud Firestore, dan Neon PostgreSQL.
type Gateway struct {
	cfg        config.Config
	logger     *slog.Logger
	rtdb       *db.Client
	firestore  *firestore.Client
	authClient *auth.Client
	neon       *pgxpool.Pool
	dbORM      *gorm.DB
}

// New menginisialisasi seluruh klien database yang dikonfigurasi.
func New(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Gateway, error) {
	gw := &Gateway{
		cfg:    cfg,
		logger: logger,
	}

	if cfg.FirebaseProjectID != "" || cfg.FirebaseDatabaseURL != "" || cfg.GoogleCredentialsFile != "" {
		fbCfg, opts := firebaseOptionsFromConfig(cfg)

		app, err := firebase.NewApp(ctx, fbCfg, opts...)
		if err != nil {
			return nil, fmt.Errorf("firebase.NewApp: %w", err)
		}

		if cfg.FirebaseDatabaseURL != "" {
			rtdbClient, err := app.Database(ctx)
			if err != nil {
				return nil, fmt.Errorf("firebase.Database: %w", err)
			}
			gw.rtdb = rtdbClient
			logger.Info("RTDB client siap", "database_url", cfg.FirebaseDatabaseURL)
		}

		if cfg.FirebaseProjectID != "" || cfg.GoogleCredentialsFile != "" {
			fsClient, err := app.Firestore(ctx)
			if err != nil {
				return nil, fmt.Errorf("firebase.Firestore: %w", err)
			}
			gw.firestore = fsClient
			logger.Info("Firestore client siap", "project_id", cfg.FirebaseProjectID)

			authClient, err := app.Auth(ctx)
			if err != nil {
				_ = fsClient.Close()
				return nil, fmt.Errorf("firebase.Auth: %w", err)
			}
			gw.authClient = authClient
		}
	}

	if cfg.NeonDatabaseURL != "" {
		poolCfg, err := pgxpool.ParseConfig(cfg.NeonDatabaseURL)
		if err != nil {
			_ = gw.Close()
			return nil, fmt.Errorf("pgxpool.ParseConfig: %w", err)
		}
		poolCfg.MaxConns = cfg.NeonMaxConns
		pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
		if err != nil {
			_ = gw.Close()
			return nil, fmt.Errorf("pgxpool.NewWithConfig: %w", err)
		}
		gw.neon = pool

		ormDB, err := initGORM(cfg.NeonDatabaseURL)
		if err != nil {
			_ = gw.Close()
			return nil, fmt.Errorf("gorm.Open: %w", err)
		}
		gw.dbORM = ormDB

		pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if err := pool.Ping(pingCtx); err != nil {
			logger.Warn("Neon pool terbuat tetapi ping awal gagal (mungkin cold start)", "error", err)
		} else {
			logger.Info("Neon PostgreSQL pool siap dan GORM terinisialisasi")
		}
	}

	return gw, nil
}

// Close menutup seluruh koneksi database dengan aman.
func (g *Gateway) Close() error {
	var errs []error
	if g.firestore != nil {
		if err := g.firestore.Close(); err != nil {
			errs = append(errs, fmt.Errorf("firestore close: %w", err))
		}
	}
	if g.neon != nil {
		g.neon.Close()
	}
	if g.dbORM != nil {
		if sqlDB, err := g.dbORM.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}
	return errors.Join(errs...)
}

// VerifyIDToken memvalidasi Firebase ID token untuk middleware Auth.
func (g *Gateway) VerifyIDToken(ctx context.Context, token string) (middleware.AuthPrincipal, error) {
	if g.authClient == nil {
		return middleware.AuthPrincipal{}, errors.New("firebase auth belum terkonfigurasi")
	}
	tok, err := g.authClient.VerifyIDToken(ctx, token)
	if err != nil {
		return middleware.AuthPrincipal{}, err
	}
	email, _ := tok.Claims["email"].(string)
	return middleware.AuthPrincipal{
		Method: "firebase",
		UID:    tok.UID,
		Email:  email,
	}, nil
}

// RegisterRoutes mendaftarkan seluruh endpoint UI, healthcheck, env probe, RTDB, Firestore, dan Neon ke ServeMux.
func (g *Gateway) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", g.handleHome)
	mux.HandleFunc("GET /health", g.handleHealth)
	mux.HandleFunc("GET /ready", g.handleReady)
	mux.HandleFunc("GET /api/v1/me", g.handleMe)
	mux.HandleFunc("POST /api/v1/env/test", g.handleEnvTest)

	// Firebase Realtime Database (RTDB)
	mux.HandleFunc("GET /api/v1/rtdb", g.handleRTDBGet)
	mux.HandleFunc("GET /api/v1/rtdb/{path...}", g.handleRTDBGet)
	mux.HandleFunc("PUT /api/v1/rtdb/{path...}", g.handleRTDBSet)
	mux.HandleFunc("POST /api/v1/rtdb", g.handleRTDBPush)
	mux.HandleFunc("POST /api/v1/rtdb/{path...}", g.handleRTDBPush)
	mux.HandleFunc("PATCH /api/v1/rtdb/{path...}", g.handleRTDBUpdate)
	mux.HandleFunc("DELETE /api/v1/rtdb/{path...}", g.handleRTDBDelete)

	// Cloud Firestore
	mux.HandleFunc("GET /api/v1/firestore/collections", g.handleFirestoreCollections)
	mux.HandleFunc("GET /api/v1/firestore/{collection}", g.handleFirestoreListDocs)
	mux.HandleFunc("POST /api/v1/firestore/{collection}", g.handleFirestoreCreateDoc)
	mux.HandleFunc("GET /api/v1/firestore/{collection}/{docID}", g.handleFirestoreGetDoc)
	mux.HandleFunc("PUT /api/v1/firestore/{collection}/{docID}", g.handleFirestoreSetDoc)
	mux.HandleFunc("PATCH /api/v1/firestore/{collection}/{docID}", g.handleFirestorePatchDoc)
	mux.HandleFunc("DELETE /api/v1/firestore/{collection}/{docID}", g.handleFirestoreDeleteDoc)

	// Neon PostgreSQL
	mux.HandleFunc("GET /api/v1/neon/tables", g.handleNeonListTables)
	mux.HandleFunc("GET /api/v1/neon/tables/{table}", g.handleNeonListRows)
	mux.HandleFunc("POST /api/v1/neon/tables/{table}", g.handleNeonInsertRow)
	mux.HandleFunc("GET /api/v1/neon/tables/{table}/{id}", g.handleNeonGetRow)
	mux.HandleFunc("PATCH /api/v1/neon/tables/{table}/{id}", g.handleNeonUpdateRow)
	mux.HandleFunc("DELETE /api/v1/neon/tables/{table}/{id}", g.handleNeonDeleteRow)
	mux.HandleFunc("POST /api/v1/neon/query", g.handleNeonRawQuery)
	mux.HandleFunc("GET /api/v1/neon/orm/devices", g.handleNeonORMListDevices)
}

func (g *Gateway) handleHealth(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"status":             "ok",
		"auth_mode":          g.cfg.AuthMode,
		"rate_limit_enabled": g.cfg.RateLimitEnabled,
		"cache_enabled":      g.cfg.CacheEnabled,
		"cors_enabled":       g.cfg.CORSEnabled,
		"backends": map[string]any{
			"rtdb": map[string]any{
				"status":           backendFlag(g.rtdb != nil),
				"target":           sanitizeURLHost(g.cfg.FirebaseDatabaseURL),
				"allowed_prefixes": g.cfg.RTDBAllowedPrefixes,
			},
			"firestore": map[string]any{
				"status":                  backendFlag(g.firestore != nil),
				"project_id":              g.cfg.FirebaseProjectID,
				"credentials_configured": g.cfg.GoogleCredentialsFile != "",
				"allowed_collections":     g.cfg.FirestoreAllowedCollections,
			},
			"neon": map[string]any{
				"status":         backendFlag(g.neon != nil),
				"target":         sanitizeDSN(g.cfg.NeonDatabaseURL),
				"max_conns":      g.cfg.NeonMaxConns,
				"allowed_tables": g.cfg.NeonAllowedTables,
			},
		},
	})
}

func (g *Gateway) handleReady(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), g.cfg.RequestTimeout)
	defer cancel()

	status := http.StatusOK
	checks := map[string]any{}

	if g.rtdb != nil {
		checks["rtdb"] = map[string]any{"status": "configured", "target": sanitizeURLHost(g.cfg.FirebaseDatabaseURL)}
	} else {
		checks["rtdb"] = map[string]any{"status": "disabled"}
	}

	if g.firestore != nil {
		checks["firestore"] = map[string]any{"status": "configured", "project_id": g.cfg.FirebaseProjectID}
	} else {
		checks["firestore"] = map[string]any{"status": "disabled"}
	}

	if g.neon != nil {
		start := time.Now()
		if err := g.neon.Ping(ctx); err != nil {
			checks["neon"] = map[string]any{
				"status":     "unhealthy: " + err.Error(),
				"target":     sanitizeDSN(g.cfg.NeonDatabaseURL),
				"latency_ms": time.Since(start).Milliseconds(),
			}
			status = http.StatusServiceUnavailable
		} else {
			checks["neon"] = map[string]any{
				"status":     "ready",
				"target":     sanitizeDSN(g.cfg.NeonDatabaseURL),
				"latency_ms": time.Since(start).Milliseconds(),
			}
		}
	} else {
		checks["neon"] = map[string]any{"status": "disabled"}
	}

	if status != http.StatusOK {
		response.Fail(w, status, reqID, "not_ready", "salah satu backend belum siap")
		return
	}
	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"status": "ready",
		"checks": checks,
	})
}

func (g *Gateway) handleMe(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	principal, ok := middleware.GetAuthPrincipal(r.Context())
	if !ok {
		response.JSON(w, http.StatusOK, reqID, map[string]any{
			"authenticated": false,
			"auth_mode":     g.cfg.AuthMode,
		})
		return
	}
	response.JSON(w, http.StatusOK, reqID, map[string]any{
		"authenticated": true,
		"principal":     principal,
	})
}

func (g *Gateway) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, g.cfg.RequestTimeout)
}

func backendFlag(enabled bool) string {
	if enabled {
		return "enabled"
	}
	return "disabled"
}
