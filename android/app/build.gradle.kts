import java.net.URI
import java.util.Properties

plugins {
    id("com.android.application") version "8.9.2"
    kotlin("android") version "2.1.21"
    kotlin("plugin.compose") version "2.1.21"
    kotlin("plugin.serialization") version "2.1.21"
}

val local = Properties().apply {
    rootProject.file("local.properties").takeIf { it.exists() }?.inputStream()?.use { load(it) }
}
val server = URI(providers.gradleProperty("FEITIN_SERVER_URL").orNull
    ?: System.getenv("FEITIN_SERVER_URL") ?: local.getProperty("FEITIN_SERVER_URL", "https://feitin.example.com"))
require(server.host != null && server.userInfo == null && server.path.trim('/').isEmpty() &&
    server.query == null && server.fragment == null && (server.scheme == "https" ||
    (server.scheme == "http" && server.host == "localhost"))) {
    "FEITIN_SERVER_URL must be an HTTPS origin (or http://localhost for adb reverse)."
}

// A release tag determines the version across retries and different CI runners.
val releaseVersion = providers.gradleProperty("feitinVersion").orNull
val releaseCode = releaseVersion?.let {
    require(Regex("(0|[1-9][0-9]{0,3})\\.(0|[1-9][0-9]{0,2})\\.(0|[1-9][0-9]{0,2})").matches(it))
    val (major, minor, patch) = it.split('.').map(String::toInt)
    require(major < 2100)
    major * 1_000_000 + minor * 1000 + patch + 1
}

android {
    namespace = "app.feitin"
    compileSdk = 35
    defaultConfig {
        applicationId = "app.feitin"
        minSdk = 26
        targetSdk = 35
        versionCode = releaseCode ?: 1
        versionName = releaseVersion ?: "0.1.0"
        buildConfigField("String", "SERVER_URL", "\"${server.toASCIIString().trimEnd('/')}\"")
        resValue("string", "asset_statements", "[{\\\"include\\\":\\\"${server.toASCIIString().trimEnd('/')}/.well-known/assetlinks.json\\\"}]")
    }
    buildFeatures {
        compose = true
        buildConfig = true
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}

kotlin { jvmToolchain(17) }

dependencies {
    implementation(platform("androidx.compose:compose-bom:2025.05.01"))
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    implementation("androidx.activity:activity-compose:1.10.1")
    implementation("androidx.lifecycle:lifecycle-runtime-compose:2.9.0")
    implementation("androidx.lifecycle:lifecycle-viewmodel-compose:2.9.0")
    implementation("androidx.credentials:credentials:1.5.0")
    implementation("androidx.credentials:credentials-play-services-auth:1.5.0")
    implementation("org.jetbrains.kotlinx:kotlinx-serialization-json:1.8.1")
    implementation("com.squareup.okhttp3:okhttp:4.12.0")
    implementation("com.squareup.okhttp3:okhttp-sse:4.12.0")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20250107")
    testImplementation("com.squareup.okhttp3:mockwebserver:4.12.0")
}
