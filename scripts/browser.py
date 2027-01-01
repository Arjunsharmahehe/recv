"""Send real files through the embedded page to a loopback agent."""
import json
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile

from playwright.sync_api import sync_playwright, expect

signal.alarm(60)
binary = Path(sys.argv[1]).resolve()


def transfer(browser, width):
    with tempfile.TemporaryDirectory() as tmp, subprocess.Popen(
        [binary, "--agent", "--bind", "127.0.0.1", "-p", "0", tmp],
        stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True,
    ) as proc:
        def event(kind):
            data = json.loads(proc.stdout.readline())
            assert data["event"] == kind, data["event"]
            return data

        try:
            url = event("ready")["url"]
            page = browser.new_page(ignore_https_errors=True, viewport={"width": width, "height": 800})
            errors, uploads = [], []
            page.on("pageerror", errors.append)
            page.on("request", lambda r: uploads.append(r.url) if r.url.endswith("/upload") else None)
            page.goto(url.rstrip("/") if width == 360 else url)
            event("connected")
            files = {".env": b"TEST=1\n", "long-" * 25 + ".bin": bytes(range(256))}
            with page.expect_file_chooser() as chooser:
                page.locator("#drop").click()
            chooser.value.set_files([
                {"name": name, "mimeType": "application/octet-stream", "buffer": data}
                for name, data in files.items()
            ])
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            for decision in ("deny", "approve"):
                page.locator("#send").click()
                offer = event("offer")
                assert offer["files"] == [{"name": k, "size": len(v)} for k, v in files.items()]
                assert not uploads and not list(Path(tmp).iterdir())
                proc.stdin.write(f"{decision} {offer['id']}\n")
                proc.stdin.flush()
                if decision == "deny":
                    event("denied")
                    expect(page.locator("#status")).to_contain_text("declined")
            expect(page.locator("#success")).to_be_visible()
            expect(page.locator("#again")).to_be_hidden()
            assert uploads == [url + "upload"]
            assert {p.name: p.read_bytes() for p in Path(tmp).iterdir()} == files
            assert not errors, errors
            assert proc.wait(timeout=8) == 0
            page.close()
        finally:
            if proc.poll() is None:
                proc.terminate()


with sync_playwright() as playwright:
    browser = playwright.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
    for width in (360, 1280):
        transfer(browser, width)
        print(f"Browser transfer passed at {width}px")
    browser.close()
