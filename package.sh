#!/bin/sh
# Builds the installers and the download zips into ./dist from source.
#   sh package.sh              all three (windows, linux, mac)
#   sh package.sh windows      one system only (also: linux, mac)
# Needs Go 1.24 or newer and either `zip` or 7-Zip (`7z`). Works on Linux, macOS and Windows (Git Bash); every system is cross-compiled.
# Result: dist/SimpleVoice-OBS-Setup-<version>-Windows.zip, ...-Linux.zip, ...-macOS.zip, each holding the installer, LICENSE and THIRD-PARTY-NOTICES.txt.
set -e
cd "$(dirname "$0")"
VER=$(sed -n 's/^const version = "\([^"]*\)".*/\1/p' relay/main.go | head -1)
[ -n "$VER" ] || { echo "version not found in relay/main.go"; exit 1; }
WHICH=${1:-all}
case "$WHICH" in all|windows|linux|mac) ;; *) echo "usage: sh package.sh [all|windows|linux|mac]"; exit 2;; esac

mkzip() { # mkzip <zip file> <folder> <file names inside the folder...>
  out=$1; dir=$2; shift 2
  rm -f "$out"
  if command -v zip >/dev/null 2>&1; then (cd "$dir" && zip -q -X "$out" "$@")
  else (cd "$dir" && 7z a -tzip -bso0 -bsp0 "$out" "$@"); fi
}
pack() { # pack <script> <installer file> <zip suffix>
  sh "./$1" >/dev/null
  rm -rf "dist/pack-$3"; mkdir -p "dist/pack-$3"
  cp "dist/$2" LICENSE THIRD-PARTY-NOTICES.txt "dist/pack-$3/"
  mkzip "$PWD/dist/SimpleVoice-OBS-Setup-$VER-$3.zip" "dist/pack-$3" "$2" LICENSE THIRD-PARTY-NOTICES.txt
  rm -rf "dist/pack-$3"
  echo "dist/SimpleVoice-OBS-Setup-$VER-$3.zip"
}
mkdir -p dist
[ "$WHICH" = all ] || [ "$WHICH" = windows ] && pack windows/build.sh SimpleVoice-OBS-Setup.exe Windows
[ "$WHICH" = all ] || [ "$WHICH" = linux ] && pack linux/build.sh SimpleVoice-OBS-Setup-linux-amd64 Linux
[ "$WHICH" = all ] || [ "$WHICH" = mac ] && pack macos/build.sh SimpleVoice-OBS-Setup-macOS-arm64 macOS
true
