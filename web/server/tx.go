package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
)

type txReq struct {
	FixtureJSON string `json:"fixture_json"`
}

func handleAnalyzeTx(w http.ResponseWriter, r *http.Request) {
	var req txReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "Invalid JSON body")
		return
	}
	if req.FixtureJSON == "" {
		writeErr(w, 400, "Please provide fixture_json (the full fixture JSON text)")
		return
	}

	tmpDir := filepath.Join("web", "tmp")
	_ = os.MkdirAll(tmpDir, 0o755)

	fixturePath := filepath.Join(tmpDir, "fixture.json")
	if err := os.WriteFile(fixturePath, []byte(req.FixtureJSON), 0o644); err != nil {
		writeErr(w, 500, "Failed to write fixture file")
		return
	}
	// Clean up the fixture file after the handler returns, regardless of outcome.
	defer os.Remove(fixturePath)

	out, err := runAnalyzer(fixturePath)
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(400)
		w.Write(out)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(200)
	w.Write(out)
}
