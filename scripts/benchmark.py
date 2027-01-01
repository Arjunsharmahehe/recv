"""Compare release binaries using real Chromium uploads over loopback HTTPS.

Use the same Playwright setup as scripts/browser.py. Point TMPDIR at the
destination filesystem to measure it instead of the system temp directory.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import statistics
import subprocess
import tempfile

from playwright.sync_api import sync_playwright


def upload(browser, binary, source, digest, dest):
    with subprocess.Popen(
        [binary, "--agent", "--no-qr", "--bind", "127.0.0.1", "-p", "0", dest],
        stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True,
    ) as proc:
        def event(kind):
            record = json.loads(proc.stdout.readline())
            if record["event"] != kind:
                raise RuntimeError(record)
            return record

        page = browser.new_page(ignore_https_errors=True)
        try:
            url = event("ready")["url"]
            page.goto(url)
            event("connected")
            page.locator("#picker").set_input_files(source)
            page.locator("#send").click()
            offer = event("offer")
            if offer["files"] != [{"name": source.name, "size": source.stat().st_size}]:
                raise RuntimeError(offer)
            proc.stdin.write(f"approve {offer['id']}\n")
            proc.stdin.flush()
            page.locator("#success").wait_for(timeout=120_000)
            # Browser request start through the receiver's final response.
            # Exclude startup, approval, UI rendering and verification.
            protocol, ms = page.evaluate("""url => {
                const [entry] = performance.getEntriesByName(url)
                return [entry.nextHopProtocol, entry.responseEnd - entry.requestStart]
            }""", url + "upload")
            if proc.wait(timeout=8):
                raise RuntimeError("receiver exited unsuccessfully")
            with (dest / source.name).open("rb") as saved:
                if hashlib.file_digest(saved, "sha256").digest() != digest:
                    raise RuntimeError("contents differ")
            return protocol, ms
        finally:
            if proc.poll() is None:
                proc.terminate()
            page.close()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binaries", nargs="+", type=Path)
    parser.add_argument("--mib", type=int, default=128)
    parser.add_argument("--runs", type=int, default=7)
    args = parser.parse_args()
    if min(args.mib, args.runs) < 1:
        parser.error("size and runs must be positive")
    samples = {path.resolve(): [] for path in args.binaries}
    with tempfile.TemporaryDirectory() as root, sync_playwright() as playwright:
        source = Path(root) / "upload.bin"
        digest = hashlib.sha256()
        with source.open("wb") as f:
            for _ in range(args.mib):
                block = os.urandom(1 << 20)
                f.write(block)
                digest.update(block)
        browser = playwright.chromium.launch(executable_path=os.getenv("CHROMIUM_BIN"))
        print(f"Chromium {browser.version}, {args.mib} MiB, temp directory {root}")
        for i in range(args.runs):
            for binary in (reversed(samples) if i % 2 else samples):
                with tempfile.TemporaryDirectory(dir=root) as dest:
                    proto, ms = upload(browser, binary, source, digest.digest(), Path(dest))
                    samples[binary].append(ms)
                    print(f"{binary} {proto} {ms:.1f} ms", flush=True)
        browser.close()
    for binary, times in samples.items():
        ms = statistics.median(times)
        print(f"{binary} ({binary.stat().st_size} bytes) median {ms:.1f} ms, "
              f"{args.mib * 1000 / ms:.1f} MiB/s")


if __name__ == "__main__":
    main()
