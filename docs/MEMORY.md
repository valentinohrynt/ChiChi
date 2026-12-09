# Persistent conversation memory

[Documentation index](README.md)

Optional, disabled by default:
```dotenv
CHICHI_MEMORY_ENABLED=true
```
Clear configuration cache and restart workers. The conversation scope remains gateway/account/chat/sender (legacy GOWA preserves its original scope). After a confirmed sent turn, the memory service stores the last selected structured filter preferences (category, kind, currency, min/max price, stock and sort), and a rolling extractive summary of up to 12 older delivered customer messages after the ten most recent prior turns. Each excerpt is capped at 200 characters and the overall summary at 2,000. Confirmation commands and request review turns are excluded, and common phone/email patterns are redacted in excerpts. This is not a complete privacy filter or a model-generated abstractive summary. Preferences reflect historical model-selected filters, not guaranteed current customer intent.

Memory is encrypted with APP_KEY. A later turn in the same scope may read preferences and older context as historical data only. The memory snapshot is not used to authorize purchases, and the live catalog still determines prices and publication. Records inactive over 30 days are not read; expired records are not automatically deleted. The older excerpts are rebuilt from retained messages within the last 30 days. For privacy, keep disabled unless the business has authorized retention and sending context to the model provider.

To clear the persisted snapshot for a conversation:
```bash
php artisan chichi:memory-clear MESSAGE_ID
```
The command acquires the conversation lock. It does not delete original chat history, and subsequent activity may rebuild a snapshot from retained messages. For actual erasure, disable memory, stop processing and follow a controlled data retention/deletion procedure for source messages, backups and provider data as well.

## Optional AI summary

Enable CHICHI_AI_SUMMARY_ENABLED=true together with CHICHI_MEMORY_ENABLED=true. An administrator can queue a bounded summary from the conversation detail or `php artisan chichi:summarize MESSAGE_ID`. It uses the selected provider and a dedicated summary-only tool on customer excerpts from up to 30 sent turns in the past 30 days; no transaction review or confirmation commands. The summary is encrypted, treated as historical untrusted context, and expires from context after 30 days. It is generated on demand, not on every message. See [WORKSPACE.md](WORKSPACE.md).
