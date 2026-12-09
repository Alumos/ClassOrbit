package main

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

// Windows resolves MIME types through the registry, where some machines map
// .js to text/plain and browsers then refuse to run the module scripts.
func registerStaticMIMETypes() {
	for ext, contentType := range map[string]string{
		".css":   "text/css; charset=utf-8",
		".html":  "text/html; charset=utf-8",
		".js":    "text/javascript; charset=utf-8",
		".json":  "application/json",
		".mjs":   "text/javascript; charset=utf-8",
		".svg":   "image/svg+xml",
		".wasm":  "application/wasm",
		".webp":  "image/webp",
		".woff2": "font/woff2",
	} {
		_ = mime.AddExtensionType(ext, contentType)
	}
}

// gzipAssets compresses each fingerprinted asset once and keeps it in memory:
// a whole class loading the app at the start of a lesson then costs a few
// hundred kilobytes per student instead of the full uncompressed bundle.
type gzipAssets struct {
	fsys  fs.FS
	mu    sync.Mutex
	cache map[string][]byte // nil entry: not worth compressing
}

func newGzipAssets(fsys fs.FS) *gzipAssets {
	return &gzipAssets{fsys: fsys, cache: map[string][]byte{}}
}

func (g *gzipAssets) serve(w http.ResponseWriter, r *http.Request, name string) bool {
	if g == nil || g.fsys == nil || r.Header.Get("Range") != "" || !acceptsGzip(r) {
		return false
	}
	switch path.Ext(name) {
	case ".js", ".mjs", ".css", ".html", ".svg", ".json":
	default:
		return false
	}
	data := g.compressed(name)
	if data == nil {
		return false
	}
	header := w.Header()
	header.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
	header.Set("Content-Encoding", "gzip")
	header.Add("Vary", "Accept-Encoding")
	header.Set("Content-Length", strconv.Itoa(len(data)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
	return true
}

func (g *gzipAssets) compressed(name string) []byte {
	g.mu.Lock()
	defer g.mu.Unlock()
	if data, ok := g.cache[name]; ok {
		return data
	}
	raw, err := fs.ReadFile(g.fsys, name)
	if err != nil {
		return nil
	}
	var buffer bytes.Buffer
	writer, _ := gzip.NewWriterLevel(&buffer, gzip.BestCompression)
	_, _ = writer.Write(raw)
	if writer.Close() != nil || buffer.Len() >= len(raw)*9/10 {
		g.cache[name] = nil
		return nil
	}
	g.cache[name] = buffer.Bytes()
	return g.cache[name]
}

func acceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		coding, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(coding), "gzip") {
			continue
		}
		if value, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			q, err := strconv.ParseFloat(value, 64)
			return err == nil && q > 0
		}
		return true
	}
	return false
}
