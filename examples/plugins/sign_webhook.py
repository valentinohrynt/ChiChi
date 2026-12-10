"""Produce a signed synthetic webhook.test event; no network request."""
import hashlib
import hmac
import json
import os
import sys
if __name__ == "__main__":
    key = os.environ.get("CHICHI_GATEWAY_TEST_SECRET", "")
    if len(key) < 32:
        raise SystemExit("Set a unique test signing secret (32+ characters).")
    body = json.dumps({"event": "webhook.test", "device_id": "demo-account", "payload": {}}, separators=(",", ":")).encode()
    print("X-Hub-Signature-256: sha256=" + hmac.new(key.encode(), body, hashlib.sha256).hexdigest(), file=sys.stderr)
    sys.stdout.buffer.write(body)
