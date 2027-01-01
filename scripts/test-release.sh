#!/bin/sh
# Exercise the public installer without touching GitHub or the user's home.
set -eu
cd "$(dirname "$0")/.."
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
export DIST_DIR="$root/dist"
mkdir "$DIST_DIR"
version=$(go run . --version)
version=${version#recv }
touch "$DIST_DIR/recv_${version}_stale.tar.gz"
./scripts/release.sh
(cd "$DIST_DIR" && sha256sum -c SHA256SUMS)
test "$(wc -l < "$DIST_DIR/SHA256SUMS")" -eq 6
for target in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do
  name="recv_${version}_${target}.tar.gz"
  line=$(cd "$DIST_DIR" && sha256sum "$name")
  grep -Fxq "$line" "$DIST_DIR/install.sh"
  grep -Fxq "$line" "$DIST_DIR/SHA256SUMS"
  mkdir "$root/$target"
  tar -xzf "$DIST_DIR/$name" -C "$root/$target"
  test -x "$root/$target/recv"
  test ! -e "$root/$target/skills/embed.go"
  for file in README.md LICENSE THIRD_PARTY_LICENSES install.sh skills/recv/SKILL.md skills/recv/windows.md; do
    cmp "$file" "$root/$target/$file"
  done
  go version -m "$root/$target/recv" > "$root/build"
  grep -Fq "GOOS=${target%_*}" "$root/build"
  grep -Fq "GOARCH=${target#*_}" "$root/build"
done

cmp install.ps1 "$DIST_DIR/install.ps1"
for arch in amd64 arm64; do
  exe="recv_${version}_windows_$arch.exe"
  go version -m "$DIST_DIR/$exe" > "$root/build"
  grep -Fq "GOOS=windows" "$root/build"
  grep -Fq "GOARCH=$arch" "$root/build"
  grep -Fq "$exe" "$DIST_DIR/SHA256SUMS"
done

export HOME="$root/home" PATH="$root:$PATH" version
mkdir "$HOME"
cat > "$root/curl" <<'STUB'
#!/bin/sh
set -eu
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64) arch=arm64 ;;
  *) exit 1 ;;
esac
name="recv_${version}_linux_${arch}.tar.gz"
test "$6" = "https://github.com/Arjunsharmahehe/recv/releases/download/v$version/$name"
test "$7" = "-o"
cp "$DIST_DIR/$name" "$8"
if [ "${CORRUPT:-}" = yes ]; then printf x >> "$8"; fi
STUB
chmod +x "$root/curl"
cat > "$root/uname" <<'STUB'
#!/bin/sh
echo MINGW64_NT-10.0
STUB
chmod +x "$root/uname"
if sh < "$DIST_DIR/install.sh" 2>"$root/error"; then
  echo "Unexpected Windows installation" >&2
  exit 1
fi
grep -q 'install.ps1 in PowerShell' "$root/error"
rm "$root/uname"
if CORRUPT=yes sh < "$DIST_DIR/install.sh" 2>"$root/error"; then
  echo "Accepted corrupted download" >&2
  exit 1
fi
grep -q 'Checksum mismatch' "$root/error"
test ! -e "$HOME/.local/bin/recv"
test ! -e "$HOME/.agents"
for attempt in 1 2; do
  echo "Testing install attempt $attempt"
  sh < "$DIST_DIR/install.sh" > "$root/prompt"
  grep -q 'recv --doctor' "$root/prompt"
done
binary="$HOME/.local/bin/recv"
skill="$HOME/.agents/skills/recv/SKILL.md"
test "$("$binary" --version)" = "recv $version"
cmp skills/recv/SKILL.md "$skill"
printf 'custom skill\n' > "$skill"
if sh < "$DIST_DIR/install.sh" 2>"$root/error"; then
  echo "Unexpected success with modified skill" >&2
  exit 1
fi
grep -q 'existing skill differs' "$root/error"
test "$(cat "$skill")" = "custom skill"
python3 scripts/smoke.py "$binary"
