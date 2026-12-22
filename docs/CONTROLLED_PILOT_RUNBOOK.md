# Controlled pilot runbook

This runbook prepares a **limited, reversible** controlled pilot. It does not authorize production rollout. Live credentials/sandbox accounts are not assumed available; if authorization/ownership cannot be evidenced, the pilot remains blocked.

## 1. Pilot scope (one workspace, one channel, bounded exposure)

- **Workspace/deployment:** one isolated deployment (`default` workspace) with its own `.env`, `APP_KEY`, database, storage, logs, backups, and domain. No shared database/keys with other customers.
- **Administrator:** one named, authorized business administrator with a strong unique password (16+ characters) and a named technical operator for deployment/rollback.
- **AI provider:** selected model is OpenRouter Free Models Router `openrouter/free` through the unified route `default` → primary provider `openrouter-free` (type `openrouter`, built-in `https://openrouter.ai/api/v1`). Keep route fallbacks empty, `CHICHI_MODEL_FALLBACK_ENABLED=false`, provider `max_retries=0` for bounded validation, and `CHICHI_UNIFIED_PROVIDER_ENABLED=true`; never add paid fallback providers or model substitution. The router may choose different free upstream models between calls; preserve requested vs actual model and provider-reported vs estimated cost separately, and treat rate limits (e.g. HTTP 429) as classified provider failures without uncontrolled retries. Historical fixed-model Gemma tests are not part of the selected configuration.
- **Messaging channel:** one verified channel initially (either one WhatsApp/GOWA sandbox number, one Instagram/GramRift sandbox account, one Telegram sandbox bot, one Email sandbox inbox, or Website Chat on one approved origin). Do not enable all integrations simultaneously.
- **Customers:** synthetic test customers first. Any real customer must be explicitly authorized and allowlisted; never use production customer data or import unapproved contact lists.
- **Tool/action permissions:** Commerce/request tools restricted to verified published catalog/knowledge; no automatic external payments, booking confirmations, refunds, or side-effecting tools without explicit human approval. Keep `CHICHI_REQUESTS_MODE=local` unless an approved business endpoint is separately verified.
- **Limits:** set `max_cost_microusd` on the provider route as a per-request/per-route cost guard; set Agent Studio `max_calls` (for example 2–4 for pilot) and `max_depth` (1–2); use gateway allowlists and rate limits. Note: ChiChi has no built-in monthly billing quota; enforce monthly spend limits with the provider account/billing alerts.
- **Human supervision:** a named operator monitors inbox/alerts during pilot windows; handoff/escalation routes to a monitored human queue. Keep `CHICHI_GO_LIVE=false` outside approved test windows until sign-off; stop immediately on any stop condition.
- **Backup checkpoint:** create and verify a backup (database + `.env`/`APP_KEY` + storage) immediately before activation. Record archive path/checksum/size and the last verified restore drill date.
- **Rollback:** know how to set `CHICHI_GO_LIVE=false`/stop service, restore previous binary/config, disable feature flags, and restore the pre-pilot backup into a new empty target if data corruption occurs.

## 2. Entry prerequisites (all must be evidenced before live enablement)

1. Authorized provider account/key and explicit permission to use it for this pilot; model ID and region/data-handling terms reviewed.
2. Authorized channel account/gateway ownership (e.g. GOWA device, GramRift account, Telegram bot, email provider) and test recipient allowlist; gateway URL/credentials/secret documented privately. For GOWA, verify the effective global and per-device webhook routing: an explicit approved HTTPS ChiChi destination (device-specific preferred), explicit event selection (for example `message,message.ack`), HMAC secret, and no unintended public/test fallback such as `webhook.site`; keep global `WHATSAPP_WEBHOOK` empty unless an owner-approved destination exists, confirm `WHATSAPP_WEBHOOK_DEVICE_MERGE_GLOBAL=false` so device and global legs do not duplicate delivery, and inspect `GET /devices/{device_id}/webhook` and global configuration without printing secrets. Note that with empty global config, clearing the device webhook leaves no forwarding destination. GOWA REST must be published only on `127.0.0.1:3000` (never `3000:3000`, `0.0.0.0`, or IPv6 wildcard); host ChiChi/browser use `http://127.0.0.1:3000`, while any authorized container consumer must use a trusted Docker internal network and service DNS/internal port, not a LAN host binding. Keep `APP_BASIC_AUTH` enabled (`APP_ALLOW_UNAUTHENTICATED=false`). Verify exposure with `docker port`, Windows listening sockets (loopback only), a failed LAN-interface request, and unauthenticated `401` checks.
2a. Named pilot owner has explicitly accepted the pilot scope, authorized provider/channel accounts, spending/reliability limits, retention/RPO/RTO, stop conditions, and emergency-disable procedure.
3. DNS/TLS/reverse proxy configured; `APP_URL=https://...`; `TRUSTED_PROXIES` lists only the proxy; `SESSION_SECURE_COOKIE=true`, `SESSION_ENCRYPT=true`, `SESSION_HTTP_ONLY=true`; firewall blocks direct app/DB/manager access.
4. `chichi:config-check` passes on the production-like deployment with zero fatal errors; production preflight startup succeeds.
5. Database is dedicated, migrations applied, native backup/restore procedure tested in disposable target; at least one verified backup exists with same `APP_KEY`.
6. Structured JSON logs are collected externally; alerts configured for readiness, 5xx, queue backlog, delivery unknown, auth failures, provider errors, backup failure; test alert received by designated operators.
7. AI provider route and Agent Studio profile verified in isolation with synthetic messages; tool allowlist/knowledge/catalog prepared; commerce actions restricted/human-approved.
8. Channel sandbox test completed: signed webhook accepted, allowlist enforced, duplicate webhook deduplicated, outbound reply observed in sandbox, no duplicate/unknown side effect.
9. Support/operator staff trained on inbox, handoff, delivery_unknown reconciliation, emergency stop, and incident contact path.
8. For public HTTPS staging, use a dedicated owner-authorized hostname and publicly trusted certificate through an authorized reverse proxy/tunnel, expose only `POST /api/webhooks/gowa`, set `APP_URL=https://...`, `TRUSTED_HOSTS` to that hostname, and `TRUSTED_PROXIES` to the exact proxy IP/CIDR (never `0.0.0.0/0`). Preserve the raw body/signature headers, enforce body/timeout limits, disable caching and proxy POST retries, and verify certificate renewal/failure recovery. Confirm the GOWA container can resolve and validate TLS for the endpoint using non-message health/connectivity checks; keep GOWA REST loopback-only, global webhook empty, and device webhook unset until all checks pass. Teardown removes the public route/staging services after owner confirmation and restores the disabled webhook state.

10. WebChat/origin allowlist exact HTTPS origin if Website Chat is the chosen pilot channel; if only API-level testing is authorized, keep Website Chat disabled and test via approved sandbox/API only.

## 3. Activation sequence

1. **Freeze baseline:** record git revision/version, `.env` checksum (not contents), database migration count, feature flags, provider route limits, channel allowlist, and backup checksum in the pilot log.
2. **Backup and verify:** create fresh backup + verify checksum; confirm restore prerequisite; keep old deployment artifact ready.
3. **Configure pilot safely:** keep `CHICHI_GO_LIVE=false`, campaigns/CRM advanced/payments/booking/TTS/RAG/MCP/evaluations off unless specifically scoped/approved. Enable only `CHICHI_UNIFIED_PROVIDER_ENABLED` (if using unified provider), configure the verified provider route with cost cap and optional fallback only if verified, configure the one selected channel with explicit allowlist, publish limited catalog/knowledge, and restrict Studio tools. Set `CHICHI_FEATURE_FLAGS_LOCKED=true` after configuration if dashboard changes are not part of the pilot.
4. **Preflight:** run `chichi:config-check`; start `chichi start`; verify `/up`, `/api/health/live`, `/api/health/ready`, `/api/version`, JSON request logs, authenticated `GET /admin`, and backup/alert pipeline.
5. **Enable live switch narrowly:** set `CHICHI_GO_LIVE=true` and restart; confirm only the intended allowlisted sandbox channel can deliver; keep all other channels disabled.
6. **Synthetic smoke:** send one allowlisted sandbox message through the real channel; verify AI reply, trace/usage accounting, exact business facts, no duplicate outbound, and no unexpected tool action. Repeat duplicate webhook/retry-safe checks; if provider is unavailable, check system fails safely with no duplicate delivery.
7. **Controlled observation window:** run bounded test traffic with the designated synthetic/authorized recipients; watch inbox, delivery states, provider usage/cost, error rates, queue depth, logs, and backup checkpoint. Capture metrics and operator notes.
8. **Checkpoint review:** compare against success/stop criteria; either continue under approved limits, pause with `CHICHI_GO_LIVE=false`, or roll back. Do not expand to additional channels/providers without repeating sandbox validation and approval.

## 4. Emergency disable and rollback

- **Immediate stop:** set `CHICHI_GO_LIVE=false` in `.env` (or stop `chichi start` via service manager). Restart/stop all processes so webhooks/workers stop live processing; keep gateway webhooks isolated/rejected at the gateway or proxy if needed. Do not delete data. For GOWA, remember ChiChi's live switch does not disable GOWA's own webhook delivery: remove/repoint/clear any unapproved or unsafe GOWA webhook destination or disconnect/stop GOWA as required during emergency isolation.
- **Disable feature:** turn affected feature flag off (or `CHICHI_FEATURE_FLAGS_LOCKED=true` with all optional flags false), restart, verify `/up`/`/api/health/ready`.
- **Investigate:** collect request IDs/logs (no secrets), audit events, traces, delivery states, provider usage; preserve backup and files for diagnosis.
- **Rollback application/config:** deploy previous binary + previous `.env`/feature flags if no incompatible schema; otherwise restore verified pre-pilot backup into a new empty target, validate with same `APP_KEY`, and cut over during maintenance. Never restore over the live database.
- **Rollback network hardening:** if the loopback-only GOWA binding breaks a legitimate authorized consumer, do not silently publish a wildcard/LAN binding or create a broad firewall exception. With explicit owner approval, either move the consumer onto an existing trusted Docker internal network using GOWA service DNS/internal port, or temporarily restore the previous Compose port mapping from the private backup, recreate only `whatsapp_go` with `docker compose up -d --no-build whatsapp_go`, verify image/mounts/session, and report the temporary exposure so loopback-only binding is restored promptly.
- **Unknown deliveries:** mark for human reconciliation with the channel provider; never blindly retry `delivery_unknown` or ambiguous external actions.

## 5. Success metrics and stop conditions

### Suggested pilot success metrics (record actual values; do not assume thresholds)

- Readiness remains healthy during observation window; zero unexplained process restarts.
- Requested allowlisted sandbox messages processed; zero duplicate outbound messages for retries/duplicate webhooks.
- Zero unauthorized tool/action mutations and zero `delivery_unknown` without documented reconciliation.
- AI responses use verified catalog/knowledge facts; unsupported policies refused; human handoffs reach the monitored queue.
- Provider error rate/latency and per-request cost remain within pilot limits; monthly provider spend cap not exceeded.
- No secrets in logs/UI/reports; backup created/verified; alert delivery verified.
- Operator can locate conversations, reply/handoff, inspect traces/usage, and execute emergency stop.

### Stop conditions (pause immediately and investigate)

- Any actual data loss/corruption, cross-workspace data exposure, secret exposure, or unauthorized external side effect.
- Duplicate outbound message or unreconciled `delivery_unknown`/ambiguous payment/booking/tool action.
- Readiness failure >5 minutes, repeated crash loop, or database/backup integrity concern.
- Provider/channel error spike or cost budget breach; unhandled human handoff/escalation.
- Any live integration fails verification or authorization cannot be evidenced.
- Missing/failed backup or inability to complete a verified restore test.

## 6. Current Phase 6 authorization status

Phase 6 local/staging hardening and controlled tests are performed with synthetic data and local mock providers/gateways. No authorized live provider or channel sandbox credentials were provided in this environment, and no live customer messages, real payments, bookings, or external transactions were performed. Therefore activation steps requiring live credentials remain **BLOCKED/NOT TESTED** until the prerequisites above are supplied and verified. Keep production `CHICHI_GO_LIVE=false` and existing port `8081` untouched until an authorized pilot owner completes sandbox validation and sign-off.
