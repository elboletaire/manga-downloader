#!/usr/bin/env bash
# Builds or re-signs the store-signed iOS IPA, checks it, uploads it to App Store Connect and
# attaches the notarized ADP to the GitHub release, which AltStore PAL reads, so no server of ours.
# The owner's Mac runs all of it; CI runs resign and upload too, after ci-setup. See usage.
set -euo pipefail

BUNDLE_ID=com.github.elboletaire.mangadownloader

usage() {
	cat >&2 <<-EOF
		usage: $0 build <version> [build]
		       $0 resign <ipa> <version> [build]
		       $0 check <ipa> [version] [build]
		       $0 upload <ipa>
		       $0 fetch <adp-id> <dir>
		       $0 fetch --zip <file> <dir>
		       $0 attach <tag> <dir> [--repo owner/name]
		       $0 ci-setup
		       $0 ci-cleanup
	EOF
	exit 2
}

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# need <tool>: exits when the tool isn't on the PATH
need() {
	command -v "$1" >/dev/null || {
		echo "$1 is needed" >&2
		exit 1
	}
}

# bad <message>: one problem line on stderr; check exits non-zero after all of them
bad() {
	echo "$*" >&2
	problems=$((problems + 1))
}

# plist_value <plist> <key>: the raw value of the key, or nothing when it is missing
plist_value() {
	plutil -extract "$2" raw -o - "$1" 2>/dev/null || true
}

# manifest_field <manifest> <key>: the value, or nothing when the key is missing
manifest_field() {
	jq -r --arg k "$2" '.[$k] // empty' "$1"
}

# read_manifest <manifest>: sets manifest_item, manifest_bundle, manifest_version and
# manifest_build, prints them, and fails unless the ADP is this app's
read_manifest() {
	manifest_item="$(manifest_field "$1" appleItemId)"
	manifest_bundle="$(manifest_field "$1" bundleId)"
	manifest_version="$(manifest_field "$1" shortVersionString)"
	manifest_build="$(manifest_field "$1" bundleVersion)"
	for value in "$manifest_item" "$manifest_bundle" "$manifest_version" "$manifest_build"; do
		[ -n "$value" ] || {
			echo "$1 lacks one of appleItemId, bundleId, shortVersionString, bundleVersion" >&2
			exit 1
		}
	done
	[ "$manifest_bundle" = "$BUNDLE_ID" ] || {
		echo "the ADP is for $manifest_bundle, not $BUNDLE_ID" >&2
		exit 1
	}
	echo "appleItemId: $manifest_item"
	echo "bundleId: $manifest_bundle"
	echo "shortVersionString: $manifest_version"
	echo "bundleVersion: $manifest_build"
}

# check_bundle <bundle>: the profile, entitlements and executable of the app or one of its
# extensions; the app's team is the one each profile must share
check_bundle() {
	local bundle="$1" name prof plist btam id ent exe arch
	name="$(basename "$bundle")"
	prof="$bundle/embedded.mobileprovision"
	plist="$tmp/check/profile-$name.plist"
	if [ ! -f "$prof" ]; then
		bad "$name has no embedded.mobileprovision: it was not signed with a store profile"
	elif ! security cms -D -i "$prof" >"$plist" 2>/dev/null; then
		bad "$name: embedded.mobileprovision isn't readable"
	else
		btam="$(plist_value "$plist" TeamIdentifier.0)"
		[ -n "$btam" ] || bad "$name: the profile has no TeamIdentifier"
		if [ "$bundle" = "$app" ]; then
			team="$btam"
		elif [ -n "$team" ] && [ -n "$btam" ] && [ "$btam" != "$team" ]; then
			bad "$name: its profile's team $btam isn't the app's $team"
		fi
		plutil -extract ProvisionedDevices xml1 -o /dev/null "$plist" 2>/dev/null &&
			bad "$name: the profile lists devices: an App Store profile has none"
		[ "$(plist_value "$plist" ProvisionsAllDevices)" != true ] ||
			bad "$name: the profile provisions all devices (enterprise): not an App Store profile"
	fi

	# the entitlements codesign embedded; its -d output carries a status line before the XML
	ent="$tmp/check/entitlements-$name.plist"
	codesign -d --entitlements - --xml "$bundle" 2>/dev/null | sed -n '/^<?xml/,$p' >"$ent" || true
	id="$(plist_value "$bundle/Info.plist" CFBundleIdentifier)"
	[ -n "$id" ] || bad "$name: Info.plist has no CFBundleIdentifier"
	if [ -n "$id" ] && [ -n "$team" ]; then
		[ "$(plist_value "$ent" application-identifier)" = "$team.$id" ] ||
			bad "$name: application-identifier isn't $team.$id"
	fi
	[ "$(plist_value "$ent" get-task-allow)" = false ] || bad "$name: get-task-allow isn't false"

	exe="$(plist_value "$bundle/Info.plist" CFBundleExecutable)"
	if [ -z "$exe" ]; then
		bad "$name: Info.plist has no CFBundleExecutable"
	else
		arch="$(lipo -archs "$bundle/$exe" 2>/dev/null || true)"
		[ "$arch" = arm64 ] || bad "$name: $exe is \"$arch\", not arm64"
	fi
	# App Store Connect refuses any bundle, extensions included, that doesn't declare it (90502)
	[ "$(plist_value "$bundle/Info.plist" UIRequiredDeviceCapabilities.0)" = arm64 ] ||
		bad "$name: Info.plist has no arm64 in UIRequiredDeviceCapabilities"
}

# check <ipa> [version] [build]: offline checks that the IPA is a store build of this app; the
# version and build are compared when given
check() {
	local ipa="${1:-}" version="${2:-}" build="${3:-}"
	local dir="$tmp/check" apps app appname appex bundle name team="" sdk major file
	local app_version app_build authority
	local -a appexes=()
	problems=0
	need unzip
	need codesign
	need lipo
	[ -f "$ipa" ] || {
		echo "no such IPA: $ipa" >&2
		exit 1
	}

	rm -rf "$dir" && mkdir -p "$dir"
	unzip -qq "$ipa" -d "$dir"
	apps=("$dir"/Payload/*.app)
	[ ${#apps[@]} -eq 1 ] && [ -d "${apps[0]}" ] || {
		echo "$ipa holds no single Payload/*.app" >&2
		exit 1
	}
	app="${apps[0]}"
	appname="$(basename "$app")"

	codesign --verify --deep --strict "$app" 2>/dev/null || bad "$appname: the signature doesn't verify"
	authority="$(codesign -dvv "$app" 2>&1 | sed -n 's/^Authority=//p' | sed -n '1p' || true)"
	case "$authority" in
	"Apple Distribution"* | "iPhone Distribution"*) ;;
	"") bad "$appname: signed with no authority (ad-hoc): an App Store build needs Apple Distribution" ;;
	*) bad "$appname: signing authority is \"$authority\": Apple Distribution or iPhone Distribution expected" ;;
	esac

	for appex in "$app"/PlugIns/*.appex; do
		[ -d "$appex" ] && appexes+=("$appex")
	done
	[ ${#appexes[@]} -gt 0 ] || bad "$appname has no share extension in PlugIns/"

	for bundle in "$app" ${appexes[@]+"${appexes[@]}"}; do
		check_bundle "$bundle"
	done

	app_version="$(plist_value "$app/Info.plist" CFBundleShortVersionString)"
	app_build="$(plist_value "$app/Info.plist" CFBundleVersion)"
	for bundle in ${appexes[@]+"${appexes[@]}"}; do
		name="$(basename "$bundle")"
		[ "$(plist_value "$bundle/Info.plist" CFBundleShortVersionString)" = "$app_version" ] ||
			bad "$name: CFBundleShortVersionString differs from the app's"
		[ "$(plist_value "$bundle/Info.plist" CFBundleVersion)" = "$app_build" ] ||
			bad "$name: CFBundleVersion differs from the app's"
	done
	[ -z "$version" ] || [ "$app_version" = "$version" ] ||
		bad "$appname: CFBundleShortVersionString is $app_version, not $version"
	[ -z "$build" ] || [ "$app_build" = "$build" ] || bad "$appname: CFBundleVersion is $app_build, not $build"
	# the marker build and resign set: AltStore PAL's copy is told apart from the release IPA by it
	[ "$(plist_value "$app/Info.plist" MDDistribution)" = pal ] ||
		bad "$appname: MDDistribution isn't pal: not a build or resign of the store IPA"

	sdk="$(plist_value "$app/Info.plist" DTSDKName)"
	major="${sdk#iphoneos}"
	major="${major%%.*}"
	case "$sdk" in
	iphoneos*) ;;
	*) bad "$appname: DTSDKName is \"$sdk\", not iphoneos" ;;
	esac
	case "$major" in
	'' | *[!0-9]*) bad "$appname: DTSDKName \"$sdk\" has no major version" ;;
	*) [ "$major" -ge 26 ] || bad "$appname: DTSDKName is $sdk: iOS 26 SDK or later is required" ;;
	esac

	for key in ITSAppUsesNonExemptEncryption CFBundleIcons UILaunchScreen; do
		plutil -extract "$key" xml1 -o /dev/null "$app/Info.plist" 2>/dev/null ||
			bad "$appname: Info.plist has no $key"
	done
	for file in AppIcon60x60@2x.png AppIcon76x76@2x~ipad.png Assets.car PrivacyInfo.xcprivacy; do
		[ -f "$app/$file" ] || bad "$appname has no $file"
	done

	[ "$problems" -eq 0 ] || exit 1
	echo "ok: $ipa is $app_version ($app_build), team $team"
}

# build <version> [build]: the store-signed IPA, copied beside the ad-hoc one under its version,
# then checked. IOS_BUILD defaults to the version, so a second upload needs its own build.
build() {
	local version="${1:-}" build="${2:-}"
	[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || usage
	[ -z "$build" ] || [[ "$build" =~ ^[0-9]+(\.[0-9]+){0,2}$ ]] || usage
	for var in IOS_DIST_IDENTITY IOS_PROFILE IOS_SHARE_PROFILE; do
		[ -n "${!var:-}" ] || {
			echo "$var must be set" >&2
			exit 1
		}
	done

	cd "$root"
	make package/gui/ios CODESIGN_IDENTITY="$IOS_DIST_IDENTITY" IOS_PROFILE="$IOS_PROFILE" \
		IOS_SHARE_PROFILE="$IOS_SHARE_PROFILE" PRODUCT_VERSION="$version" IOS_BUILD="$build" IOS_DISTRIBUTION=pal
	store="gui/build/bin/ios/manga-downloader-store-$version.ipa"
	cp gui/build/bin/ios/manga-downloader.ipa "$store"
	check "$store" "$version" "$build"
	echo "$store"
}

# upload <ipa>: validates, then uploads with the App Store Connect API key; altool finds the key
# file in its usual folders unless ASC_KEY_PATH names it
upload() {
	local ipa="${1:-}" key_args=()
	need xcrun
	[ -n "${ASC_KEY_ID:-}" ] && [ -n "${ASC_ISSUER_ID:-}" ] || {
		echo "ASC_KEY_ID and ASC_ISSUER_ID must be set" >&2
		exit 1
	}
	if [ -n "${ASC_KEY_PATH:-}" ]; then
		[ -f "$ASC_KEY_PATH" ] || {
			echo "ASC_KEY_PATH isn't a file" >&2
			exit 1
		}
		key_args=(--p8-file-path "$ASC_KEY_PATH")
	fi
	check "$ipa" >/dev/null
	xcrun altool --validate-app "$ipa" --api-key "$ASC_KEY_ID" --api-issuer "$ASC_ISSUER_ID" ${key_args[@]+"${key_args[@]}"}
	xcrun altool --upload-app -f "$ipa" --api-key "$ASC_KEY_ID" --api-issuer "$ASC_ISSUER_ID" ${key_args[@]+"${key_args[@]}"}
}

# no_symlinks <dir>: refuses a symbolic link, which could point outside the archive
no_symlinks() {
	local links
	links="$(find "$1" -type l)"
	[ -z "$links" ] || {
		echo "the archive holds a symbolic link, refused: $(sed -n 1p <<<"$links")" >&2
		exit 1
	}
}

# asset_ok <publicId> <assetPath>: the path stays inside the ADP and names <publicId>.ipa
asset_ok() {
	case "$2" in
	"" | /* | */../* | ../* | */.. | ..) return 1 ;;
	esac
	[ "$(basename "$2")" = "$1.ipa" ]
}

# adp_files <dir>: sets adp_paths to the IPAs the manifest lists, each at its assetPath under
# <dir>; fails without a variant, on a path it refuses or a missing file, or on an IPA the
# manifest doesn't list
adp_files() {
	local dir="$1" publicId assetPath extra missing=""
	adp_paths=()
	no_symlinks "$dir"
	[ "$(jq '(.variants // []) | length' "$dir/manifest.json")" -gt 0 ] || {
		echo "the manifest lists no variant" >&2
		exit 1
	}
	while IFS=$'\t' read -r publicId assetPath; do
		if ! asset_ok "$publicId" "$assetPath"; then
			missing="$missing $publicId(assetPath refused: $assetPath)"
		elif [ -f "$dir/$assetPath" ]; then
			adp_paths+=("$dir/$assetPath")
		else
			missing="$missing $assetPath"
		fi
	done < <(jq -r '((.variants // []) + (.deltas // []))[] | "\(.publicId // "")\t\(.assetPath // "")"' "$dir/manifest.json")
	[ -z "$missing" ] || {
		echo "the ADP lacks or refuses these IPAs:$missing" >&2
		exit 1
	}
	extra="$(find "$dir" -name '*.ipa' | wc -l | tr -d ' ')"
	[ "$extra" -eq ${#adp_paths[@]} ] || {
		echo "the ADP holds $extra IPAs, the manifest lists ${#adp_paths[@]}" >&2
		exit 1
	}
	echo "IPAs: ${#adp_paths[@]}"
}

# unpack_adp <zip> <dir>: the ADP unzipped into an empty <dir>, its manifest read and its IPAs checked.
# It is unpacked in a folder beside <dir> and moved into place only once every check passed, so a
# refused ADP leaves nothing behind and a rerun can use the same <dir>
unpack_adp() {
	local zip="$1" dir="$2" count listing stage
	need unzip
	need jq
	if [ -d "$dir" ] && [ -n "$(ls -A "$dir")" ]; then
		echo "$dir isn't empty" >&2
		exit 1
	fi
	# unzip refuses some links with its own error, so the listing is checked first
	listing="$(unzip -Z "$zip" 2>/dev/null)" || {
		echo "$zip isn't a readable zip archive" >&2
		exit 1
	}
	grep -q '^l' <<<"$listing" && {
		echo "the ADP holds a symbolic link, refused" >&2
		exit 1
	}
	mkdir -p "$(dirname "$dir")"
	unpack_stage="$(mktemp -d "$(dirname "$dir")/.unpack.XXXXXX")"
	trap 'rm -rf "$tmp" "$unpack_stage"' EXIT
	stage="$unpack_stage"
	unzip -qq "$zip" -d "$stage"
	no_symlinks "$stage"
	[ -f "$stage/manifest.json" ] && [ -f "$stage/signature" ] || {
		echo "the ADP has no manifest.json and signature at its root" >&2
		exit 1
	}
	count="$(find "$stage" -name manifest.json | wc -l | tr -d ' ')"
	[ "$count" = 1 ] || {
		echo "the ADP has $count manifest.json files, one expected" >&2
		exit 1
	}
	read_manifest "$stage/manifest.json"
	adp_files "$stage"
	[ ! -d "$dir" ] || rmdir "$dir"
	mv "$stage" "$dir"
}

# fetch_adp <adp-id> <dir>: asks AltStore to process the ADP, waits for its download URL, then
# unpacks it; the files stay as Apple and AltStore made them. IOS_PAL_POLL sets the seconds
# between polls (tests shorten it)
fetch_adp() {
	local id="$1" dir="$2" zip="$tmp/adp.zip" url="" status code body i=0
	[[ "$id" =~ ^[0-9A-Za-z-]+$ ]] || {
		echo "the ADP ID has characters other than letters, digits and -: refused" >&2
		exit 1
	}
	need curl
	need jq
	code="$(jq -n --arg id "$id" '{adpID: $id}' |
		curl -sS -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' --data @- https://api.altstore.io/adps || true)"
	case "$code" in
	2??) ;;
	*) echo "AltStore answered $code to the request: polling for the ADP anyway" >&2 ;;
	esac
	while [ $i -lt 40 ]; do
		body="$(curl -fsS "https://api.altstore.io/adps/$id" || true)"
		url="$(jq -r '.downloadURL // empty' <<<"$body" 2>/dev/null || true)"
		[ -z "$url" ] || break
		status="$(jq -r '.status // empty' <<<"$body" 2>/dev/null || true)"
		case "$(printf '%s' "$status" | tr '[:upper:]' '[:lower:]')" in
		fail | failed | error)
			echo "AltStore reports $status for $id" >&2
			exit 1
			;;
		esac
		i=$((i + 1))
		sleep "${IOS_PAL_POLL:-30}"
	done
	[ -n "$url" ] || {
		echo "AltStore gave no downloadURL for $id after $i polls" >&2
		exit 1
	}
	curl -fsSL -o "$zip" "$url"
	unpack_adp "$zip" "$dir"
}

# remote_assets <tag> [repo]: the release's assets, one tab-separated name, size and digest each
remote_assets() {
	if [ -n "${2:-}" ]; then
		gh release view "$1" --repo "$2" --json assets --jq '.assets[] | [.name, (.size | tostring), (.digest // "")] | @tsv'
	else
		gh release view "$1" --json assets --jq '.assets[] | [.name, (.size | tostring), (.digest // "")] | @tsv'
	fi
}

# on_release <remote> <file>: the release's line for the file's name, or nothing
on_release() {
	awk -F '\t' -v n="$(basename "$2")" '$1 == n { print; exit }' <<<"$1"
}

# same_asset <file> <line>: the release's size matches the file, and its digest too when gh
# reports one
same_asset() {
	local size digest
	size="$(wc -c <"$1" | tr -d ' ')"
	[ "$(cut -f 2 <<<"$2")" = "$size" ] || return 1
	digest="$(cut -f 3 <<<"$2")"
	[ -z "$digest" ] || [ "$digest" = "sha256:$(shasum -a 256 "$1" | cut -d ' ' -f 1)" ]
}

# attach <tag> <dir> [--repo owner/name]: puts the ADP's manifest, signature and IPAs on the
# release under Apple's names. A file already there with the same size and digest is kept, one
# with other contents fails before anything is uploaded, and a rerun finishes a stopped upload.
attach() {
	local tag repo="" dir file base remote line dupes left=""
	local -a files=() pending=()
	[ $# -ge 2 ] || usage
	tag="$1"
	dir="$2"
	shift 2
	while [ $# -gt 0 ]; do
		case "$1" in
		--repo)
			[ $# -ge 2 ] || usage
			repo="$2"
			shift 2
			;;
		*) usage ;;
		esac
	done
	need gh
	need jq
	[ -f "$dir/manifest.json" ] && [ -f "$dir/signature" ] || {
		echo "$dir needs manifest.json and signature at its root" >&2
		exit 1
	}
	read_manifest "$dir/manifest.json" >/dev/null
	[ "$tag" = "v$manifest_version" ] || {
		echo "$tag isn't v$manifest_version, the version the manifest names" >&2
		exit 1
	}
	adp_files "$dir" >/dev/null

	files=("$dir/manifest.json" "$dir/signature" "${adp_paths[@]}")
	dupes="$(for file in "${files[@]}"; do basename "$file"; done | sort | uniq -d)"
	[ -z "$dupes" ] || {
		echo "two files share the name: $dupes" >&2
		exit 1
	}
	for file in "${files[@]}"; do
		base="$(basename "$file")"
		case "$base" in
		manga-downloader-*)
			echo "$base would clash with the store-signed IPAs: rename the ADP's file" >&2
			exit 1
			;;
		esac
	done

	remote="$(remote_assets "$tag" "$repo")" || {
		echo "gh couldn't list the assets of $tag" >&2
		exit 1
	}
	for file in "${files[@]}"; do
		line="$(on_release "$remote" "$file")"
		if [ -z "$line" ]; then
			pending+=("$file")
		elif ! same_asset "$file" "$line"; then
			echo "$(basename "$file") is on $tag with other contents: delete it on GitHub or rename the file, nothing is overwritten" >&2
			exit 1
		fi
	done

	if [ ${#pending[@]} -gt 0 ]; then
		if [ -n "$repo" ]; then
			gh release upload "$tag" --repo "$repo" "${pending[@]}" || {
				echo "the upload stopped: run attach again, it skips what is already there" >&2
				exit 1
			}
		else
			gh release upload "$tag" "${pending[@]}" || {
				echo "the upload stopped: run attach again, it skips what is already there" >&2
				exit 1
			}
		fi
		remote="$(remote_assets "$tag" "$repo")" || {
			echo "gh couldn't list the assets of $tag after the upload" >&2
			exit 1
		}
	fi

	for file in "${files[@]}"; do
		line="$(on_release "$remote" "$file")"
		if [ -z "$line" ] || ! same_asset "$file" "$line"; then
			left="$left $(basename "$file")"
		fi
	done
	[ -z "$left" ] || {
		echo "$tag lacks or differs from these ADP files:$left" >&2
		exit 1
	}
	echo "$tag has all ${#files[@]} ADP files (${#pending[@]} uploaded now)"
}

# resign <ipa> <version> [build]: re-signs the release's ad-hoc IPA with the store identity and
# profiles, without a rebuild; ios-bundle.sh's IOS_SIGN_ONLY keeps what the build wrote
resign() {
	local ipa="${1:-}" version="${2:-}" build="${3:-}" dir="$tmp/resign" apps app appex out listing entries
	[ $# -ge 2 ] && [ $# -le 3 ] || usage
	[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || usage
	[ -z "$build" ] || [[ "$build" =~ ^[0-9]+(\.[0-9]+){0,2}$ ]] || usage
	for var in IOS_DIST_IDENTITY IOS_PROFILE IOS_SHARE_PROFILE; do
		[ -n "${!var:-}" ] || {
			echo "$var must be set" >&2
			exit 1
		}
	done
	need unzip
	need zip
	[ -f "$ipa" ] || {
		echo "no such IPA: $ipa" >&2
		exit 1
	}

	# unzip refuses some links with its own error, so the listing is checked first
	listing="$(unzip -Z "$ipa" 2>/dev/null)" || {
		echo "$ipa isn't a readable zip archive" >&2
		exit 1
	}
	grep -q '^l' <<<"$listing" && {
		echo "$ipa holds a symbolic link, refused" >&2
		exit 1
	}
	rm -rf "$dir" && mkdir -p "$dir"
	unzip -qq "$ipa" -d "$dir"
	no_symlinks "$dir"
	# ls -A counts hidden entries too, which the glob below doesn't
	entries="$(ls -A "$dir/Payload" 2>/dev/null | wc -l | tr -d ' ' || true)"
	apps=("$dir"/Payload/*.app)
	[ "$entries" = 1 ] && [ ${#apps[@]} -eq 1 ] && [ -d "${apps[0]}" ] || {
		echo "$ipa holds no single Payload/*.app" >&2
		exit 1
	}
	app="${apps[0]}"
	[ "$(plist_value "$app/Info.plist" CFBundleShortVersionString)" = "$version" ] || {
		echo "$(basename "$app"): CFBundleShortVersionString isn't $version" >&2
		exit 1
	}
	# the build number goes into the extensions too, so the app and its PlugIns stay equal
	if [ -n "$build" ]; then
		plutil -replace CFBundleVersion -string "$build" "$app/Info.plist"
		for appex in "$app"/PlugIns/*.appex; do
			[ -d "$appex" ] || continue
			plutil -replace CFBundleVersion -string "$build" "$appex/Info.plist"
		done
	fi

	# the marker goes in before the signing, so the store IPA's seal covers it
	plutil -replace MDDistribution -string pal "$app/Info.plist"
	IOS_SIGN_ONLY=1 IOS_KEYCHAIN="${IOS_KEYCHAIN:-}" IOS_SHARE_PROFILE="$IOS_SHARE_PROFILE" \
		"$root/scripts/ios-bundle.sh" "$app" iphoneos "$IOS_DIST_IDENTITY" "$IOS_PROFILE"

	out="$root/gui/build/bin/ios/manga-downloader-store-$version.ipa"
	mkdir -p "$(dirname "$out")"
	rm -f "$out"
	(cd "$dir" && zip -qry "$out" Payload)
	check "$out" "$version" "$build"
	echo "$out"
}

# expiry_check <profile> <name>: prints the profile's ExpirationDate; an expired profile fails
# the setup, an unreadable date only warns, and so does a date under 30 days away
expiry_check() {
	local plist exp exp_epoch="" now
	plist="$(mktemp "$tmp/expiry.XXXXXX")"
	security cms -D -i "$1" >"$plist" 2>/dev/null || {
		echo "$2 isn't a readable provisioning profile" >&2
		exit 1
	}
	exp="$(plist_value "$plist" ExpirationDate)"
	echo "$2 expires $exp"
	exp_epoch="$(date -u -j -f '%Y-%m-%dT%H:%M:%SZ' "$exp" +%s 2>/dev/null || true)"
	if [ -z "$exp_epoch" ]; then
		echo "::warning::could not read the expiry date of the $2"
		return 0
	fi
	now="$(date +%s)"
	if [ "$exp_epoch" -le "$now" ]; then
		echo "::error::the $2 has expired, renew it" >&2
		exit 1
	fi
	if [ $((exp_epoch - now)) -lt $((30 * 86400)) ]; then
		echo "::warning::the $2 expires within 30 days, renew it"
	fi
}

# ci_owned <path>: 0 for a file ci-setup writes straight under $RUNNER_TEMP, so cleanup never
# deletes another path, not even one reached through ..
ci_owned() {
	case "$(basename "$1")" in
	pal.keychain-db | pal-keychains.txt | pal-dist.p12 | pal-store.mobileprovision | pal-share.mobileprovision | AuthKey_*.p8) ;;
	*) return 1 ;;
	esac
	[ "$(dirname "$1")" = "$RUNNER_TEMP" ]
}

# find_identities <keychain>: sets identities to the hash of each valid Apple Distribution
# identity; the names stay out of the log
find_identities() {
	local out
	out="$(security find-identity -v -p codesigning "$1" 2>/dev/null)" || {
		echo "::error::security find-identity failed on the keychain" >&2
		exit 1
	}
	identities="$(sed -n 's/^ *[0-9][0-9]*) \([0-9A-F]\{40\}\) "Apple Distribution.*/\1/p' <<<"$out")"
}

# ci-setup: CI only. Imports the Apple Distribution identity into a throwaway keychain, and
# writes the keychain, profile and key paths to GITHUB_ENV for the re-sign and the upload
ci_setup() {
	set +x
	: "${GITHUB_ENV:?ci-setup needs GITHUB_ENV}"
	: "${RUNNER_TEMP:?ci-setup needs RUNNER_TEMP}"
	local name missing="" pw key="" kc="$RUNNER_TEMP/pal.keychain-db" saved="$RUNNER_TEMP/pal-keychains.txt"
	local p12="$RUNNER_TEMP/pal-dist.p12" store="$RUNNER_TEMP/pal-store.mobileprovision"
	local share="$RUNNER_TEMP/pal-share.mobileprovision"
	local keychains=() k ca n identities count
	for name in IOS_DIST_CERT_P12 IOS_DIST_CERT_PASSWORD IOS_PROFILE_B64 IOS_SHARE_PROFILE_B64 ASC_KEY_P8 ASC_KEY_ID ASC_ISSUER_ID; do
		[ -n "${!name:-}" ] || missing="$missing $name"
	done
	[ -z "$missing" ] || {
		echo "::error::missing iOS signing secrets:$missing" >&2
		exit 1
	}
	[[ "$ASC_KEY_ID" =~ ^[0-9A-Za-z]+$ ]] || {
		echo "::error::ASC_KEY_ID has characters other than letters and digits" >&2
		exit 1
	}
	key="$RUNNER_TEMP/AuthKey_$ASC_KEY_ID.p8"

	umask 077
	# the user's search list as it was, saved before anything changes it
	security list-keychains -d user | sed -e 's/^[[:space:]]*"//' -e 's/"[[:space:]]*$//' >"$saved"
	pw="$(openssl rand -base64 24)"
	security create-keychain -p "$pw" "$kc"
	# set before the rest, so ci-cleanup removes the keychain after a failure
	echo "IOS_KEYCHAIN=$kc" >> "$GITHUB_ENV"
	security set-keychain-settings -lut 21600 "$kc"
	security unlock-keychain -p "$pw" "$kc"
	printf '%s' "$IOS_DIST_CERT_P12" | base64 --decode >"$p12"
	security import "$p12" -k "$kc" -f pkcs12 -P "$IOS_DIST_CERT_PASSWORD" -T /usr/bin/codesign >/dev/null
	rm -f "$p12"
	security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$pw" "$kc" >/dev/null

	keychains=("$kc")
	while IFS= read -r k; do
		[ -z "$k" ] || keychains+=("$k")
	done <"$saved"
	security list-keychains -d user -s "${keychains[@]}"

	find_identities "$kc"
	if [ -z "$identities" ]; then
		# a certificate whose chain Apple's intermediates don't complete isn't valid, so it's not listed
		for n in G3 G6; do
			ca="$tmp/AppleWWDRCA$n.cer"
			curl -fsSL -o "$ca" "https://www.apple.com/certificateauthority/AppleWWDRCA$n.cer"
			security import "$ca" -k "$kc" >/dev/null
		done
		find_identities "$kc"
	fi
	count="$(grep -c . <<<"$identities" || true)"
	[ "$count" = 1 ] || {
		echo "::error::expected exactly one Apple Distribution identity, found $count" >&2
		exit 1
	}

	printf '%s' "$IOS_PROFILE_B64" | base64 --decode >"$store"
	echo "IOS_PROFILE=$store" >> "$GITHUB_ENV"
	printf '%s' "$IOS_SHARE_PROFILE_B64" | base64 --decode >"$share"
	echo "IOS_SHARE_PROFILE=$share" >> "$GITHUB_ENV"
	printf '%s\n' "$ASC_KEY_P8" >"$key"
	echo "ASC_KEY_PATH=$key" >> "$GITHUB_ENV"
	expiry_check "$store" "store profile"
	expiry_check "$share" "share profile"
	echo "IOS_DIST_IDENTITY=$identities" >> "$GITHUB_ENV"
}

# ci-cleanup: CI only. Removes what ci-setup made, each step on its own so a half-finished setup
# still gets cleaned; the search list goes back to the one ci-setup saved
ci_cleanup() {
	: "${GITHUB_ENV:?ci-cleanup needs GITHUB_ENV}"
	: "${RUNNER_TEMP:?ci-cleanup needs RUNNER_TEMP}"
	local saved="$RUNNER_TEMP/pal-keychains.txt" k f
	local keychains=()
	if [ -n "${IOS_KEYCHAIN:-}" ] && ci_owned "$IOS_KEYCHAIN"; then
		security delete-keychain "$IOS_KEYCHAIN" >/dev/null 2>&1 || true
	fi
	if [ -f "$saved" ]; then
		while IFS= read -r k; do
			[ -z "$k" ] || keychains+=("$k")
		done <"$saved"
		if [ ${#keychains[@]} -gt 0 ]; then
			security list-keychains -d user -s "${keychains[@]}" || true
		fi
		rm -f "$saved" || true
	fi
	for f in "${IOS_PROFILE:-}" "${IOS_SHARE_PROFILE:-}" "${ASC_KEY_PATH:-}" "$RUNNER_TEMP/pal-dist.p12"; do
		if [ -n "$f" ] && ci_owned "$f"; then
			rm -f "$f" || true
		fi
	done
}

case "${1:-}" in
build)
	shift
	build "$@"
	;;
resign)
	shift
	resign "$@"
	;;
ci-setup)
	ci_setup
	;;
ci-cleanup)
	ci_cleanup
	;;
check)
	shift
	check "$@"
	;;
upload)
	shift
	upload "$@"
	;;
fetch)
	shift
	if [ "${1:-}" = --zip ] && [ $# -eq 3 ]; then
		unpack_adp "$2" "$3"
	elif [ "${1:-}" != --zip ] && [ $# -eq 2 ]; then
		fetch_adp "$1" "$2"
	else
		usage
	fi
	;;
attach)
	shift
	attach "$@"
	;;
*) usage ;;
esac
