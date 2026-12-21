#!/usr/bin/env bash
# One-time setup: installs the backup cron job, log file, and log rotation (Ubuntu).
# Run as root (or with sudo) on the production server.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
BACKUP_SCRIPT="$SCRIPT_DIR/backup-db.sh"
S3_BACKUP_SCRIPT="$SCRIPT_DIR/backup-to-s3.sh"
LOG=/var/log/app-backup.log
S3_LOG=/var/log/app-backup-s3.log

# Install rclone if not present (used for R2 and S3 uploads)
if ! command -v rclone &>/dev/null; then
  echo "Installing rclone..."
  if command -v apt-get &>/dev/null; then
    apt-get install -y rclone
  else
    curl https://rclone.org/install.sh | bash
  fi
fi

# Verify backup scripts exist
if [ ! -f "$BACKUP_SCRIPT" ]; then
  echo "ERROR: $BACKUP_SCRIPT not found." >&2
  exit 1
fi
if [ ! -f "$S3_BACKUP_SCRIPT" ]; then
  echo "ERROR: $S3_BACKUP_SCRIPT not found." >&2
  exit 1
fi
if [ ! -f "$SCRIPT_DIR/backup-common.sh" ]; then
  echo "ERROR: backup-common.sh not found beside the backup scripts." >&2
  exit 1
fi
chmod +x "$BACKUP_SCRIPT"
chmod +x "$S3_BACKUP_SCRIPT"
chmod +x "$SCRIPT_DIR/restore-db.sh"
chmod +x "$SCRIPT_DIR/restore-from-s3.sh"
chmod +x "$SCRIPT_DIR/setup-backup-cron.sh"

# Create log files
touch "$LOG"
chmod 644 "$LOG"
echo "Log file: $LOG"

touch "$S3_LOG"
chmod 644 "$S3_LOG"
echo "Log file: $S3_LOG"

# Create backup storage directory
mkdir -p /var/backups/app
echo "Backup dir: /var/backups/app"

# ── Log rotation (weekly, keep 4 weeks) ──────────────────────────────────────
cat > /etc/logrotate.d/app-backup << 'EOF'
/var/log/app-backup.log
/var/log/app-backup-s3.log {
    weekly
    rotate 4
    compress
    copytruncate
    missingok
    notifempty
}
EOF
echo "Log rotation: /etc/logrotate.d/app-backup (weekly, 4 weeks)"

# ── Cron jobs ─────────────────────────────────────────────────────────────────
# Stagger daily runs using the server's cron timezone.
if ! CURRENT_CRON=$(LC_ALL=C crontab -l 2>&1); then
  if [[ "$CURRENT_CRON" == 'no crontab for '* ]]; then
    CURRENT_CRON=
  else
    printf 'Could not read existing crontab: %s\n' "$CURRENT_CRON" >&2
    exit 1
  fi
fi

# Replace the exact direct commands installed by previous versions and our
# tagged jobs. Keep unrelated cron entries and install both schedules at once.
PRESERVED_CRON=$(
  printf '%s\n' "$CURRENT_CRON" |
    BACKUP_SCRIPT="$BACKUP_SCRIPT" S3_BACKUP_SCRIPT="$S3_BACKUP_SCRIPT" awk '
      / # gift-highway-backup-(r2|s3)$/ { next }
      /^[[:space:]]*[^#[:space:]]/ {
        command = $0
        sub(/^[[:space:]]*/, "", command)
        for (i = 0; i < 5 && sub(/^[^[:space:]]+[[:space:]]+/, "", command); i++) {}
        sub(/[[:space:]]+$/, "", command)
        if (i == 5 && (command == ENVIRON["BACKUP_SCRIPT"] || command == ENVIRON["S3_BACKUP_SCRIPT"])) next
      }
      { print }
    '
)

{
  if [ -n "$PRESERVED_CRON" ]; then printf '%s\n' "$PRESERVED_CRON"; fi
  printf '0 2 * * * "%s" # gift-highway-backup-s3\n' "$S3_BACKUP_SCRIPT"
  printf '0 3 * * * "%s" # gift-highway-backup-r2\n' "$BACKUP_SCRIPT"
} | crontab -

echo "S3 cron job installed: daily at 02:00"
echo "R2 cron job installed: daily at 03:00"

echo ""
echo "Done. Useful commands:"
echo "  Test R2 backup:    sudo $BACKUP_SCRIPT"
echo "  Test S3 backup:    sudo $S3_BACKUP_SCRIPT"
echo "  Watch R2 log:      tail -f $LOG"
echo "  Watch S3 log:      tail -f $S3_LOG"
echo "  List backups:      ls -lh /var/backups/app/"
echo "  View cron:         crontab -l"
