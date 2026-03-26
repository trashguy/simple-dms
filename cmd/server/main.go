// @title           Simple DMS API
// @version         1.0
// @description     Document Management System API for managing SOPs, runbooks, DR docs, and other QMS documents.
// @termsOfService  http://swagger.io/terms/

// @contact.name   API Support
// @contact.email  support@simple-dms.io

// @license.name  Proprietary

// @host      localhost:8080
// @BasePath  /

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description JWT Bearer token (e.g. "Bearer eyJhbG...")

// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name Authorization
// @description API Key (e.g. "ApiKey sdms_...")

package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	httpSwagger "github.com/swaggo/http-swagger/v2"
	"golang.org/x/sync/errgroup"

	"github.com/trashguy/simple-dms/internal/config"
	_ "github.com/trashguy/simple-dms/docs"
	"github.com/trashguy/simple-dms/internal/handler"
	"github.com/trashguy/simple-dms/internal/mcpserver"
	"github.com/trashguy/simple-dms/internal/middleware"
	"github.com/trashguy/simple-dms/internal/repository"
	"github.com/trashguy/simple-dms/internal/service"
	"github.com/trashguy/simple-dms/internal/storage"
	"github.com/trashguy/simple-dms/internal/ui"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	logger := setupLogger(cfg.Log)
	logger.Info("starting simple-dms", "version", version)

	// Database
	poolCfg, err := pgxpool.ParseConfig(cfg.DB.DSN())
	if err != nil {
		logger.Error("failed to parse db config", "error", err)
		os.Exit(1)
	}
	poolCfg.MaxConns = cfg.DB.MaxConns

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	logger.Info("connected to database")

	// S3 Storage
	store, err := storage.NewS3Storage(ctx, cfg.S3, logger)
	if err != nil {
		logger.Error("failed to initialize s3 storage", "error", err)
		os.Exit(1)
	}
	logger.Info("initialized s3 storage", "bucket", cfg.S3.Bucket)

	// Repositories
	ouRepo := repository.NewOURepository(pool)
	docRepo := repository.NewDocumentRepository(pool)
	versionRepo := repository.NewVersionRepository(pool)
	templateRepo := repository.NewTemplateRepository(pool)
	approvalRepo := repository.NewApprovalRepository(pool)

	// Services
	docSvc := service.NewDocumentService(docRepo, versionRepo, store)
	templateSvc := service.NewTemplateService(templateRepo, store)
	approvalSvc := service.NewApprovalService(approvalRepo, docRepo, versionRepo, store)

	// Handlers
	healthHandler := handler.NewHealthHandler(pool, store)
	ouHandler := handler.NewOUHandler(ouRepo)
	docHandler := handler.NewDocumentHandler(docSvc)
	versionHandler := handler.NewVersionHandler(versionRepo, docSvc)
	templateHandler := handler.NewTemplateHandler(templateSvc)
	approvalHandler := handler.NewApprovalHandler(approvalSvc, approvalRepo)
	authHandler := handler.NewAuthHandler(pool, nil, cfg.JWT, logger) // OIDC provider set to nil until configured
	authMw := middleware.NewAuthMiddleware(pool, nil, cfg.JWT.Secret, logger)
	_ = middleware.NewRBACMiddleware(pool)

	// App router
	appRouter := chi.NewRouter()
	appRouter.Use(chimw.Recoverer)
	appRouter.Use(chimw.RealIP)
	appRouter.Use(middleware.RequestID)
	appRouter.Use(middleware.Logging(logger))

	// Auth routes (public)
	appRouter.Route("/auth", authHandler.Routes)

	appRouter.Route("/api/v1", func(r chi.Router) {
		r.Use(authMw.Authenticate) // All API routes require authentication
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"service":"simple-dms","version":"` + version + `"}`))
		})

		r.Route("/ous", ouHandler.Routes)
		r.Route("/documents", func(r chi.Router) {
			docHandler.Routes(r)
			versionHandler.Routes(r)
			approvalHandler.DocumentRoutes(r)
		})
		r.Route("/templates", templateHandler.Routes)
		r.Route("/approvals", approvalHandler.ApprovalRoutes)
		r.Route("/approval-rules", approvalHandler.RuleRoutes)
		r.Route("/api-keys", authHandler.APIKeyRoutes)
	})

	// Swagger UI
	appRouter.Get("/swagger/*", httpSwagger.Handler(
		httpSwagger.URL("/swagger/doc.json"),
	))
	logger.Info("swagger ui enabled", "path", "/swagger/")

	// MCP server
	if cfg.MCP.Enabled {
		mcpSrv := mcpserver.New(docSvc, templateSvc, approvalSvc, ouRepo, versionRepo,
			pool, nil, cfg.OIDC, cfg.JWT, logger) // OIDC provider nil until configured
		appRouter.Handle(cfg.MCP.Path, mcpSrv.Handler())
		appRouter.Handle(cfg.MCP.Path+"/*", mcpSrv.Handler())

		// OAuth protected resource metadata for MCP clients
		appRouter.Get("/.well-known/oauth-protected-resource", mcpSrv.OAuthMetadataHandler())
		logger.Info("mcp server enabled", "path", cfg.MCP.Path)
	}

	// Web UI
	uiHandler, err := ui.NewHandler(
		docSvc, templateSvc, approvalSvc,
		ouRepo, versionRepo, approvalRepo,
		pool, cfg.JWT, logger,
	)
	if err != nil {
		logger.Error("failed to initialize ui", "error", err)
		os.Exit(1)
	}
	uiHandler.RegisterRoutes(appRouter)
	logger.Info("web ui enabled")

	// Metrics router (internal port)
	metricsRouter := chi.NewRouter()
	metricsRouter.Get("/healthz", healthHandler.Liveness)
	metricsRouter.Get("/readyz", healthHandler.Readiness)

	// Servers
	appAddr := net.JoinHostPort(cfg.Server.Host, cfg.Server.Port)
	metricsAddr := net.JoinHostPort(cfg.Server.Host, cfg.Server.MetricsPort)

	appSrv := &http.Server{
		Addr:         appAddr,
		Handler:      appRouter,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	metricsSrv := &http.Server{
		Addr:    metricsAddr,
		Handler: metricsRouter,
	}

	g, gCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		logger.Info("app server listening", "addr", appAddr)
		return appSrv.ListenAndServe()
	})

	g.Go(func() error {
		logger.Info("metrics server listening", "addr", metricsAddr)
		return metricsSrv.ListenAndServe()
	})

	g.Go(func() error {
		<-gCtx.Done()
		logger.Info("shutting down servers", "timeout", cfg.Server.ShutdownTimeout)

		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
		defer cancel()

		_ = metricsSrv.Shutdown(shutdownCtx)
		return appSrv.Shutdown(shutdownCtx)
	})

	if err := g.Wait(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server error", "error", err)
		os.Exit(1)
	}

	logger.Info("server stopped")
}

func setupLogger(cfg config.LogConfig) *slog.Logger {
	var level slog.Level
	switch cfg.Level {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{Level: level}

	var h slog.Handler
	if cfg.Format == "console" {
		h = slog.NewTextHandler(os.Stdout, opts)
	} else {
		h = slog.NewJSONHandler(os.Stdout, opts)
	}

	logger := slog.New(h)
	slog.SetDefault(logger)
	return logger
}
