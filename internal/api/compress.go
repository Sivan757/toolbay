package api

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

const minGzipBytes = 512

var gzipWriterPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, 5)
		return w
	},
}

func gzipBytes(src []byte) []byte {
	var buf bytes.Buffer
	gz := gzipWriterPool.Get().(*gzip.Writer)
	gz.Reset(&buf)
	_, _ = gz.Write(src)
	_ = gz.Close()
	gz.Reset(io.Discard)
	gzipWriterPool.Put(gz)
	return buf.Bytes()
}

// gzipBytesLevel compresses src at a specific gzip level for cached pre-compressed responses.
func gzipBytesLevel(src []byte, level int) []byte {
	var buf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&buf, level)
	if err != nil {
		return gzipBytes(src)
	}
	_, _ = gz.Write(src)
	_ = gz.Close()
	return buf.Bytes()
}

func acceptsEncoding(r *http.Request, target string) bool {
	if r == nil {
		return false
	}
	header := r.Header.Get("Accept-Encoding")
	if header == "" {
		return false
	}
	for _, part := range strings.Split(header, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		name := item
		qZero := false
		if semi := strings.IndexByte(item, ';'); semi != -1 {
			name = strings.TrimSpace(item[:semi])
			params := strings.TrimSpace(item[semi+1:])
			for _, p := range strings.Split(params, ";") {
				kv := strings.SplitN(strings.TrimSpace(p), "=", 2)
				if len(kv) == 2 && strings.EqualFold(strings.TrimSpace(kv[0]), "q") {
					if qVal, err := strconv.ParseFloat(strings.TrimSpace(kv[1]), 64); err == nil && qVal <= 0 {
						qZero = true
					}
				}
			}
		}
		if !qZero && strings.EqualFold(name, target) {
			return true
		}
	}
	return false
}

// MatchesETag reports whether an If-None-Match header matches etag (supporting weak/strong tags and *).
func MatchesETag(ifNoneMatch, etag string) bool {
	raw := strings.TrimSpace(ifNoneMatch)
	if raw == "" || etag == "" {
		return false
	}
	if raw == "*" {
		return true
	}
	normTarget := strings.TrimPrefix(strings.TrimSpace(etag), "W/")
	for _, part := range strings.Split(raw, ",") {
		cand := strings.TrimPrefix(strings.TrimSpace(part), "W/")
		if cand == normTarget {
			return true
		}
	}
	return false
}

func addVaryHeader(h http.Header, value string) {
	for _, existing := range h.Values("Vary") {
		for _, part := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(part), value) {
				return
			}
		}
	}
	h.Add("Vary", value)
}

func setHeaderIfEmpty(h http.Header, key, value string) {
	if h.Get(key) == "" {
		h.Set(key, value)
	}
}

func staticContentTypeForPath(p string) string {
	ext := strings.ToLower(path.Ext(p))
	switch ext {
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".webmanifest":
		return "application/manifest+json; charset=utf-8"
	case ".svg":
		return "image/svg+xml; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".wasm":
		return "application/wasm"
	}
	if ctype := mime.TypeByExtension(ext); ctype != "" {
		return ctype
	}
	return "application/octet-stream"
}

// ServePrecompressedStatic serves pre-compressed .br or .gz static assets from fsys when accepted.
func ServePrecompressedStatic(fsys fs.FS, cleanPath string, w http.ResponseWriter, r *http.Request) bool {
	if fsys == nil || r == nil {
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	p := strings.TrimPrefix(path.Clean("/"+cleanPath), "/")
	if !strings.HasPrefix(p, "assets/") && p != "manifest.webmanifest" && p != "sw.js" {
		return false
	}

	var (
		enc        string
		compressed []byte
	)
	if acceptsEncoding(r, "br") {
		if data, err := fs.ReadFile(fsys, p+".br"); err == nil {
			enc = "br"
			compressed = data
		}
	}
	if compressed == nil && acceptsEncoding(r, "gzip") {
		if data, err := fs.ReadFile(fsys, p+".gz"); err == nil {
			enc = "gzip"
			compressed = data
		}
	}
	if compressed == nil {
		return false
	}

	h := w.Header()
	h.Set("Content-Type", staticContentTypeForPath(p))
	h.Set("Content-Encoding", enc)
	addVaryHeader(h, "Accept-Encoding")
	if strings.HasPrefix(p, "assets/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else if p == "sw.js" {
		h.Set("Cache-Control", "no-cache, no-store, must-revalidate")
		h.Set("Service-Worker-Allowed", "/")
	} else if p == "manifest.webmanifest" {
		h.Set("Cache-Control", "public, max-age=3600")
	}

	etag := fmt.Sprintf(`"%s-%s"`, computeSDKHash(compressed), enc)
	h.Set("ETag", etag)
	if MatchesETag(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return true
	}

	h.Set("Content-Length", strconv.Itoa(len(compressed)))
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return true
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(compressed)
	return true
}

func isCompressibleContentType(ct string) bool {
	if ct == "" {
		return false
	}
	mediaType := strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	if strings.HasPrefix(mediaType, "text/") && mediaType != "text/event-stream" {
		return true
	}
	switch mediaType {
	case "application/javascript",
		"application/x-javascript",
		"application/json",
		"application/manifest+json",
		"application/wasm",
		"application/xml",
		"application/xhtml+xml",
		"image/svg+xml":
		return true
	default:
		return strings.HasSuffix(mediaType, "+json") || strings.HasSuffix(mediaType, "+xml")
	}
}

func isStreamingContentType(ct string) bool {
	mediaType := strings.ToLower(strings.TrimSpace(strings.SplitN(ct, ";", 2)[0]))
	return mediaType == "text/event-stream"
}

type gzipResponseWriter struct {
	w           http.ResponseWriter
	buf         bytes.Buffer
	status      int
	wroteHeader bool
	passthrough bool
}

func (g *gzipResponseWriter) Header() http.Header {
	return g.w.Header()
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	if g.passthrough {
		g.w.WriteHeader(code)
		return
	}
	if g.wroteHeader {
		return
	}
	g.status = code
	g.wroteHeader = true
}

func (g *gzipResponseWriter) switchToPassthrough() {
	if g.passthrough {
		return
	}
	g.passthrough = true
	if !g.wroteHeader {
		g.status = http.StatusOK
		g.wroteHeader = true
	}
	g.w.WriteHeader(g.status)
	if g.buf.Len() > 0 {
		_, _ = g.w.Write(g.buf.Bytes())
		g.buf.Reset()
	}
}

func (g *gzipResponseWriter) Write(p []byte) (int, error) {
	if g.passthrough {
		return g.w.Write(p)
	}
	if !g.wroteHeader {
		g.status = http.StatusOK
		g.wroteHeader = true
	}
	if g.status < 200 || g.status == http.StatusNoContent || g.status == http.StatusNotModified ||
		g.w.Header().Get("Content-Encoding") != "" ||
		isStreamingContentType(g.w.Header().Get("Content-Type")) {
		g.switchToPassthrough()
		return g.w.Write(p)
	}
	return g.buf.Write(p)
}

func (g *gzipResponseWriter) Flush() {
	g.switchToPassthrough()
	if fl, ok := g.w.(http.Flusher); ok {
		fl.Flush()
	}
}

func (g *gzipResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := g.w.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijacker not supported")
	}
	return hj.Hijack()
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.w
}

func (g *gzipResponseWriter) finish() {
	if g.passthrough {
		return
	}
	if !g.wroteHeader {
		return
	}
	h := g.w.Header()
	body := g.buf.Bytes()
	if g.status < 200 || g.status == http.StatusNoContent || g.status == http.StatusNotModified ||
		h.Get("Content-Encoding") != "" || len(body) < minGzipBytes {
		g.w.WriteHeader(g.status)
		if len(body) > 0 {
			_, _ = g.w.Write(body)
		}
		return
	}
	ct := h.Get("Content-Type")
	if ct == "" {
		ct = http.DetectContentType(body)
		h.Set("Content-Type", ct)
	}
	if !isCompressibleContentType(ct) {
		g.w.WriteHeader(g.status)
		if len(body) > 0 {
			_, _ = g.w.Write(body)
		}
		return
	}

	h.Del("Content-Length")
	h.Set("Content-Encoding", "gzip")
	addVaryHeader(h, "Accept-Encoding")
	g.w.WriteHeader(g.status)

	gz := gzipWriterPool.Get().(*gzip.Writer)
	gz.Reset(g.w)
	_, _ = gz.Write(body)
	_ = gz.Close()
	gz.Reset(io.Discard)
	gzipWriterPool.Put(gz)
}

// GzipMiddleware compresses eligible HTTP responses >= 512 bytes with a pooled gzip writer.
func GzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r == nil || next == nil {
			return
		}
		if r.Method == http.MethodHead ||
			!acceptsEncoding(r, "gzip") ||
			strings.HasPrefix(r.URL.Path, "/downloads/") ||
			strings.HasPrefix(r.URL.Path, "/_blobs/") ||
			strings.HasPrefix(r.URL.Path, "/_fn/") ||
			strings.EqualFold(r.Header.Get("Upgrade"), "websocket") ||
			strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/event-stream") {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipResponseWriter{w: w}
		defer gw.finish()
		next.ServeHTTP(gw, r)
	})
}
