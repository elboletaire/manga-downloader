#!/usr/bin/env bash
# Finishes a linked iOS app bundle and its PlugIns/*.appex extensions (resources, DT* keys,
# signatures); a profile for another app id fails here, not at upload. IOS_SHARE_PROFILE
# signs the extensions in place of the app's profile, and an extension no profile covers is
# dropped with a warning. IOS_KEYCHAIN optionally picks the keychain.
#   scripts/ios-bundle.sh <app> <iphoneos|iphonesimulator> <identity> [profile]
set -euo pipefail

if [ $# -lt 3 ]; then
	echo "usage: $0 <app> <iphoneos|iphonesimulator> <identity> [profile]" >&2
	exit 2
fi
app="$1"
sdk="$2"
identity="$3"
profile="${4:-}"
share_profile="${IOS_SHARE_PROFILE:-}"

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
res="$root/gui/build/ios"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

case "$sdk" in
iphoneos) platform=iPhoneOS ;;
iphonesimulator) platform=iPhoneSimulator ;;
*)
	echo "unknown SDK $sdk: use iphoneos or iphonesimulator" >&2
	exit 2
	;;
esac

sdkname="$(xcrun --sdk "$sdk" --show-sdk-version)"
platdir="$(xcrun --sdk "$sdk" --show-sdk-platform-path)"
platbuild="$(plutil -extract ProductBuildVersion raw -o - "$platdir/version.plist")"
xcodeline="$(xcodebuild -version)"
xcodever="$(echo "$xcodeline" | awk 'NR==1{split($2,v,"."); printf "%d%d%d", v[1], v[2], v[3]}')"
xcodebuild="$(echo "$xcodeline" | awk 'NR==2{print $3}')"

# stamp_info <bundle>: the platform and DT* keys Xcode writes into each bundle's Info.plist
stamp_info() {
	local info="$1/Info.plist"
	plutil -replace CFBundleSupportedPlatforms -json "[\"$platform\"]" "$info"
	plutil -replace DTPlatformName -string "$sdk" "$info"
	plutil -replace DTPlatformVersion -string "$sdkname" "$info"
	plutil -replace DTPlatformBuild -string "$platbuild" "$info"
	plutil -replace DTSDKName -string "$sdk$sdkname" "$info"
	plutil -replace DTSDKBuild -string "$(xcrun --sdk "$sdk" --show-sdk-build-version)" "$info"
	plutil -replace DTXcode -string "$xcodever" "$info"
	plutil -replace DTXcodeBuild -string "$xcodebuild" "$info"
	plutil -replace DTCompiler -string "com.apple.compilers.llvm.clang.1_0" "$info"
	plutil -replace BuildMachineOSBuild -string "$(sw_vers -buildVersion)" "$info"
}

# covered <bundle> <profile>: whether the profile's application-identifier allows the
# bundle's id under the profile's team; a wildcard profile (TEAM.*) covers every id
covered() {
	local plist team id allowed
	plist="$(mktemp "$tmp/profile.XXXXXX")"
	security cms -D -i "$2" > "$plist" || return 1
	team="$(plutil -extract TeamIdentifier.0 raw -o - "$plist")" || return 1
	id="$(plutil -extract CFBundleIdentifier raw -o - "$1/Info.plist")" || return 1
	allowed="$(plutil -extract Entitlements.application-identifier raw -o - "$plist" 2>/dev/null)" || return 1
	# the profile's value is a glob, so a wildcard profile covers every id of its team
	# shellcheck disable=SC2254
	case "$team.$id" in
	$allowed) return 0 ;;
	*) return 1 ;;
	esac
}

# sign_bundle <bundle> <profile>: an empty profile (or the simulator) signs with the identity
# and no entitlements, since its entitlements would stop SpringBoard launching it
sign_bundle() {
	local bundle="$1" prof="$2" plist team id get_task_allow beta ent
	local -a signer=(--force --sign "$identity")
	if [ "$sdk" != iphoneos ] || [ -z "$prof" ]; then
		codesign "${signer[@]}" "$bundle"
		return 0
	fi

	plist="$tmp/profile-$(basename "$bundle").plist"
	security cms -D -i "$prof" > "$plist"
	team="$(plutil -extract TeamIdentifier.0 raw -o - "$plist")"
	id="$(plutil -extract CFBundleIdentifier raw -o - "$bundle/Info.plist")"
	get_task_allow="$(plutil -extract Entitlements.get-task-allow raw -o - "$plist" 2>/dev/null)" || {
		echo "$prof has no get-task-allow entitlement" >&2
		exit 1
	}

	ent="$tmp/entitlements-$(basename "$bundle").plist"
	plutil -create xml1 "$ent"
	/usr/libexec/PlistBuddy \
		-c "Add :application-identifier string $team.$id" \
		-c "Add :com.apple.developer.team-identifier string $team" \
		-c "Add :get-task-allow bool $get_task_allow" "$ent"
	if beta="$(plutil -extract Entitlements.beta-reports-active raw -o - "$plist" 2>/dev/null)"; then
		/usr/libexec/PlistBuddy -c "Add :beta-reports-active bool $beta" "$ent"
	fi

	cp "$prof" "$bundle/embedded.mobileprovision"
	if [ -n "${IOS_KEYCHAIN:-}" ]; then
		signer+=(--keychain "$IOS_KEYCHAIN")
	fi
	codesign "${signer[@]}" --entitlements "$ent" "$bundle"
}

# checked_profile <path> <name>: the profile as an absolute path (~/ expanded), or exit when
# it isn't a file; the makefile resolves it already, this keeps the script usable alone
checked_profile() {
	local path="$1"
	case "$path" in
	\~/*) path="$HOME/${path#??}" ;;
	esac
	case "$path" in
	/*) ;;
	*)
		echo "$2 must be an absolute path: $1" >&2
		exit 1
		;;
	esac
	if [ ! -f "$path" ]; then
		echo "$2: no such file: $path" >&2
		exit 1
	fi
	echo "$path"
}

cp "$res/PrivacyInfo.xcprivacy" "$app/"
cp -R "$res"/*.lproj "$app/"

stamp_info "$app"
for appex in "$app"/PlugIns/*.appex; do
	[ -d "$appex" ] || continue
	stamp_info "$appex"
done

xattr -cr "$app"

# a device build signs with a profile; the simulator and an unsigned build take none
device=false
if [ "$sdk" = iphoneos ] && [ -n "$profile" ]; then
	device=true
	profile="$(checked_profile "$profile" IOS_PROFILE)"
	if [ -n "$share_profile" ]; then
		share_profile="$(checked_profile "$share_profile" IOS_SHARE_PROFILE)"
	fi
	if ! covered "$app" "$profile"; then
		echo "$profile doesn't cover $(plutil -extract CFBundleIdentifier raw -o - "$app/Info.plist"): use a profile for this bundle id" >&2
		exit 1
	fi
fi

# extensions sign before the app, so the app's seal covers their signatures
for appex in "$app"/PlugIns/*.appex; do
	[ -d "$appex" ] || continue
	if [ "$device" != true ]; then
		sign_bundle "$appex" ""
		continue
	fi
	appex_profile="${share_profile:-$profile}"
	if covered "$appex" "$appex_profile"; then
		sign_bundle "$appex" "$appex_profile"
	else
		echo "warning: $appex_profile doesn't cover $(plutil -extract CFBundleIdentifier raw -o - "$appex/Info.plist"), so $(basename "$appex") is left out of the build (set IOS_SHARE_PROFILE to a profile for it)" >&2
		rm -rf "$appex"
	fi
done

sign_bundle "$app" "$profile"
