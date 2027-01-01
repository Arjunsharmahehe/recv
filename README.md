# recv

**Receive files from a browser on your LAN. Approve each batch in the terminal or through an agent.**

Run `recv . --once`, scan the QR, and choose files on the other device.
Review the names and sizes before the sender uploads anything beyond that
metadata. The receiver exits after one successful batch. No sender app,
account, hosted relay or internet connection is required.

## Install

On Linux or macOS (Intel/AMD 64-bit and ARM64), run:

```sh
curl -fsSL https://github.com/Arjunsharmahehe/recv/releases/latest/download/install.sh | sh
```

This runs a [release installer](https://github.com/Arjunsharmahehe/recv/releases/latest/download/install.sh)
from GitHub. It detects your platform and checks the archive against the
SHA-256 digest embedded in that installer. Only run it if you trust the
publisher. To inspect it first, download the script and read it before
running `sh install.sh`.

### Windows

In PowerShell on Windows x64 or ARM64, run the following if you trust
the [installer](install.ps1).

```powershell
irm https://github.com/Arjunsharmahehe/recv/releases/latest/download/install.ps1 | iex
```

The installer verifies the executable against GitHub's SHA-256 digest,
installs it under `%LOCALAPPDATA%\Programs\recv`, updates your user PATH,
and registers the agent skill. Open a new terminal if needed. Run
`recv --doctor`, then `recv`. Use an NTFS destination with hard-link support.
The installer makes no firewall changes. Only allow inbound access on
trusted private networks.

For portable use, download the matching unsigned `windows_amd64.exe` or
`windows_arm64.exe` release asset and compare `Get-FileHash` with `SHA256SUMS`
before running it. Use `recv --licenses` for license notices.

### Manual download on Linux and macOS

Download the archive for your **receiver** and `SHA256SUMS` from
[GitHub Releases](https://github.com/Arjunsharmahehe/recv/releases/latest).
Choose `linux` or `darwin` (macOS), and `amd64` (Intel/AMD) or `arm64`
(Apple silicon or ARM64 Linux). Windows, Android and iOS can send from a browser.

For example, on Linux x86-64, from the download directory:

```sh
sha256sum --check --ignore-missing SHA256SUMS
mkdir recv-install
tar -xzf recv_0.2.0_linux_amd64.tar.gz -C recv-install
./recv-install/install.sh
```

Check that the archive reports OK before extracting. On macOS use
`shasum -a 256 <archive>` and compare to the corresponding checksum.
The installer adds `~/.local/bin/recv` and a user-global agent skill at
`~/.agents/skills/recv/SKILL.md`. No sudo required. Keep `~/.local/bin`
on PATH. After installation, paste the printed first-run prompt into your agent to check the firewall and receive a test image. Restart your agent to refresh skill discovery. If using a different
skill directory, copy the included `skills/recv` folder there.

Every binary embeds the skill. For a manually copied binary, run
`recv --install-skill` to register it. The installer preserves differing
skill files. Back up a customized skill before replacing it.

## Update

Run `recv update` to check GitHub for a newer stable release. This command
works with the standard user installation on all three platforms. It verifies
the download against GitHub's SHA-256 digest, checks the binary version,
then replaces the executable. Windows keeps the prior image as `recv.exe.previous`. Locally edited skills are preserved.
Normal transfers never check for updates.

On v0.1.1 or earlier, rerun the install command above once to enable
self-update support. Older versions interpret `update` as a
directory. Use `recv ./update` to receive files into a directory with that name.

## Run

```sh
recv
recv . --once
recv ~/Incoming --timeout 10m --max-size 2G
recv --doctor
recv -p 8787 -d ~/Incoming
recv --bind 192.168.1.10 -p 0 -d .
```

Run one command at a time. The default port is 8000. Port 0 selects a free
port. Files go to `~/Downloads/recv` by default. Use a private local
directory on a filesystem that supports hard links. Avoid project folders
where a new .env or other configuration file could be loaded automatically.

1. Share the full printed URL or scan the QR code. A new URL and certificate are generated
   on each launch. Keep the terminal open.
2. Expect a browser warning for the temporary self-signed HTTPS certificate.
   Compare the browser's SHA-256 certificate fingerprint with the terminal
   over a trusted channel before proceeding. If you can't verify it, avoid
   sending secrets. Restart the receiver after 24 hours to renew the certificate.
3. Choose files and click **Request approval**. The browser sends names
   and sizes. Check the sender IP and every filename in the terminal.
4. Type the displayed four characters and press Enter to accept the batch.
   Enter alone or any other answer declines. Ctrl+C stops the receiver.

If the page won't open, check the printed address, Wi-Fi client isolation,
and inbound firewall settings. Use `--bind` to choose the right local address
when multiple adapters are active. Don't forward this port through a router.

## Agent handoff

Ask your agent to “Use recv to get one screenshot from my phone and inspect it.”
The [skill](skills/recv/SKILL.md) covers the handoff and connection diagnostics.
The agent needs an interactive process on a machine reachable from your device.

```sh
recv --agent --max-size 20M "$(mktemp -d)"
```

- Read one JSON object per line from stdout. Diagnostics go to stderr.
  Keep stdin open. Closing it ends the session.
- Display the local `qr_path` from `ready` and the `fingerprint_sha256`.
  The URL and QR grant access to the offer page. Keep them private.
  The PNG is removed on normal exit. Use `--no-qr` for URL only.
- A page visit emits `connected`. Each `offer` contains `id`, `ip`,
  `files` (names and sizes), and total `bytes`. For a matching request,
  write `approve <id>` plus newline to stdin. Otherwise write `deny <id>`.
  An incorrect ID emits `invalid_decision` and leaves the prompt open.
- Expect `approved`, then one `saved` per final path, then `complete` and
  `stopped`. Only `complete` confirms success. A denial, cancellation,
  expiry or failed upload allows a retry. Agent mode forces one successful
  batch and disables desktop alerts. Use `recv --doctor` separately.

## Options and controls

| Option | Behavior |
| --- | --- |
| Directory argument or `-d`, `--dir` | Save here. Flags may come before or after the directory. |
| `-p`, `--port`, `--bind` | Choose a TCP port or local private IPv4 address. |
| `--once` | Exit after the first successful batch. Declined or interrupted transfers don't count. |
| `--timeout 10m` | Stop after inactivity (default 15 minutes, 0 disables). Active requests and uploads keep the process open. |
| `--max-size 2G` | Batch limit in bytes or binary K/M/G/T units. Default and maximum 1T. |
| `--simple` | Approve with y or Y. Enter still declines. |
| `--no-qr` | Hide the QR code. |
| `--no-notify` | Disable optional desktop alerts via notify-send. Alerts include count and sender IP only. |
| `--doctor` | Test local binding, directory writes, hard links and available space. Report UFW configuration where available. |

Diagnostics create the destination if needed and remove the test files.
They never change firewall rules. A UFW hint does not mean the port is blocked.
Use the suggested command only if necessary and on a trusted network.

The sender can see local image previews, an approval countdown, transfer
speed, estimated time remaining and a completion screen. Matching names,
sizes and modification dates are treated as duplicate selections. Send
matching files separately if their contents differ. Cancellation works
during approval or upload. Once the receiver is finishing the save, wait
for confirmation. The terminal shows progress interactively. Set NO_COLOR
to suppress title color.

## Transfer behavior

- Up to 12 offer attempts per minute per IP. The terminal flags hidden
  files and common executable extensions. These warnings can't verify contents.
  Free space is checked before the prompt and again on approval. Space is
  not reserved, so concurrent disk usage can still interrupt a transfer.
- One batch at a time, up to 100 files and 1 TiB total. Approval expires
  after five minutes. The browser has one minute to start an approved upload.
- The browser sends a single binary request with a one-use ticket tied to
  the requesting IP. The receiver checks its length and splits the stream
  using the approved sizes, with a 256 KiB copy buffer.
- Temporary files are staged in the destination. After receiving the body,
  the receiver links each file into place without overwriting existing names.
  Duplicates get numbered suffixes. On Unix, new files are owner-only.
  A filesystem error during publication can leave some complete files saved.
  Windows protects staging files with user and SYSTEM access and leaves crash remnants for manual review. On Unix after a crash, the next launch in the same destination tries to
  clean private staging directories from exited receiver processes. It
  leaves unrelated files and legacy loose .part-* files alone.
- The server provides no file listing or download route. Anyone on the
  subnet with the session link can request approval. Names and sizes are
  sender-provided and cannot establish file contents or sender identity.
  Only accept expected transfers from people you trust.

## Build and install

Use Go 1.24+ on Linux or macOS. QR generation uses [go-qrcode](https://github.com/skip2/go-qrcode), compiled into the executable.

```sh
go build -trimpath -ldflags="-s -w" -o recv .
./install.sh
```

Run `go test -race ./...`, `go vet ./...` and `python3 scripts/smoke.py ./recv`
to exercise the agent protocol on loopback. Install `zbarimg` to verify
that the QR code decodes to the session link. CI requires it on Linux.

The [CI workflow](.github/workflows/ci.yml) runs the receiver on Windows, Linux and
macOS. On Linux it also runs [a Chromium test](scripts/browser.py) at phone
and desktop widths. The browser requests approval, retries after denial
and checks the saved files. Playwright is only needed for this test.

On Linux, run `./scripts/test-release.sh` to build all six builds in a
temporary directory, check their contents and test the generated installer
against local downloads. It uses a temporary home directory. Set
`RELEASE_TAG` to the intended tag to check it against `recv --version`.

Build release archives and checksums with `./scripts/release.sh`. CI checks
tag pushes but does not publish releases. Before publishing, verify that
all four jobs passed for the tagged commit.

## License

[MIT](LICENSE). See [third-party notices](THIRD_PARTY_LICENSES).
