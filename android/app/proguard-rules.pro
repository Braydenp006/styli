# Styli release rules.
#
# AndroidX, Compose, protobuf-javalite and androidx.ink ship their own consumer rules.
# The generated messages are read by field name through protobuf reflection, so keeping their field names is required;
# without this, R8 renames width_ etc. and opening the library crashes.
-keep class app.styli.ink.proto.** { *; }

# If the Go core is embedded with gomobile later, add targeted rules here for the generated go.** bindings, go.Seq
# and any JNI callbacks. Do not add a blanket keep for app.styli.ink.** because that defeats R8.

# The editor page calls these from JavaScript, by name.
-keepclassmembers class * { @android.webkit.JavascriptInterface <methods>; }

# Audire's speech recognizer (src/main/cpp/whisper_jni.c) finds these by name: the native methods, and the progress callback.
-keepclasseswithmembernames class app.styli.ink.Whisper { native <methods>; }
-keep interface app.styli.ink.Whisper$Listener { void onProgress(int); }

# sherpa-onnx (VoiceEmbedder.kt): its native code reads the config classes' fields and calls back by name, and the AAR
# ships no rules of its own.
-keep class com.k2fsa.sherpa.onnx.** { *; }
