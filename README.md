# recv

[![Latest release](https://img.shields.io/github/v/release/Arjunsharmahehe/recv?label=release)](https://github.com/Arjunsharmahehe/recv/releases/latest)
[![CI](https://github.com/Arjunsharmahehe/recv/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Arjunsharmahehe/recv/actions/workflows/ci.yml)
[![Supported platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-555)](https://github.com/Arjunsharmahehe/recv/releases/latest)

Receive files from any browser on your local network. The sender scans a QR code or types a short link.
You review the filenames and sizes in your terminal before the upload starts.
Files go directly to your computer.

## Install

**Linux and macOS**

```sh
curl -fsSL https://github.com/Arjunsharmahehe/recv/releases/latest/download/install.sh | sh
```

**Windows PowerShell**

```powershell
irm https://github.com/Arjunsharmahehe/recv/releases/latest/download/install.ps1 | iex
```

[Manual downloads](https://github.com/Arjunsharmahehe/recv/releases/latest) are available for x64 and ARM64.

## Receive files

Run this on the computer where you want to save the files.

```sh
recv --once
```

1. On the other device, join the same Wi-Fi network. Scan the QR code or type the link shown in the terminal, for example `https://192.168.1.41:8000/k7mp`.
2. Expect a browser warning for the temporary HTTPS certificate. [Verify its fingerprint](SECURITY.md) against the terminal before sending sensitive files.
3. Choose files and tap **Request approval**.
4. Check the sender IP, filenames and sizes. Type the code shown in the terminal to accept, or press Enter to decline.

Files land in `~/Downloads/recv`. To save one batch in the current folder, run `recv . --once`.

| Command | What it does |
| --- | --- |
| `recv` | Keep receiving until you press Ctrl+C or the session times out |
| `recv --doctor` | Check the network address, port and destination folder |
| `recv update` | Install the latest release |
| `recv --help` | Show all options |

## Using an agent

The installer includes a [skill](skills/recv/SKILL.md) for agents running on your computer. Try asking:

> Use recv to get a screenshot from my phone and help me debug the error.

[MIT license](LICENSE) · [Third-party notices](THIRD_PARTY_LICENSES)
