#!/usr/bin/env bash
set -euo pipefail
# Consistent online SQLite snapshot + matching private key files.
umask 077
DB_PATH="${DB_PATH:-./data/observatory.db}"
BACKUP_DIR="${BACKUP_DIR:-./backups}"
mkdir -p "$BACKUP_DIR"
python3 - "$DB_PATH" "$BACKUP_DIR" <<'PYBACKUP'
import datetime
import pathlib
import shutil
import sqlite3
import sys
import os

source = pathlib.Path(sys.argv[1])
directory = pathlib.Path(sys.argv[2])
stamp = datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%SZ')
snapshot = directory / f'observatory-{stamp}.db'
if not source.exists():
    raise SystemExit('Database missing: ' + str(source))
fd = os.open(snapshot, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
os.close(fd)
with sqlite3.connect(str(source)) as src, sqlite3.connect(str(snapshot)) as dst:
    src.backup(dst)
    if dst.execute('PRAGMA integrity_check').fetchall() != [('ok',)]:
        raise SystemExit('Backup integrity check failed')
    has_hosting = dst.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name='hosting_billing'").fetchone()
    needs_hosting = has_hosting and dst.execute('SELECT 1 FROM hosting_billing LIMIT 1').fetchone()
    if needs_hosting and not (source.parent / 'hosting.key').is_file():
        raise SystemExit('Hosting credentials exist but hosting.key is missing; backup incomplete')
snapshot.chmod(0o600)
print(snapshot)
for name in ('telegram', 'session', 'hosting'):
    key = source.parent / f'{name}.key'
    if key.exists():
        if key.stat().st_size != 32:
            raise SystemExit(f'Invalid {name}.key; backup incomplete')
        destination = directory / f'{name}-{stamp}.key'
        with key.open('rb') as src, destination.open('xb') as dst:
            shutil.copyfileobj(src, dst)
        destination.chmod(0o600)
        print(destination)
print('Keep the database and matching private keys together, protected from public access.')
PYBACKUP
