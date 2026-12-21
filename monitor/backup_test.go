package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackupScheduleUsesConfiguredInterval(t *testing.T) {
	const name = "TEST_MONITOR_BACKUP_INTERVAL"
	t.Setenv(name, "")
	if interval := backupInterval(name); interval != 24*time.Hour {
		t.Fatalf("default interval got %s, want 24h", interval)
	}
	t.Setenv(name, "36h")
	status := BackupStatus{LastOK: 100}.withInterval(backupInterval(name))
	if status.Interval != 36*3600 || status.NextDue != 100+36*3600 {
		t.Fatalf("unexpected backup schedule: %+v", status)
	}
}

func TestBackupStatusSeparatesLocalDumpFromOffsiteUpload(t *testing.T) {
	const start = "Starting S3 backup"
	const verified = "Local backup verified: app_s3_fixture.sql.gz"
	const legacyDump = "Dump complete: app_s3_fixture.sql.gz"
	const uploaded = "Uploaded to S3: s3://backup/db-backups/app_s3_fixture.sql.gz"
	tests := []struct {
		name                   string
		logs                   []string
		local, offsite         string
		lastLocal, lastOffsite int
	}{
		{"success", []string{start, verified, uploaded}, "ok", "ok", 1, 2},
		{"failed with earlier success", []string{start, verified, uploaded, start, verified, "ERROR: S3 upload failed — verified local backup is intact"}, "ok", "failed", 4, 2},
		{"legacy failed", []string{start, legacyDump, "WARNING: S3 upload failed — local backup is still intact", "Done."}, "ok", "failed", 1, -1},
		{"legacy skipped", []string{"Starting backup", legacyDump, "INFO: rclone or R2 creds not found — skipping R2 upload", "Done."}, "ok", "skipped", 1, -1},
		{"legacy unconfirmed", []string{start, legacyDump, "Done."}, "ok", "unverified", 1, -1},
		{"skipped", []string{start, verified, "INFO: S3 upload skipped — missing configuration"}, "ok", "skipped", 1, -1},
		{"invalid dump", []string{start, "ERROR: Local backup failed: dump did not pass gzip and SQL completeness checks"}, "failed", "skipped", -1, -1},
		{"dump running", []string{start}, "running", "waiting", -1, -1},
		{"upload running", []string{start, verified}, "ok", "running", 1, -1},
	}
	started := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var data strings.Builder
			for i, message := range tc.logs {
				data.WriteString("[" + started.Add(time.Duration(i)*time.Second).Format(time.RFC3339) + "] " + message + "\n")
			}
			file := filepath.Join(t.TempDir(), "backup.log")
			if err := os.WriteFile(file, []byte(data.String()), 0600); err != nil {
				t.Fatal(err)
			}
			status, err := collectBackupStatus(file)
			if err != nil {
				t.Fatal(err)
			}
			stamp := func(offset int) int64 {
				if offset < 0 {
					return 0
				}
				return started.Unix() + int64(offset)
			}
			if status.LocalStatus != tc.local || status.Status != tc.offsite ||
				status.LastLocalOK != stamp(tc.lastLocal) || status.LastOK != stamp(tc.lastOffsite) {
				t.Fatalf("unexpected backup status: %+v", status)
			}
		})
	}
}
