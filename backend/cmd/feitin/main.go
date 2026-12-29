package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/squiter/feitin/backend/internal/components"
	"github.com/squiter/feitin/backend/internal/controllers"
	authdb "github.com/squiter/feitin/backend/internal/db/auth"
	remindersdb "github.com/squiter/feitin/backend/internal/db/reminders"
	syncdb "github.com/squiter/feitin/backend/internal/db/sync"
	tasksdb "github.com/squiter/feitin/backend/internal/db/tasks"
	httpin "github.com/squiter/feitin/backend/internal/diplomat/http_in"
	pushout "github.com/squiter/feitin/backend/internal/diplomat/push_out"
	"github.com/squiter/feitin/backend/migrations"
)

// buildVersion is overridden at build time via -ldflags "-X main.buildVersion=vX.Y.Z".
var buildVersion = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "gen-vapid" {
		pub, priv, err := pushout.GenerateVAPIDKeys()
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed generating VAPID keys: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("FEITIN_VAPID_PUBLIC_KEY=%s\nFEITIN_VAPID_PRIVATE_KEY=%s\n", pub, priv)
		return
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(logger); err != nil {
		logger.Error("feitin exited with error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := components.LoadConfigFromEnv()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	sqliteDB, err := components.OpenSQLite(ctx, cfg.DBPath, migrations.Files)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := sqliteDB.Close(); closeErr != nil {
			logger.Error("failed closing sqlite database", "error", closeErr)
		}
	}()

	authStore := authdb.NewSQLiteStore(sqliteDB)
	authDeps, err := controllers.NewAuthDeps(
		authStore,
		cfg.RegistrationMode,
		cfg.SessionTTL,
		cfg.InviteTTL,
		cfg.Argon2Params,
	)
	if err != nil {
		return err
	}

	syncStore := syncdb.NewSQLiteStore(sqliteDB)
	syncBroker := components.NewSyncBroker()
	syncPublisher := httpin.SyncBrokerAdapter{Broker: syncBroker}

	remindersStore := remindersdb.NewSQLiteStore(sqliteDB)
	taskStore := tasksdb.NewSQLiteStore(sqliteDB)
	taskDeps := controllers.NewTaskDeps(taskStore)
	taskDeps.ReminderStore = remindersStore
	taskDeps.Publisher = syncPublisher
	taskDeps.SeqReader = syncStore.GetCurrentSeq
	if err := controllers.AssignMissingTaskCodes(ctx, taskDeps); err != nil {
		return err
	}

	syncDeps := controllers.SyncDeps{
		SyncStore: syncStore,
		TaskDeps:  taskDeps,
		Publisher: syncPublisher,
		Now:       func() time.Time { return time.Now().UTC() },
	}
	var pushSender controllers.PushSender
	if cfg.VAPIDPublicKey != "" && cfg.VAPIDPrivateKey != "" {
		subject := cfg.VAPIDSubject
		if subject == "" {
			subject = cfg.PublicURL
		}
		pushSender = pushout.NewWebPushClient(subject, cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey, nil)
		logger.Info("web push VAPID enabled")
	}
	reminderDeps := controllers.ReminderDeps{
		Store:          remindersStore,
		TaskDeps:       taskDeps,
		PushSender:     pushSender,
		VAPIDPublicKey: cfg.VAPIDPublicKey,
		Now:            func() time.Time { return time.Now().UTC() },
	}

	if pushSender != nil {
		scheduler := components.NewReminderScheduler(15*time.Second, func(tickCtx context.Context) error {
			_, dispatchErr := controllers.DispatchDueReminders(tickCtx, reminderDeps)
			return dispatchErr
		}, logger)
		go scheduler.Run(ctx)
	}

	backupDir := filepath.Join(filepath.Dir(cfg.DBPath), "backups")
	backupMgr := components.NewSQLiteBackupManager(sqliteDB, backupDir, 14)

	passkeySvc, pkErr := components.NewPasskeyService(cfg.PublicURL, cfg.AndroidSHA256CertFingerprint)
	if pkErr != nil {
		logger.Warn("webauthn passkeys disabled", "error", pkErr)
	}

	limiter := components.NewRateLimiter(cfg.AuthRateLimit, cfg.AuthRateWindow, time.Now)
	handler := httpin.NewServer(httpin.ServerOptions{
		Version:                      buildVersion,
		PublicURL:                    cfg.PublicURL,
		SessionTTL:                   cfg.SessionTTL,
		WebDistDir:                   cfg.WebDistDir,
		AppleAppID:                   cfg.AppleAppID,
		AndroidSHA256CertFingerprint: cfg.AndroidSHA256CertFingerprint,
		AndroidAPKPath:               filepath.Join(filepath.Dir(cfg.DBPath), "android", "Feitin.apk"),
		AuthDeps:                     authDeps,
		TaskDeps:                     taskDeps,
		SyncDeps:                     syncDeps,
		ReminderDeps:                 reminderDeps,
		SyncBroker:                   syncBroker,
		BackupManager:                backupMgr,
		Passkeys:                     passkeySvc,
		RateLimiter:                  limiter,
		Logger:                       logger,
	})

	// Automatic daily SQLite online backup (VACUUM INTO, 14-day retention).
	go func() {
		_ = backupMgr.EnsureDailyBackup(ctx, time.Now())
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := backupMgr.EnsureDailyBackup(ctx, time.Now()); err != nil {
					logger.Error("daily sqlite backup failed", "error", err)
				}
			}
		}
	}()

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("feitin server listening", "addr", cfg.Addr)
		if serveErr := httpServer.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutting down feitin server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	case serveErr := <-errCh:
		return serveErr
	}
}
