package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"db-gateway/internal/config"
	"db-gateway/internal/gateway"
	"db-gateway/internal/middleware"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := config.Load(".env")
	if err != nil {
		logger.Error("gagal memuat konfigurasi", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	gw, err := gateway.New(ctx, cfg, logger)
	if err != nil {
		logger.Error("gagal menginisialisasi gateway", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := gw.Close(); err != nil {
			logger.Error("gagal menutup koneksi gateway", "error", err)
		}
	}()

	mux := http.NewServeMux()
	gw.RegisterRoutes(mux)

	var corsMw middleware.Middleware
	if cfg.CORSEnabled {
		corsMw = middleware.CORS(cfg.CORSAllowedOrigins, cfg.CORSAllowedMethods, cfg.CORSAllowedHeaders)
	}

	handler := middleware.Chain(
		mux,
		middleware.RequestID(),
		middleware.Recovery(logger),
		middleware.Logging(logger),
		corsMw,
		middleware.RateLimit(ctx, cfg.RateLimitEnabled, cfg.RateLimitRPS, cfg.RateLimitBurst),
		middleware.Auth(cfg.AuthMode, cfg.APIKeys, gw),
		middleware.ResponseCache(cfg.CacheEnabled, cfg.CacheTTL, cfg.CacheMaxEntries),
	)

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      handler,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("db-gateway berjalan",
			"addr", srv.Addr,
			"auth_mode", cfg.AuthMode,
			"rate_limit", cfg.RateLimitEnabled,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("http server error", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("menerima sinyal shutdown, menutup server...")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown gagal", "error", err)
	}
}
