#!/usr/bin/env bash
# Signs, notarizes and packages the macOS release: the GUI's .app (zip and DMG)
# and the CLI binaries. The release workflows call it; by hand, MACOS_SIGN=0
# packages unsigned, and the default ad hoc identity signs without notarizing.
#
#   scripts/macos-sign.sh <command> [args]
#
# Commands: setup, sign <path>..., sign-dmg <dmg>, dmg <app> <out.dmg>,
# notarize <file>, staple <path>, assess <path>, package-app <app> <base>,
# cli <binary>, cleanup. Env: MACOS_SIGN (1 signs and notarizes),
# MACOS_SIGN_IDENTITY, MACOS_KEYCHAIN, ASC_KEY_PATH, ASC_KEY_ID, ASC_ISSUER_ID,
# DMG_BACKGROUND (the DMG's background image, default packaging/macos/dmg-background.png).
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENT="$here/../packaging/macos/entitlements.plist"
DEVELOPER_ID="Developer ID Application: Oscar Casajuana (QDT879WR9Q)"
TMP="${RUNNER_TEMP:-${TMPDIR:-/tmp}}"

usage() {
	echo "usage: $0 <setup|sign|sign-dmg|dmg|notarize|staple|assess|package-app|cli|cleanup> [args]" >&2
	exit 2
}

# Sets SIGN to the codesign flags every call shares: the identity, a secure
# timestamp (Apple's server, which ad hoc signing doesn't need) and the keychain.
sign_flags() {
	local identity="${MACOS_SIGN_IDENTITY:--}"
	SIGN=(--force --sign "$identity")
	[ "$identity" = "-" ] || SIGN+=(--timestamp)
	[ -z "${MACOS_KEYCHAIN:-}" ] || SIGN+=(--keychain "$MACOS_KEYCHAIN")
}

# CI only: imports the Developer ID certificate into a throwaway keychain, or
# leaves the build unsigned when the secrets are missing (a fork's build).
setup() {
	: "${GITHUB_ENV:?setup needs GITHUB_ENV}"
	local name missing=""
	for name in MACOS_CERT_P12 MACOS_CERT_PASSWORD ASC_KEY_P8 ASC_KEY_ID ASC_ISSUER_ID; do
		[ -n "${!name:-}" ] || missing="$missing $name"
	done
	if [ -n "$missing" ]; then
		if [ "${REQUIRE_SIGNING:-}" = true ]; then
			echo "::error::missing macOS signing secrets:$missing" >&2
			exit 1
		fi
		echo "::notice::missing macOS signing secrets:$missing; the macOS builds ship unsigned"
		echo "MACOS_SIGN=0" >> "$GITHUB_ENV"
		return 0
	fi

	umask 077
	local pw kc="$TMP/signing.keychain-db" ca="$TMP/DeveloperIDG2CA.cer"
	local p12="$TMP/cert.p12" key="$TMP/AuthKey_$ASC_KEY_ID.p8"
	local keychains=() k identities
	# a failure after this point must not leave the certificate on the runner
	trap 'rm -f "$TMP/cert.p12" "$TMP/DeveloperIDG2CA.cer"' EXIT
	pw="$(openssl rand -base64 24)"
	security create-keychain -p "$pw" "$kc"
	# set before the rest of setup, so cleanup removes the keychain after a failure
	echo "MACOS_KEYCHAIN=$kc" >> "$GITHUB_ENV"
	security set-keychain-settings -lut 21600 "$kc"
	security unlock-keychain -p "$pw" "$kc"
	curl -fsSL -o "$ca" https://www.apple.com/certificateauthority/DeveloperIDG2CA.cer
	security import "$ca" -k "$kc"
	rm -f "$ca"
	printf '%s' "$MACOS_CERT_P12" | base64 --decode > "$p12"
	security import "$p12" -k "$kc" -f pkcs12 -P "$MACOS_CERT_PASSWORD" -T /usr/bin/codesign
	rm -f "$p12"
	security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$pw" "$kc" >/dev/null

	keychains=("$kc")
	while IFS= read -r k; do
		if [ -n "$k" ]; then keychains+=("$k"); fi
	done < <(security list-keychains -d user | sed -e 's/^[[:space:]]*"//' -e 's/"[[:space:]]*$//')
	security list-keychains -d user -s "${keychains[@]}"

	identities="$(security find-identity -v -p codesigning "$kc")"
	case "$identities" in
	*"$DEVELOPER_ID"*) ;;
	*)
		echo "::error::the Developer ID identity is not in the certificate's keychain" >&2
		exit 1
		;;
	esac

	printf '%s\n' "$ASC_KEY_P8" > "$key"
	{
		echo "MACOS_SIGN=1"
		echo "MACOS_SIGN_IDENTITY=$DEVELOPER_ID"
		echo "ASC_KEY_PATH=$key"
		echo "ASC_KEY_ID=$ASC_KEY_ID"
		echo "ASC_ISSUER_ID=$ASC_ISSUER_ID"
	} >> "$GITHUB_ENV"
}

# Signs each path with the hardened runtime and the entitlements, then verifies it.
sign() {
	[ $# -gt 0 ] || usage
	local p
	for p in "$@"; do
		sign_flags
		codesign "${SIGN[@]}" --options runtime --entitlements "$ENT" "$p"
		if [[ $p == *.app ]]; then
			codesign --verify --deep --strict --verbose=2 "$p"
		else
			codesign --verify --strict --verbose=2 "$p"
		fi
		codesign -d --entitlements - --verbose=2 "$p"
	done
}

sign_dmg() {
	[ $# -eq 1 ] || usage
	sign_flags
	codesign "${SIGN[@]}" "$1"
	codesign --verify --strict --verbose=2 "$1"
}

# Installs dmgbuild into a venv under $TMP and prints its path. The venv is keyed
# on the requirements file, so a change to it gets a fresh install. dmgbuild
# writes the window layout itself, so the DMG needs no Finder.
dmgbuild_bin() {
	local reqs="$here/../packaging/macos/dmg-requirements.txt" venv
	venv="$TMP/dmgbuild-venv-$(shasum -a 256 "$reqs" | cut -c1-12)"
	if ! "$venv/bin/python" -I -c 'import dmgbuild' 2>/dev/null; then
		/bin/rm -rf "$venv"
		if ! python3 -c 'import sys; sys.exit(sys.version_info < (3, 11))'; then
			echo "dmg: dmgbuild needs Python 3.11 or later" >&2
			exit 1
		fi
		python3 -m venv "$venv" >&2
		"$venv/bin/pip" install --quiet --disable-pip-version-check --require-hashes --no-deps --only-binary :all: \
			-r "$reqs" >&2
	fi
	echo "$venv/bin/dmgbuild"
}

# Builds the DMG with the app, an Applications link, the background and the app's
# icon as the volume icon. hdiutil sometimes fails with "Resource busy" right
# after a copy, so it retries.
dmg() {
	[ $# -eq 2 ] || usage
	local app="$1" out="$2" bin bg icon_name icon attempt
	bin="$(dmgbuild_bin)"
	bg="${DMG_BACKGROUND:-$here/../packaging/macos/dmg-background.png}"
	if [ ! -f "$bg" ]; then
		echo "::warning::no DMG background at $bg"
		bg=""
	fi
	icon_name="$(plutil -extract CFBundleIconFile raw -o - "$app/Contents/Info.plist" 2>/dev/null || echo iconfile)"
	[[ $icon_name == *.icns ]] || icon_name="$icon_name.icns"
	icon="$app/Contents/Resources/$icon_name"
	[ -f "$icon" ] || icon=""
	for attempt in 1 2 3; do
		rm -f "$out"
		if "$bin" -s "$here/../packaging/macos/dmg-settings.py" -D app="$app" -D background="$bg" -D icon="$icon" \
			"$(basename "$app" .app)" "$out"; then
			break
		fi
		if [ "$attempt" -eq 3 ]; then
			echo "dmg: dmgbuild failed 3 times" >&2
			exit 1
		fi
		sleep 5
	done
}

# Submits to the notary service and fails unless it accepts the file. The log
# is printed either way, since it says why a file was rejected.
notarize() {
	[ $# -eq 1 ] || usage
	local file="$1" tmp status id
	tmp="$(mktemp -d "$TMP/notary.XXXXXX")"
	xcrun notarytool submit "$file" --key "$ASC_KEY_PATH" --key-id "$ASC_KEY_ID" \
		--issuer "$ASC_ISSUER_ID" --wait --timeout 1h --output-format json > "$tmp/notary.json" || true
	status="$(plutil -extract status raw -o - "$tmp/notary.json" 2>/dev/null || true)"
	id="$(plutil -extract id raw -o - "$tmp/notary.json" 2>/dev/null || true)"
	if [ -n "$id" ]; then
		xcrun notarytool log "$id" --key "$ASC_KEY_PATH" --key-id "$ASC_KEY_ID" --issuer "$ASC_ISSUER_ID" || true
	fi
	if [ "$status" != "Accepted" ]; then
		cat "$tmp/notary.json" >&2
		rm -rf "$tmp"
		echo "notarize: $file was not accepted (status: ${status:-unknown})" >&2
		exit 1
	fi
	rm -rf "$tmp"
}

staple() {
	[ $# -eq 1 ] || usage
	xcrun stapler staple "$1"
	xcrun stapler validate "$1"
}

# Informational only: Gatekeeper's verdict is printed, never a failure.
assess() {
	[ $# -eq 1 ] || usage
	case "$1" in
	*.app)
		spctl -a -vv -t exec "$1" || echo "note: Gatekeeper does not accept $1"
		;;
	*.dmg)
		spctl -a -vv -t open --context context:primary-signature "$1" || echo "note: Gatekeeper does not accept $1"
		;;
	*)
		echo "assess: $1 is neither an .app nor a .dmg" >&2
		exit 2
		;;
	esac
}

# Writes <base>.zip and <base>.dmg in the current directory. The app is notarized
# and stapled before the zip is made, so the updater's zip carries a stapled app.
package_app() {
	[ $# -eq 2 ] || usage
	local app="$1" base="$2" tmp
	if [ "${MACOS_SIGN:-0}" != 1 ]; then
		echo "::warning::MACOS_SIGN is not 1: $app ships unsigned"
		ditto -c -k --norsrc --noextattr --keepParent "$app" "$base.zip"
		dmg "$app" "$base.dmg"
		return 0
	fi

	tmp="$(mktemp -d "$TMP/package-app.XXXXXX")"
	sign "$app"
	ditto -c -k --norsrc --noextattr --keepParent "$app" "$tmp/app.zip"
	notarize "$tmp/app.zip"
	staple "$app"
	ditto -c -k --norsrc --noextattr --keepParent "$app" "$base.zip"

	dmg "$app" "$base.dmg"
	sign_dmg "$base.dmg"
	notarize "$base.dmg"
	staple "$base.dmg"
	assess "$app"
	assess "$base.dmg"
	rm -rf "$tmp"
}

# Signs and notarizes a CLI binary. A bare Mach-O can't be stapled, so the
# notarization ticket lives only with Apple.
cli() {
	[ $# -eq 1 ] || usage
	if [ "${MACOS_SIGN:-0}" != 1 ]; then
		echo "::notice::MACOS_SIGN is not 1: $1 stays unsigned"
		return 0
	fi

	local tmp
	tmp="$(mktemp -d "$TMP/cli-notary.XXXXXX")"
	sign "$1"
	ditto -c -k --norsrc --noextattr --keepParent "$1" "$tmp/cli.zip"
	notarize "$tmp/cli.zip"
	rm -rf "$tmp"
}

# Removes the CI keychain and the App Store Connect key. Never fails.
cleanup() {
	[ -z "${MACOS_KEYCHAIN:-}" ] || security delete-keychain "$MACOS_KEYCHAIN" || true
	[ -z "${ASC_KEY_PATH:-}" ] || rm -f "$ASC_KEY_PATH" || true
}

[ $# -gt 0 ] || usage
command="$1"
shift
case "$command" in
setup | sign | sign-dmg | dmg | notarize | staple | assess | package-app | cli | cleanup)
	# the functions use underscores where the commands use dashes
	"${command//-/_}" "$@"
	;;
*) usage ;;
esac
