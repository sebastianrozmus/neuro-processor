"""Strażnik cen jako mały serwer HTTP dla gry (CPU, jeden wątek: parser nie jest wielowątkowy).

    python3 serve.py [--port 7791] [--trim]

POST /straznik  {"format": "v28"|"v27", "system", "gra", "player", "reply", "previous": [...], "slots": {nazwa: tekst},
                 "money": [nazwy], "forms": [mianownik, po 1, po 2–4, po 5+], "mode": "check"|"repair"}
           →    {"issues": [...], "before": [...], "text": "...", "changes": [...], "repaired": bool}
GET  /zdrowie   → {"ok": true}
Gra: NEURO_STRAZNIK_URL=http://127.0.0.1:7791 (internal/straznik).
"""
import argparse
import json
import os
import sys
from http.server import BaseHTTPRequestHandler, HTTPServer

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import straznik as S  # noqa: E402

TRIM = False


class Handler(BaseHTTPRequestHandler):
    def _send(self, code, obj):
        body = json.dumps(obj, ensure_ascii=False).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):  # noqa: N802
        if self.path.rstrip("/") == "/zdrowie":
            self._send(200, {"ok": True})
        else:
            self._send(404, {"error": "nie ma"})

    def do_POST(self):  # noqa: N802
        if self.path.rstrip("/") != "/straznik":
            self._send(404, {"error": "nie ma"})
            return
        try:
            req = json.loads(self.rfile.read(int(self.headers.get("Content-Length") or 0)) or b"{}")
            turn = {"player": req.get("player") or "", "gra": req.get("gra") or "", "slots": req.get("slots") or {},
                    "money": req.get("money") or []}
            res = S.guard(turn, req.get("system") or "", req.get("reply") or "", req.get("previous") or [],
                          req.get("format") or "v28", forms=req.get("forms"), mode=req.get("mode") or "check",
                          trim=bool(req.get("trim", TRIM)))
            self._send(200, {k: res[k] for k in ("issues", "before", "text", "changes", "repaired")})
        except Exception as e:  # noqa: BLE001 — gra i tak zostawia kwestię bez zmian
            self._send(500, {"error": f"{type(e).__name__}: {e}"})

    def log_message(self, fmt, *args):
        pass


def main():
    global TRIM
    ap = argparse.ArgumentParser()
    ap.add_argument("--host", default="127.0.0.1")
    ap.add_argument("--port", type=int, default=7791)
    ap.add_argument("--trim", action="store_true", help="tnij nadmiarowe zdania (domyślnie nie)")
    args = ap.parse_args()
    TRIM = args.trim
    S.default_parser()("Rozgrzewka parsera.")
    print(f"strażnik cen: http://{args.host}:{args.port}/straznik", flush=True)
    HTTPServer((args.host, args.port), Handler).serve_forever()


if __name__ == "__main__":
    main()
