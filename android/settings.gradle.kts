pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}
dependencyResolutionManagement {
    repositories {
        google()
        mavenCentral()
    }
}
rootProject.name = "StyliInk"
include(":app")
include(":llama") // llama.cpp for on-device AI, kept apart from the app's whisper.cpp: each brings its own ggml
include(":wear") // Wear OS companion app for recording meetings into Audire
