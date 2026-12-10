#!/usr/bin/env bash
# Checks the version resource of Windows PE files before SignPath signs them: ProductName must be
# "Manga Downloader" and ProductVersion the plain X.Y.Z of the release, the string both the Wails
# info.json and the NSIS script write. Prints a GitHub error per problem and fails.
#
#   scripts/check-pe-metadata.sh <version> <file>...
set -euo pipefail

PRODUCT_NAME="Manga Downloader"

usage() {
	echo "usage: $0 <version> <file>..." >&2
	exit 2
}

[ "$#" -ge 2 ] || usage
# a tag such as v1.2.3 is accepted, as release-gui.yaml passes ${TAG#v}
version="${1#v}"
shift
if ! [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
	echo "::error::the version $version isn't X.Y.Z, which the PE version resource holds" >&2
	exit 1
fi
command -v exiftool >/dev/null || {
	echo "::error::exiftool isn't installed, so the PE metadata can't be checked" >&2
	exit 1
}

status=0
for file in "$@"; do
	if [ ! -f "$file" ]; then
		echo "::error file=$file::no such file"
		status=1
		continue
	fi
	name=$(exiftool -s3 -ProductName "$file" 2>/dev/null || true)
	found=$(exiftool -s3 -ProductVersion "$file" 2>/dev/null || true)
	if [ "$name" != "$PRODUCT_NAME" ]; then
		echo "::error file=$file::ProductName is '$name', want '$PRODUCT_NAME'"
		status=1
	fi
	if [ "$found" != "$version" ]; then
		echo "::error file=$file::ProductVersion is '$found', want '$version'"
		status=1
	fi
done
exit "$status"
