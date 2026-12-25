package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xjam-byte/erx-platform/backend/internal/admin"
	"github.com/xjam-byte/erx-platform/backend/internal/audit"
	"github.com/xjam-byte/erx-platform/backend/internal/auth"
	"github.com/xjam-byte/erx-platform/backend/internal/catalogs"
	"github.com/xjam-byte/erx-platform/backend/internal/cds"
	"github.com/xjam-byte/erx-platform/backend/internal/config"
	"github.com/xjam-byte/erx-platform/backend/internal/database"
	"github.com/xjam-byte/erx-platform/backend/internal/httpserver"
	"github.com/xjam-byte/erx-platform/backend/internal/patients"
	"github.com/xjam-byte/erx-platform/backend/internal/pharmacy"
	"github.com/xjam-byte/erx-platform/backend/internal/pki"
	"github.com/xjam-byte/erx-platform/backend/internal/prescriptions"
	"github.com/xjam-byte/erx-platform/backend/internal/qr"
)

type poolPinger struct {
	pool *pgxpool.Pool
}

func (p poolPinger) Ping(ctx context.Context) error {
	return database.HealthPing(ctx, p.pool)
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.NewPool(rootCtx, cfg.DatabaseURL())
	if err != nil {
		logger.Error("failed to connect to PostgreSQL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	auditLogger := audit.NewPGLoggerWithPool(pool)

	var pkiVerifier pki.Verifier
	if cfg.NCATestMode {
		mockVerifier, err := pki.NewMockVerifier(cfg.AppEnv, cfg.NCATestMode, cfg.NCAMockSecret)
		if err != nil {
			logger.Error("failed to initialize mock PKI verifier", "error", err)
			os.Exit(1)
		}
		pkiVerifier = mockVerifier
	} else {
		pkiVerifier = pki.NewNCANodeVerifier(cfg.NCANodeURL, nil)
	}

	authRepo := auth.NewPGRepository(pool)
	jwtSvc := auth.NewJWTService(cfg.JWTSigningKey, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	authService := auth.NewService(authRepo, jwtSvc, pkiVerifier, auditLogger, cfg.AppEnv, cfg.SMSProvider, logger)
	authHandler := auth.NewHandler(authService, logger)

	catalogRepo := catalogs.NewPGRepository(pool)
	catalogHandler := catalogs.NewHandler(catalogRepo, auditLogger, logger)

	patientRepo := patients.NewPGRepository(pool)
	patientHandler := patients.NewHandler(patientRepo, auditLogger, logger)

	cdsRepo := cds.NewPGRepository(pool)
	cdsService := cds.NewService(cdsRepo, logger)
	cdsHandler := cds.NewHandlerWithVerifier(cdsService, cdsRepo, logger)
	cdsHandler.SetAuditLogger(auditLogger)
	patientHandler.SetDoctorVerifier(cdsRepo)

	rxRepo := prescriptions.NewPGRepository(pool)
	sigRepo := pki.NewPGRepository()
	rxService := prescriptions.NewService(rxRepo, rxRepo, sigRepo, pkiVerifier, auditLogger, logger)
	rxService.SetCDSEngine(cdsService)
	rxLifecycle := prescriptions.NewLifecycleService(rxRepo, auditLogger, logger)
	rxLifecycle.SetCDSEngine(cdsService)
	rxHandler := prescriptions.NewHandler(rxService, logger)
	rxHandler.SetAuditLogger(auditLogger)
	rxHandler.SetLifecycleService(rxLifecycle)

	// Background expiration job (B-06): transition overdue active/partially_dispensed prescriptions hourly.
	go func() {
		if count, err := rxRepo.ExpireOverdue(rootCtx); err != nil && rootCtx.Err() == nil {
			logger.Warn("startup prescription expiry job failed", "error", err)
		} else if count > 0 {
			logger.Info("expired overdue prescriptions on startup", "count", count)
		}
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-rootCtx.Done():
				return
			case <-ticker.C:
				if count, err := rxRepo.ExpireOverdue(rootCtx); err != nil && rootCtx.Err() == nil {
					logger.Warn("hourly prescription expiry job failed", "error", err)
				} else if count > 0 {
					logger.Info("expired overdue prescriptions", "count", count)
				}
			}
		}
	}()

	qrRepo := qr.NewPGRepository(pool)
	qrService := qr.NewService(qrRepo, cfg.QRTokenRotation, cfg.QRTokenAcceptWindow)
	qrHandler := qr.NewHandler(qrService, logger)
	qrHandler.SetAuditLogger(auditLogger)

	pharmacyService := pharmacy.NewService(pool, qrRepo, sigRepo, pkiVerifier, auditLogger, logger)
	pharmacyHandler := pharmacy.NewHandler(pharmacyService, logger)
	pharmacyHandler.SetAuditLogger(auditLogger)

	adminRepo := admin.NewPGRepository(pool)
	adminService := admin.NewService(adminRepo, auditLogger, logger)
	adminHandler := admin.NewHandler(adminService, auditLogger, logger)

	handler := httpserver.NewRouter(httpserver.RouterDeps{
		Logger:             logger,
		DB:                 poolPinger{pool: pool},
		CORSAllowedOrigins: cfg.CORSAllowedOrigins,
		AuthMiddleware:     auth.RequireAuthWithChecker(cfg.JWTSigningKey, authRepo),
		RegisterRootRoutes: httpserver.RegisterDocsRootRoutes,
		RegisterPublicRoutes: func(r chi.Router) {
			httpserver.RegisterDocsPublicRoutes(r)
			authHandler.RegisterPublicRoutes(r)
		},
		RegisterRoutes: func(r chi.Router) {
			authHandler.RegisterProtectedRoutes(r)
			catalogHandler.RegisterRoutes(r)
			patientHandler.RegisterRoutes(r)
			cdsHandler.RegisterRoutes(r)
			rxHandler.RegisterRoutes(r)
			qrHandler.RegisterRoutes(r)
			pharmacyHandler.RegisterRoutes(r)
			adminHandler.RegisterRoutes(r)
		},
	})

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.APIPort),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api server starting", "env", cfg.AppEnv, "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-rootCtx.Done():
		logger.Info("shutdown signal received")
	case err := <-errCh:
		logger.Error("http server error", "error", err)
		os.Exit(1)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("api server stopped cleanly")
}
