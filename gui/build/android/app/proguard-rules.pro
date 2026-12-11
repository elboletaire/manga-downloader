# Add project specific ProGuard rules here.
# You can control the set of applied configuration files using the
# proguardFiles setting in build.gradle.

# Keep native methods
-keepclasseswithmembernames class * {
    native <methods>;
}

# Keep Wails bridge classes
-keep class com.wails.app.WailsBridge { *; }
-keep class com.wails.app.WailsJSBridge { *; }

# The page calls these by name through addJavascriptInterface, so R8 must keep them
-keepclassmembers class * {
    @android.webkit.JavascriptInterface <methods>;
}
# JavascriptInterface is found at runtime by its annotation
-keepattributes *Annotation*

# Tink (under security-crypto) references JSR-305 annotations that aren't shipped at runtime
-dontwarn javax.annotation.**
