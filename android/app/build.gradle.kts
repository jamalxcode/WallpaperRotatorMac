plugins { id("com.android.application") }

// -PappVersion=1.16.0 (from the release's tag); 1.16.0 becomes code 11600.
val appVersion = (findProperty("appVersion") as String?) ?: "0.0.1"
val parts = appVersion.split(".").map { it.toIntOrNull() ?: 0 } + listOf(0, 0, 0)

android {
    namespace = "com.jamalxcode.wallpaperrotator"
    compileSdk = 35
    defaultConfig {
        applicationId = "com.jamalxcode.wallpaperrotator"
        minSdk = 31 // Android 12: widgets that change layout with their size
        targetSdk = 35
        versionName = appVersion
        versionCode = maxOf(1, parts[0] * 10000 + parts[1] * 100 + parts[2])
        ndk { abiFilters += "arm64-v8a" }
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }
    // The release key comes from the environment (GitHub's secrets); without it
    // only debug builds are signed.
    val store = System.getenv("ANDROID_KEYSTORE")
    if (!store.isNullOrEmpty()) {
        signingConfigs.create("release") {
            storeFile = file(store)
            storePassword = System.getenv("ANDROID_KEYSTORE_PASSWORD")
            keyAlias = "wallpaperrotator"
            keyPassword = System.getenv("ANDROID_KEYSTORE_PASSWORD")
        }
    }
    buildTypes {
        release {
            // No code shrinking: it breaks WorkManager's database, and nearly all of the
            // size is native libraries anyway.
            signingConfig = signingConfigs.findByName("release")
        }
    }
    packaging.jniLibs.useLegacyPackaging = true // compressed: a much smaller download
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

dependencies {
    implementation(files("libs/core.aar"))
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.work:work-runtime:2.10.5")
    // The on-device people check; the models are inside the app, nothing is uploaded.
    implementation("com.google.mlkit:face-detection:16.1.7")
    implementation("com.google.mlkit:image-labeling:17.0.9")
    implementation("com.google.mlkit:segmentation-selfie:16.0.0-beta6")
    androidTestImplementation("androidx.test:runner:1.6.2")
    androidTestImplementation("androidx.test.ext:junit:1.2.1")
}
