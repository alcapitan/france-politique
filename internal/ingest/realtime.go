package ingest

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// WatchRealtime polls the Assemblée nationale daily "au fil de l'eau" CSV feed
// (1-minute latency) and upserts newly published amendments into PostgreSQL.
func (r *Runner) WatchRealtime(ctx context.Context, legislature int16, interval time.Duration) error {
	seen := make(map[string]struct{})
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	poll := func() {
		url := "https://www.assemblee-nationale.fr/dyn/opendata/list-publication/publication_j.csv"
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return
		}
		resp, err := r.Client.Do(req)
		if err != nil {
			r.Logger.Warn("realtime poll failed", "err", err)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return
		}

		batch := &pgx.Batch{}
		updated := 0
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			line := sc.Text()
			parts := strings.SplitN(line, ";", 2)
			if len(parts) != 2 {
				continue
			}
			key := parts[0] + "|" + parts[1]
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}

			itemURL := strings.TrimSpace(parts[1])
			if strings.Contains(itemURL, fmt.Sprintf("AMANR5L%d", legislature)) && strings.HasSuffix(itemURL, ".xml") {
				jsonURL := strings.TrimSuffix(itemURL, ".xml") + ".json"
				amReq, err := http.NewRequestWithContext(ctx, http.MethodGet, jsonURL, nil)
				if err != nil {
					continue
				}
				amResp, err := r.Client.Do(amReq)
				if err != nil || amResp.StatusCode != http.StatusOK {
					if amResp != nil {
						amResp.Body.Close()
					}
					continue
				}
				raw, _ := io.ReadAll(amResp.Body)
				amResp.Body.Close()
				if am, err := parseAmendementJSON(raw); err == nil && am.UID.Str() != "" {
					queueAmendement(batch, am, legislature)
					updated++
				}
			}
		}

		if batch.Len() > 0 {
			br := r.Pool.SendBatch(ctx, batch)
			for i := 0; i < batch.Len(); i++ {
				_, _ = br.Exec()
			}
			br.Close()
			r.Logger.Info("realtime au-fil-de-l-eau upserted amendements", "count", updated)
		}
	}

	r.Logger.Info("starting realtime watcher", "legislature", legislature, "interval", interval)
	poll()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			poll()
		}
	}
}
