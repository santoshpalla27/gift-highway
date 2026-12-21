package main

import (
	"bufio"
	"log"
	"os"
	"regexp"
	"strings"
	"time"
)

// Primary log paths (written by backup scripts when running as root via cron).
// The scripts fall back to /tmp/ when the /var/log/ path cannot be created, so
// resolveLogPath() checks both and returns whichever has real content.
const backupLogPath = "/var/log/app-backup.log"
const s3BackupLogPath = "/var/log/app-backup-s3.log"

// fallback paths used by the backup scripts when /var/log/ is unavailable
var backupLogFallbacks = map[string]string{
	backupLogPath:   "/tmp/app-backup.log",
	s3BackupLogPath: "/tmp/app-backup-s3.log",
}

var logTsRe = regexp.MustCompile(`^\[(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z)\]`)

var (
	r2BackupInterval = backupInterval("MONITOR_R2_BACKUP_INTERVAL")
	s3BackupInterval = backupInterval("MONITOR_S3_BACKUP_INTERVAL")
)

func backupInterval(name string) time.Duration {
	const daily = 24 * time.Hour
	if value := os.Getenv(name); value != "" {
		if duration, err := time.ParseDuration(value); err == nil && duration >= time.Second {
			return duration
		}
		log.Printf("invalid %s, using %s", name, daily)
	}
	return daily
}

type BackupStatus struct {
	Status      string `json:"status"`        // Off-site upload status.
	LastRun     int64  `json:"last_run"`      // Unix time of the last attempt.
	LastOK      int64  `json:"last_ok"`       // Unix time of the last successful upload.
	LocalStatus string `json:"local_status"`  // Local dump status.
	LastLocalOK int64  `json:"last_local_ok"` // Unix time of the last completed dump.
	LogPath     string `json:"log_path"`
	Interval    int64  `json:"interval_seconds"`
	NextDue     int64  `json:"next_due"`
}

func (s BackupStatus) withInterval(interval time.Duration) BackupStatus {
	s.Interval = int64(interval / time.Second)
	if s.LastOK > 0 {
		s.NextDue = s.LastOK + s.Interval
	}
	return s
}

// resolveLogPath returns the best available log file path.
// It prefers the primary path; if that file is missing or empty it tries the
// /tmp/ fallback that the backup script uses when running without full root
// access to /var/log/.
func resolveLogPath(primary string) string {
	if info, err := os.Stat(primary); err == nil && info.Size() > 0 {
		return primary
	}
	if fallback, ok := backupLogFallbacks[primary]; ok {
		if info, err := os.Stat(fallback); err == nil && info.Size() > 0 {
			return fallback
		}
	}
	// Return primary so callers get a clear "not found" message rather than
	// silently returning nothing.
	return primary
}

func collectBackupLogs(logPath string, n int) ([]string, error) {
	resolved := resolveLogPath(logPath)
	f, err := os.Open(resolved)
	if os.IsNotExist(err) {
		return []string{"(backup log not found — no backup has run yet)"}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines, nil
}

func collectBackupStatus(logPath string) (*BackupStatus, error) {
	resolved := resolveLogPath(logPath)
	out := &BackupStatus{Status: "never", LocalStatus: "never", LogPath: resolved}
	f, err := os.Open(resolved)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		m := logTsRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		t, err := time.Parse("2006-01-02T15:04:05Z", m[1])
		if err != nil {
			continue
		}
		message := strings.TrimSpace(line[len(m[0]):])
		switch {
		case message == "Starting backup" || message == "Starting S3 backup":
			out.LastRun = t.Unix()
			out.LocalStatus = "running"
			out.Status = "waiting"
		case strings.HasPrefix(message, "Local backup verified:") || strings.HasPrefix(message, "Dump complete:"):
			out.LastLocalOK = t.Unix()
			out.LocalStatus = "ok"
			out.Status = "running"
		case strings.HasPrefix(message, "ERROR: Local backup failed:"),
			strings.HasPrefix(message, "ERROR: pg_dump or gzip failed"),
			strings.HasPrefix(message, "ERROR: Dump is only"):
			out.LocalStatus = "failed"
			out.Status = "skipped"
		case strings.HasPrefix(message, "Uploaded to R2:") || strings.HasPrefix(message, "Uploaded to S3:"):
			out.LastOK = t.Unix()
			out.Status = "ok"
		case strings.HasPrefix(message, "ERROR: R2 upload failed"), strings.HasPrefix(message, "WARNING: R2 upload failed"),
			strings.HasPrefix(message, "ERROR: S3 upload failed"), strings.HasPrefix(message, "WARNING: S3 upload failed"):
			out.Status = "failed"
		case strings.HasPrefix(message, "INFO: R2 upload skipped"), strings.HasPrefix(message, "INFO: S3 upload skipped"),
			strings.HasPrefix(message, "INFO: rclone or ") && strings.Contains(message, "upload"):
			out.Status = "skipped"
		case message == "Done.":
			// Older scripts printed this even when the upload failed or was skipped.
			out.markUnfinished()
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if out.LastRun > 0 && time.Since(time.Unix(out.LastRun, 0)) >= 5*time.Minute {
		out.markUnfinished()
	}

	return out, nil
}

func (s *BackupStatus) markUnfinished() {
	if s.LocalStatus == "running" {
		s.LocalStatus = "unverified"
	}
	if s.Status == "running" || s.Status == "waiting" {
		s.Status = "unverified"
	}
}
