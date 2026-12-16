// On-device AI: llama.cpp, built from source at a pinned commit (src/main/cpp/CMakeLists.txt) into libstyli_llama.so,
// which LocalLlamaEngine in the app loads. A module of its own because whisper.cpp in the app brings its own copy of
// ggml, and CMake can't hold two in one build.
plugins {
    id("com.android.library")
}

android {
    namespace = "app.styli.llama"
    compileSdk = 37
    ndkVersion = "27.3.13750724"
    defaultConfig {
        minSdk = 30
        ndk { abiFilters += "arm64-v8a" }
        externalNativeBuild { cmake { arguments += "-DCMAKE_BUILD_TYPE=Release" } }
    }
    externalNativeBuild { cmake { path = file("src/main/cpp/CMakeLists.txt"); version = "3.22.1" } }
}
