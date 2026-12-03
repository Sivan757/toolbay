package cas

import (
	"archive/zip"
	"bytes"
	"testing"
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
