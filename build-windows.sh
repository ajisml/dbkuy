#!/bin/sh
# Build DBKuy Windows (amd64) dari Linux — cara yang terbukti dipakai
# POS Kaskuy dan DBKuy: Wails CLI, BUKAN `go build` silang polos.
# Wails CLI yang memasang tags `desktop,wv2runtime.download,production`,
# ldflags `-w -s -H windowsgui`, resource ikon/manifest/info.json dari
# build/windows/, dan CGO_ENABLED=0 (driver pure Go). `go build` tanpa
# tags itu menghasilkan binary dev tanpa resource — jangan dipakai.
#
# Prasyarat di PATH: Go 1.22.12 dan Wails CLI v2.10.2.
# Hasil: build/bin/dbkuy.exe. Installer NSIS dibangun terpisah dengan
# build/windows/installer/build-installer.sh.
set -eu
cd "$(dirname "$0")"
export GOTOOLCHAIN=local
go version
wails version
wails build -platform windows/amd64
ls -l build/bin/dbkuy.exe
sha256sum build/bin/dbkuy.exe
go version -m build/bin/dbkuy.exe | grep -E 'build\s+-(tags|ldflags)|CGO_ENABLED|GOOS|GOARCH'
