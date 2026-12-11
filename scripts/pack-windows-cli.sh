#!/usr/bin/env bash
# Packs the signed Windows CLI binaries into the zips the releases ship (the exe, LICENSE, README.md
# and docs/ at the top level, plus a .zip.md5 with the bare hex digest).
#   scripts/pack-windows-cli.sh <tag> <signed-dir> <out-dir>   (reads <signed-dir>/{386,amd64,arm64}/manga-downloader.exe)
set -euo pipefail

usage() {
	echo "usage: $0 <tag> <signed-dir> <out-dir>" >&2
	exit 2
}

[ "$#" -eq 3 ] || usage
tag="$1"
signed="$2"
mkdir -p "$3"
out="$(cd "$3" && pwd)"
root="$(cd "$(dirname "$0")/.." && pwd)"

command -v zip >/dev/null || {
	echo "::error::zip isn't installed, so the Windows archives can't be packed" >&2
	exit 1
}

# 386 is named 32bit-legacy, as the releases have it, so people don't pick it by mistake
declare -A names=(
	[386]="manga-downloader-$tag-windows-32bit-legacy"
	[amd64]="manga-downloader-$tag-windows-amd64"
	[arm64]="manga-downloader-$tag-windows-arm64"
)

# staged outside the checkout, as the other platforms' archives are, so the build of the next run isn't marked modified
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT

for arch in 386 amd64 arm64; do
	exe="$signed/$arch/manga-downloader.exe"
	[ -f "$exe" ] || {
		echo "::error::missing $exe" >&2
		exit 1
	}
	work="$stage/$arch"
	mkdir -p "$work"
	cp "$exe" "$work/"
	# the signed copy may come back without the executable bit; zip stores it, so set it as the archive has it
	chmod 755 "$work/manga-downloader.exe"
	cp -R "$root/LICENSE" "$root/README.md" "$root/docs" "$work/"
	# zip appends to an existing archive, so a leftover from an earlier run is removed first
	rm -f "$out/${names[$arch]}.zip"
	(cd "$work" && zip -X -q -r "$out/${names[$arch]}.zip" manga-downloader.exe LICENSE README.md docs)
	md5sum "$out/${names[$arch]}.zip" | cut -d' ' -f1 > "$out/${names[$arch]}.zip.md5"
done
