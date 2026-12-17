plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
}

android {
    namespace = "app.styli.ink.wear"
    compileSdk = 36

    defaultConfig {
        // The phone app's applicationId: Wear OS joins apps that share it through the Data Layer,
        // so the watch can hand a recording to the phone without any pairing screen.
        applicationId = "app.styli.ink"
        minSdk = 30
        targetSdk = 35
        // GitHub sets STYLI_VERSION_CODE to the Play workflow's run number, as for the phone app.
        versionCode = System.getenv("STYLI_VERSION_CODE")?.toIntOrNull() ?: 1
        versionName = "0.1"
    }
    buildTypes {
        release {
            isMinifyEnabled = false
        }
    }
}

dependencies {
    implementation("androidx.activity:activity-compose:1.10.1")
    implementation(platform("androidx.compose:compose-bom:2025.05.00"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.material3:material3")
    // The Data Layer: the watch finds the phone's node and sends the recording over a channel.
    implementation("com.google.android.gms:play-services-wearable:19.0.0")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.10.1")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-play-services:1.10.1")
}
