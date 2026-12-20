import java.net.URI
import java.security.MessageDigest

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
    id("com.google.protobuf")
}

// sherpa-onnx, for telling Audire's speakers apart (VoiceEmbedder.kt): its released library, onnxruntime linked in,
// downloaded once into android/.third-party and used only if its SHA-256 is the one GitHub publishes for it.
//   sherpa-onnx 1.13.4    Apache-2.0 (onnxruntime included, MIT)
val sherpaAar: File = rootProject.file(".third-party/sherpa-onnx-static-link-onnxruntime-1.13.4.aar").also { aar ->
    val url = "https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.13.4/sherpa-onnx-static-link-onnxruntime-1.13.4.aar"
    val sha = "dc5ac19a28dee3bffc5e5a5d50cb6afa977703fc4a7ee535a308506990fdd295"
    fun sum(f: File) = MessageDigest.getInstance("SHA-256").digest(f.readBytes()).joinToString("") { "%02x".format(it) }
    if (!aar.isFile || sum(aar) != sha) {
        aar.parentFile.mkdirs()
        val tmp = File(aar.path + ".tmp")
        URI(url).toURL().openStream().use { input -> tmp.outputStream().use { input.copyTo(it) } }
        check(sum(tmp) == sha) { tmp.delete(); "sherpa-onnx download did not match its SHA-256" }
        tmp.renameTo(aar)
    }
}

// One copy of the editor: its bundle, tokens, fonts and Document-view styles come from the web UI, laid out like the web
// UI's /static/ so the stylesheets' absolute URLs work unchanged (the app serves assets under /static/).
val editorAssets = file("build/generated/editorAssets")
val syncEditorAssets by tasks.registering(Copy::class) {
    val ui = rootProject.file("../core/internal/web/ui/static")
    into(editorAssets)
    from(ui.resolve("css")) { include("tokens.css", "fonts.css", "components.css", "editor.css"); into("css") }
    from(ui.resolve("js")) { include("dom.js", "icons.js", "menu.js", "mdsettings.js", "formatbar.js", "rendermd.js", "mermaid.js"); into("js") }
    from(ui.resolve("fonts")) { into("fonts") }
    from(ui.resolve("vendor/editor")) { into("vendor/editor") }
    from(ui.resolve("vendor/katex")) { into("vendor/katex") } // typesets the math in the Read view
    from(ui.resolve("vendor/mermaid")) { into("vendor/mermaid") } // draws ```mermaid diagrams in the Read view
    from("src/main/editor-host") { into("host") }
}
// Anything that reads the assets (the merge, and lint's model of them) waits for the copy.
tasks.matching { (it.name.startsWith("merge") && it.name.endsWith("Assets")) || it.name.contains("lint", ignoreCase = true) }.configureEach { dependsOn(syncEditorAssets) }

android {
    namespace = "app.styli.ink"
    compileSdk = 37

    defaultConfig {
        applicationId = "app.styli.ink"
        minSdk = 30
        targetSdk = 36
        // GitHub sets STYLI_VERSION_CODE to the Play workflow's run number, so each upload to Play is newer than the last.
        versionCode = System.getenv("STYLI_VERSION_CODE")?.toIntOrNull() ?: 1
        versionName = "0.2"
        // The Go core is built for 64-bit ARM only (see the Makefile), so the speech recognizer is too.
        // -PstyliCore=/path/to/stylicore.aar swaps in another core build (an x86_64 one for the emulator) and packages x86_64 too.
        ndk { abiFilters += "arm64-v8a"; if (findProperty("styliCore") != null) abiFilters += "x86_64" }
        externalNativeBuild { cmake { arguments += "-DCMAKE_BUILD_TYPE=Release" } }
    }
    // Audire's speech recognizer: whisper.cpp, built from source at a pinned commit (src/main/cpp/CMakeLists.txt).
    ndkVersion = "27.3.13750724"
    externalNativeBuild { cmake { path = file("src/main/cpp/CMakeLists.txt"); version = "3.22.1" } }
    sourceSets {
        // The ink format's schema and sample file are shared with the Go core.
        (getByName("main") as ExtensionAware).extensions.getByName<SourceDirectorySet>("proto").srcDir("../../proto")
        getByName("test").resources.srcDir("../../proto/testdata")
        // The outlines map charts draw are the core's own files (see core/internal/inkdraw/maps.go), read as resources.
        getByName("main").resources.srcDir("../../core/internal/inkdraw/maps")
        // The Markdown editor page (see src/main/editor-host) is the web UI's own editor, copied in at build time.
        getByName("main").assets.srcDir(editorAssets)
    }
    // The upload key for Google Play (Play App Signing re-signs the app with Google's key before it reaches a phone).
    // Only set on GitHub, from the repository's secrets, by .github/workflows/play.yml; see docs/ANDROID-PLAY.md.
    val uploadKeystore = System.getenv("STYLI_UPLOAD_KEYSTORE")?.takeIf { it.isNotBlank() }
    signingConfigs {
        if (uploadKeystore != null) create("upload") {
            storeFile = file(uploadKeystore)
            storePassword = System.getenv("STYLI_UPLOAD_STORE_PASSWORD")
            keyAlias = System.getenv("STYLI_UPLOAD_KEY_ALIAS")
            keyPassword = System.getenv("STYLI_UPLOAD_KEY_PASSWORD")
        }
    }
    buildTypes {
        // A release build for trying the app at real speed on the tablet: not debuggable, so ART can compile it
        // ahead of time. On your own computer it is signed with the debug key, so it installs over the debug build and
        // keeps the notes folder choice and the "all files" grant. On GitHub's Play workflow it is signed with the upload key.
        // R8 is on now. The app uses protobuf-lite and hand-written JSON, so only the generated protobuf messages need
        // an app-side keep rule (their field names are read by reflection). Review mapping/seeds after each build.
        debug {
            manifestPlaceholders["profileable"] = "false" // debuggable already
        }
        release {
            isDebuggable = false
            isMinifyEnabled = true
            signingConfig = signingConfigs.getByName(if (uploadKeystore != null) "upload" else "debug")
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            manifestPlaceholders["profileable"] = "false" // no profiler can attach to the app people use
        }
        // The release build with profiling allowed, for Perfetto and Android Studio: `./gradlew assembleBenchmark`.
        create("benchmark") {
            initWith(getByName("release"))
            matchingFallbacks += listOf("release")
            manifestPlaceholders["profileable"] = "true"
        }
    }
}

if (findProperty("styliCore") == null && !file("libs/stylicore.aar").exists()) throw GradleException("android/app/libs/stylicore.aar is missing: run `make android-core` from the repo root first (needs gomobile and the NDK, see the Makefile).")

val protobufVersion = "4.31.1"
protobuf {
    protoc { artifact = "com.google.protobuf:protoc:$protobufVersion" }
    generateProtoTasks {
        all().forEach { it.builtins { create("java") { option("lite") } } }
    }
}

dependencies {
    implementation(project(":llama")) // libstyli_llama.so, the on-device AI (LocalLlamaEngine)
    implementation(files(sherpaAar)) // sherpa-onnx, Audire's voice model (VoiceEmbedder)
    // androidx.ink is still alpha: its API can change between releases, so the version is pinned.
    val ink = "1.1.0-alpha12"
    implementation("androidx.ink:ink-authoring:$ink")
    implementation("androidx.ink:ink-brush:$ink")
    implementation("androidx.ink:ink-rendering:$ink")
    implementation("androidx.ink:ink-strokes:$ink")
    // Predicts where the pen is heading, which hides some latency.
    implementation("androidx.input:input-motionprediction:1.0.1")

    implementation(platform("androidx.compose:compose-bom:2026.08.00"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.activity:activity-compose:1.13.0")
    // The Go core (core/mobile), built by `make android-core` into libs/ (not committed).
    // -PstyliCore=/path/to/stylicore.aar swaps in another core build (an x86_64 one for the emulator).
    implementation(files(findProperty("styliCore")?.let { file(it.toString()) } ?: "libs/stylicore.aar"))
    implementation("androidx.webkit:webkit:1.14.0") // WebViewAssetLoader: serves the editor page from the app, no network
    implementation("androidx.profileinstaller:profileinstaller:1.4.1")
    implementation("com.google.android.gms:play-services-wearable:19.0.0")
    implementation("com.google.protobuf:protobuf-javalite:$protobufVersion")
    testImplementation("junit:junit:4.13.2")
}
