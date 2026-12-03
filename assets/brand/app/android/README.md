# Android launcher icon

Masters of the Android adaptive icon. The Gradle project will take them at `gui/build/android/app/src/main/res/`.

| file | what |
|---|---|
| `ic_launcher_foreground.svg` | the Soft mascot on transparent, 108dp canvas. It sits in a 62dp circle around the centre, 2dp inside the 66dp safe zone, so no launcher mask clips it |
| `ic_launcher_background.svg` | the app tile's gradient, `#FBF9FF` (top) to `#E8E0FD` (bottom), full 108dp |
| `ic_launcher_monochrome.svg` | the themed icon (Android 13+): the `mark-mono` artwork as plain paths, same placement as the foreground. Only its alpha is used; the launcher tints it |
| `ic_launcher_legacy.svg`, `ic_launcher_legacy_round.svg` | the full icons for Android 7.1 and older, drawn at 192 (xxxhdpi): the tile, and a circle |
| `drawable/*.xml` | the three layers as vector drawables, written by `gen.py` from the SVGs. Don't edit them |
| `gen.py` | converts the three SVG layers to `drawable/*.xml` (Python 3, standard library only) |

## Changing a layer

Edit the SVG, then convert it and commit both:

```bash
python3 assets/brand/app/android/gen.py          # rewrites drawable/*.xml
python3 assets/brand/app/android/gen.py --check  # exits 1 when the XML is stale
```

`gen.py` knows only what these layers use: paths, ellipses and circles in one group with a `translate`/`scale` transform, and a canvas-sized rect with a linear gradient. It stops with an error on anything else. The legacy icons have no XML.

## Wiring

Copy `drawable/*.xml` to `res/drawable/`, and write `res/mipmap-anydpi-v26/ic_launcher.xml` (and the same as `ic_launcher_round.xml`):

```xml
<?xml version="1.0" encoding="utf-8"?>
<adaptive-icon xmlns:android="http://schemas.android.com/apk/res/android">
    <background android:drawable="@drawable/ic_launcher_background" />
    <foreground android:drawable="@drawable/ic_launcher_foreground" />
    <monochrome android:drawable="@drawable/ic_launcher_monochrome" />
</adaptive-icon>
```

The background drawable is a gradient (`aapt:attr`, fine from API 24, and the adaptive icon is API 26+). Where one colour is needed instead (a `@color/ic_launcher_background`, the Play listing), use Lavender mist `#F6F2FF`.

With a `minSdk` under 26, render the legacy icons to `res/mipmap-<density>/ic_launcher.png` and `ic_launcher_round.png`: 48px (mdpi), 72 (hdpi), 96 (xhdpi), 144 (xxhdpi) and 192 (xxxhdpi), for example `resvg -w 96 ic_launcher_legacy.svg ic_launcher.png`. With `minSdk` 26 or higher they aren't needed.

The Play Store icon is a 512² PNG without transparency: render `../appicon-ios.svg` at 512, since Play applies its own mask as iOS does.
