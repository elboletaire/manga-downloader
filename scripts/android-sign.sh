#!/usr/bin/env bash
# Sets up the Android release keystore from the CI secrets, or leaves the release
# debug-signed when they're missing (a fork's build). Gradle reads the keystore
# from the ANDROID_* variables this writes to $GITHUB_ENV. Needs keytool (a JDK,
# from setup-java in CI) and base64 on PATH.
#
#   scripts/android-sign.sh <setup|cleanup>
#
# Env: ANDROID_KEYSTORE_B64, ANDROID_KEYSTORE_PASSWORD, ANDROID_KEY_ALIAS,
# ANDROID_KEY_PASSWORD, GITHUB_ENV (setup), RUNNER_TEMP (setup falls back to
# TMPDIR or /tmp; cleanup requires it), REQUIRE_SIGNING (true fails instead of
# shipping a debug-signed release).
set -euo pipefail

usage() {
	echo "usage: $0 <setup|cleanup>" >&2
	exit 2
}

# Decodes the keystore and checks it opens with the store password and alias. A
# wrong key password is caught for JKS stores only (see below).
setup() {
	: "${GITHUB_ENV:?setup needs GITHUB_ENV}"
	local name missing="" keystore="${RUNNER_TEMP:-${TMPDIR:-/tmp}}/upload.jks"
	for name in ANDROID_KEYSTORE_B64 ANDROID_KEYSTORE_PASSWORD ANDROID_KEY_ALIAS ANDROID_KEY_PASSWORD; do
		[ -n "${!name:-}" ] || missing="$missing $name"
	done
	if [ -n "$missing" ]; then
		if [ "${REQUIRE_SIGNING:-}" = true ]; then
			echo "::error::missing Android signing secrets:$missing" >&2
			exit 1
		fi
		echo "::notice::missing Android signing secrets:$missing; the Android release is debug-signed"
		echo "ANDROID_SIGNED=0" >> "$GITHUB_ENV"
		return 0
	fi

	umask 077
	echo "::add-mask::$ANDROID_KEYSTORE_PASSWORD"
	echo "::add-mask::$ANDROID_KEY_PASSWORD"
	# tr drops the line breaks a wrapped secret has; base64 --decode fails on any
	# other invalid input, on GNU and macOS alike
	if ! printf '%s' "$ANDROID_KEYSTORE_B64" | tr -d '\r\n' | base64 --decode > "$keystore"; then
		rm -f "$keystore"
		echo "::error::ANDROID_KEYSTORE_B64 isn't valid base64" >&2
		exit 1
	fi
	if ! keytool -list -keystore "$keystore" -storepass:env ANDROID_KEYSTORE_PASSWORD \
		-alias "$ANDROID_KEY_ALIAS" >/dev/null 2>&1; then
		rm -f "$keystore"
		echo "::error::the Android keystore didn't open: check ANDROID_KEYSTORE_PASSWORD and ANDROID_KEY_ALIAS" >&2
		exit 1
	fi
	# certreq needs the private key, so a wrong key password fails here on JKS
	# stores; keytool ignores -keypass for PKCS12, which fails only in Gradle
	if ! keytool -certreq -keystore "$keystore" -alias "$ANDROID_KEY_ALIAS" \
		-storepass:env ANDROID_KEYSTORE_PASSWORD -keypass:env ANDROID_KEY_PASSWORD >/dev/null 2>&1; then
		rm -f "$keystore"
		echo "::error::the Android key didn't open: check ANDROID_KEY_PASSWORD" >&2
		exit 1
	fi
	{
		echo "ANDROID_KEYSTORE_FILE=$keystore"
		echo "ANDROID_SIGNED=1"
	} >> "$GITHUB_ENV"
}

# Removes the decoded keystore. It requires RUNNER_TEMP, so a manual run never
# deletes a file at the /tmp fallback that this script didn't create.
cleanup() {
	rm -f "${RUNNER_TEMP:?cleanup runs in CI only}/upload.jks"
}

[ $# -gt 0 ] || usage
case "$1" in
setup | cleanup)
	"$1"
	;;
*) usage ;;
esac
