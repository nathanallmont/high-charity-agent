"""Stands in for High Charity: accepts one key and refuses any other."""
import http.server, json, sys


class Handler(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        sent = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        ok = sent["p_key"] == sys.argv[1]
        body = json.dumps({"ok": True, "name": "Test"} if ok else {"ok": False, "error": "key"}).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


http.server.HTTPServer(("127.0.0.1", 9462), Handler).serve_forever()
