"""Servidor HTTP/TLS local para comparar os clientes do Vereda e do CakePHP."""

import argparse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import ssl
from threading import Lock, Thread
from time import sleep


class Fixture(BaseHTTPRequestHandler):
    attempts = {}
    lock = Lock()

    def do_GET(self):
        status = 200
        if self.path == "/retry":
            run = self.headers.get("X-Fixture-Run")
            with self.lock:
                if run not in self.attempts:
                    self.attempts[run] = True
                    status = 503
                else:
                    del self.attempts[run]
        elif self.path == "/unavailable":
            status = 404
        elif self.path == "/redirect":
            self.send_response(302)
            self.send_header("Location", "/ok")
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        elif self.path == "/timeout":
            sleep(2.5)
        elif self.path != "/ok":
            status = 404
        payload = json.dumps({"header": self.headers.get("X-Editorial-Source", "")}).encode()
        try:
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(payload)))
            self.end_headers()
            self.wfile.write(payload)
        except OSError:
            pass


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, required=True)
    parser.add_argument("--tls-port", type=int, required=True)
    parser.add_argument("--cert", required=True)
    parser.add_argument("--key", required=True)
    args = parser.parse_args()
    with ThreadingHTTPServer(("127.0.0.1", args.port), Fixture) as server, ThreadingHTTPServer(
        ("127.0.0.1", args.tls_port), Fixture
    ) as secure:
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.load_cert_chain(args.cert, args.key)
        secure.socket = tls.wrap_socket(secure.socket, server_side=True)
        Thread(target=secure.serve_forever, daemon=True).start()
        server.serve_forever()
