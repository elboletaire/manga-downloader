#!/bin/bash
# Retakes the app-store screenshots in assets/store/ from the real apps: the iOS app on
# the simulators and the Android app on the emulator, both showing the frontend's
# store-safe mock (?mock&scenario=store-…, gui/frontend/src/mock-store.ts), so no real
# site, series or group is on screen. macOS only. See README.md.
#
# usage: [SHOT_LANG=en|es|ca|ja|all] tools/store-shots/capture.sh [ios] [android] [--no-build]
#   no platform means both; SHOT_LANG (default all) is the window's language;
#   ANDROID_ONLY=phone|tablet takes only that emulator's sets, IOS_ONLY=iphone|ipad that simulator's;
#   SHOTS="03-downloading 04-done" retakes only the shots named, keeping the others;
#   --no-build reuses the apps in gui/build/bin (they must be VITE_MOCK=1 builds,
#   the iOS one with capture.patch applied)
#
# Needs: Xcode with the iPhone and iPad simulators below, the Android SDK with an
# android-36 google_apis image, node (the devtools client), ImageMagick and pngquant.
set -euo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
OUT=$ROOT/assets/store

IPHONE=${IPHONE:-iPhone 18 Pro Max}         # 1320x2868, the App Store's 6.9" size
IPAD=${IPAD:-iPad Pro 13-inch (M5)}         # 2064x2752, the 13" size
AVD_PHONE=${AVD_PHONE:-manga-downloader-api36}
AVD_TABLET=${AVD_TABLET:-manga-downloader-tablet}
ANDROID_HOME=${ANDROID_HOME:-$HOME/Library/Android/sdk}
export JAVA_HOME=${JAVA_HOME:-/opt/homebrew/opt/openjdk@21}
ADB=$ANDROID_HOME/platform-tools/adb
EMULATOR=$ANDROID_HOME/emulator/emulator
AVDMANAGER=${AVDMANAGER:-$ANDROID_HOME/cmdline-tools/latest/bin/avdmanager}
BUNDLE=com.github.elboletaire.mangadownloader
PORT= # the devtools port adb forwards, set by android_display

ios=0 android=0 build=1
for arg in "$@"; do
  case $arg in
    ios) ios=1 ;;
    android) android=1 ;;
    --no-build) build=0 ;;
    *) echo "usage: [SHOT_LANG=en|es|ca|ja|all] $0 [ios] [android] [--no-build]" >&2; exit 2 ;;
  esac
done
[ $ios = 1 ] || [ $android = 1 ] || { ios=1; android=1; }

SHOT_LANG=${SHOT_LANG:-all}
case $SHOT_LANG in
  en | es | ca | ja) LANGS=$SHOT_LANG ;;
  all) LANGS="en es ca ja" ;;
  *) echo "SHOT_LANG must be en, es, ca, ja or all" >&2; exit 2 ;;
esac

SHOTS=${SHOTS:-}
want() { [ -z "$SHOTS" ] || [[ " $SHOTS " == *" $1 "* ]]; }
# a set's folder, emptied unless only some of its shots are retaken
fresh() { [ -n "$SHOTS" ] || rm -rf "$1"; mkdir -p "$1"; }

# the stores' locale folders, as packaging/store names them
locale() { # platform lang
  case $2 in
    en) echo en-US ;;
    es) echo es-ES ;;
    ca) echo ca ;;
    ja) [ "$1" = android ] && echo ja-JP || echo ja ;;
  esac
}

# The shots: name, scenario, theme and the script run on the loaded page.
OPTIONS='document.querySelector(".dock-options")?.click();'
PHONE_SHOTS="01-start:store-start:light: 02-chapters:store-loaded:light: 03-downloading:store-running:light: 04-done:store-done:light: 05-options:store-loaded:light:options 06-dark:store-running:dark:"
TABLET_SHOTS="01-chapters:store-loaded:light: 02-downloading:store-running:light: 03-done:store-done:light: 04-options:store-loaded:light:options"

query() { echo "?mock&platform=$1&scenario=$2&freeze&shot&lang=$3"; } # platform scenario lang
script() { [ "$1" != options ] || echo "$OPTIONS"; }

# 24-bit PNG with no alpha, as both stores ask. The colours are reduced first (pngquant),
# which the flat UI doesn't show and which halves the files.
finish() { # png
  pngquant --force --skip-if-larger --quality 90-100 --speed 1 --output "$1.q.png" 256 "$1" || cp "$1" "$1.q.png"
  magick "$1.q.png" -alpha off -strip -define png:color-type=2 -define png:compression-level=9 "$1"
  rm -f "$1.q.png"
}

if [ $build = 1 ]; then
  if [ $ios = 1 ]; then
    # the hook that takes the mock query and the script from the environment, taken out again whatever happens
    git -C "$ROOT" apply "$HERE/capture.patch"
    trap 'git -C "$ROOT" apply -R "$HERE/capture.patch"' EXIT
    VITE_MOCK=1 make -C "$ROOT" build/gui/ios
    git -C "$ROOT" apply -R "$HERE/capture.patch"
    trap - EXIT
    # the Android build below replaces the frontend, not the iOS app
  fi
  [ $android = 0 ] || VITE_MOCK=1 make -C "$ROOT" build/gui/android
fi

# --- iOS: one launch per shot, with the query and the script in the app's environment
ios_boot() { # udid
  xcrun simctl boot "$1" 2>/dev/null || true
  xcrun simctl bootstatus "$1" -b >/dev/null
  xcrun simctl status_bar "$1" override --time 9:41 --batteryState discharging --batteryLevel 100 --wifiBars 3 --cellularBars 4 --dataNetwork wifi
}

# the system's language and region, which take a restart of the simulator
ios_language() { # udid region language...
  local udid=$1 region=$2
  shift 2
  xcrun simctl spawn "$udid" defaults write -g AppleLanguages -array "$@"
  xcrun simctl spawn "$udid" defaults write -g AppleLocale -string "$region"
  xcrun simctl shutdown "$udid"
  ios_boot "$udid"
}

region() { # lang
  case $1 in
    en) echo en_US ;;
    es) echo es_ES ;;
    ca) echo ca_ES ;;
    ja) echo ja_JP ;;
  esac
}

ios_device() { # simulator name, output folder, shots
  local udid dir lang shot name scenario theme js try
  udid=$(xcrun simctl list devices available | grep -F "$1 (" | head -1 | grep -oE '[0-9A-F]{8}(-[0-9A-F]{4}){3}-[0-9A-F]{12}')
  [ -n "$udid" ] || { echo "no simulator named $1: see xcrun simctl list devices available" >&2; exit 1; }
  ios_boot "$udid"
  # the simulator's own language and region, put back at the end
  local was_langs was_region
  was_langs=$(xcrun simctl spawn "$udid" defaults read -g AppleLanguages | sed -n 's/^ *"\{0,1\}\([A-Za-z-]*\)"\{0,1\},\{0,1\}$/\1/p' | tr '\n' ' ')
  was_region=$(xcrun simctl spawn "$udid" defaults read -g AppleLocale)
  # An iPad in a windowing mode (Windowed Apps, Stage Manager) names the app in its status bar
  # and draws a resize handle on it. This is Settings' Full-Screen Apps, put back at the end;
  # SpringBoard reads it at boot, which ios_language's restart gives it.
  local was_windowing
  was_windowing=$(xcrun simctl spawn "$udid" defaults read com.apple.springboard SBMedusaMultitaskingEnabled 2>/dev/null || true)
  xcrun simctl spawn "$udid" defaults write com.apple.springboard SBMedusaMultitaskingEnabled -bool false
  xcrun simctl install "$udid" "$ROOT/gui/build/bin/ios/Manga Downloader.app"
  for lang in $LANGS; do
    # the iPad's status bar shows the date, so the system speaks the shot's language too
    ios_language "$udid" "$(region "$lang")" "$lang"
    dir=$OUT/appstore/$2/$(locale ios "$lang")
    fresh "$dir"
    for shot in $3; do
      IFS=: read -r name scenario theme js <<<"$shot"
      want "$name" || continue
      xcrun simctl ui "$udid" appearance "$theme"
      xcrun simctl terminate "$udid" $BUNDLE 2>/dev/null || true
      # a simulator just restarted refuses the first launches
      for try in 1 2 3 4 5 6; do
        SIMCTL_CHILD_SHOT_Q=$(query ios "$scenario" "$lang") SIMCTL_CHILD_SHOT_JS=$(script "$js") \
          xcrun simctl launch "$udid" $BUNDLE >/dev/null 2>&1 && break
        [ $try -lt 6 ] || { echo "the app didn't launch on $1" >&2; exit 1; }
        sleep 5
      done
      sleep 8
      xcrun simctl io "$udid" screenshot --type=png "$dir/$name.png" 2>/dev/null
      finish "$dir/$name.png"
      echo "$dir/$name.png"
    done
  done
  xcrun simctl ui "$udid" appearance light
  xcrun simctl terminate "$udid" $BUNDLE 2>/dev/null || true
  xcrun simctl uninstall "$udid" $BUNDLE
  if [ -n "$was_windowing" ]; then
    xcrun simctl spawn "$udid" defaults write com.apple.springboard SBMedusaMultitaskingEnabled -bool "$was_windowing"
  else
    xcrun simctl spawn "$udid" defaults delete com.apple.springboard SBMedusaMultitaskingEnabled
  fi
  # shellcheck disable=SC2086
  ios_language "$udid" "${was_region:-en_US}" ${was_langs:-en}
  xcrun simctl status_bar "$udid" clear
  xcrun simctl shutdown "$udid"
}

# --- Android: the page is driven through the WebView's devtools port, with no relaunch
adb_wait_boot() {
  local end=$(($(date +%s) + 240))
  until [ "$($ADB get-state 2>/dev/null)" = device ] && [ "$($ADB shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ]; do
    [ "$(date +%s)" -lt $end ] || { echo "the emulator didn't boot within 240 s" >&2; exit 1; }
    sleep 2
  done
}

android_start() { # avd
  if $ADB devices | awk 'NR>1 && $2=="device"{found=1} END{exit !found}'; then
    echo "an Android device is already attached: detach it or stop its emulator first" >&2; exit 1
  fi
  if ! $EMULATOR -list-avds | grep -qx "$1"; then
    # the phone AVD is the one make run/gui/android creates; the tablet is ours
    local device=pixel_8
    [ "$1" = "$AVD_TABLET" ] && device=pixel_tablet
    echo no | $AVDMANAGER create avd -n "$1" -k 'system-images;android-36;google_apis;arm64-v8a' -d $device
  fi
  (nohup "$EMULATOR" -avd "$1" -no-snapshot-save -no-boot-anim -gpu host </dev/null >"/tmp/store-shots-$1.log" 2>&1 &)
  adb_wait_boot
}

android_stop() {
  $ADB shell am broadcast -a com.android.systemui.demo -e command exit >/dev/null
  $ADB shell wm size reset && $ADB shell wm density reset
  $ADB shell settings put system user_rotation 0
  $ADB shell cmd uimode night no >/dev/null
  $ADB uninstall $BUNDLE >/dev/null || true
  [ -z "$PORT" ] || $ADB forward --remove "tcp:$PORT" 2>/dev/null || true
  $ADB emu kill >/dev/null
  while $ADB devices | grep -q emulator; do sleep 1; done
}

# a clean status bar: SystemUI's demo mode, with 9:41 as on iOS
android_statusbar() {
  $ADB shell settings put global sysui_demo_allowed 1
  local demo="$ADB shell am broadcast -a com.android.systemui.demo -e command"
  $demo enter >/dev/null
  $demo clock -e hhmm 0941 >/dev/null
  $demo notifications -e visible false >/dev/null
  $demo battery -e level 100 -e plugged false >/dev/null
  $demo network -e wifi show -e level 4 -e fully true >/dev/null
  $demo network -e mobile hide >/dev/null
}

# the display set to size and density, in landscape or portrait, with the app started on it
android_display() { # WxH density rotation(0|1)
  $ADB shell am force-stop $BUNDLE
  $ADB shell settings put system accelerometer_rotation 0
  $ADB shell settings put system user_rotation "$3"
  $ADB shell wm size "$1" && $ADB shell wm density "$2"
  sleep 3
  android_statusbar
  $ADB shell am start -n $BUNDLE/com.wails.app.MainActivity >/dev/null
  local pid='' end=$(($(date +%s) + 90))
  # the WebView opens its devtools socket once the page is up, later on a busy machine
  until [ -n "$pid" ] && $ADB shell cat /proc/net/unix | grep -q "webview_devtools_remote_$pid"; do
    [ "$(date +%s)" -lt $end ] || { echo "the app's WebView didn't come up within 90 s" >&2; exit 1; }
    sleep 2
    pid=$($ADB shell pidof $BUNDLE | tr -d '\r')
  done
  # adb picks a free port (tcp:0) and prints it
  [ -z "$PORT" ] || $ADB forward --remove "tcp:$PORT" 2>/dev/null || true
  PORT=$($ADB forward tcp:0 "localabstract:webview_devtools_remote_$pid")
  until node "$HERE/cdp.mjs" "$PORT" 'document.readyState' 2>/dev/null | grep -q complete; do
    [ "$(date +%s)" -lt $end ] || { echo "the app's page didn't load within 90 s" >&2; exit 1; }
    sleep 2
  done
}

android_shots() { # output folder, expected size, shots
  local dir lang shot name scenario theme js night
  for lang in $LANGS; do
    dir=$OUT/play/$1/$(locale android "$lang")
    fresh "$dir"
    for shot in $3; do
      IFS=: read -r name scenario theme js <<<"$shot"
      want "$name" || continue
      night=no && [ "$theme" = dark ] && night=yes
      $ADB shell cmd uimode night $night >/dev/null
      node "$HERE/cdp.mjs" "$PORT" "location.search='$(query android "$scenario" "$lang")'" >/dev/null
      # the mock's page is up once the app is drawn in the shot's scenario, with its fonts
      until node "$HERE/cdp.mjs" "$PORT" "location.search.includes('$scenario&') && !!document.querySelector('.app.mobile') && document.fonts.ready.then(() => 'drawn')" 2>/dev/null | grep -q drawn; do
        sleep 1
      done
      sleep 2
      node "$HERE/cdp.mjs" "$PORT" "$(script "$js")0" >/dev/null
      sleep 2
      $ADB exec-out screencap -p >"$dir/$name.png"
      [ "$(magick identify -format '%wx%h' "$dir/$name.png")" = "$2" ] || { echo "$dir/$name.png isn't $2" >&2; exit 1; }
      finish "$dir/$name.png"
      echo "$dir/$name.png"
    done
  done
}

if [ $ios = 1 ] && [ "${IOS_ONLY:-iphone}" = iphone ]; then
  ios_device "$IPHONE" iphone-6.9 "$PHONE_SHOTS"
fi
if [ $ios = 1 ] && [ "${IOS_ONLY:-ipad}" = ipad ]; then
  ios_device "$IPAD" ipad-13 "$TABLET_SHOTS"
fi

if [ $android = 1 ] && [ "${ANDROID_ONLY:-phone}" = phone ]; then
  # Play's phone shots are 9:16, so the Pixel's 9:20 display is cut to 1080x1920
  android_start "$AVD_PHONE"
  $ADB install -r "$ROOT/gui/build/bin/android/manga-downloader.apk" >/dev/null
  android_display 1080x1920 420 0
  android_shots phone 1080x1920 "$PHONE_SHOTS"
  android_stop
fi

if [ $android = 1 ] && [ "${ANDROID_ONLY:-tablet}" = tablet ]; then
  # the tablets are 16:9 landscape: a 7" one at 1920x1080 (600dp tall) and a 10" one at 2560x1440 (800dp)
  android_start "$AVD_TABLET"
  $ADB install -r "$ROOT/gui/build/bin/android/manga-downloader.apk" >/dev/null
  android_display 1920x1080 288 0
  android_shots tablet-7 1920x1080 "$TABLET_SHOTS"
  android_display 2560x1440 288 0
  android_shots tablet-10 2560x1440 "$TABLET_SHOTS"
  android_stop
fi

echo "screenshots in $OUT"
