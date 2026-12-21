package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

//go:embed static
var staticFiles embed.FS

var (
	systemSnapshot    = snapshot[*SystemStats]{interval: 5 * time.Second, collect: collectSystem}
	containerSnapshot = snapshot[[]ContainerStat]{interval: 5 * time.Second, collect: collectContainers}
	volumeSnapshot    = snapshot[[]VolumeStat]{interval: time.Minute, collect: collectVolumes}
	errorSnapshot     = snapshot[ErrorScan]{interval: 30 * time.Second, collect: collectErrors}
	r2BackupSnapshot  = snapshot[*BackupStatus]{interval: 30 * time.Second, collect: func() (*BackupStatus, error) {
		return collectBackupStatus(backupLogPath)
	}}
	s3BackupSnapshot = snapshot[*BackupStatus]{interval: 30 * time.Second, collect: func() (*BackupStatus, error) {
		return collectBackupStatus(s3BackupLogPath)
	}}
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "9090"
	}

	sub, err := fs.Sub(staticFiles, "static")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(sub)))
	mux.HandleFunc("/api/system", handleSystem)
	mux.HandleFunc("/api/containers", handleContainers)
	mux.HandleFunc("/api/volumes", handleVolumes)
	mux.HandleFunc("/api/logs/", handleLogs)
	mux.HandleFunc("/api/errors", handleErrors)
	mux.HandleFunc("/api/backup", handleBackup)
	mux.HandleFunc("/api/backup/logs", handleBackupLogs)
	mux.HandleFunc("/api/backup/s3", handleS3Backup)
	mux.HandleFunc("/api/backup/s3/logs", handleS3BackupLogs)

	log.Printf("monitor listening on :%s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}

func handleSystem(w http.ResponseWriter, r *http.Request) {
	if stats, ok := snapshotResponse(w, r, &systemSnapshot); ok {
		respond(w, stats)
	}
}

func handleContainers(w http.ResponseWriter, r *http.Request) {
	if list, ok := snapshotResponse(w, r, &containerSnapshot); ok {
		respond(w, list)
	}
}

func handleVolumes(w http.ResponseWriter, r *http.Request) {
	if list, ok := snapshotResponse(w, r, &volumeSnapshot); ok {
		respond(w, list)
	}
}

func handleErrors(w http.ResponseWriter, r *http.Request) {
	scan, ok := snapshotResponse(w, r, &errorSnapshot)
	if !ok {
		return
	}
	if r.URL.Query().Get("details") == "1" {
		respond(w, scan)
	} else if len(scan.Unavailable) > 0 {
		jsonError(w, http.StatusServiceUnavailable, fmt.Errorf("log scan incomplete for %d containers", len(scan.Unavailable)))
	} else {
		respond(w, scan.Lines)
	}
}

func handleLogs(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/logs/")
	if id == "" {
		jsonError(w, http.StatusBadRequest, fmt.Errorf("missing container id"))
		return
	}
	lines, err := fetchLogs(r.Context(), id, 300)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err)
		return
	}
	respond(w, map[string]any{"logs": lines})
}

func handleBackup(w http.ResponseWriter, r *http.Request) {
	if status, ok := snapshotResponse(w, r, &r2BackupSnapshot); ok {
		respond(w, status.withInterval(r2BackupInterval))
	}
}

func handleBackupLogs(w http.ResponseWriter, r *http.Request) {
	lines, err := collectBackupLogs(backupLogPath, 200)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err)
		return
	}
	respond(w, map[string]any{"logs": lines})
}

func handleS3Backup(w http.ResponseWriter, r *http.Request) {
	if status, ok := snapshotResponse(w, r, &s3BackupSnapshot); ok {
		respond(w, status.withInterval(s3BackupInterval))
	}
}

func handleS3BackupLogs(w http.ResponseWriter, r *http.Request) {
	lines, err := collectBackupLogs(s3BackupLogPath, 200)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err)
		return
	}
	respond(w, map[string]any{"logs": lines})
}

func respond(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

// jsonError always responds with a JSON body so the frontend's r.json() never
// receives a plain-text string (which would cause "Unexpected token" errors).
func jsonError(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": fmt.Sprintf("%v", err)})
}
