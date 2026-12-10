"""Synthetic reference plugin, local development only."""
import json
from http.server import BaseHTTPRequestHandler, HTTPServer
from urllib.parse import urlparse, parse_qs
class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        url = urlparse(self.path)
        sku = parse_qs(url.query).get("sku", [""])[0]
        if url.path != "/stock" or sku not in {"DEMO-1", "DEMO-2"}:
            self.send_error(404)
            return
        data = json.dumps({"sku": sku, "stock": {"DEMO-1": 5, "DEMO-2": 0}[sku]}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)
if __name__ == "__main__":
    HTTPServer(("127.0.0.1", 8099), Handler).serve_forever()
