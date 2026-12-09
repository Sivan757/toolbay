package cas

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPutAndDeduplicateHTML(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("new cas store: %v", err)
	}

	res1, err := store.IngestHTML([]byte("<h1>hello</h1>"))
	if err != nil {
		t.Fatalf("ingest html 1: %v", err)
	}
	res2, err := store.IngestHTML([]byte("<h1>hello</h1>"))
	if err != nil {
		t.Fatalf("ingest html 2: %v", err)
	}
	if res1.BundleHash != res2.BundleHash {
		t.Fatalf("expected identical bundle hashes, got %s vs %s", res1.BundleHash, res2.BundleHash)
	}
	got, err := store.GetBytes(res1.Manifest["index.html"].Hash)
	if err != nil || string(got) != "<h1>hello</h1>" {
		t.Fatalf("unexpected CAS bytes: %q, err=%v", string(got), err)
	}
}

func TestIngestZIPStripsWrapperAndRejectsTraversal(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("new cas store: %v", err)
	}

	// Valid wrapped dist/ bundle
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f1, _ := zw.Create("dist/index.html")
	_, _ = f1.Write([]byte("<html><body>ok</body></html>"))
	f2, _ := zw.Create("dist/app.js")
	_, _ = f2.Write([]byte("console.log(1)"))
	_ = zw.Close()

	res, err := store.IngestZIP(buf.Bytes())
	if err != nil {
		t.Fatalf("expected valid zip to succeed: %v", err)
	}
	if res.EntryFile != "index.html" {
		t.Fatalf("expected entry index.html, got %s", res.EntryFile)
	}
	if _, ok := res.Manifest["app.js"]; !ok {
		t.Fatalf("expected wrapper folder dist/ to be stripped, manifest=%+v", res.Manifest)
	}

	// Zip-slip traversal
	var bad bytes.Buffer
	zw2 := zip.NewWriter(&bad)
	fb, _ := zw2.Create("../../etc/passwd")
	_, _ = fb.Write([]byte("x"))
	_ = zw2.Close()

	if _, err := store.IngestZIP(bad.Bytes()); err == nil {
		t.Fatal("expected zip-slip path traversal to fail")
	}
}

func TestStatsAndSweepOrphans(t *testing.T) {
	root := t.TempDir()
	store, err := New(root)
	if err != nil {
		t.Fatalf("new cas store: %v", err)
	}

	emptyStats, err := store.Stats()
	if err != nil {
		t.Fatalf("empty stats: %v", err)
	}
	if emptyStats.BlobCount != 0 || emptyStats.TotalBytes != 0 {
		t.Fatalf("expected empty stats, got %+v", emptyStats)
	}

	refBytes := []byte("<html>referenced</html>")
	freshBytes := []byte("<html>fresh orphan</html>")
	staleBytes := []byte("<html>stale orphan blob with more bytes</html>")

	refHash, err := store.PutBytes(refBytes)
	if err != nil {
		t.Fatalf("put ref: %v", err)
	}
	freshHash, err := store.PutBytes(freshBytes)
	if err != nil {
		t.Fatalf("put fresh: %v", err)
	}
	staleHash, err := store.PutBytes(staleBytes)
	if err != nil {
		t.Fatalf("put stale: %v", err)
	}

	// Create a non-hash temp file in a shard dir; Stats and SweepOrphans must ignore/keep it.
	tmpPath := filepath.Join(root, refHash[:2], ".tmp-upload-in-progress")
	if err := os.WriteFile(tmpPath, []byte("partial"), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	// Backdate referenced and stale blobs by 2 hours; keep fresh blob recent.
	oldTime := time.Now().Add(-2 * time.Hour)
	for _, h := range []string{refHash, staleHash} {
		p := filepath.Join(root, h[:2], h)
		if err := os.Chtimes(p, oldTime, oldTime); err != nil {
			t.Fatalf("chtimes %s: %v", h, err)
		}
	}

	stats, err := store.Stats()
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	wantTotal := int64(len(refBytes) + len(freshBytes) + len(staleBytes))
	if stats.BlobCount != 3 || stats.TotalBytes != wantTotal {
		t.Fatalf("unexpected stats: got %+v, want count=3 bytes=%d", stats, wantTotal)
	}

	referenced := map[string]struct{}{
		refHash: {},
	}
	gcRes, err := store.SweepOrphans(referenced, 30*time.Minute)
	if err != nil {
		t.Fatalf("sweep orphans: %v", err)
	}
	wantRetained := int64(len(refBytes) + len(freshBytes))
	if gcRes.Scanned != 3 || gcRes.Deleted != 1 || gcRes.ReclaimedBytes != int64(len(staleBytes)) || gcRes.RetainedBytes != wantRetained {
		t.Fatalf("unexpected GCResult: %+v (want scanned=3 deleted=1 reclaimed=%d retained=%d)",
			gcRes, len(staleBytes), wantRetained)
	}

	// Referenced and fresh blobs remain readable; stale orphan is gone; temp file untouched.
	if got, err := store.GetBytes(refHash); err != nil || !bytes.Equal(got, refBytes) {
		t.Fatalf("referenced blob missing or corrupted: err=%v", err)
	}
	if got, err := store.GetBytes(freshHash); err != nil || !bytes.Equal(got, freshBytes) {
		t.Fatalf("fresh unreferenced blob should be kept within minAge: err=%v", err)
	}
	if _, err := store.GetBytes(staleHash); !os.IsNotExist(err) {
		t.Fatalf("expected stale orphan to be deleted, got err=%v", err)
	}
	if _, err := os.Stat(tmpPath); err != nil {
		t.Fatalf("expected non-hash temp file to remain untouched: %v", err)
	}

	afterStats, err := store.Stats()
	if err != nil {
		t.Fatalf("after stats: %v", err)
	}
	if afterStats.BlobCount != 2 || afterStats.TotalBytes != wantRetained {
		t.Fatalf("unexpected after stats: got %+v, want count=2 bytes=%d", afterStats, wantRetained)
	}

	// With minAge=0, the fresh unreferenced blob is also swept.
	gcRes2, err := store.SweepOrphans(referenced, 0)
	if err != nil {
		t.Fatalf("sweep orphans minAge=0: %v", err)
	}
	if gcRes2.Scanned != 2 || gcRes2.Deleted != 1 || gcRes2.ReclaimedBytes != int64(len(freshBytes)) || gcRes2.RetainedBytes != int64(len(refBytes)) {
		t.Fatalf("unexpected GCResult minAge=0: %+v", gcRes2)
	}
}
