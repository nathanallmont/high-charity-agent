"""Takes the agent's address as soon as the service appears, and prints whatever it is sent."""
import http.server, os, time


class Handler(http.server.BaseHTTPRequestHandler):
    def answer(self):
        print(self.path, self.rfile.read(int(self.headers.get("Content-Length", 0))).decode(), flush=True)
        self.send_response(200)
        self.send_header("Content-Length", "2")
        self.end_headers()
        self.wfile.write(b"{}")

    do_GET = do_POST = answer


while not os.path.exists("/etc/systemd/system/high-charity-agent.service"):
    time.sleep(0.01)
http.server.HTTPServer(("127.0.0.1", 8462), Handler).serve_forever()
