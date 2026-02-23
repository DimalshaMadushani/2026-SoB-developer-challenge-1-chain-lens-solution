package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{
		"ok": false,
		"error": map[string]any{
			"code":    "WEB_ERROR",
			"message": msg,
		},
	})
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	mux := http.NewServeMux()

	// --- API routes ---
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /api/analyze/tx", handleAnalyzeTx)
	mux.HandleFunc("POST /api/analyze/block", handleAnalyzeBlock)

	uiDir := filepath.Join("web", "ui", "dist")
	if st, err := os.Stat(uiDir); err == nil && st.IsDir() {
		fileServer := http.FileServer(http.Dir(uiDir))

		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}

			reqPath := filepath.Clean(r.URL.Path)
			if reqPath == "." {
				reqPath = "/"
			}
			full := filepath.Join(uiDir, reqPath)

			if info, err := os.Stat(full); err == nil && !info.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}

			http.ServeFile(w, r, filepath.Join(uiDir, "index.html"))
		})
	} else {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("UI not built. Run: (cd web/ui && npm install && npm run build)\n"))
		})
	}

	// Bind to loopback only 
	addr := "127.0.0.1:" + port

	srv := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	_ = srv.ListenAndServe()
}

func runAnalyzer(args ...string) ([]byte, error) {
	// Build once into web/tmp/analyzer(.exe)
	outDir := filepath.Join("web", "tmp")
	_ = os.MkdirAll(outDir, 0o755)

	bin := filepath.Join(outDir, "chain_lens_analyzer")
	if isWindows() {
		bin += ".exe"
	}

	// Build if missing
	if _, err := os.Stat(bin); err != nil {
		cmd := exec.Command("go", "build", "-o", bin, "./chain_lens")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("failed to build analyzer: %w", err)
		}
	}

	cmd := exec.Command(bin, args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	out := stdout.Bytes()
	if len(out) == 0 {
		out = stderr.Bytes()
	}
	if err != nil {
		return out, fmt.Errorf("analyzer failed: %s", string(out))
	}
	return out, nil
}

func isWindows() bool {
	return os.PathSeparator == '\\'
}

func saveUpload(dst string, f multipart.File) error {
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, f)
	return err
}