# Deployment and operations

[Documentation index](README.md)

## Production topology

Run three independent processes: Laravel HTTP application behind an HTTPS web server, database queue worker, scheduler. Keep gateway admin/API ports private. Reverse proxy document root must be ChiChi/public; never project root. Use a supported PHP-FPM or IIS/Apache deployment, configure trusted proxy and TLS appropriately, and keep APP_DEBUG=false. Serve /up only for liveness; it is not a test of AI or external account connection.

Example Supervisor worker configuration on Linux (replace paths/user with your service identity):
```ini
[program:chichi-worker]
command=/usr/bin/php /srv/chichi/artisan queue:work database --queue=chatbot --timeout=150 --tries=10
directory=/srv/chichi
user=www-data
autostart=true
autorestart=true
stopwaitsecs=180
redirect_stderr=true
stdout_logfile=/var/log/chichi-worker.log
```
For scheduler add a cron entry under the application user:
```cron
* * * * * cd /srv/chichi && /usr/bin/php artisan schedule:run >> /dev/null 2>&1
```
For Windows use a service manager or Task Scheduler with explicit executable, working directory and restart policy; php artisan schedule:work is convenient for supervised dev. Do not run overlapping duplicate deployments against the same gateway connection.

Database queue retry_after 300 seconds exceeds timeout 150. Conversation lock 200 seconds exceeds worker timeout. Use shared DB-backed cache across workers. Reserve headroom for external request timeout and optional media retrieval. PHP CLI timeout support varies by platform; run supervised processes and test forced stop behavior.

Deployment:
```bash
composer install --no-dev --optimize-autoloader --no-interaction
php artisan migrate --force
php artisan config:cache
php artisan queue:restart
```
Restart scheduler and any persistent HTTP processes. Run migrations once with appropriate permissions; restrict runtime access to the application database. Set correct write permissions on storage and bootstrap/cache. For SQLite production avoid multi-host file sharing; use a server database for horizontal workers. Do not expose Basic Auth over cleartext public networks.

## Dashboard

Use /admin for counts and navigation. /admin/settings manages encrypted runtime profile and model settings; /admin/gateways manages encrypted full gateway definitions; /admin/catalog manages manual catalog records, images and sync/index metrics; /admin/knowledge manages approved FAQ records; /admin/requests shows and reviews customer-confirmed requests. /admin/messages is a paginated cross-gateway inbox; add ?gateway=CONNECTION_ID to filter. Detail pages decrypt stored text only on request. Pause AI from a conversation detail page: subsequent inbound work becomes human_pending. A held message can be replied to manually through its original gateway. Resume AI affects future turns, not already held messages. To avoid races, pause/resume/reply acquires the conversation lock and returns 409 if busy. Manual replies use the same durable delivery and confirmation checks; no resend of sent or uncertain messages is allowed. Access uses the root administrator and restricted operator roles. See [roles and tenant deployment](TENANTS.md). Writes require CSRF and gateway/settings revisions where applicable. Use HTTPS or localhost; administrator-only local conversation erasure is available; no unsolicited send controls exist.

The /admin/social page collects signed comments and stores draft publications and replies for compatible social gateways. An administrator must approve the exact draft before dispatch. Recommendation photos use their own queued delivery state; a failed photo never causes the already-sent text to be replayed. See [media and social operations](SOCIAL.md).

## Commands

| Command | Purpose |
| --- | --- |
| php artisan chichi:gateways | list configured IDs and validate settings without printing secrets |
| php artisan chichi:webhook-test ID | signed synthetic inbound test to APP_URL; no outbound customer message |
| php artisan chichi:probe-ai | real provider function-call probe; synthetic text only |
| php artisan chichi:import FILE | validate and upsert approved public business data |
| php artisan chichi:status | count messages by connection and state |
| php artisan chichi:catalog-sync [SOURCE] --dry-run | validate external source without importing |
| php artisan chichi:catalog-sync [SOURCE] | import configured external source(s) |
| php artisan chichi:catalog-image SKU FILE | attach approved private image |
| php artisan chichi:vector-setup | initialize/check versioned Qdrant collection |
| php artisan chichi:vector-index --limit=100 | incremental indexing, max 100 attempted entries per run |
| php artisan chichi:recover-ready --dry-run | inspect ready recovery eligibility |
| php artisan chichi:recover-ready | enqueue up to 100 stale ready records |
| php artisan queue:failed | list failed queue jobs; restrict access |
| php artisan queue:restart | graceful worker restart |
| php artisan test | run application tests |

## Delivery states

| State | Meaning / operator action |
| --- | --- |
| pending | accepted, waiting for processing |
| human_pending | AI paused, awaiting operator reply |
| merged | original turn included in a prior buffered message |
| ready | answer saved, no send has started; stale replies eligible for recovery |
| sending | send may be in progress or interrupted; reconcile externally |
| sent | gateway returned explicit confirmation, not proof of read receipt |
| delivery_unknown | external result uncertain; inspect external inbox; never blindly replay |
| delivery_rejected | gateway rejected request; fix contract/auth then manually reconcile |
| delivery_deferred | rate limited; inspect upstream policy before manual action |
| gateway_unavailable | connection disabled, removed or route changed; do not silently reroute |
| failed | terminal local job failure |
| disabled | global bot disabled during worker processing |

Scheduled recovery considers ready rows older than five minutes only. It never retries sending/unknown/deferred/rejected states. Duplicate recovery jobs are serialized by the conversation lock and status checks. Stuck pending records require investigation of queue jobs, worker availability and failed jobs. Do not run queue:retry all indiscriminately.

## Security and backups

- Separate secrets per connection; strong GOWA auth, GramRift scoped send token, distinct provider keys.
- Never give a model access to gateway credentials, arbitrary endpoints or external SQL credentials.
- Use sender allowlists and a sandbox initially. Disable unsolicited or mass messaging.
- Encrypt and restrict backups; back up APP_KEY separately from database backups and test restoration. Key loss makes encrypted history unreadable. Never run key:generate during upgrade.
- Use database-native consistent backup procedures; for SQLite stop writes or use SQLite backup tooling. Include private gateway JSON and environment secrets in encrypted backup strategy.
- Establish retention, deletion, access review and privacy disclosures. Current version has no full retention/deletion UI; do not delete pending rows or jobs ad hoc. For erasure use a controlled maintenance process after stopping relevant workers and ensuring no pending sends; consider backups and provider retention obligations.
- GOWA/GramRift may use unofficial client protocols; verify platform terms and accept integration risks. For regulated or sensitive information, consult applicable legal and privacy obligations.

## Release verification

CI runs PHP lint and tests with SQLite/mocked providers. Before production, perform real staging checks on the intended database, one sandbox device per gateway, actual LLM model, webhook retries, account isolation, unknown send outcomes, media limits, customer context, access policy, backup and rollback. Passing CI alone is not production certification.

Inspect configured gateway capabilities with `php artisan chichi:capabilities` (optionally add a connection ID). The output is a local contract/configuration report, not a live health check. See [CAPABILITIES.md](CAPABILITIES.md).

See [WORKSPACE.md](WORKSPACE.md) for inbox polling, transcription, manual gateway actions, summary generation, erasure/retention and analytics. Erasure retains hashed dedupe keys, transaction records and operational metadata; it is not a remote gateway deletion.
