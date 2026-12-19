import java.util.Properties
import org.gradle.api.file.FileSystemOperations
import org.jetbrains.kotlin.gradle.dsl.JvmTarget
import javax.inject.Inject

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
}

// SpoolUp's version comes from the repository's package.json, the one place it is set, so the
// app always matches the release it ships with. The version code counts up with it
// (3.0.0 -> 30000), which Google Play needs for every upload; a pre-release suffix
// ("3.0.1-beta.1") stays in the name but not in the code.
val spoolUpVersion: String = Regex("\"version\"\\s*:\\s*\"([^\"]+)\"")
    .find(rootProject.file("../package.json").readText())?.groupValues?.get(1)
    ?: error("package.json has no \"version\"")
val spoolUpVersionCode: Int = spoolUpVersion.substringBefore('-').substringBefore('+').split(".")
    .map { it.toInt() }.let { (a, b, c) -> a * 10000 + b * 100 + c }

// Release signing, from either:
//  - environment variables (the Release workflow): SPOOLUP_KEYSTORE (a path),
//    SPOOLUP_KEYSTORE_PASSWORD, SPOOLUP_KEY_ALIAS, SPOOLUP_KEY_PASSWORD, or
//  - keystore/keystore.properties (storeFile, storePassword, keyAlias, keyPassword), gitignored.
// With neither, the release build is unsigned. docs/ANDROID.md says how to make the key.
val signing: Map<String, String>? = run {
    val env = System.getenv()
    if (!env["SPOOLUP_KEYSTORE"].isNullOrBlank()) {
        mapOf(
            "storeFile" to env.getValue("SPOOLUP_KEYSTORE"),
            "storePassword" to env["SPOOLUP_KEYSTORE_PASSWORD"].orEmpty(),
            "keyAlias" to env["SPOOLUP_KEY_ALIAS"].orEmpty(),
            "keyPassword" to env["SPOOLUP_KEY_PASSWORD"].orEmpty(),
        )
    } else {
        val f = rootProject.file("keystore/keystore.properties")
        if (!f.exists()) null else Properties().apply { f.inputStream().use { load(it) } }
            .let { p -> listOf("storeFile", "storePassword", "keyAlias", "keyPassword").associateWith { p.getProperty(it).orEmpty() } }
            .let { it + ("storeFile" to rootProject.file(it.getValue("storeFile")).path) }
    }
}

/**
 * The offline demo: a copy of the repository's deck/ (and data/ as deck/data/) in the APK's
 * assets, served by WebViewAssetLoader at https://appassets.androidplatform.net/deck/.
 * Only what a browser would load: no dev server, tests, the PC's Bridge page or fixtures.
 * It is copied at build time, so the demo is always the deck of the commit being built.
 */
abstract class BundleDeck : DefaultTask() {
    @get:InputDirectory @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val deckDir: DirectoryProperty

    @get:InputDirectory @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val dataDir: DirectoryProperty

    @get:OutputDirectory
    abstract val outputDir: DirectoryProperty

    @get:Inject
    abstract val fs: FileSystemOperations

    @TaskAction
    fun bundle() {
        fs.sync {
            into(outputDir.dir("deck"))
            from(deckDir) {
                // .mjs files are Node tools (the dev server, tests, checks); the deck's modules are .js.
                exclude("bridge/**", "fixtures/**", "**/dev/**", "**/*.mjs", "README.md")
            }
            from(dataDir) {
                into("data")
                include("*.json")
                exclude("*.tests.json")
            }
        }
    }
}

val bundleDeck = tasks.register<BundleDeck>("bundleDeck") {
    deckDir.set(rootProject.layout.projectDirectory.dir("../deck"))
    dataDir.set(rootProject.layout.projectDirectory.dir("../data"))
    outputDir.set(layout.buildDirectory.dir("generated/deckAssets"))
}

android {
    namespace = "dev.xattribution.spoolup"
    compileSdk = 36
    buildToolsVersion = "36.0.0"

    defaultConfig {
        applicationId = "dev.xattribution.spoolup"
        minSdk = 26
        targetSdk = 36
        versionCode = spoolUpVersionCode
        versionName = spoolUpVersion
    }

    signingConfigs {
        if (signing != null) {
            create("release") {
                storeFile = file(signing.getValue("storeFile"))
                storePassword = signing.getValue("storePassword")
                keyAlias = signing.getValue("keyAlias")
                keyPassword = signing.getValue("keyPassword")
            }
        }
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release")
        }
        debug {
            // Installs next to the release build, which is signed with a different key.
            applicationIdSuffix = ".debug"
            versionNameSuffix = "-debug"
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        buildConfig = true
    }

    androidResources {
        // The deck's fonts are already compressed; JSON and JS compress well in the APK.
        noCompress += listOf("woff2")
    }

    lint {
        abortOnError = true
        checkReleaseBuilds = true
        // New library versions come with SpoolUp releases, not from lint.
        disable += setOf("GradleDependency", "NewerVersionAvailable", "AndroidGradlePluginVersion", "OldTargetApi")
    }

    // No dependency metadata blob: it's only readable by Google, and the APK on GitHub
    // doesn't need it. Play builds don't either.
    dependenciesInfo {
        includeInApk = false
        includeInBundle = false
    }
}

androidComponents {
    onVariants { variant ->
        variant.sources.assets?.addGeneratedSourceDirectory(bundleDeck, BundleDeck::outputDir)
    }
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_17)
    }
}

dependencies {
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.core:core-splashscreen:1.0.1")
    implementation("androidx.activity:activity-ktx:1.10.1")
    // WebViewAssetLoader: the launch screen and the offline demo from the APK's assets over
    // https://appassets.androidplatform.net, so ES modules and fetch() work as on a server.
    implementation("androidx.webkit:webkit:1.12.1")
    // The QR code scanner: CameraX for the preview and frames, ZXing to read the code.
    // Both work on the device alone; nothing is sent anywhere.
    implementation("androidx.camera:camera-camera2:1.4.2")
    implementation("androidx.camera:camera-lifecycle:1.4.2")
    implementation("androidx.camera:camera-view:1.4.2")
    implementation("com.google.zxing:core:3.5.3")

    testImplementation("junit:junit:4.13.2")
    // Android's org.json is a stub in local unit tests; this is the real thing.
    testImplementation("org.json:json:20240303")
}
