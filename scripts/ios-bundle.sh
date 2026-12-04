#!/usr/bin/env bash
# Finishes an iOS app bundle after its binary is linked: the resources, the DT*
# keys and the signature. A device build with a profile gets entitlements that
# must match the profile, so a profile for another app id fails here, not at upload.
#
#   scripts/ios-bundle.sh <app> <iphoneos|iphonesimulator> <identity> [profile]
#
# Env: IOS_KEYCHAIN (the keychain codesign signs with, optional). The makefile's
# build/gui/ios calls this with the app's Info.plist already merged.
set -euo pipefail

if [ $# -lt 3 ]; then
	echo "usage: $0 <app> <iphoneos|iphonesimulator> <identity> [profile]" >&2
	exit 2
fi
app="$1"
sdk="$2"
identity="$3"
profile="${4:-}"

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
res="$root/gui/build/ios"
info="$app/Info.plist"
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

cp "$res/PrivacyInfo.xcprivacy" "$app/"
cp -R "$res"/*.lproj "$app/"

plutil -replace CFBundleSupportedPlatforms -json "[\"$platform\"]" "$info"
sdkname="$(xcrun --sdk "$sdk" --show-sdk-version)"
platdir="$(xcrun --sdk "$sdk" --show-sdk-platform-path)"
xcodeline="$(xcodebuild -version)"
plutil -replace DTPlatformName -string "$sdk" "$info"
plutil -replace DTPlatformVersion -string "$sdkname" "$info"
plutil -replace DTPlatformBuild -string "$(plutil -extract ProductBuildVersion raw -o - "$platdir/version.plist")" "$info"
plutil -replace DTSDKName -string "$sdk$sdkname" "$info"
plutil -replace DTSDKBuild -string "$(xcrun --sdk "$sdk" --show-sdk-build-version)" "$info"
plutil -replace DTXcode -string "$(echo "$xcodeline" | awk 'NR==1{split($2,v,"."); printf "%d%d%d", v[1], v[2], v[3]}')" "$info"
plutil -replace DTXcodeBuild -string "$(echo "$xcodeline" | awk 'NR==2{print $3}')" "$info"
plutil -replace DTCompiler -string "com.apple.compilers.llvm.clang.1_0" "$info"
plutil -replace BuildMachineOSBuild -string "$(sw_vers -buildVersion)" "$info"

xattr -cr "$app"

if [ "$sdk" != iphoneos ] || [ -z "$profile" ]; then
	# the simulator takes no profile: its entitlements would stop SpringBoard launching it
	codesign --force --sign "$identity" "$app"
	exit 0
fi

# the profile path is absolute (the makefile resolves it); ~/ is expanded here too
case "$profile" in
\~/*) profile="$HOME/${profile#??}" ;;
esac
case "$profile" in
/*) ;;
*)
	echo "IOS_PROFILE must be an absolute path: $profile" >&2
	exit 1
	;;
esac
if [ ! -f "$profile" ]; then
	echo "IOS_PROFILE: no such file: $profile" >&2
	exit 1
fi

security cms -D -i "$profile" > "$tmp/profile.plist"
team="$(plutil -extract TeamIdentifier.0 raw -o - "$tmp/profile.plist")"
bundle="$(plutil -extract CFBundleIdentifier raw -o - "$info")"
expected="$team.$bundle"
allowed="$(plutil -extract Entitlements.application-identifier raw -o - "$tmp/profile.plist" 2>/dev/null)" || {
	echo "$profile has no application-identifier entitlement" >&2
	exit 1
}
# the profile's value is a glob: a wildcard profile (TEAM.*) covers every bundle id
# shellcheck disable=SC2254
case "$expected" in
$allowed) ;;
*)
	echo "$profile allows application-identifier $allowed, not $expected (team $team, bundle $bundle): use a profile for this bundle id" >&2
	exit 1
	;;
esac
get_task_allow="$(plutil -extract Entitlements.get-task-allow raw -o - "$tmp/profile.plist" 2>/dev/null)" || {
	echo "$profile has no get-task-allow entitlement" >&2
	exit 1
}

ent="$tmp/entitlements.plist"
plutil -create xml1 "$ent"
/usr/libexec/PlistBuddy \
	-c "Add :application-identifier string $expected" \
	-c "Add :com.apple.developer.team-identifier string $team" \
	-c "Add :get-task-allow bool $get_task_allow" "$ent"
if beta="$(plutil -extract Entitlements.beta-reports-active raw -o - "$tmp/profile.plist" 2>/dev/null)"; then
	/usr/libexec/PlistBuddy -c "Add :beta-reports-active bool $beta" "$ent"
fi

cp "$profile" "$app/embedded.mobileprovision"
if [ -n "${IOS_KEYCHAIN:-}" ]; then
	codesign --force --sign "$identity" --keychain "$IOS_KEYCHAIN" --entitlements "$ent" "$app"
else
	codesign --force --sign "$identity" --entitlements "$ent" "$app"
fi
