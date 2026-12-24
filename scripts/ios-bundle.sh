#!/usr/bin/env bash
# Finishes a linked iOS app bundle and its PlugIns/*.appex (resources, DT* keys, signatures); a
# profile for another app id fails at build time. IOS_SHARE_PROFILE signs the extensions;
# IOS_SIGN_ONLY=1 only re-signs a bundle that was already built (see ios-pal.sh resign).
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

# profile_plist <profile>: the decoded profile under $tmp, its path on stdout; exits when
# the file isn't a profile
profile_plist() {
	local plist
	plist="$(mktemp "$tmp/profile.XXXXXX")"
	if ! security cms -D -i "$1" > "$plist" 2>/dev/null; then
		echo "$1 isn't a readable provisioning profile" >&2
		exit 1
	fi
	echo "$plist"
}

# covered <bundle> <profile>: 0 when the profile's application-identifier allows the bundle's
# TEAM.id; else says what it allows and returns 1. A wildcard profile (TEAM.*) covers every id.
covered() {
	local plist team id needed allowed
	plist="$(profile_plist "$2")" || return 1
	team="$(plutil -extract TeamIdentifier.0 raw -o - "$plist")" || return 1
	id="$(plutil -extract CFBundleIdentifier raw -o - "$1/Info.plist")" || return 1
	needed="$team.$id"
	allowed="$(plutil -extract Entitlements.application-identifier raw -o - "$plist" 2>/dev/null)" || {
		echo "$2 has no application-identifier entitlement" >&2
		return 1
	}
	# shellcheck disable=SC2254
	case "$needed" in
	$allowed) return 0 ;;
	esac
	echo "$2 allows application-identifier $allowed, not $needed (team $team, bundle $id)" >&2
	return 1
}

# sign_bundle <bundle> <profile>: an empty profile (or the simulator) signs with the identity
# and no entitlements, since its entitlements would stop SpringBoard launching it; IOS_KEYCHAIN
# picks the keychain
sign_bundle() {
	local bundle="$1" prof="$2" plist team id get_task_allow beta ent
	local -a signer=(--force --sign "$identity")
	if [ "$sdk" != iphoneos ] || [ -z "$prof" ]; then
		codesign "${signer[@]}" "$bundle"
		return 0
	fi

	plist="$(profile_plist "$prof")"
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

# IOS_SIGN_ONLY=1 keeps the resources and DT* keys the build wrote: stamping them again on
# another Xcode would name an SDK the binary wasn't built with
if [ "${IOS_SIGN_ONLY:-}" != 1 ]; then
	cp "$res/PrivacyInfo.xcprivacy" "$app/"
	cp -R "$res"/*.lproj "$app/"

	stamp_info "$app"
	for appex in "$app"/PlugIns/*.appex; do
		[ -d "$appex" ] || continue
		stamp_info "$appex"
	done
fi

xattr -cr "$app"

# a device build signs with a profile; the simulator and an unsigned build take none
device=false
if [ "$sdk" = iphoneos ] && [ -n "$profile" ]; then
	device=true
	profile="$(checked_profile "$profile" IOS_PROFILE)"
	if [ -n "$share_profile" ]; then
		share_profile="$(checked_profile "$share_profile" IOS_SHARE_PROFILE)"
	fi
	covered "$app" "$profile" || {
		echo "use a profile for this bundle id" >&2
		exit 1
	}
fi

# extensions sign before the app, so the app's seal covers their signatures
for appex in "$app"/PlugIns/*.appex; do
	[ -d "$appex" ] || continue
	if [ "$device" != true ]; then
		sign_bundle "$appex" ""
	elif [ -n "$share_profile" ]; then
		# an explicit IOS_SHARE_PROFILE is what the caller asked for: a mismatch fails
		covered "$appex" "$share_profile" || {
			echo "IOS_SHARE_PROFILE must cover $(basename "$appex")" >&2
			exit 1
		}
		sign_bundle "$appex" "$share_profile"
	elif covered "$appex" "$profile"; then
		sign_bundle "$appex" "$profile"
	else
		# the app's profile is the fallback: it can't sign the extension, so the extension is left out
		echo "warning: $(basename "$appex") left out of the build: the app's profile doesn't cover it (set IOS_SHARE_PROFILE to a profile for it)" >&2
		rm -rf "$appex"
		rmdir "$app/PlugIns" 2>/dev/null || true
	fi
done

sign_bundle "$app" "$profile"
