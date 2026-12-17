package cas

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"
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

func TestStoreLRUCacheHitEvictionAndIsolation(t *testing.T) {
	root := t.TempDir()
	store, err := New(root)
	if err != nil {
		t.Fatalf("new cas store: %v", err)
	}

	// 1. PutBytes populates cache and isolates caller mutation; GetBytes isolates returned slice.
	input := []byte("hello-cas-lru-cache")
	origCopy := append([]byte(nil), input...)
	h, err := store.PutBytes(input)
	if err != nil {
		t.Fatalf("put bytes: %v", err)
	}
	input[0] = 'X' // mutate caller slice after PutBytes

	// Remove backing file to prove GetBytes hits the in-memory LRU cache.
	if err := os.Remove(filepath.Join(root, h[:2], h)); err != nil {
		t.Fatalf("remove backing blob: %v", err)
	}
	got1, err := store.GetBytes(h)
	if err != nil {
		t.Fatalf("expected cache hit after file removal, got err=%v", err)
	}
	if !bytes.Equal(got1, origCopy) {
		t.Fatalf("cache mutated by PutBytes caller: got %q want %q", got1, origCopy)
	}
	got1[0] = 'Y' // mutate returned slice

	got2, err := store.GetBytes(h)
	if err != nil {
		t.Fatalf("expected second cache hit, got err=%v", err)
	}
	if !bytes.Equal(got2, origCopy) {
		t.Fatalf("cache mutated by GetBytes caller: got %q want %q", got2, origCopy)
	}

	// 2. Objects > 2 MiB bypass cache.
	oversize := make([]byte, defaultCacheMaxObj+1)
	oversize[0] = 42
	oh, err := store.PutBytes(oversize)
	if err != nil {
		t.Fatalf("put oversize: %v", err)
	}
	if _, ok := store.cache.get(oh); ok {
		t.Fatal("expected object > 2 MiB to skip LRU cache")
	}

	// 3. Eviction when total cached bytes exceed 16 MiB; recent GetBytes promotes entry.
	chunkSize := 2 * 1024 * 1024
	hashes := make([]string, 0, 9)
	for i := 0; i < 8; i++ {
		buf := make([]byte, chunkSize)
		copy(buf, []byte(fmt.Sprintf("chunk-%d", i)))
		ch, putErr := store.PutBytes(buf)
		if putErr != nil {
			t.Fatalf("put chunk %d: %v", i, putErr)
		}
		hashes = append(hashes, ch)
	}
	// Touch hashes[0] so hashes[1] becomes the LRU victim when adding chunk 8.
	if _, err := store.GetBytes(hashes[0]); err != nil {
		t.Fatalf("touch hashes[0]: %v", err)
	}
	buf8 := make([]byte, chunkSize)
	copy(buf8, []byte("chunk-8"))
	h8, err := store.PutBytes(buf8)
	if err != nil {
		t.Fatalf("put chunk 8: %v", err)
	}
	if _, ok := store.cache.get(h8); !ok {
		t.Fatal("expected newly inserted chunk 8 in cache")
	}
	if _, ok := store.cache.get(hashes[0]); !ok {
		t.Fatal("expected recently accessed chunk 0 to remain in cache")
	}
	if _, ok := store.cache.get(hashes[1]); ok {
		t.Fatal("expected LRU chunk 1 (and/or older small item) to be evicted")
	}
	// Evicted entry still reads cleanly from disk and repopulates cache.
	gotEvicted, err := store.GetBytes(hashes[1])
	if err != nil || !bytes.HasPrefix(gotEvicted, []byte("chunk-1")) {
		t.Fatalf("expected evicted entry to read from disk, err=%v", err)
	}
}

func TestStoreLRUCacheConcurrent(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("new cas store: %v", err)
	}
	hashes := make([]string, 12)
	for i := range hashes {
		data := []byte(fmt.Sprintf("concurrent-payload-%d", i))
		h, putErr := store.PutBytes(data)
		if putErr != nil {
			t.Fatalf("put %d: %v", i, putErr)
		}
		hashes[i] = h
	}

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for iter := 0; iter < 50; iter++ {
				idx := (id + iter) % len(hashes)
				b, getErr := store.GetBytes(hashes[idx])
				if getErr != nil {
					t.Errorf("GetBytes err: %v", getErr)
					return
				}
				if len(b) == 0 {
					t.Errorf("empty bytes for %s", hashes[idx])
					return
				}
				b[0] ^= 0xff // mutate returned copy concurrently
				_, _ = store.PutBytes([]byte(fmt.Sprintf("extra-%d-%d", id, iter)))
			}
		}(g)
	}
	wg.Wait()
}

func TestStoreExportZIPRoundTrip(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("new cas store: %v", err)
	}

	// 1. Single-HTML manifest exports into a valid ZIP containing index.html.
	rawHTML := []byte("<!doctype html><html><body><h1>Meal App</h1></body></html>")
	htmlIngest, err := store.IngestHTML(rawHTML)
	if err != nil {
		t.Fatalf("IngestHTML: %v", err)
	}
	singleZip, err := store.ExportZIP(htmlIngest.Manifest)
	if err != nil {
		t.Fatalf("ExportZIP single HTML: %v", err)
	}
	reIngestSingle, err := store.IngestZIP(singleZip)
	if err != nil {
		t.Fatalf("IngestZIP single round-trip: %v", err)
	}
	if reIngestSingle.BundleHash != htmlIngest.BundleHash {
		t.Fatalf("single HTML round-trip bundle hash mismatch: got %s want %s", reIngestSingle.BundleHash, htmlIngest.BundleHash)
	}
	gotHTML, err := store.GetBytes(reIngestSingle.Manifest["index.html"].Hash)
	if err != nil || !bytes.Equal(gotHTML, rawHTML) {
		t.Fatalf("single HTML bytes mismatch: got %q err=%v", string(gotHTML), err)
	}

	// 2. Multi-file nested ZIP bundle round-trip preserves paths, bytes, and bundle hash.
	var srcBuf bytes.Buffer
	zw := zip.NewWriter(&srcBuf)
	files := map[string]string{
		"dist/index.html":    "<html><script src=\"assets/app.js\"></script></html>",
		"dist/assets/app.js": "console.log('toolbay');",
		"dist/styles/main.css": "body { color: #171615; }",
	}
	for name, content := range files {
		w, cErr := zw.Create(name)
		if cErr != nil {
			t.Fatalf("create zip entry %s: %v", name, cErr)
		}
		if _, wErr := w.Write([]byte(content)); wErr != nil {
			t.Fatalf("write zip entry %s: %v", name, wErr)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close source zip: %v", err)
	}

	multiIngest, err := store.IngestZIP(srcBuf.Bytes())
	if err != nil {
		t.Fatalf("IngestZIP multi: %v", err)
	}
	exportedZip, err := store.ExportZIP(multiIngest.Manifest)
	if err != nil {
		t.Fatalf("ExportZIP multi: %v", err)
	}
	reIngestMulti, err := store.IngestZIP(exportedZip)
	if err != nil {
		t.Fatalf("IngestZIP multi round-trip: %v", err)
	}
	if reIngestMulti.BundleHash != multiIngest.BundleHash {
		t.Fatalf("multi round-trip hash mismatch: got %s want %s", reIngestMulti.BundleHash, multiIngest.BundleHash)
	}
	for _, rel := range []string{"index.html", "assets/app.js", "styles/main.css"} {
		entry, ok := reIngestMulti.Manifest[rel]
		if !ok {
			t.Fatalf("missing %s after round-trip", rel)
		}
		got, gErr := store.GetBytes(entry.Hash)
		if gErr != nil || string(got) != files["dist/"+rel] {
			t.Fatalf("mismatch for %s: got %q err=%v", rel, string(got), gErr)
		}
	}

	// 3. Path traversal keys in manifest are rejected cleanly.
	if _, err := store.ExportZIP(map[string]FileEntry{
		"../evil.txt": {Hash: htmlIngest.Manifest["index.html"].Hash, Size: int64(len(rawHTML))},
	}); err == nil {
		t.Fatal("expected traversal key in manifest to fail ExportZIP")
	}
}
