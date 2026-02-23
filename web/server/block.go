package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
)

func handleAnalyzeBlock(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(256 << 20); err != nil {
		writeErr(w, 400, "Invalid multipart form")
		return
	}

	blkF, blkH, err := r.FormFile("blk_file")
	if err != nil {
		writeErr(w, 400, "Missing blk_file")
		return
	}
	defer blkF.Close()

	revF, revH, err := r.FormFile("rev_file")
	if err != nil {
		writeErr(w, 400, "Missing rev_file")
		return
	}
	defer revF.Close()

	xorF, xorH, err := r.FormFile("xor_file")
	if err != nil {
		writeErr(w, 400, "Missing xor_file")
		return
	}
	defer xorF.Close()

	tmpDir, err := os.MkdirTemp(filepath.Join("web", "tmp"), "block-*")
	if err != nil {
		writeErr(w, 500, "Failed to create temp dir")
		return
	}
	// Clean up the entire temp directory (uploaded files) after the handler returns.
	defer os.RemoveAll(tmpDir)

	blkPath := filepath.Join(tmpDir, blkH.Filename)
	revPath := filepath.Join(tmpDir, revH.Filename)
	xorPath := filepath.Join(tmpDir, xorH.Filename)

	if err := saveUpload(blkPath, blkF); err != nil {
		writeErr(w, 500, "Failed saving blk")
		return
	}
	if err := saveUpload(revPath, revF); err != nil {
		writeErr(w, 500, "Failed saving rev")
		return
	}
	if err := saveUpload(xorPath, xorF); err != nil {
		writeErr(w, 500, "Failed saving xor")
		return
	}

	_, runErr := runAnalyzer("--block", blkPath, revPath, xorPath)
	if runErr != nil {
		writeErr(w, 400, runErr.Error())
		return
	}

	outDir := "out"
	entries, err := os.ReadDir(outDir)
	if err != nil {
		writeErr(w, 500, "Block analyzed, but cannot read out/ directory")
		return
	}

	var newest string
	var newestInfo os.FileInfo
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if newest == "" || info.ModTime().After(newestInfo.ModTime()) {
			newest = filepath.Join(outDir, e.Name())
			newestInfo = info
		}
	}

	if newest == "" {
		writeErr(w, 500, "Block analyzed but no JSON report found in out/")
		return
	}

	b, err := os.ReadFile(newest)
	if err != nil {
		writeErr(w, 500, "Failed reading block report")
		return
	}
	// Clean up the report file from out/ after reading it — it was only needed to
	// pass results back from the analyzer subprocess.
	defer os.Remove(newest)

	var tmp map[string]any
	if err := json.Unmarshal(b, &tmp); err != nil {
		writeErr(w, 500, "Block report is not valid JSON")
		return
	}

	// Cap only the "transactions" field to first 10 items
	if txsRaw, ok := tmp["transactions"]; ok {
		if txs, ok := txsRaw.([]any); ok && len(txs) > 10 {
			tmp["transactions"] = txs[:10]
		}
	}

	writeJSON(w, 200, map[string]any{
		"ok":    true,
		"block": tmp,
	})
}
