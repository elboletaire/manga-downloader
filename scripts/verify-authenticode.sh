#!/usr/bin/env bash
# Checks the Authenticode signatures SignPath returned: each file must be signed, with a digest that matches it.
# With --ca-file the signature must verify against that root; without it, a chain or timestamp this runner doesn't trust only warns.
#
#   scripts/verify-authenticode.sh [--signer <name>] [--ca-file <pem>] <file>...
set -euo pipefail

usage() {
	echo "usage: $0 [--signer <name>] [--ca-file <pem>] <file>..." >&2
	exit 2
}

signer=""
ca_file=""
while [ "$#" -gt 0 ]; do
	case "$1" in
	--signer)
		[ "$#" -ge 2 ] || usage
		signer="$2"
		shift 2
		;;
	--ca-file)
		[ "$#" -ge 2 ] || usage
		ca_file="$2"
		shift 2
		;;
	*) break ;;
	esac
done
[ "$#" -ge 1 ] || usage
command -v osslsigncode >/dev/null || {
	echo "::error::osslsigncode isn't installed, so the signatures can't be checked" >&2
	exit 1
}
ca=()
if [ -n "$ca_file" ]; then
	[ -f "$ca_file" ] || {
		echo "::error file=$ca_file::no such CA file"
		exit 1
	}
	ca=(-CAfile "$ca_file")
fi

# the first field after the label: osslsigncode appends "MISMATCH!!!" to a calculated digest that differs
digest() {
	sed -n "s/^$1 message digest *: *//p" <<<"$report" | awk '{print toupper($1)}'
}

status=0
for file in "$@"; do
	if [ ! -f "$file" ]; then
		echo "::error file=$file::no such file"
		status=1
		continue
	fi
	report=$(osslsigncode verify "${ca[@]}" -in "$file" 2>&1 || true)
	if ! grep -q '^Signature Index:' <<<"$report"; then
		echo "::error file=$file::not signed"
		status=1
		continue
	fi
	# an empty digest means osslsigncode couldn't compute one
	current=$(digest Current)
	if [ -z "$current" ] || [ "$current" != "$(digest Calculated)" ]; then
		echo "::error file=$file::the signature's message digest doesn't match the file"
		status=1
		continue
	fi
	if [ -n "$signer" ]; then
		subject=$(grep -m1 'Subject:' <<<"$report" || true)
		if [[ "$subject" != *"$signer"* ]]; then
			echo "::error file=$file::the signer is '${subject#*Subject: }', want one that contains '$signer'"
			status=1
			continue
		fi
	fi
	if grep -q '^Signature verification: ok' <<<"$report"; then
		continue
	fi
	if [ -n "$ca_file" ] || ! grep -q -E 'certificate chain|PKCS7_verify error|Timestamp Server Signature verification: failed' <<<"$report"; then
		echo "::error file=$file::the signature doesn't verify"
		status=1
	else
		echo "::warning file=$file::the signature's chain or timestamp isn't trusted on this runner"
	fi
done
exit "$status"
