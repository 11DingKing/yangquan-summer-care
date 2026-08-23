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

	"github.com/11DingKing/yangquan-summer-care/internal/clock"
	"github.com/11DingKing/yangquan-summer-care/internal/config"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/common"
	"github.com/11DingKing/yangquan-summer-care/internal/domain/identity"
	"github.com/11DingKing/yangquan-summer-care/internal/httpapi"
	"github.com/11DingKing/yangquan-summer-care/internal/observability"
	"github.com/11DingKing/yangquan-summer-care/internal/service"
	"github.com/11DingKing/yangquan-summer-care/internal/storage/sqlite"
	"github.com/11DingKing/yangquan-summer-care/internal/worker"
)

func main() {
	logger := observability.NewLogger(os.Stdout, os.Getenv("CARE_LOG_LEVEL"))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	root, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	database, err := sqlite.Open(root, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer database.Close()
	if err := bootstrap(root, database); err != nil {
		return err
	}
	application, err := service.New(database, clock.System{}, cfg.SessionTTL)
	if err != nil {
		return err
	}
	dispatcher, err := worker.NewDispatcher(application, worker.LocalDelivery{}, logger, cfg.WorkerPoll, cfg.WorkerLease, cfg.WorkerBatch, 4)
	if err != nil {
		return err
	}
	server := httpapi.New(cfg.Address, application, database, logger)
	errCh := make(chan error, 2)
	go func() { errCh <- dispatcher.Run(root) }()
	go func() {
		logger.Info("http server listening", "address", cfg.Address)
		errCh <- server.ListenAndServe()
	}()
	select {
	case <-root.Done():
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, context.Canceled) {
			cancel()
			return err
		}
	}
	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}
	return nil
}

func bootstrap(ctx context.Context, database *sqlite.DB) error {
	tenantID := env("CARE_BOOTSTRAP_TENANT", "tenant_yangquan_mining")
	if err := database.SeedTenant(ctx, tenantID, env("CARE_BOOTSTRAP_TENANT_NAME", "Yangquan Summer Care Coordination"), env("CARE_TIMEZONE", "Asia/Shanghai"), time.Now().UTC()); err != nil {
		return err
	}
	username := os.Getenv("CARE_BOOTSTRAP_USERNAME")
	password := os.Getenv("CARE_BOOTSTRAP_PASSWORD")
	if username == "" && password == "" {
		return nil
	}
	if username == "" || len(password) < 10 {
		return errors.New("both bootstrap username and a password of at least 10 characters are required")
	}
	id, err := common.NewID("usr")
	if err != nil {
		return err
	}
	user, err := identity.NewUser(id, tenantID, username, "Bootstrap Commander", password, identity.RoleCommander, time.Now().UTC())
	if err != nil {
		return err
	}
	if err := database.Users().Create(ctx, user); err != nil && !errors.Is(err, common.ErrAlreadyExists) {
		return err
	}
	return nil
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
