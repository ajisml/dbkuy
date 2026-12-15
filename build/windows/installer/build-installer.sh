#!/usr/bin/env bash
# Build installer NSIS DBKuy 0.2.1 dari exe Windows yang SUDAH jadi.
#
# Pemakaian:
#   ./build-installer.sh [path-ke-dbkuy.exe]
# Bawaan exe: ../../bin/dbkuy.exe (build/bin/dbkuy.exe).
# Hasil:      ../../bin/DBKuy-0.2.1-amd64-installer.exe
#
# Sengaja makensis langsung, BUKAN `wails build -nsis`: exe dibangun
# terpisah, dan project.nsi di folder ini adalah skrip yang dirawat
# (per-user, cek proses, WebView2 terverifikasi). Release v0.2.1
# dibangun dengan NSIS 3.09. Secara bawaan makensis dicari di PATH;
# lokasi lain dapat diberikan lewat MAKENSIS dan, bila perlu, NSISDIR.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$(cd "$SCRIPT_DIR/../../.." && pwd)"
EXE="${1:-$APP_DIR/build/bin/dbkuy.exe}"
MAKENSIS="${MAKENSIS:-$(command -v makensis || true)}"
if [ -n "${NSISDIR:-}" ]; then export NSISDIR; fi

# Binary bootstrapper Microsoft tidak disimpan di repo. Unduh Evergreen
# Bootstrapper resmi dari https://developer.microsoft.com/microsoft-edge/webview2/
# lalu letakkan sebagai tmp/MicrosoftEdgeWebview2Setup.exe. Hash di bawah
# adalah file yang dipakai release v0.2.1 dan dikunci supaya file yang
# tertanam tidak berganti diam-diam; bila memakai bootstrapper yang lebih
# baru, verifikasi penerbitnya lalu perbarui hash ini secara sadar.
BOOTSTRAPPER="$SCRIPT_DIR/tmp/MicrosoftEdgeWebview2Setup.exe"
BOOTSTRAPPER_SHA256="7ebc4ce80143ef89cea86a61ea151502868db6caaa678b8b43660a66ace11c3a"

[ -x "$MAKENSIS" ] || { echo "makensis tidak ditemukan: $MAKENSIS" >&2; exit 1; }
[ -f "$EXE" ] || { echo "exe DBKuy tidak ditemukan: $EXE" >&2; exit 1; }
[ -f "$SCRIPT_DIR/../icon.ico" ] || { echo "ikon tidak ditemukan: $SCRIPT_DIR/../icon.ico" >&2; exit 1; }
[ -f "$BOOTSTRAPPER" ] || { echo "bootstrapper WebView2 tidak ditemukan: $BOOTSTRAPPER" >&2; exit 1; }
printf '%s  %s\n' "$BOOTSTRAPPER_SHA256" "$BOOTSTRAPPER" | sha256sum -c -

EXE="$(realpath "$EXE")"
mkdir -p "$APP_DIR/build/bin"

echo "makensis: $("$MAKENSIS" -VERSION)"
echo "exe:      $EXE ($(stat -c %s "$EXE") byte)"
sha256sum "$EXE"

cd "$SCRIPT_DIR"
"$MAKENSIS" -DARG_WAILS_AMD64_BINARY="$EXE" project.nsi

OUT="$APP_DIR/build/bin/DBKuy-0.2.1-amd64-installer.exe"
echo "installer: $OUT ($(stat -c %s "$OUT") byte)"
sha256sum "$OUT"
