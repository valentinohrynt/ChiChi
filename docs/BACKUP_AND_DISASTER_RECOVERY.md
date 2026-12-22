# Backup, restore, and disaster recovery

This document defines backup procedures for all supported internal databases, verification/restore steps, and the data lifecycle policy. Always test restore into a disposable isolated target; never restore over a live database or production data directory.

## 1. What must be backed up together

For a consistent recovery point, capture:

1. **Internal database** (`chichi_go`/configured database): conversations, messages, customers, catalog, knowledge, encrypted provider/gateway settings, requests/payments/bookings, workflow runs/approvals, ADK sessions, WebChat sessions, traces, audit events, usage.
2. **`APP_KEY` and `.env`** (`APP_PREVIOUS_KEYS` if present): required to decrypt database ciphertext, cookies/sessions, and stored credentials. Losing or rotating the key without the old key makes encrypted data unreadable.
3. **Private storage** (`storage/app`, especially uploads/imports/documents/catalog images) if used.
4. **Private gateway configuration** (`CHICHI_GATEWAYS_FILE`) and any host-owned plugin/MCP/CA files if used.
5. **Operational logs** collected by the host/container platform, if required for audit/retention.

Store database, key/`.env`, and private storage in the same protected backup set or coordinated snapshot. Keep backups private: `.env` and archives contain secrets. Encrypt at rest, restrict access, and copy off-host to a separate failure domain.

## 2. RPO, RTO, retention, and alerting policy template

Define values with the business owner before production use; do not assume defaults are validated targets.

| Policy item | Required decision |
|---|---|
| Backup frequency | e.g., daily full + periodic incremental/binlog/WAL where supported; document the chosen cadence |
| RPO (max acceptable data loss) | Record approved duration based on backup frequency and database log archiving |
| RTO (target restore time) | Measure from a timed restore drill; record result |
| Retention | Daily/weekly/monthly retention and off-host copy retention; align with privacy/legal requirements |
| Encryption at rest | Backup encryption tool/key storage separate from `APP_KEY` backup |
| Access control | Who can create/read/restore backups and where credentials live (secret manager, not shell history) |
| Restore verification | Schedule recurring restore of a backup into an isolated empty target |
| Backup failure alerting | Alert when scheduled backup is missing, failed, older than RPO, or restore check fails |
| Test frequency | At least before each pilot/upgrade and at the interval required by policy |

**Important:** ChiChi does not have a built-in backup scheduler or off-host uploader. Schedule backup commands/scripts with the host scheduler (cron, Windows Task Scheduler, Kubernetes CronJob, etc.) and send completion/failure signals to the monitoring pipeline. Verify the backup destination's disk capacity and retention independently.

## 3. SQLite portable backup (supported command)

Back up an isolated SQLite deployment (all paths are deployment-local, not the source checkout):

```bash
cd /srv/chichi
./chichi chichi:backup-create --output /secure/backups/chichi
```

Restore into a **new empty directory** while all processes are stopped and `CHICHI_GO_LIVE=false`:

```bash
./chichi chichi:backup-restore \
  --archive /secure/backups/chichi/chichi-backup-YYYYMMDD-HHMMSS.tar.gz \
  --target /srv/restore/chichi-verified \
  --confirm-restore RESTORE
```

Behavior verified by Phase 5 and preserved:

- `VACUUM INTO` consistent snapshot while running; archive contains `database/chichi.sqlite`, optional `.env`, `storage/app` regular files (symlinks not followed), and SHA-256 manifest.
- Files are written with mode `0600`; archive is confidential because it can contain `.env`.
- Restore rejects path traversal, symlinks/unsupported entries, oversized entries, corrupted gzip/checksums, existing non-empty targets, missing manifest/SQLite header, and failed `PRAGMA quick_check`.
- Restore never overwrites an existing installation. Review `.env`/permissions, use the same `APP_KEY` as encrypted data, and start the app against the restored directory on an isolated port/network first.
- Portable command rejects non-SQLite drivers by design.

## 4. Native MySQL/MariaDB backup and restore

### Prerequisites

- `mysqldump`/`mysql` (or MariaDB equivalents) matching the server major version; install on the backup host or use a controlled admin container.
- A backup/admin account with read access (and explicit `--single-transaction` for InnoDB; `--routines`/`--triggers`/`--events` require corresponding privileges). Prefer a dedicated account and a private option file/secret-manager injection, not a password on the command line/history.
- An isolated empty target database/server for restore drills. Never restore over production.

### Backup

Create a private backup directory and use a defaults-extra-file (or equivalent secret injection) with `0600` permissions:

```bash
chmod 700 /secure/backups/chichi
# Example defaults file (protect with filesystem ACL; never commit):
# [client]
# user=backup_user
# password=<secret>
# host=db.internal
# port=3306
mysqldump --defaults-extra-file=/secure/backups/chichi/mysql-backup.cnf \
  --single-transaction --quick --routines --triggers --events --hex-blob \
  --set-gtid-purged=OFF \
  chichi > /secure/backups/chichi/mysql-$(date +%Y%m%d-%H%M%S).sql
chmod 600 /secure/backups/chichi/mysql-*.sql
sha256sum /secure/backups/chichi/mysql-*.sql > /secure/backups/chichi/mysql-*.sha256
```

If GTID/binlog coordinates or replication metadata are required, omit/adjust `--set-gtid-purged` for the server version/strategy. For a consistent cross-table snapshot, the application data tables are InnoDB in the migrations; verify the storage engine before relying on `--single-transaction` for a custom schema.

Encrypt the dump before off-host storage (for example with an approved backup encryption tool), and keep checksum + size metadata with the backup. Do not upload backups to unapproved storage.

### Restore into an isolated target

Only during a planned restore drill/maintenance window, with ChiChi stopped, `CHICHI_GO_LIVE=false`, and an explicitly selected empty target:

```bash
# Verify checksum first
sha256sum -c /secure/backups/chichi/mysql-YYYYMMDD-HHMMSS.sql.sha256

# On a disposable MySQL/MariaDB server or dedicated empty database:
mysql --defaults-extra-file=/secure/restore/mysql-restore.cnf \
  -e "CREATE DATABASE chichi_restore CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
mysql --defaults-extra-file=/secure/restore/mysql-restore.cnf \
  chichi_restore < /secure/backups/chichi/mysql-YYYYMMDD-HHMMSS.sql
```

Verify schema/data before switching traffic: `SHOW TABLES`, table row counts for key tables (`migrations`, `chichi_offerings`, `chichi_knowledge`, `chichi_messages`, `chichi_providers`/provider configs, `chichi_adk_sessions`), and `chichi:config-check` against the restored database. Start ChiChi against the restored DB on an isolated port with the same `APP_KEY`, check `/up`, `/api/health/ready` and authenticated `GET /admin` (synthetic read-only operation). Confirm the original database was not modified.

## 5. Native PostgreSQL backup and restore

### Prerequisites

- `pg_dump`/`pg_restore`/`psql` matching the PostgreSQL major version; a least-privilege backup role with read access (or `pg_dump` owned by the app role).
- Private connection settings through `~/.pgpass` (`0600`), `PGPASSFILE`, or secret-manager-injected `PG*` variables; avoid passwords in command history/logs.
- Empty isolated database/role for restore tests. Preserve ownership/privileges understanding; `--no-owner --no-privileges` can simplify restores to another account but verify application grants afterwards.

### Backup

```bash
chmod 700 /secure/backups/chichi
pg_dump --format=custom --compress=9 \
  --file=/secure/backups/chichi/pg-$(date +%Y%m%d-%H%M%S).dump \
  --dbname="postgresql://backup_user@db.internal:5432/chichi?sslmode=require"
chmod 600 /secure/backups/chichi/pg-*.dump
pg_restore --list /secure/backups/chichi/pg-YYYYMMDD-HHMMSS.dump >/dev/null
sha256sum /secure/backups/chichi/pg-*.dump > /secure/backups/chichi/pg-*.sha256
```

Use custom format (or directory/tar with verification per your policy) so `pg_restore --list` can verify readability. Encrypt before off-host transfer.

### Restore into an isolated target

With all ChiChi processes stopped and `CHICHI_GO_LIVE=false`:

```bash
sha256sum -c /secure/backups/chichi/pg-YYYYMMDD-HHMMSS.sha256
createdb --maintenance-db="postgresql://restore_admin@restore.internal:5432/postgres?sslmode=require" chichi_restore
pg_restore --exit-on-error --no-owner --no-privileges \
  --dbname="postgresql://restore_admin@restore.internal:5432/chichi_restore?sslmode=require" \
  /secure/backups/chichi/pg-YYYYMMDD-HHMMSS.dump
```

`--exit-on-error` stops on the first restore failure; check the exit status. If the dump references extensions not installed on the target, install the same required extension versions before restore. The current ChiChi migrations do not require pgvector; if a future/custom extension is present, verify `CREATE EXTENSION` and privileges separately. Ensure the application database role has appropriate privileges on the restored database (`GRANT`/ownership) before starting ChiChi.

Verify with `psql` table/row counts (`SELECT count(*)` on `migrations`, catalog, knowledge, messages, provider configs), `chichi:config-check` against the restored database, then start ChiChi on an isolated port with the same `APP_KEY`; verify `/up`, `/api/health/ready`, and authenticated read-only `GET /admin`. Never point the restored test app at the production database.

## 6. Backup verification and restore drill (both native engines)

Run this drill at least before pilot activation and periodically:

1. Create a fresh backup from a disposable/isolated source.
2. Verify checksum/readability (`sha256sum`, `pg_restore --list`, or dump file inspection).
3. Restore into a **new empty** database/directory.
4. Validate schema (`migrations` table present and expected count) and essential rows/relationships.
5. Start ChiChi against the restored target on an isolated port (same `APP_KEY` as the encrypted data).
6. Run `chichi:config-check` and a synthetic read-only business operation (for example `/api/health/ready`, `/api/version`, authenticated `GET /admin`, or catalog read).
7. Record date, source/target engine versions, backup size, restore elapsed time, checksum verification, row-count comparison, app startup/read-only result, and any caveats in the operations log.
8. Delete the disposable target and encrypted backup test copies according to retention policy.

If Docker/native database infrastructure is unavailable, mark the drill **NOT RUN** with exact prerequisites; do not claim a restore passed. Never perform a drill against production data or an unapproved server.

## 7. Data lifecycle and retention policy

### Defaults and explicit opt-in

- `CHICHI_RETENTION_DAYS=0` (default) disables automatic conversation retention. Do not set a value without a documented business/privacy policy.
- When `CHICHI_RETENTION_DAYS` is between `1` and `3650`, the daily `chichi-retention` (`inbox.Prune`) task:
  - Erases resolved conversations whose latest message is older than the cutoff: message payload/answer/transcript/agent trace are replaced/cleared, `status='erased'`, and CRM operational rows for that scope are removed; the message row and unresolved guards remain to avoid replay or orphaning.
  - Deletes stale encrypted ADK session rows for workspace `default` and `app_name='chichi'` older than the cutoff, in batches of up to 100.
  - Deletes stale WebChat session rows (workspace `default`, `last_seen_at` older than cutoff) and their encrypted `chichi_webchat_messages` for those conversations, in bounded batches (up to 100 sessions).
  - Writes a `retention.prune` audit event with counts when anything is deleted.
- Unresolved conversations, unresolved business/media/tool actions, and conversations with activity after the cutoff are preserved. Workspaces other than `default` are not touched by the session cleanup. Cleanup is retry-safe; a failed batch can be re-run by the next daily schedule.
- Retention is opt-in and destructive. Review the cutoff with the business/legal owner and test on a copy before enabling in production.

### Data intentionally not auto-deleted

The following are retained unless a separate operator-approved archival/deletion procedure is established:

- Business/financial records: requests/receipts, payments/refunds, bookings, revenue entries, CRM pipeline/consent history, unresolved deliveries/actions.
- Security/audit evidence: `chichi_audit_events`, execution traces, delivery/action records needed to reconcile `delivery_unknown`.
- Evaluation datasets/reviews, workflow definitions/runs/approvals (including audit trail), plugin/MCP token metadata.
- Provider/gateway/encrypted settings and `APP_KEY`-encrypted records.
- Host/container logs and backups (managed by their own retention policy).

If legal/business requirements prohibit deletion, set `CHICHI_RETENTION_DAYS=0` and document that decision. Never edit or delete records directly in a live database to simulate retention; use the documented command/test controls on isolated copies.

### Backups and deletion interactions

- Retention deletes rows from the live database; existing backups still contain the pre-deletion data until backup retention expires. Therefore backup retention must align with privacy/erasure commitments, and backups must be encrypted/access-controlled.
- Restoring an older backup can reintroduce previously deleted data; after a restore, re-run the retention job or document the restoration decision.
- Rotating/deleting `APP_KEY` without retaining `APP_PREVIOUS_KEYS` can make backups unrestorable even if the database backup is intact. Keep key backup and rotation records with the same recovery controls as the database.

## 8. Failure handling checklist

- Backup command failed / checksum mismatch: alert, do not overwrite older good backups, retry, inspect disk/DB credentials/permissions.
- Restore failed: stop, preserve the failed target for diagnosis, do not point production at it, fix prerequisites (extensions, roles, disk, engine version), retry into a fresh empty target.
- Unexpected row-count/schema mismatch: treat backup as suspect, do not cut over, investigate migration/engine version and partial dump/restore logs.
- Never delete the only backup or run destructive restore against a live database.
