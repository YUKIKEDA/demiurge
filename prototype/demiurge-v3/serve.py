#!/usr/bin/env python3
"""Demiurge standalone local HTTP server serving dist/index.html."""
import http.server
import os
import socketserver
import sys
from pathlib import Path

PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 8765
DIST_DIR = Path(__file__).resolve().parent / "dist"


class SinglePageHandler(http.server.SimpleHTTPRequestHandler):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, directory=str(DIST_DIR), **kwargs)

    def do_GET(self):
        clean = self.path.split("?", 1)[0].split("#", 1)[0]
        target = DIST_DIR / clean.lstrip("/")
        if clean == "/" or not target.exists():
            self.path = "/index.html"
        return super().do_GET()


if __name__ == "__main__":
    os.chdir(DIST_DIR)
    socketserver.TCPServer.allow_reuse_address = True
    with socketserver.TCPServer(("127.0.0.1", PORT), SinglePageHandler) as httpd:
        print(f"Serving Demiurge v3 on http://127.0.0.1:{PORT}")
        httpd.serve_forever()
