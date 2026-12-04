#!/usr/bin/env bash
# Sets up the Android release keystore from the CI secrets, or leaves the release
# debug-signed when they're missing (a fork's build). Gradle reads the keystore
# from the ANDROID_* variables this writes to $GITHUB_ENV.
#
#   scripts/android-sign.sh <setup|cleanup>
#
# Env: ANDROID_KEYSTORE_B64, ANDROID_KEYSTORE_PASSWORD, ANDROID_KEY_ALIAS,
# ANDROID_KEY_PASSWORD, GITHUB_ENV (setup), RUNNER_TEMP.
set -euo pipefail

TMP="${RUNNER_TEMP:-${TMPDIR:-/tmp}}"
KEYSTORE="$TMP/upload.jks"

usage() {
	echo "usage: $0 <setup|cleanup>" >&2
	exit 2
}

# Decodes the keystore and checks it opens with the password and alias. The
# key password isn't checked here; a wrong one fails the Gradle signing step.
setup() {
	: "${GITHUB_ENV:?setup needs GITHUB_ENV}"
	local name missing=""
	for name in ANDROID_KEYSTORE_B64 ANDROID_KEYSTORE_PASSWORD ANDROID_KEY_ALIAS ANDROID_KEY_PASSWORD; do
		[ -n "${!name:-}" ] || missing="$missing $name"
	done
	if [ -n "$missing" ]; then
		echo "::notice::missing Android signing secrets:$missing; the Android release is debug-signed"
		echo "ANDROID_SIGNED=0" >> "$GITHUB_ENV"
		return 0
	fi

	umask 077
	echo "::add-mask::$ANDROID_KEYSTORE_PASSWORD"
	echo "::add-mask::$ANDROID_KEY_PASSWORD"
	echo "::add-mask::$ANDROID_KEY_ALIAS"
	# the secret may be wrapped at 76 columns, which openssl -A doesn't accept
	if ! printf '%s' "$ANDROID_KEYSTORE_B64" | tr -d '\r\n' | openssl base64 -d -A > "$KEYSTORE"; then
		rm -f "$KEYSTORE"
		echo "::error::ANDROID_KEYSTORE_B64 isn't valid base64" >&2
		exit 1
	fi
	if ! keytool -list -keystore "$KEYSTORE" -storepass "$ANDROID_KEYSTORE_PASSWORD" \
		-alias "$ANDROID_KEY_ALIAS" >/dev/null 2>&1; then
		rm -f "$KEYSTORE"
		echo "::error::the Android keystore didn't open: check ANDROID_KEYSTORE_PASSWORD and ANDROID_KEY_ALIAS" >&2
		exit 1
	fi
	{
		echo "ANDROID_KEYSTORE_FILE=$KEYSTORE"
		echo "ANDROID_SIGNED=1"
	} >> "$GITHUB_ENV"
}

# Removes the decoded keystore. Only that path: ANDROID_KEYSTORE_FILE may point at
# a keystore the person keeps.
cleanup() {
	rm -f "$KEYSTORE"
}

[ $# -gt 0 ] || usage
case "$1" in
setup | cleanup)
	"$1"
	;;
*) usage ;;
esac
