// The Android libraries come from Maven Central; with voqalize.mavenLocal=true
// (gradle.properties), from a build published into ~/.m2 first: the plugin's
// README.md, "Unreleased Android libraries".
allprojects {
    repositories {
        google()
        mavenCentral()
        if (findProperty("voqalize.mavenLocal") == "true") mavenLocal()
    }
}

val newBuildDir: Directory =
    rootProject.layout.buildDirectory
        .dir("../../build")
        .get()
rootProject.layout.buildDirectory.value(newBuildDir)

subprojects {
    val newSubprojectBuildDir: Directory = newBuildDir.dir(project.name)
    project.layout.buildDirectory.value(newSubprojectBuildDir)
}
subprojects {
    project.evaluationDependsOn(":app")
}

tasks.register<Delete>("clean") {
    delete(rootProject.layout.buildDirectory)
}
