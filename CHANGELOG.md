# recv v0.3.0

## Shorter URLs and faster transfers

Session links now end in a four-character code like `/k7mp/`. Type the link or scan the QR code. Repeated incorrect guesses are rate limited. HTTPS, manual approval, one-use upload tickets and overwrite protection remain in place.

- A 256 MiB Chromium upload reached 1.9× the previous throughput over loopback HTTPS. Wi-Fi speeds depend on your network and devices.
- Saving a 1 KiB file allocated 99% fewer bytes.
- Saving 100 files with the same name was 3.3× faster.
- The Linux x64 executable was 7.7% smaller.

See the [benchmark results](https://github.com/Arjunsharmahehe/recv/blob/v0.3.0/PERFORMANCE.md) for test conditions and reproduction steps.

Run `recv update` to upgrade a standard installation from v0.1.2 or later.

# recv v0.2.0

## Native Windows receiver

Install on Windows x64 or ARM64 from PowerShell:

```powershell
irm https://github.com/Arjunsharmahehe/recv/releases/latest/download/install.ps1 | iex
```

- Receive files with the same QR code, HTTPS, terminal approval and agent workflow.
- Run `recv --doctor` to check storage, hard links and the listening address.
- Run `recv update` for verified updates of the standard installation.
- Choose a local NTFS folder. Windows executables are unsigned. Portable users
  should verify the binary with `Get-FileHash` against `SHA256SUMS`.

Linux and macOS users can upgrade with `recv update` from v0.1.2.

# recv v0.1.2

## Update from the terminal

Run `recv update` on Linux or macOS to install a newer stable release.
The updater verifies the archive checksum and binary version before
replacing the standard installation. It preserves customized agent skills.

**Upgrading from v0.1.1 or earlier?** Run the installer once to get the
new command. Older versions treat `update` as a destination directory.

```sh
curl -fsSL https://github.com/Arjunsharmahehe/recv/releases/latest/download/install.sh | sh
```

The installer now explains that the Windows receiver is still pending.
Windows users can send files from a browser.

# recv v0.1.1

## Updated browser upload page

- Switch between warm dark and light paper themes.
- Use the compact header and new folder icon to choose files.
- Review long filenames more easily on phones, with file sizes on a separate line.
- Load Commit Mono directly from the receiver, even offline.

The transfer protocol and agent commands are unchanged.

## Install or update

```sh
curl -fsSL https://github.com/Arjunsharmahehe/recv/releases/latest/download/install.sh | sh
```

Restart recv to use the updated page.

# recv v0.1.0

Initial public release for Linux and macOS on amd64 and arm64.

- Receive files from a browser over local HTTPS with a built-in QR code.
- Review names and sizes before upload, then stream files to a private destination.
- Run one-shot transfers, set idle and size limits, and diagnose local connectivity.
- Let an agent show the QR, review each offer and approve it through stdin.
- Install the embedded recv skill globally for the current user with the included installer.

The receiver uses a temporary self-signed certificate. Compare the displayed
fingerprint before proceeding. The sender needs a browser on the same IPv4 subnet.

## Install

```sh
curl -fsSL https://github.com/Arjunsharmahehe/recv/releases/latest/download/install.sh | sh
```

The installer prints a first-run prompt for your agent, including connectivity
checks and a test upload. Inspect the script before running if preferred.
