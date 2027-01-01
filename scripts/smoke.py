"""Exercise the release binary's agent protocol on loopback only."""
import concurrent.futures
import hashlib
import http.client
import json
import os
import re
from pathlib import Path
import shutil
import signal
import ssl
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit

if os.name != "nt":
    signal.alarm(30)
binary = Path(sys.argv[1]).resolve()
with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    env = dict(os.environ, HOME=tmp, USERPROFILE=tmp)
    for _ in range(2):
        subprocess.run([binary, "--install-skill"], env=env, check=True)
    expected = Path("skills/recv/SKILL.md").read_bytes()
    if os.name == "nt":
        expected += Path("skills/recv/windows.md").read_bytes()
    assert (root / ".agents/skills/recv/SKILL.md").read_bytes() == expected
    inbox = root / "incoming"
    proc = subprocess.Popen(
        [binary, "--agent", "--bind", "127.0.0.1", "-p", "0", str(inbox)],
        stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True, env=env,
    )

    def event(kind):
        record = json.loads(proc.stdout.readline())
        assert record["event"] == kind, record["event"]
        return record

    def decide(action, offer_id):
        proc.stdin.write(f"{action} {offer_id}\n")
        proc.stdin.flush()

    try:
        ready = event("ready")
        qr = Path(ready["qr_path"])
        if os.name != "nt":
            assert qr.stat().st_mode & 0o077 == 0
        assert qr.read_bytes().startswith(b"\x89PNG")
        if shutil.which("zbarimg"):
            assert subprocess.check_output(["zbarimg", "-q", "--raw", qr], text=True).strip() == ready["url"]
        url = ready["url"]
        assert re.fullmatch(r"/[a-km-np-z2-9]{4}/", urlsplit(url).path)
        origin = url.rsplit("/", 2)[0]
        port = int(origin.rsplit(":", 1)[1])
        cert = ssl.get_server_certificate(("127.0.0.1", port))
        digest = hashlib.sha256(ssl.PEM_cert_to_DER_cert(cert)).digest()
        assert digest == bytes.fromhex(ready["fingerprint_sha256"])
        context = ssl.create_default_context(cadata=cert)
        # Offer both protocols like a browser. A release without HTTP/2
        # support must not negotiate h2 and then reset the connection.
        context.set_alpn_protocols(["h2", "http/1.1"])

        def request(route, data=None, ticket="", *, base=url, headers=None):
            # urllib forces Connection: close. On Windows, a close with an
            # unread POST body can reset the socket before the 403 arrives.
            # Use HTTP/1.1 defaults and close only after reading the response.
            conn = http.client.HTTPSConnection("127.0.0.1", port, context=context, timeout=8)
            fields = {"Origin": origin} if headers is None else headers
            try:
                conn.request("GET" if data is None else "POST", urlsplit(base + route).path,
                             body=data, headers={"X-Ticket": ticket, **fields})
                with conn.getresponse() as response:
                    return response.status, response.read()
            finally:
                conn.close()

        assert request("/", base=origin)[0] == 404
        assert request("/wrong-session/", base=origin)[0] == 404
        assert request("", headers={"Host": "other.invalid"})[0] == 404
        assert request(urlsplit(url).path.rstrip("/").upper(), base=origin)[0] == 307
        assert request("") == (200, Path("internal/receive/web/index.html").read_bytes())
        assert request("commit-mono.woff2") == (200, Path("internal/receive/web/commit-mono.woff2").read_bytes())
        event("connected")
        offer = b'[{"name":"example.txt","size":3}]'
        for headers in ({}, {"Origin": "null"}, {"Origin": "https://other.invalid"}):
            assert request("offer", offer, headers=headers)[0] == 403
        with concurrent.futures.ThreadPoolExecutor() as pool:
            first = pool.submit(request, "offer", offer)
            old = event("offer")["id"]
            decide("deny", old)
            event("denied")
            assert first.result()[0] == 403
            second = pool.submit(request, "offer", offer)
            current = event("offer")
            assert current["files"] == json.loads(offer)
            decide("approve", old)
            event("invalid_decision")
            assert not list(inbox.iterdir())
            decide("approve", current["id"])
            event("approved")
            status, key = second.result()
            assert status == 200 and re.fullmatch(rb"[0-9a-f]{32}", key)
            assert request("upload", b"abc", key.decode(), headers={})[0] == 403
            assert not list(inbox.iterdir())
            assert request("upload", b"abc", key.decode())[0] == 204
            saved = event("saved")
            assert Path(saved["path"]) == inbox / "example.txt"
            assert Path(saved["path"]).read_bytes() == b"abc"
            assert event("complete")["id"] == current["id"]
            event("stopped")
            assert proc.wait(timeout=7) == 0
            assert not qr.exists()
    finally:
        if proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=7)
print("Agent handoff passed")
