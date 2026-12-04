# App-store images

What made the images in `assets/store/`: Google Play's icon, feature graphic and
screenshots, and the App Store's screenshots. The listing text is in `packaging/store/`.

## Rules

No image shows a real site, brand, series, character or scanlation group (App Store
guideline 5.2.3, Google Play's IP policy). The screenshots show the frontend's store
scenarios (`?mock&scenario=store-start|store-loaded|store-running|store-done`, data in
`gui/frontend/src/mock-store.ts`): an invented series on `example.com`, with invented
chapter titles in the four languages and two invented groups. The phone and tablet
apps show no Ko-fi cup (a third party's mark, and a donation link), so no shot has one.

## Sizes

| folder | size | from |
|---|---|---|
| `play/icon-512.png` | 512x512, 32-bit PNG, full square (Play masks it, 30% radius) | the adaptive icon's layers, cropped to their 72dp viewport |
| `play/feature-1024x500.png` | 1024x500, 24-bit PNG | `play/feature-1024x500.svg` |
| `play/phone/<locale>/` | 1080x1920 (9:16) | the phone AVD, its display cut from 9:20 with `wm size` |
| `play/tablet-7/<locale>/` | 1920x1080 (16:9), 1067x600dp | the tablet AVD, `wm size` and `wm density 288` |
| `play/tablet-10/<locale>/` | 2560x1440 (16:9), 1422x800dp | the same AVD |
| `appstore/iphone-6.9/<locale>/` | 1320x2868 | the iPhone 18 Pro Max simulator |
| `appstore/ipad-13/<locale>/` | 2064x2752 | the iPad Pro 13-inch (M5) simulator |

The locale folders are `packaging/store`'s: `en-US`, `es-ES`, `ca` and `ja-JP` on Play,
`ja` on the App Store. The App Store takes the 6.9" iPhone set for every smaller iPhone,
so there is no 6.5" set. Every screenshot is a 24-bit PNG with no alpha.

## Retaking them

```bash
tools/store-shots/art.sh        # the icon and the feature graphic
tools/store-shots/capture.sh    # every screenshot, in the four languages
SHOT_LANG=ja tools/store-shots/capture.sh android --no-build
```

`capture.sh` builds both apps with the mock bundled (`VITE_MOCK=1`) and takes the shots
from the real apps, so the safe areas and the system bars are the devices' own:

- **iOS**: `capture.patch` (applied for the build only) makes the app read the mock query
  and a script from its environment, which `simctl launch` passes as `SIMCTL_CHILD_SHOT_Q`
  and `SIMCTL_CHILD_SHOT_JS`. One launch per shot, then `simctl io screenshot`. The
  simulator's language follows the shot's (the iPad's status bar shows the date), and the
  iPad runs full-screen apps (`SBMedusaMultitaskingEnabled` off in SpringBoard's defaults:
  a windowing mode adds the app's name to the status bar and a resize handle). Both are put
  back afterwards.
- **Android**: the debug build's WebView has devtools on, so `cdp.mjs` moves the page to
  the mock query and runs the script through a port adb forwards. `adb exec-out screencap`
  takes the shot. The status bar is SystemUI's demo mode. The tablet AVD
  (`manga-downloader-tablet`, a Pixel Tablet on the android-36 image) is created when missing.

Both leave the simulators shut down and the emulators stopped, with the app uninstalled.

Needs macOS, Xcode with those simulators, the Android SDK, node, ImageMagick, pngquant
and rsvg-convert.
