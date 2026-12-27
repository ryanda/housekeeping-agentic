#!/bin/sh
# Pasang cchat dari GitHub Release. Pemakaian:
#   curl -fsSL https://raw.githubusercontent.com/ryanda/housekeeping-agentic/main/install.sh | sh
# Opsi lewat env: VERSION=v0.1.0  INSTALL_DIR=/usr/local/bin
set -eu

REPO="ryanda/housekeeping-agentic"
INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux)  os=linux ;;
  *) echo "OS tidak didukung: $(uname -s). Untuk Windows unduh .zip dari Releases." >&2; exit 1 ;;
esac
case "$(uname -m)" in
  arm64|aarch64) arch=arm64 ;;
  x86_64|amd64)  arch=amd64 ;;
  *) echo "Arsitektur tidak didukung: $(uname -m)" >&2; exit 1 ;;
esac

if [ -z "${VERSION:-}" ]; then
  VERSION=$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" |
    sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n1)
  [ -n "$VERSION" ] || { echo "Gagal menentukan versi terbaru." >&2; exit 1; }
fi

name="cchat_${VERSION}_${os}_${arch}.tar.gz"
base="https://github.com/$REPO/releases/download/$VERSION"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Mengunduh $name ..."
curl -fsSL "$base/$name" -o "$tmp/$name"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"

want=$(grep " $name\$" "$tmp/checksums.txt" | awk '{print $1}')
[ -n "$want" ] || { echo "Checksum untuk $name tidak ditemukan." >&2; exit 1; }
if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/$name" | awk '{print $1}')
else got=$(shasum -a 256 "$tmp/$name" | awk '{print $1}'); fi
[ "$want" = "$got" ] || { echo "Checksum tidak cocok, dibatalkan." >&2; exit 1; }

tar -xzf "$tmp/$name" -C "$tmp"
if [ -w "$INSTALL_DIR" ]; then mv "$tmp/cchat" "$INSTALL_DIR/cchat"
else echo "Butuh sudo untuk menulis ke $INSTALL_DIR"; sudo mv "$tmp/cchat" "$INSTALL_DIR/cchat"; fi

echo "Terpasang: $INSTALL_DIR/cchat"
"$INSTALL_DIR/cchat" -version
