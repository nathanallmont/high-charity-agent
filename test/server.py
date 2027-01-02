"""Stands in for High Charity: accepts one key and one code, and refuses any other."""
import http.server, json, sys

good = {sys.argv[1]}


class Handler(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        sent = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        joining = self.path.endswith("/listener_join")
        if joining and sent["p_code"] == sys.argv[2]:
            good.add(sent["p_key"])
        ok = sent["p_key"] in good
        body = json.dumps({"ok": True, "name": "Test"} if ok else {"error": "code" if joining else "key"}).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


http.server.HTTPServer(("127.0.0.1", 9462), Handler).serve_forever()
