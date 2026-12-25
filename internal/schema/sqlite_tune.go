package schema

import (
	"fmt"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
)

// SQLiteDSNPragmas matches PocketBase's DefaultDBConnect settings with enlarged cache_size (64 MiB)
// and memory-mapped I/O (256 MiB) applied to every connection opened by the pool.
const SQLiteDSNPragmas = "?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=journal_size_limit(200000000)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=temp_store(MEMORY)&_pragma=cache_size(-65536)&_pragma=mmap_size(268435456)&_defensive=1"

// DBConnect opens a SQLite database with ToolBay's tuned per-connection PRAGMAs.
// Pass as pocketbase.Config.DBConnect so every connection in the reader/writer pools is configured.
func DBConnect(dbPath string) (*dbx.DB, error) {
	return dbx.Open("sqlite", dbPath+SQLiteDSNPragmas)
}

// sqliteRuntimePragmas configures SQLite connections for low-latency reads and predictable write concurrency.
// Used by TuneSQLite for apps initialized without DBConnect (e.g., PocketBase test apps).
var sqliteRuntimePragmas = []string{
	"PRAGMA busy_timeout = 10000",
	"PRAGMA synchronous = NORMAL",
	"PRAGMA cache_size = -65536",
	"PRAGMA mmap_size = 268435456",
	"PRAGMA temp_store = MEMORY",
}

// TuneSQLite applies runtime SQLite PRAGMAs to PocketBase's data DB pools.
func TuneSQLite(app core.App) error {
	if app == nil {
		return nil
	}
	pools := make([]struct {
		name string
		db   dbx.Builder
	}, 0, 2)
	if db := app.DB(); db != nil {
		pools = append(pools, struct {
			name string
			db   dbx.Builder
		}{name: "concurrent", db: db})
	}
	if db := app.NonconcurrentDB(); db != nil {
		pools = append(pools, struct {
			name string
			db   dbx.Builder
		}{name: "nonconcurrent", db: db})
	}
	for _, pool := range pools {
		for _, stmt := range sqliteRuntimePragmas {
			if _, err := pool.db.NewQuery(stmt).Execute(); err != nil {
				return fmt.Errorf("sqlite tune (%s) %q: %w", pool.name, stmt, err)
			}
		}
	}
	return nil
}
