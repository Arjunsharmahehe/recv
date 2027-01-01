#!/bin/sh
set -eu
cd "$(dirname "$0")"
bin="${HOME}/.local/bin"
mkdir -p "$bin"
./recv --install-skill
install -m 755 ./recv "$bin/recv"
echo "Installed $bin/recv. Keep $bin on PATH and restart your agent to discover the skill."
