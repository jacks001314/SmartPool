package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/syntropy/model-gateway/internal/bootstrap"
	"github.com/syntropy/model-gateway/internal/config"
	"github.com/syntropy/model-gateway/internal/consoleapi"
	"github.com/syntropy/model-gateway/internal/obs"
	"github.com/syntropy/model-gateway/internal/syntropyissues"
)

func main() {
	logger := obs.NewLogger(os.Getenv("LOG_LEVEL"))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	runtime, err := bootstrap.New(ctx, cfg, cfg.MigrateOnStart)
	if err != nil {
		logger.Error("bootstrap failed", "error", err)
		os.Exit(1)
	}
	defer runtime.Close()
	created, err := bootstrap.EnsureAdmin(ctx, runtime.Store, cfg)
	if err != nil {
		logger.Error("admin bootstrap failed", "error", err)
		os.Exit(1)
	}
	if created {
		logger.Info("platform administrator created")
	}
	consoleOptions := make([]consoleapi.Option, 0, 1)
	if cfg.SyntropyIssuesEnabled() {
		reporter, reporterErr := syntropyissues.NewGitHubReporter(syntropyissues.GitHubConfig{
			Token: cfg.SyntropyIssueToken, Repository: cfg.SyntropyIssueRepository,
			APIConnect: cfg.SyntropyIssueAPIConnect,
		})
		if reporterErr != nil {
			logger.Error("initialize Syntropy issue reporter", "error", reporterErr)
			os.Exit(1)
		}
		consoleOptions = append(consoleOptions, consoleapi.WithSyntropyIssueReporter(reporter))
		logger.Info("Syntropy issue reporting enabled", "repository", cfg.SyntropyIssueRepository)
	} else {
		logger.Info("Syntropy issue reporting disabled")
	}
	server := &http.Server{
		Addr:              cfg.ConsoleAddr,
		Handler:           consoleapi.New(cfg, runtime.Store, runtime.Auth, runtime.Connections, runtime.AccessKeys, runtime.Gateway, logger, runtime.RedisPing, consoleOptions...).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	go func() {
		logger.Info("console api listening", "addr", cfg.ConsoleAddr, "environment", cfg.AppEnv)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("console api stopped", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("console shutdown failed", "error", err)
	}
}
