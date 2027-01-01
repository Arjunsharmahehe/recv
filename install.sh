#!/bin/sh
set -eu
cd "$(dirname "$0")"
bin="${HOME}/.local/bin"
mkdir -p "$bin"
./recv --install-skill
install -m 755 ./recv "$bin/recv"
echo "Installed $bin/recv. Keep $bin on PATH and restart your agent to discover the skill."

cat <<'PROMPT'

Paste this into your agent on this computer:

Use the recv skill to help me receive a test file from my phone over Wi-Fi.
If needed, read ~/.agents/skills/recv/SKILL.md and run ~/.local/bin/recv.
Run recv --doctor first. Check the LAN address, port and firewall, then
start a private one-shot agent session for one small test image. Show me
the QR code and certificate fingerprint. If I cannot connect, diagnose
the issue with me. Ask before changing firewall or network settings.
Approve only my expected test image and confirm where it was saved.
PROMPT
