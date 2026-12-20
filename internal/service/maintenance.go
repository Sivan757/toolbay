package service

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/tools/types"
	"github.com/Sivan757/toolbay/internal/cas"
	"github.com/Sivan757/toolbay/internal/config"
	"github.com/Sivan757/toolbay/internal/schema"
)

const (
	analyticsFlushInterval = 5 * time.Second
	casGCInterval          = 6 * time.Hour
	casGCMinAge            = 15 * time.Minute
	auxLogsRetention       = 7 * 24 * time.Hour
	auxLogsMaxRows         = 10000
)

// CASGCReport records the timestamp and outcome of a CAS garbage collection run.
type CASGCReport struct {
	RanAt          string `json:"ran_at"`
	Scanned        int    `json:"scanned"`
	Deleted        int    `json:"deleted"`
	ReclaimedBytes int64  `json:"reclaimed_bytes"`
	RetainedBytes  int64  `json:"retained_bytes"`
}

// SystemHealthStats summarizes runtime version, storage usage, catalog counts, and analytics buffer state.
type SystemHealthStats struct {
	Version               string       `json:"version"`
	DatabaseBytes         int64        `json:"database_bytes"`
	CASBlobCount          int          `json:"cas_blob_count"`
	CASTotalBytes         int64        `json:"cas_total_bytes"`
	PendingAnalyticsCount int          `json:"pending_analytics_count"`
	ToolCount             int          `json:"tool_count"`
	VersionCount          int          `json:"version_count"`
	UserCount             int          `json:"user_count"`
	LastGC                *CASGCReport `json:"last_gc,omitempty"`
}

// CollectReferencedCASHashes scans all tool versions and returns every CAS blob hash still referenced.
func (s *OpsWebhookService) CollectReferencedCASHashes() (map[string]struct{}, error) {
	if s.app == nil {
		return nil, errors.New("app is not initialized")
	}

	referenced := make(map[string]struct{})
	const batchSize = 500
	for offset := 0; ; offset += batchSize {
		records, err := s.app.FindRecordsByFilter(schema.ColVersions, "", "", batchSize, offset)
		if err != nil {
			return nil, err
		}
		for _, rec := range records {
			if bundleHash := strings.TrimSpace(rec.GetString("bundle_hash")); bundleHash != "" {
				referenced[bundleHash] = struct{}{}
			}
			if thumbHash := strings.TrimSpace(rec.GetString("thumbnail_hash")); thumbHash != "" {
				referenced[thumbHash] = struct{}{}
			}
			manifest, err := ParseManifest(rec)
			if err != nil {
				return nil, err
			}
			for _, entry := range manifest {
				if entry.Hash != "" {
					referenced[entry.Hash] = struct{}{}
				}
			}
		}
		if len(records) < batchSize {
			break
		}
	}
	for offset := 0; ; offset += batchSize {
		records, err := s.app.FindRecordsByFilter(schema.ColTools, "", "", batchSize, offset)
		if err != nil {
			return nil, err
		}
		for _, rec := range records {
			if ogHash := strings.TrimSpace(rec.GetString("og_image_hash")); ogHash != "" {
				referenced[ogHash] = struct{}{}
			}
			if thumbHash := strings.TrimSpace(rec.GetString("thumbnail_hash")); thumbHash != "" {
				referenced[thumbHash] = struct{}{}
			}
		}
		if len(records) < batchSize {
			break
		}
	}
	for offset := 0; ; offset += batchSize {
		records, err := s.app.FindRecordsByFilter(schema.ColBlobReleases, "", "", batchSize, offset)
		if err != nil {
			return nil, err
		}
		for _, rec := range records {
			if h := strings.TrimSpace(rec.GetString("sha256")); h != "" {
				referenced[h] = struct{}{}
			}
		}
		if len(records) < batchSize {
			break
		}
	}
	return referenced, nil
}

// RunCASGC collects all referenced CAS hashes and sweeps unreferenced blobs older than minAge.
func (s *OpsWebhookService) RunCASGC(minAge time.Duration) (cas.GCResult, error) {
	if s.cas == nil {
		return cas.GCResult{}, errors.New("CAS store is not initialized")
	}
	referenced, err := s.CollectReferencedCASHashes()
	if err != nil {
		return cas.GCResult{}, err
	}
	res, err := s.cas.SweepOrphans(referenced, minAge)
	if err != nil {
		return res, err
	}

	report := CASGCReport{
		RanAt:          time.Now().UTC().Format(time.RFC3339),
		Scanned:        res.Scanned,
		Deleted:        res.Deleted,
		ReclaimedBytes: res.ReclaimedBytes,
		RetainedBytes:  res.RetainedBytes,
	}
	s.gcMu.Lock()
	s.lastGC = &report
	s.gcMu.Unlock()

	return res, nil
}

// GetSystemHealthStats returns current storage, catalog, analytics buffer, and GC metrics.
func (s *OpsWebhookService) GetSystemHealthStats() (*SystemHealthStats, error) {
	if s.app == nil {
		return nil, errors.New("app is not initialized")
	}
	if s.cas == nil {
		return nil, errors.New("CAS store is not initialized")
	}

	var dbBytes int64
	dbPath := filepath.Join(s.app.DataDir(), "data.db")
	if info, err := os.Stat(dbPath); err == nil {
		dbBytes = info.Size()
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	casStats, err := s.cas.Stats()
	if err != nil {
		return nil, err
	}

	toolCount, err := s.app.CountRecords(schema.ColTools)
	if err != nil {
		return nil, err
	}
	versionCount, err := s.app.CountRecords(schema.ColVersions)
	if err != nil {
		return nil, err
	}
	userCount, err := s.app.CountRecords(schema.ColUserProfiles)
	if err != nil {
		return nil, err
	}

	var lastGCCopy *CASGCReport
	s.gcMu.RLock()
	if s.lastGC != nil {
		cp := *s.lastGC
		lastGCCopy = &cp
	}
	s.gcMu.RUnlock()

	return &SystemHealthStats{
		Version:               config.AppVersion,
		DatabaseBytes:         dbBytes,
		CASBlobCount:          casStats.BlobCount,
		CASTotalBytes:         casStats.TotalBytes,
		PendingAnalyticsCount: s.PendingAnalyticsCount(),
		ToolCount:             int(toolCount),
		VersionCount:          int(versionCount),
		UserCount:             int(userCount),
		LastGC:                lastGCCopy,
	}, nil
}

// CreateDBBackupSnapshot writes a consistent SQLite hot backup snapshot to destPath using VACUUM INTO.
func (s *OpsWebhookService) CreateDBBackupSnapshot(destPath string) error {
	if s.app == nil {
		return errors.New("app is not initialized")
	}
	cleanDest := strings.TrimSpace(destPath)
	if cleanDest == "" {
		return errors.New("backup destination path cannot be empty")
	}
	if err := os.MkdirAll(filepath.Dir(cleanDest), 0o755); err != nil {
		return err
	}

	// Ensure buffered analytics are persisted into the snapshot.
	_ = s.FlushAnalytics()

	if _, err := s.app.DB().NewQuery("VACUUM INTO {:dest}").Bind(dbx.Params{"dest": cleanDest}).Execute(); err != nil {
		_ = os.Remove(cleanDest)
		return err
	}
	return nil
}

// PruneAuxLogs removes auxiliary.db _logs entries older than retention (defaults to 7 days)
// and caps remaining entries to the most recent maxRows (defaults to 10,000 rows).
func (s *OpsWebhookService) PruneAuxLogs(retention time.Duration, maxRows int) (int64, error) {
	if s == nil || s.app == nil {
		return 0, errors.New("app is not initialized")
	}
	auxDB := s.app.AuxDB()
	if auxDB == nil {
		return 0, errors.New("auxiliary database is not initialized")
	}
	if retention <= 0 {
		retention = auxLogsRetention
	}
	if maxRows <= 0 {
		maxRows = auxLogsMaxRows
	}

	cutoff := time.Now().UTC().Add(-retention).Format(types.DefaultDateLayout)
	resAge, err := auxDB.NewQuery("DELETE FROM _logs WHERE created < {:cutoff}").
		Bind(dbx.Params{"cutoff": cutoff}).
		Execute()
	if err != nil {
		return 0, err
	}
	var deleted int64
	if n, nErr := resAge.RowsAffected(); nErr == nil {
		deleted += n
	}

	resCap, err := auxDB.NewQuery(
		"DELETE FROM _logs WHERE rowid NOT IN (SELECT rowid FROM _logs ORDER BY created DESC, rowid DESC LIMIT {:maxRows})",
	).Bind(dbx.Params{"maxRows": maxRows}).Execute()
	if err != nil {
		return deleted, err
	}
	if n, nErr := resCap.RowsAffected(); nErr == nil {
		deleted += n
	}
	return deleted, nil
}

// StartBackgroundWorkers launches periodic analytics flush (5s), CAS orphan GC (6h), and aux _logs pruning (6h).
func (s *OpsWebhookService) StartBackgroundWorkers(ctx context.Context) {
	s.workerMu.Lock()
	if s.workerCancel != nil {
		s.workerMu.Unlock()
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	workerCtx, cancel := context.WithCancel(ctx)
	s.workerCancel = cancel
	s.workerWG.Add(1)
	s.workerMu.Unlock()

	go func() {
		defer s.workerWG.Done()
		flushTicker := time.NewTicker(analyticsFlushInterval)
		gcTicker := time.NewTicker(casGCInterval)
		defer flushTicker.Stop()
		defer gcTicker.Stop()

		for {
			select {
			case <-workerCtx.Done():
				return
			case <-flushTicker.C:
				if err := s.FlushAnalytics(); err != nil {
					log.Printf("toolbay analytics flush error: %v", err)
				}
			case <-gcTicker.C:
				if res, err := s.RunCASGC(casGCMinAge); err != nil {
					log.Printf("toolbay CAS GC error: %v", err)
				} else if res.Deleted > 0 {
					log.Printf("toolbay CAS GC reclaimed %d bytes (%d blobs)", res.ReclaimedBytes, res.Deleted)
				}
				if pruned, err := s.PruneAuxLogs(auxLogsRetention, auxLogsMaxRows); err != nil {
					log.Printf("toolbay aux _logs prune error: %v", err)
				} else if pruned > 0 {
					log.Printf("toolbay aux _logs pruned %d rows", pruned)
				}
			}
		}
	}()
}

// StopBackgroundWorkers stops background tickers and performs a final analytics flush.
func (s *OpsWebhookService) StopBackgroundWorkers() {
	s.workerMu.Lock()
	cancel := s.workerCancel
	s.workerCancel = nil
	s.workerMu.Unlock()

	if cancel != nil {
		cancel()
	}
	s.workerWG.Wait()
	_ = s.FlushAnalytics()
}
