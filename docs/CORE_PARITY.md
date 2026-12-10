# Core parity — incremental implementation

Reference only: Karat refactor/production-optimization. No Karat changes.

## Optional queue isolation
Set the inherited process environment variable CHICHI_CHATBOT_QUEUE_SHARDS to 2–8 before starting ChiChi (PowerShell: $env:CHICHI_CHATBOT_QUEUE_SHARDS="4"). This is not a .env variable. The supervisor starts the old chatbot queue, each stable conversation shard and a separate social queue, plus the existing catalog and scheduler. Routing uses the conversation scope rather than hardcoded channel names, retaining per-conversation locks and ordering. Shards may collide; this is not dedicated per-account isolation. All HTTP/scheduler/worker processes must inherit the same value. For independently managed workers start all named queues, including chatbot. Drain pending, reserved and delayed jobs before changing shard count or disabling; do not move serialized jobs. A rollback requires draining old shards first. More workers may overload SQLite or shared provider limits: start with 2 in a disposable environment. Unknown sends are never replayed.

## Optional AI checks
CHICHI_INTENT_REVIEW=true enables a fresh tool-isolated intent verifier before a model-generated checkout/booking/quotation draft is created. CHICHI_RESPONSE_REVIEW=true reviews general responses and document syntheses. Both default off. Same configured model/provider; independent context, not an independent vendor. Reviews share the agent call budget and deadline, with a maximum 12 seconds per review. Denial, ambiguity, malformed response or budget exhaustion holds the turn for staff instead of creating a draft or sending an unreviewed answer. Existing explicit confirmation, exact result rendering, private status and gateway delivery guards remain unchanged. CHICHI_RESPONSE_REPAIR=true (requires response review) permits one tool-isolated rewrite after an explicit denial, followed by a mandatory independent re-review. Uncertain results, errors and insufficient budget still hold for staff. No external tool rerun, deterministic result rewrite or post-delivery retraction is implemented. Document review uses only the selected cited evidence.

## Acceptance
Run gofmt on modified Go files, go test ./..., build frontend and binary. Exercise isolated database and mock providers, both feature switches off/on, denied and timed-out reviews, delegation and budgets, same-scope ordering, different scopes, legacy queue drain, social approval, operator reply and scheduler recovery. Verify provider latency and cost. Never enable live accounts for smoke testing. CI remains disabled.

CHICHI_CONTEXT_BOUNDARIES=true limits implicit recent/older history after a persisted transaction submission, including uncertain outcomes, while retaining the receipt and later turns. Explicit outgoing quotes resolve by exact scoped ID even beyond the latest 50 turns. Topic/cancellation boundaries and structured preference state remain unfinished.

Remaining: durable debounce/merge, structured conversation state, full response repair, richer catalog/media delivery and retrieval, per-worker restart/heartbeat, production benchmarks and comprehensive regression suite.

## Optional worker restart
Set inherited process environment CHICHI_RESTART_WORKERS=true before chichi start. Only queue workers restart independently after a confirmed exit, with a two-second backoff and at most three restarts per worker per rolling five minutes. Server/scheduler exit and worker crash loops remain fail-fast. A restart does not reconcile an ambiguous remote send: durable inbox recovery still marks interrupted sending rows unknown. Validate actual process shutdown and restart on Windows and Linux; no live queue load tests have been run.
