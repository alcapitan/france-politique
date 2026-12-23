package ingest

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotModified = errors.New("source not modified")

type Runner struct {
	Pool   *pgxpool.Pool
	Client *http.Client
	Logger *slog.Logger
	Force  bool
}

func NewRunner(pool *pgxpool.Pool, logger *slog.Logger, force bool) *Runner {
	return &Runner{
		Pool: pool,
		Client: &http.Client{
			Timeout: 10 * time.Minute,
		},
		Logger: logger,
		Force:  force,
	}
}

type DownloadResult struct {
	TempFilePath string
	ETag         string
	LastModified string
	RunID        int64
}

func (r *Runner) StartRun(ctx context.Context, sourceKey, url string, legislature *int16) (*DownloadResult, error) {
	var prevETag, prevLastMod *string
	if !r.Force {
		err := r.Pool.QueryRow(ctx, `
			SELECT etag, last_modified
			FROM ingest_runs
			WHERE source_key = $1 AND status = 'success'
			ORDER BY finished_at DESC
			LIMIT 1
		`, sourceKey).Scan(&prevETag, &prevLastMod)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("query previous ingest run: %w", err)
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "france-politique-api/1.0 (+https://data.assemblee-nationale.fr)")
	if prevETag != nil && *prevETag != "" {
		req.Header.Set("If-None-Match", *prevETag)
	}
	if prevLastMod != nil && *prevLastMod != "" {
		req.Header.Set("If-Modified-Since", *prevLastMod)
	}

	r.Logger.Info("downloading source", "source", sourceKey, "url", url)
	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http get %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		_, _ = r.Pool.Exec(ctx, `
			INSERT INTO ingest_runs (source_key, url, legislature, etag, last_modified, status, finished_at)
			VALUES ($1, $2, $3, $4, $5, 'skipped', NOW())
		`, sourceKey, url, legislature, prevETag, prevLastMod)
		r.Logger.Info("source unchanged, skipping", "source", sourceKey)
		return nil, ErrNotModified
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d for %s", resp.StatusCode, url)
	}

	etag := resp.Header.Get("ETag")
	lastMod := resp.Header.Get("Last-Modified")

	var runID int64
	err = r.Pool.QueryRow(ctx, `
		INSERT INTO ingest_runs (source_key, url, legislature, etag, last_modified, status)
		VALUES ($1, $2, $3, $4, $5, 'running')
		RETURNING id
	`, sourceKey, url, legislature, nilIfEmpty(etag), nilIfEmpty(lastMod)).Scan(&runID)
	if err != nil {
		return nil, fmt.Errorf("insert ingest_run: %w", err)
	}

	tmp, err := os.CreateTemp("", "an-ingest-*")
	if err != nil {
		return nil, fmt.Errorf("create temp file: %w", err)
	}
	defer tmp.Close()

	n, err := io.Copy(tmp, resp.Body)
	if err != nil {
		os.Remove(tmp.Name())
		r.FailRun(ctx, runID, err)
		return nil, fmt.Errorf("download body: %w", err)
	}
	r.Logger.Info("downloaded source", "source", sourceKey, "bytes", n)

	return &DownloadResult{
		TempFilePath: tmp.Name(),
		ETag:         etag,
		LastModified: lastMod,
		RunID:        runID,
	}, nil
}

func (r *Runner) FinishRun(ctx context.Context, runID int64, items int) {
	_, _ = r.Pool.Exec(ctx, `
		UPDATE ingest_runs
		SET status = 'success', items_processed = $2, finished_at = NOW()
		WHERE id = $1
	`, runID, items)
}

func (r *Runner) FailRun(ctx context.Context, runID int64, runErr error) {
	_, _ = r.Pool.Exec(ctx, `
		UPDATE ingest_runs
		SET status = 'error', error_message = $2, finished_at = NOW()
		WHERE id = $1
	`, runID, runErr.Error())
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}
