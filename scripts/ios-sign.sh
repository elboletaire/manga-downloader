#!/usr/bin/env bash
# Sets up iOS distribution signing from the CI secrets and uploads the .ipa to
# TestFlight when the App Store Connect key is set. Without the secrets the iOS
# app stays unsigned (a fork's build), unless REQUIRE_SIGNING=true.
#
#   scripts/ios-sign.sh <setup|upload <ipa>|cleanup>
#
# Env: IOS_DIST_CERT_P12, IOS_DIST_CERT_PASSWORD, IOS_PROVISIONING_PROFILE (base64),
# ASC_KEY_P8, ASC_KEY_ID, ASC_ISSUER_ID, REQUIRE_SIGNING, GITHUB_ENV (setup), RUNNER_TEMP.
set -euo pipefail

TEAM=QDT879WR9Q
APP_ID=com.github.elboletaire.mangadownloader
WWDR_URL=https://www.apple.com/certificateauthority/AppleWWDRCAG3.cer
# altool's messages for a build that's already uploaded for this version
DUPLICATE_BUILD='ITMS-90189|Redundant Binary Upload|(build number|bundle version).*already'

usage() {
	echo "usage: $0 <setup|upload <ipa>|cleanup>" >&2
	exit 2
}

# Checks the profile before any keychain exists, so a bad one never touches the
# search list. Writes the decoded profile to $1 and returns 1 with ::error:: when refused.
check_profile() {
	local profile="$1" plist="$RUNNER_TEMP/profile.plist" allowed devices all_devices beta get_task_allow expires now team
	if ! printf '%s' "$IOS_PROVISIONING_PROFILE" | tr -d ' \r\n' | base64 --decode > "$profile"; then
		echo "::error::IOS_PROVISIONING_PROFILE is not valid base64" >&2
		return 1
	fi
	if ! security cms -D -i "$profile" > "$plist" 2>/dev/null; then
		echo "::error::IOS_PROVISIONING_PROFILE is not a provisioning profile" >&2
		return 1
	fi
	team="$(plutil -extract TeamIdentifier.0 raw -o - "$plist" 2>/dev/null || true)"
	allowed="$(plutil -extract Entitlements.application-identifier raw -o - "$plist" 2>/dev/null || true)"
	devices="$(plutil -extract ProvisionedDevices raw -o - "$plist" 2>/dev/null || true)"
	all_devices="$(plutil -extract ProvisionsAllDevices raw -o - "$plist" 2>/dev/null || true)"
	beta="$(plutil -extract Entitlements.beta-reports-active raw -o - "$plist" 2>/dev/null || true)"
	get_task_allow="$(plutil -extract Entitlements.get-task-allow raw -o - "$plist" 2>/dev/null || true)"
	expires="$(plutil -extract ExpirationDate raw -o - "$plist" 2>/dev/null || true)"
	rm -f "$plist"

	if [ "$team" != "$TEAM" ]; then
		echo "::error::the profile is for team '${team:-none}', not $TEAM" >&2
		return 1
	fi
	# the profile's value is a glob, so a wildcard profile (TEAM.*) covers this app
	# shellcheck disable=SC2254
	case "$TEAM.$APP_ID" in
	$allowed) ;;
	*)
		echo "::error::the profile allows application-identifier '$allowed', not $TEAM.$APP_ID" >&2
		return 1
		;;
	esac
	if [ -n "$devices" ] || [ "$all_devices" = true ] || [ "$get_task_allow" = true ]; then
		echo "::error::the profile is not an App Store profile (it lists devices, is enterprise or allows debugging)" >&2
		return 1
	fi
	if [ "$beta" != true ]; then
		echo "::error::the profile lacks beta-reports-active, which TestFlight needs: use an App Store profile" >&2
		return 1
	fi
	if [ -z "$expires" ]; then
		echo "::error::the profile has no ExpirationDate" >&2
		return 1
	fi
	now="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
	if [[ "$expires" < "$now" ]]; then
		echo "::error::the profile expired on $expires" >&2
		return 1
	fi
}

# Imports the distribution certificate into a throwaway keychain and writes the
# signing variables. The profile is checked first, so a refusal leaves no keychain.
setup() {
	: "${GITHUB_ENV:?setup needs GITHUB_ENV}"
	: "${RUNNER_TEMP:?setup needs RUNNER_TEMP}"
	local name missing=""
	for name in IOS_DIST_CERT_P12 IOS_DIST_CERT_PASSWORD IOS_PROVISIONING_PROFILE; do
		[ -n "${!name:-}" ] || missing="$missing $name"
	done
	if [ -n "$missing" ]; then
		if [ "${REQUIRE_SIGNING:-}" = true ]; then
			echo "::error::missing iOS signing secrets:$missing" >&2
			exit 1
		fi
		echo "::notice::missing iOS signing secrets:$missing; the iOS app is not signed for distribution"
		echo "IOS_SIGNED=0" >> "$GITHUB_ENV"
		return 0
	fi

	umask 077
	echo "::add-mask::$IOS_DIST_CERT_PASSWORD"
	local p12="$RUNNER_TEMP/dist-cert.p12" profile="$RUNNER_TEMP/app.mobileprovision"
	local wwdr="$RUNNER_TEMP/AppleWWDRCAG3.cer" kc="$RUNNER_TEMP/ios-signing.keychain-db"
	local pw keychains=() k identities identity
	if ! check_profile "$profile"; then
		rm -f "$profile"
		exit 1
	fi
	# the certificate must not outlive a failed setup
	trap 'rm -f "$RUNNER_TEMP/dist-cert.p12" "$RUNNER_TEMP/AppleWWDRCAG3.cer"' EXIT
	pw="$(openssl rand -base64 24)"
	# saved first, so cleanup can restore the search list whatever setup did to it
	security list-keychains -d user | sed -e 's/^[[:space:]]*"//' -e 's/"[[:space:]]*$//' > "$RUNNER_TEMP/ios-keychains.txt"
	security create-keychain -p "$pw" "$kc"
	security set-keychain-settings -lut 21600 "$kc"
	security unlock-keychain -p "$pw" "$kc"
	# without the intermediate, the identity doesn't validate; a self-hosted runner may not have it
	if curl -fsSL -o "$wwdr" "$WWDR_URL"; then
		security import "$wwdr" -k "$kc"
	else
		echo "::warning::could not fetch the Apple WWDR certificate from $WWDR_URL; the identity may not validate"
	fi
	rm -f "$wwdr"
	printf '%s' "$IOS_DIST_CERT_P12" | tr -d ' \r\n' | base64 --decode > "$p12"
	security import "$p12" -k "$kc" -f pkcs12 -P "$IOS_DIST_CERT_PASSWORD" -T /usr/bin/codesign
	rm -f "$p12"
	security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$pw" "$kc" >/dev/null

	keychains=("$kc")
	while IFS= read -r k; do
		if [ -n "$k" ]; then keychains+=("$k"); fi
	done < "$RUNNER_TEMP/ios-keychains.txt"
	security list-keychains -d user -s "${keychains[@]}"

	# -v leaves out expired, revoked and untrusted certificates
	identities="$(security find-identity -v -p codesigning "$kc")"
	identity="$(printf '%s\n' "$identities" | sed -n "s/.*\"\(Apple Distribution: .* ($TEAM)\)\".*/\1/p" | sed -n '1p')"
	if [ -z "$identity" ]; then
		echo "::error::no valid Apple Distribution identity for team $TEAM: it may be expired, revoked or missing its Apple WWDR chain" >&2
		exit 1
	fi

	{
		echo "IOS_SIGNED=1"
		echo "CODESIGN_IDENTITY=$identity"
		echo "IOS_PROFILE=$profile"
		echo "IOS_KEYCHAIN=$kc"
	} >> "$GITHUB_ENV"
}

# Validates, then uploads the .ipa to App Store Connect (TestFlight). A build
# that's already there is a warning, so a re-run of the job doesn't fail.
upload() {
	[ $# -eq 1 ] || usage
	local ipa="$1" name missing="" action out
	for name in ASC_KEY_P8 ASC_KEY_ID ASC_ISSUER_ID; do
		[ -n "${!name:-}" ] || missing="$missing $name"
	done
	if [ -n "$missing" ]; then
		echo "::notice::missing App Store Connect secrets:$missing; the iOS app is not uploaded to TestFlight"
		return 0
	fi
	: "${RUNNER_TEMP:?upload needs RUNNER_TEMP}"
	if [ ! -f "$ipa" ]; then
		echo "::error::no such .ipa: $ipa" >&2
		exit 1
	fi

	umask 077
	mkdir -p "$RUNNER_TEMP/private_keys"
	printf '%s\n' "$ASC_KEY_P8" > "$RUNNER_TEMP/private_keys/AuthKey_$ASC_KEY_ID.p8"
	out="$RUNNER_TEMP/altool.log"
	export API_PRIVATE_KEYS_DIR="$RUNNER_TEMP/private_keys"
	# the new altool accepts unknown flags without an error, so check these against
	# `xcrun altool --help` when changing them
	for action in --validate-app --upload-package; do
		if xcrun altool "$action" "$ipa" --platform ios --api-key "$ASC_KEY_ID" --api-issuer "$ASC_ISSUER_ID" > "$out" 2>&1; then
			cat "$out"
			continue
		fi
		cat "$out" >&2
		if grep -Eiq "$DUPLICATE_BUILD" "$out"; then
			echo "::warning::$ipa was not uploaded: this build number already exists for this version"
			return 0
		fi
		echo "::error::altool $action failed for $ipa" >&2
		exit 1
	done
}

# Restores the search list, deletes the temporary keychain, and removes the
# decoded profile and the App Store Connect key. CI only: needs RUNNER_TEMP.
cleanup() {
	: "${RUNNER_TEMP:?cleanup needs RUNNER_TEMP}"
	local kc="$RUNNER_TEMP/ios-signing.keychain-db" keychains=() k
	if [ -f "$RUNNER_TEMP/ios-keychains.txt" ]; then
		while IFS= read -r k; do
			if [ -n "$k" ]; then keychains+=("$k"); fi
		done < "$RUNNER_TEMP/ios-keychains.txt"
		security list-keychains -d user -s "${keychains[@]}" || true
		rm -f "$RUNNER_TEMP/ios-keychains.txt"
	fi
	if [ -f "$kc" ]; then
		security delete-keychain "$kc" || true
	fi
	rm -f "$RUNNER_TEMP/app.mobileprovision" "$RUNNER_TEMP/dist-cert.p12" "$RUNNER_TEMP/profile.plist" "$RUNNER_TEMP/altool.log"
	rm -rf "$RUNNER_TEMP/private_keys"
}

[ $# -gt 0 ] || usage
case "$1" in
setup | cleanup)
	"$1"
	;;
upload)
	shift
	upload "$@"
	;;
*) usage ;;
esac
