# Operations, logging, health, monitoring, and alerting

This guide covers structured logging, liveness/readiness, and vendor-neutral monitoring. Pair it with [PRODUCTION_DEPLOYMENT.md](PRODUCTION_DEPLOYMENT.md) and [BACKUP_AND_DISASTER_RECOVERY.md](BACKUP_AND_DISASTER_RECOVERY.md).

## 1. Structured application logging

ChiChi uses Go `log/slog` through Laravel for Go. Production baseline:

```ini
LOG_CHANNEL=stderr
LOG_FORMAT=json
LOG_LEVEL=info
# Optional local copy; collect/rotate or leave off when the platform collects stderr:
# LOG_CHANNEL=stderr,daily
# LOG_DAILY_DAYS=14
```

- `LOG_CHANNEL` accepts `stderr`, `stdout`, `daily`, and comma-separated combinations. Containers/systemd should collect `stderr`/`stdout` with their normal log driver; `daily` writes to `storage/logs` and needs its own disk/retention monitoring.
- `LOG_FORMAT=json` is recommended in production; `LOG_LEVEL` supports package overrides (for example `info,app/services/agent=debug`) but avoid debug globally in production because debug can include more detail and reduce signal.
- Bootstrap adds base attributes `service=chichi` and `environment=<APP_ENV>` to every log record.
- The application request logger emits one `http_request` info entry per non-static request after the response completes:
  - `method`, sanitized `route` pattern (such as `/admin/messages/{id}`, `/feedback/{token}`, `/api/webhooks/{gateway}`), `status`, `duration_ms`, `outcome` (`success`, `redirect`, `client_error`, `server_error`).
  - Framework-provided `request_id` (preserved from a valid incoming `X-Request-Id` or generated per request) and the `service`/`environment` base fields. The response also includes `X-Request-Id` for support correlation.
  - Static assets, `/up`, `/api/health/live`, and `/api/health/ready` are excluded from access logs to avoid probe/asset noise.
- Raw request paths containing tokens, query strings, headers, cookies, authorization values, request/response bodies, customer message contents, prompts, completions, API keys, passwords, and encrypted payloads are **not** logged by the request logger. Standard-handler routes (webhooks, WebChat, feedback, MCP, payment webhook) are wrapped so their actual status is logged after streaming/non-streaming responses while keeping only the fixed route pattern.
- Business actions emit audit events in encrypted `chichi_audit_events` and traces in `chichi_execution_traces` when observability is enabled; these are not a replacement for external logs but are queryable through admin observability views.
- Never configure a log collector to capture request/response bodies or environment dumps. Restrict access to logs because they may include operational metadata (route, status, timing, request ID, error classes).

## 2. Health and readiness contract

| Endpoint | Purpose | Behavior |
|---|---|---|
| `GET /up` | Process liveness | Framework health page `200` while the process is running; skips dependency checks and app middleware. Not proof of database/provider/channel health. |
| `GET /api/health/live` | JSON liveness | `200 {"status":"alive"}`; no dependency checks. |
| `GET /api/health/ready` | Readiness | Bounded `SELECT 1` (2-second timeout). `200 {"status":"ready","checks":{"database":"ok"}}` when database responds; `503 {"status":"not_ready","checks":{"database":"unavailable"}}` without exposing connection details/secrets. |
| `GET /api/version` | Engine identity | Application/engine/framework version and actual `live_messaging` switch state; not provider/gateway health. |

Health probe logs are suppressed from the access log; keep probe endpoints unauthenticated/private to the load balancer/monitoring network and do not expose detailed configuration. Readiness returning `200` means the HTTP process can reach its database; it does not prove queue workers, scheduler, or external provider/gateway availability. Monitor those independently (below).

## 3. Monitoring and alerting specification

Use any log/metric backend; no paid vendor is required. Export host metrics + container/systemd logs, and use the database/HTTP checks below. Suggested starter conditions are starting points for controlled pilot tuning, **not** production-validated thresholds.

### Signals and collection points

| Area | Signal / source | Suggested starter condition (tune during pilot) |
|---|---|---|
| Availability | `/up` liveness probe, process supervisor state | Alert after 2 consecutive liveness failures or process down/restart loop |
| Readiness / DB | `/api/health/ready` probe; `http_request` 503 rate | Alert after 3 consecutive not-ready responses or >5 minutes not ready |
| HTTP errors | `http_request` logs grouped by route/status/outcome | 5xx rate >2% over 5 minutes or sudden route-specific 5xx spike |
| Authentication anomalies | `http_request` 401/429 on `/admin`; audit events | Alert on elevated 401/429 volume from one IP or unexpected admin access attempts |
| Queue backlog | Database queue tables (`jobs`, `failed_jobs`; check actual queue names/tables in DB) and pending message count | Alert when pending jobs/messages exceed baseline, oldest pending job exceeds 5 minutes, or failed jobs grow |
| Worker/scheduler | `chichi start` supervisor logs, worker process presence, scheduled recovery task logs (`recover-inbox`, retention); duplicate `queue:work` processes exit with a “queue worker already running” lease error | Alert on worker crash loop/missing worker, duplicate-worker lease rejection, or no scheduler tick/log progress. One worker per queue is enforced via the shared cache; use opt-in shards for bounded per-conversation concurrency rather than duplicate queue workers. |
| Delivery state | `chichi_messages.status` counts + ages; `chichi_requests` unresolved states; `chichi_operator_media` unresolved states | Immediate review of any new `delivery_unknown` / ambiguous external state; alert on growth or unresolved >5 minutes |
| Human handoff | `chichi_messages` `human_pending`/oldest age, inbox counts | Alert when held conversations exceed staffing SLA |
| AI providers | `chichi_ai_usage` non-200 rate, latency, tokens, estimated cost; `chichi_execution_traces` when enabled | Alert on provider error rate >5% over 5 minutes, timeout/429 spikes, or latency above pilot baseline; budget alert per pilot cap |
| Webhooks/verification | `http_request` status on `/api/webhooks/{gateway}` and `/api/payments/stripe/webhook`; audit `payment.webhook`/tool actions | Alert on spikes in 401/404/503 or signature failures; preserve provider retry windows and don't drop valid retries |
| Backup jobs | External scheduler status + backup file age/size/checksum + restore drill result | Alert on failed/missing backup, age > RPO, size anomaly, or failed restore drill |
| Storage/host | Disk usage of database/log/storage/backup volumes, memory, CPU | Alert at 80% disk (tune); watch logs/backups growth; restart if memory/CPU sustained above pilot baseline |
| Config drift | `chichi:config-check` output at deploy/start; audit/config changes | Block deploy or alert on errors; review warnings and unexpected feature-flag changes |

### Example database checks (read-only, run from monitoring account)

Adapt table/column names to the deployed schema/version; never expose database credentials in dashboards or logs:

```sql
-- Delivery states that need operator attention
SELECT status, count(*) FROM chichi_messages
WHERE status IN ('pending','ready','manual_ready','sending','delivery_unknown','human_pending','failed')
GROUP BY status;

-- Oldest unresolved conversation message (use UTC cutoff)
SELECT min(updated_at), max(updated_at), count(*) FROM chichi_messages
WHERE status IN ('pending','sending','delivery_unknown','human_pending');

-- Provider error/usage summary for the last hour (adjust timestamp parameter to your SQL dialect)
SELECT provider, model, count(*) AS calls,
       sum(CASE WHEN http_status <> 200 THEN 1 ELSE 0 END) AS errors
FROM chichi_ai_usage
WHERE created_at >= CURRENT_TIMESTAMP - INTERVAL '1 hour'
GROUP BY provider, model;

-- Queue backlog for the database queue connection (table name may be configured):
SELECT count(*) FROM jobs;
SELECT count(*) FROM failed_jobs;
```

SQLite has different date syntax; use parameters/bindings from the monitoring script or query safely without exposing data. Do not grant monitoring accounts write access to production data.

### HTTP/log-derived alerts

- Parse JSON log lines with `msg="http_request"` and group by `environment`, `route`, `status`, `outcome`.
- Alert on `/api/health/ready` non-200, sustained 5xx, auth 401/429 spikes, and unexpected webhook verification failures.
- Keep `request_id` for incident correlation; never add raw tokens, customer messages, or authorization headers in alerts/dashboards.

### Alert routing

Define an on-call/operator channel and escalation path in the deployment's runbook. During controlled pilot, alert only to the authorized pilot operators. Do not send alerts to real customers. Record alert rule versions alongside deployment config; verify alert delivery during pilot drills.

## 4. Incident quick responses

- **Readiness 503:** check database process/network/disk first; application should stay alive on `/up` and recover once DB returns. Do not restart blindly; inspect logs request IDs and DB logs.
- **Provider outage/timeouts:** route fallback if configured/validated; system fails closed with user-safe reply; monitor `chichi_ai_usage` errors. Do not bypass provider/routing safeguards.
- **`delivery_unknown` delivery:** external send may or may not have happened. Reconcile with the gateway/business system; never automatically retry unknown sends. Follow admin review workflow and audit.
- **Queue backlog:** verify worker processes and database health, inspect failed jobs/job errors, scale workers only within deployment design; do not drop pending messages.
- **Auth/abuse spike:** verify rate limits at app/proxy, block abusive IP at proxy, preserve legitimate allowlisted gateways/operators, review audit logs.
- **Secret leak suspicion:** stop traffic, rotate affected external credential in secret manager and via admin UI, review `.env`/logs/backups, rotate `APP_KEY` only with controlled re-encryption/key rotation procedure and backup. Never print secrets into tickets/logs.

## 5. Log and trace retention

- Host/container log retention is controlled by the platform; set finite retention aligned with policy and disk capacity. `LOG_DAILY_DAYS` controls daily file age only when using `daily`.
- Application audit events/traces in the database are separate from external logs; see [BACKUP_AND_DISASTER_RECOVERY.md](BACKUP_AND_DISASTER_RECOVERY.md) for the opt-in `CHICHI_RETENTION_DAYS` data lifecycle policy.
- Never turn on debug logging for an extended production period without checking disk/CPU and sensitive-data redaction.
