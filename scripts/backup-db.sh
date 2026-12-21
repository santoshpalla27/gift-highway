#!/usr/bin/env bash
# PostgreSQL backup for GiftHighway — secondary daily backup to Cloudflare R2.
# Runs pg_dump inside the existing postgres container — zero extra RAM cost.
# Off-site upload uses rclone (apt install rclone) — no AWS CLI needed.
# S3 is the primary backup and R2 is the secondary backup. Each runs daily.
set -euo pipefail

# ── Config ────────────────────────────────────────────────────────────────────
LOG=/var/log/app-backup.log
BACKUP_DIR=/var/backups/app
KEEP_DAYS=1
CONTAINER=app-postgres
LOCK_FILE=/tmp/app-backup.lock

# ── Load .env (get DB creds + R2 creds) ──────────────────────────────────────
# Checks same directory first (standalone deployment), then parent directory
# (repo deployment where scripts live in gift-highway/scripts/).
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
source "$SCRIPT_DIR/backup-common.sh"
# shellcheck disable=SC1090
if   [ -f "$SCRIPT_DIR/.env.prod" ];    then set -a; source "$SCRIPT_DIR/.env.prod";    set +a
elif [ -f "$SCRIPT_DIR/.env" ];         then set -a; source "$SCRIPT_DIR/.env";          set +a
elif [ -f "$SCRIPT_DIR/../.env.prod" ]; then set -a; source "$SCRIPT_DIR/../.env.prod";  set +a
elif [ -f "$SCRIPT_DIR/../.env" ];      then set -a; source "$SCRIPT_DIR/../.env";        set +a
fi

POSTGRES_USER="${POSTGRES_USER:-app}"
POSTGRES_DB="${POSTGRES_DB:-appdb}"

# Derive R2_ENDPOINT from R2_ACCOUNT_ID if not set explicitly
if [ -z "${R2_ENDPOINT:-}" ] && [ -n "${R2_ACCOUNT_ID:-}" ]; then
  R2_ENDPOINT="https://${R2_ACCOUNT_ID}.r2.cloudflarestorage.com"
fi

# ── Fix log path if it was accidentally created as a directory ────────────────
if [ -d "$LOG" ]; then sudo rm -rf "$LOG"; fi
sudo touch "$LOG" 2>/dev/null || LOG=/tmp/app-backup.log && touch "$LOG"
sudo chmod 644 "$LOG" 2>/dev/null || true

# ── Helpers ───────────────────────────────────────────────────────────────────
log() { echo "[$(date -u +%Y-%m-%dT%H:%M:%SZ)] $*" | tee -a "$LOG"; }

# Redirect all unexpected stderr to the log as well
exec 2>> "$LOG"

# ── Lock — prevent concurrent runs ───────────────────────────────────────────
exec 9>"$LOCK_FILE"
if ! flock -n 9; then
  log "ERROR: Another backup is already running (lock: $LOCK_FILE). Exiting."
  exit 1
fi
PARTIAL_DUMP=''
trap 'if [ -n "$PARTIAL_DUMP" ]; then rm -f -- "$PARTIAL_DUMP"; fi' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# ── Start ─────────────────────────────────────────────────────────────────────
if [ ! -d "$BACKUP_DIR" ] || [ ! -w "$BACKUP_DIR" ]; then
  sudo mkdir -p "$BACKUP_DIR"
  sudo chown "$(id -u):$(id -g)" "$BACKUP_DIR"
  sudo chmod 755 "$BACKUP_DIR"
fi
mkdir -p "$BACKUP_DIR"
touch "$LOG"

DATE=$(date -u +%Y-%m-%d_%H-%M-%S)
FILENAME="app_${DATE}.sql.gz"
DUMP_FILE="$BACKUP_DIR/$FILENAME"

log "Starting backup"

create_verified_backup

upload_exit=0

# ── Upload to Cloudflare R2 (optional — requires rclone) ─────────────────────
if command -v rclone &>/dev/null \
   && [ -n "${R2_ACCESS_KEY:-}" ] \
   && [ -n "${R2_SECRET_KEY:-}" ] \
   && [ -n "${R2_ENDPOINT:-}" ] \
   && [ -n "${R2_BUCKET:-}" ]; then

  if RCLONE_CONFIG_R2_TYPE=s3 \
     RCLONE_CONFIG_R2_PROVIDER=Cloudflare \
     RCLONE_CONFIG_R2_ACCESS_KEY_ID="$R2_ACCESS_KEY" \
     RCLONE_CONFIG_R2_SECRET_ACCESS_KEY="$R2_SECRET_KEY" \
     RCLONE_CONFIG_R2_ENDPOINT="$R2_ENDPOINT" \
     RCLONE_CONFIG_R2_NO_CHECK_BUCKET=true \
     rclone copy "$DUMP_FILE" "r2:${R2_BUCKET}/db-backups/" \
       --no-traverse \
       --log-level ERROR 2>> "$LOG"; then
    log "Uploaded to R2: db-backups/$FILENAME"
  else
    log "ERROR: R2 upload failed — verified local backup is intact"
    upload_exit=1
  fi
else
  log "INFO: R2 upload skipped — missing configuration (need: rclone, R2_ACCESS_KEY, R2_SECRET_KEY, R2_ACCOUNT_ID, R2_BUCKET)"
fi

# ── Rotate local backups ──────────────────────────────────────────────────────
DELETED=$(find "$BACKUP_DIR" -maxdepth 1 -name "app_*.sql.gz" -not -name "app_s3_*.sql.gz" -mtime "+${KEEP_DAYS}" -print -delete | wc -l)
[ "$DELETED" -gt 0 ] && log "Rotated $DELETED local backup(s) older than ${KEEP_DAYS} day(s)"

exit "$upload_exit"
