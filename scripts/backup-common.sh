#!/usr/bin/env bash

# Read the whole gzip stream so pipefail catches decompression or CRC errors.
# pg_dump writes a completion marker at the end of a plain SQL dump.
validate_backup_dump() (
  set -o pipefail
  gzip -dc -- "$1" | LC_ALL=C awk '
    NR <= 15 && $0 == "-- PostgreSQL database dump" { header = 1 }
    $0 == "-- PostgreSQL database dump complete" { footer = NR }
    END { exit !(header && footer && NR - footer < 15) }
  '
)

create_verified_backup() {
  if ! PARTIAL_DUMP=$(mktemp "$BACKUP_DIR/.$FILENAME.XXXXXX.partial"); then
    log "ERROR: Local backup failed: could not create the temporary dump"
    return 1
  fi
  if ! docker exec "$CONTAINER" pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" | gzip -6 > "$PARTIAL_DUMP"; then
    log "ERROR: Local backup failed: pg_dump or gzip exited unsuccessfully"
    return 1
  fi
  if ! validate_backup_dump "$PARTIAL_DUMP"; then
    log "ERROR: Local backup failed: dump did not pass gzip and SQL completeness checks"
    return 1
  fi
  if ! mv -- "$PARTIAL_DUMP" "$DUMP_FILE"; then
    log "ERROR: Local backup failed: could not publish the verified dump"
    return 1
  fi
  PARTIAL_DUMP=''
  log "Local backup verified: $FILENAME"
}

download_verified_backup() {
  local rclone_remote="$1" source="$2" dest="$3" partial
  partial=$(mktemp "$BACKUP_DIR/.$(basename "$dest").XXXXXX.partial") || return 1
  if "$rclone_remote" copyto "$source" "$partial" --no-traverse --log-level ERROR &&
      validate_backup_dump "$partial" &&
      mv -- "$partial" "$dest"; then
    return 0
  fi
  rm -f -- "$partial"
  return 1
}
