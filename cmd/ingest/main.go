package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/france-politique/api/internal/db"
	"github.com/france-politique/api/internal/ingest"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: ingest <sync|refresh-stats|watch> [flags]\n")
		os.Exit(1)
	}

	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	legFlag := fs.Int("legislature", 17, "Numéro de législature (14, 15, 16, 17)")
	onlyFlag := fs.String("only", "amo,collaborateurs,dossiers,scrutins,reunions,questions,debats,amendements", "Catégories séparées par virgules")
	forceFlag := fs.Bool("force", false, "Ignorer ETag/Last-Modified et forcer la ré-ingestion")
	intervalFlag := fs.Duration("interval", 2*time.Minute, "Intervalle de polling pour watch (flux au fil de l'eau)")
	_ = fs.Parse(os.Args[2:])

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://an_user:an_password@localhost:5432/an_opendata?sslmode=disable"
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, dbURL)
	if err != nil {
		logger.Error("database connection failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	runner := ingest.NewRunner(pool, logger, *forceFlag)
	leg := int16(*legFlag)

	switch cmd {
	case "sync":
		cats := strings.Split(*onlyFlag, ",")
		for _, c := range cats {
			cat := strings.TrimSpace(strings.ToLower(c))
			if cat == "" {
				continue
			}
			var runErr error
			switch cat {
			case "amo":
				runErr = runner.SyncAMO(ctx, leg)
			case "collaborateurs":
				runErr = runner.SyncCollaborateurs(ctx, leg)
			case "dossiers":
				runErr = runner.SyncDossiers(ctx, leg)
			case "scrutins":
				runErr = runner.SyncScrutins(ctx, leg)
			case "reunions":
				runErr = runner.SyncReunions(ctx, leg)
			case "questions":
				runErr = runner.SyncQuestions(ctx, leg)
			case "debats":
				runErr = runner.SyncDebats(ctx, leg)
			case "amendements":
				runErr = runner.SyncAmendements(ctx, leg)
			default:
				logger.Warn("unknown category, skipping", "category", cat)
				continue
			}
			if runErr != nil {
				logger.Error("sync failed", "category", cat, "err", runErr)
				os.Exit(1)
			}
		}
		if err := runner.RefreshStats(ctx); err != nil {
			logger.Warn("stats refresh skipped or failed (run migrations first?)", "err", err)
		}
	case "refresh-stats":
		if err := runner.RefreshStats(ctx); err != nil {
			logger.Error("refresh-stats failed", "err", err)
			os.Exit(1)
		}
	case "watch":
		if err := runner.WatchRealtime(ctx, leg, *intervalFlag); err != nil && ctx.Err() == nil {
			logger.Error("watch failed", "err", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", cmd)
		os.Exit(1)
	}
}
