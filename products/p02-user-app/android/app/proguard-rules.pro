# Add project specific ProGuard rules here.
# By default, the flags in this file are appended to flags specified
# in proguard-android-optimize.txt.
#
# For more details, see
#   http://developer.android.com/guide/developing/tools/proguard.html

# NU54 renter app, BLE/Owner/Commerce/DApp/Market/Nearby/QR TurboModules, and JNI hooks.
-keep class com.nu54renter.** { *; }
-keep class com.nu54.** { *; }

# Preserve reflection metadata, annotations, and generics required by React Native and JNI.
-keepattributes *Annotation*,Signature,InnerClasses,EnclosingMethod

# React Native TurboModules, NativeModules, @DoNotStrip, and @ReactMethod entry points.
-keep @com.facebook.proguard.annotations.DoNotStrip class * { *; }
-keepclassmembers class * {
    @com.facebook.proguard.annotations.DoNotStrip <fields>;
    @com.facebook.proguard.annotations.DoNotStrip <methods>;
    @com.facebook.react.bridge.ReactMethod <methods>;
}
-keep class * implements com.facebook.react.bridge.NativeModule { *; }
-keep class * implements com.facebook.react.turbomodule.core.interfaces.TurboModule { *; }

# ZXing Core QR decoder used by OwnerPsbtQr and ShopQrModule.
-keep class com.google.zxing.** { *; }
