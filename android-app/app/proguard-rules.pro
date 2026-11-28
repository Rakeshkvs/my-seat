# Keep attributes needed by kotlinx-serialization and reflection
-keepattributes *Annotation*, Signature, InnerClasses, EnclosingMethod

# Keep kotlinx-serialization classes, Companion, and generated serializers
-keep,includedescriptorclasses class com.myseat.app.model.** { *; }
-keepclassmembers class com.myseat.app.model.** {
    *** Companion;
}
-keepclassmembers class com.myseat.app.model.**$Companion {
    kotlinx.serialization.KSerializer serializer(...);
}
-keepclassmembers class com.myseat.app.model.**$$serializer { *; }
-dontnote kotlinx.serialization.AnnotationsKt

# Keep WebView JS bridge methods and BmsWebViewRelay inner classes
-keepclassmembers class * {
    @android.webkit.JavascriptInterface <methods>;
}
-keep class com.myseat.app.data.BmsWebViewRelay$* { *; }

# Keep FCM service and notification action receiver
-keep class com.myseat.app.fcm.SeatMessagingService { *; }
-keep class com.myseat.app.fcm.NotificationActionsReceiver { *; }
