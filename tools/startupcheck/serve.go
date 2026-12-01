package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type serveInfo struct {
	URL string `json:"url"`
}

// newBundleHandler serves files from root. Every lookup goes through os.Root, so a request path or a symlink inside the bundle cannot reach a file outside it.
func newBundleHandler(root *os.Root) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		reqPath := path.Clean("/" + r.URL.Path)
		if reqPath == "/" {
			reqPath = "/index.html"
		}
		rel := strings.TrimPrefix(reqPath, "/")
		info, err := root.Stat(rel)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}

		contentType := contentTypeFor(rel)
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Vary", "Accept-Encoding")

		servePath := rel
		ae := r.Header.Get("Accept-Encoding")
		if acceptsEncoding(ae, "br") {
			if st, err := root.Stat(rel + ".br"); err == nil && !st.IsDir() {
				servePath = rel + ".br"
				w.Header().Set("Content-Encoding", "br")
			}
		}
		if servePath == rel && acceptsEncoding(ae, "gzip") {
			if st, err := root.Stat(rel + ".gz"); err == nil && !st.IsDir() {
				servePath = rel + ".gz"
				w.Header().Set("Content-Encoding", "gzip")
			}
		}

		f, err := root.Open(servePath)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		http.ServeContent(w, r, path.Base(rel), st.ModTime(), f)
	})
}

func contentTypeFor(file string) string {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".wasm":
		return "application/wasm"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".json", ".webmanifest":
		return "application/json; charset=utf-8"
	default:
		if ct := mime.TypeByExtension(filepath.Ext(file)); ct != "" {
			return ct
		}
		return "application/octet-stream"
	}
}

func acceptsEncoding(header, encoding string) bool {
	for _, token := range strings.Split(header, ",") {
		name, _, _ := strings.Cut(strings.TrimSpace(token), ";")
		if strings.EqualFold(strings.TrimSpace(name), encoding) {
			return true
		}
	}
	return false
}

func serveBundle(ctx context.Context, dir string) error {
	st, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("stat %s: %w", dir, err)
	}
	if !st.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	defer root.Close()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()

	srv := &http.Server{Handler: newBundleHandler(root)}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()

	payload, err := json.Marshal(serveInfo{URL: "http://" + ln.Addr().String() + "/"})
	if err != nil {
		return err
	}
	fmt.Println(string(payload))

	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
		return err
	}
	return nil
}
