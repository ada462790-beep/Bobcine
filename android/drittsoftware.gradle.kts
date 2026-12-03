// Bobcine — eigener Streaming-Server fürs Heimnetz.
// Copyright (C) 2026 Die Bobcine-Autoren. Alle Rechte vorbehalten.
//
// Proprietär – siehe LICENSE.
// SPDX-License-Identifier: LicenseRef-Bobcine-Proprietary

// Lizenzen der Drittsoftware für die Seite „Einstellungen › Über ›
// Lizenzen der Drittsoftware" (Handy und TV).
//
// Apache-2.0 (und andere) verlangen, dass Lizenztext und NOTICE-Dateien
// mit jeder Kopie mitgehen. Dieser Task sammelt das beim Bauen aus den
// Abhängigkeiten, die wirklich in der App landen (die Laufzeit-Klassenpfade
// der Variante), und legt es als Asset „drittsoftware.json" ab:
//
//   - je Bibliothek Gruppe, Name, Fassung, Projektseite und Lizenzen aus
//     ihrer POM-Datei (bei Bedarf aus den Eltern-POMs),
//   - NOTICE-, LICENSE- und third_party_licenses-Dateien aus der JAR/AAR
//     selbst (Google Play services legt dort die Hinweise seiner
//     eingebauten Open-Source-Teile ab),
//   - die vollen Lizenztexte aus lizenztexte/ im Wurzelverzeichnis des
//     Repositorys, je einmal.
//
// Kein Plugin von aussen nötig (das oss-licenses-Plugin von Google liegt
// nicht im Offline-Spiegel), kein Netz: alles kommt aus dem Gradle-Cache,
// in dem die Abhängigkeiten ohnehin liegen.
//
// Aufbau des Assets (gelesen von org.bobcine.core.Drittsoftware):
//
//   { "bibliotheken": [ { "gruppe", "artefakt", "fassung", "name", "url",
//                         "lizenzen": [ { "name", "url", "texte": ["Apache-2.0"] } ],
//                         "hinweise": [ { "datei", "text": "h1" } ] } ],
//     "lizenztexte":  { "Apache-2.0": "…" },
//     "hinweistexte": { "h1": "…" } }
//
// Gleiche Hinweise mehrerer Bibliotheken stehen nur einmal unter
// hinweistexte. Der blosse Apache-Text in einer AAR fällt weg — er steht
// schon unter lizenztexte.
//
// Eingebunden in app/ und tv/ mit apply(from = …).

import groovy.json.JsonOutput
import java.util.zip.ZipFile
import javax.xml.parsers.DocumentBuilderFactory
import org.gradle.api.artifacts.component.ModuleComponentIdentifier
import org.gradle.api.artifacts.result.ResolvedArtifactResult
import org.gradle.api.attributes.Attribute
import org.gradle.maven.MavenModule
import org.gradle.maven.MavenPomArtifact
import org.w3c.dom.Element

/** Eine Lizenz, wie sie in der POM steht. */
data class PomLizenz(val name: String, val url: String)

/** Was aus einer POM (samt Eltern) zählt. */
data class PomAngaben(val name: String, val url: String, val lizenzen: List<PomLizenz>)

abstract class DrittsoftwareSammeln : DefaultTask() {
    /** Die Bibliotheken der Variante: Kennung und Datei (JAR/AAR). */
    @get:Internal
    abstract val artefakte: SetProperty<ResolvedArtifactResult>

    /** Nur für die Prüfung „ist etwas neu": die Dateien selbst. */
    @get:InputFiles
    @get:PathSensitive(PathSensitivity.NONE)
    abstract val artefaktDateien: ConfigurableFileCollection

    @get:InputDirectory
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val lizenztexte: DirectoryProperty

    @get:OutputDirectory
    abstract val ausgabe: DirectoryProperty

    /** Liest eine POM (g:a:v) aus dem Cache — über eine abgetrennte Konfiguration. */
    @get:Internal
    lateinit var pomLeser: (String) -> File?

    companion object {
        // Die vollen Texte in lizenztexte/: Schlüssel → Datei.
        val lizenzDateien = mapOf(
            "Apache-2.0" to "Apache-2.0.txt",
            "GPL-2.0" to "GPL-2.0.txt",
            "GPL-3.0" to "GPL-3.0.txt",
            "LGPL-2.1" to "LGPL-2.1.txt",
            "LGPL-3.0" to "LGPL-3.0.txt",
            "MIT" to "MIT.txt",
            "BSD-3-Clause" to "BSD-3-Clause.txt",
            "Classpath-exception-2.0" to "Classpath-exception-2.0.txt",
        )

        /** Ordnet Name oder Adresse einer Lizenz den Texten in lizenztexte/ zu — leer, wenn keiner passt. */
        fun lizenzSchluessel(l: PomLizenz): List<String> {
            val n = (l.name + " " + l.url).lowercase()
            return when {
                "apache" in n && ("2.0" in n || "2" in n) -> listOf("Apache-2.0")
                "classpath" in n && ("gpl" in n || "general public" in n) -> listOf("GPL-2.0", "Classpath-exception-2.0")
                ("lesser" in n || "lgpl" in n) && "2.1" in n -> listOf("LGPL-2.1")
                ("lesser" in n || "lgpl" in n) && "3" in n -> listOf("LGPL-3.0")
                ("gpl" in n || "general public" in n) && "3" in n -> listOf("GPL-3.0")
                ("gpl" in n || "general public" in n) && "2" in n -> listOf("GPL-2.0")
                "mit" in n.split(Regex("[^a-z]")) || "opensource.org/licenses/mit" in n -> listOf("MIT")
                "bsd" in n -> listOf("BSD-3-Clause")
                else -> emptyList()
            }
        }

        fun kinder(e: Element, name: String): List<Element> {
            val out = mutableListOf<Element>()
            val nodes = e.childNodes
            for (i in 0 until nodes.length) {
                val n = nodes.item(i)
                if (n is Element && (n.localName ?: n.nodeName) == name) out += n
            }
            return out
        }

        fun text(e: Element, name: String): String = kinder(e, name).firstOrNull()?.textContent?.trim().orEmpty()
    }

    private val pomCache = mutableMapOf<String, PomAngaben?>()

    private fun pom(gav: String, tiefe: Int = 0): PomAngaben? = pomCache.getOrPut(gav) {
        val datei = runCatching { pomLeser(gav) }.getOrNull() ?: return@getOrPut null
        val f = DocumentBuilderFactory.newInstance().apply { isNamespaceAware = true }
        val doc = runCatching { f.newDocumentBuilder().parse(datei) }.getOrNull() ?: return@getOrPut null
        val wurzel = doc.documentElement
        var name = text(wurzel, "name")
        var url = text(wurzel, "url")
        var lizenzen = kinder(wurzel, "licenses").flatMap { kinder(it, "license") }
            .map { PomLizenz(text(it, "name"), text(it, "url")) }
        // Eltern-POM: Lizenz und Adresse stehen oft nur dort.
        val eltern = kinder(wurzel, "parent").firstOrNull()
        if (eltern != null && tiefe < 5 && (lizenzen.isEmpty() || url.isEmpty())) {
            val p = pom("${text(eltern, "groupId")}:${text(eltern, "artifactId")}:${text(eltern, "version")}", tiefe + 1)
            if (p != null) {
                if (lizenzen.isEmpty()) lizenzen = p.lizenzen
                if (url.isEmpty()) url = p.url
            }
        }
        if (name.contains("\${")) name = ""
        if (url.contains("\${")) url = ""
        PomAngaben(name, url, lizenzen)
    }

    /** NOTICE-, LICENSE- und third_party_licenses-Dateien aus der JAR/AAR (in einer AAR auch aus classes.jar). */
    private fun hinweise(datei: File): List<Map<String, String>> {
        val out = mutableListOf<Map<String, String>>()
        val muster = Regex("""(^|/)(NOTICE|LICENSE|third_party_licenses)(\.txt|\.md)?$""", RegexOption.IGNORE_CASE)
        fun lesen(zip: ZipFile) {
            for (e in zip.entries()) {
                if (e.isDirectory || e.size > 2_000_000) continue
                if (e.name == "classes.jar") {
                    val tmp = File.createTempFile("drittsoftware", ".jar")
                    try {
                        zip.getInputStream(e).use { i -> tmp.outputStream().use { i.copyTo(it) } }
                        ZipFile(tmp).use { lesen(it) }
                    } finally {
                        tmp.delete()
                    }
                    continue
                }
                if (!muster.containsMatchIn(e.name)) continue
                val t = zip.getInputStream(e).use { it.readBytes().toString(Charsets.UTF_8) }.trim()
                if (t.isNotEmpty()) out += mapOf("datei" to e.name, "text" to t)
            }
        }
        runCatching { ZipFile(datei).use { lesen(it) } }
        return out
    }

    @TaskAction
    fun sammeln() {
        val texteOrdner = lizenztexte.get().asFile
        val benutzt = sortedSetOf<String>()
        val gesehen = mutableSetOf<String>()
        val bibliotheken = mutableListOf<Map<String, Any>>()
        val hinweisSchluessel = linkedMapOf<String, String>() // Text → Schlüssel
        // Gleiche Lizenztexte (etwa der Apache-Text in jeder AndroidX-AAR)
        // nur einmal: Er steht ohnehin unter lizenztexte.
        val apacheText = File(texteOrdner, "Apache-2.0.txt").takeIf { it.isFile }?.readText()
            ?.replace(Regex("\\s+"), " ")?.trim()
        // AARs vor JARs: Von einer AAR zählt die AAR selbst, nicht ihre classes.jar.
        for (a in artefakte.get().sortedWith(compareBy({ it.id.componentIdentifier.displayName }, { !it.file.name.endsWith(".aar") }))) {
            val id = a.id.componentIdentifier as? ModuleComponentIdentifier ?: continue
            val gav = "${id.group}:${id.module}:${id.version}"
            if (!gesehen.add(gav)) continue
            val p = pom(gav)
            val lizenzen = (p?.lizenzen ?: emptyList()).map { l ->
                val schluessel = lizenzSchluessel(l).filter { File(texteOrdner, lizenzDateien.getValue(it)).isFile }
                benutzt += schluessel
                mapOf("name" to l.name, "url" to l.url, "texte" to schluessel)
            }
            val eigene = hinweise(a.file).filterNot { h ->
                // Der blosse Apache-Text (AndroidX legt ihn ohne den Anhang
                // „APPENDIX" in jede AAR) ist schon unter lizenztexte.
                val t = h.getValue("text").replace(Regex("\\s+"), " ").trim()
                apacheText != null && t.length > 5000 && apacheText.startsWith(t)
            }
            // Gleiche Hinweise (Google Play services legt dieselbe Datei in
            // mehrere AARs) nur einmal; die Bibliothek nennt den Schlüssel.
            val verweise = eigene.map { h ->
                val t = h.getValue("text")
                val k = hinweisSchluessel.getOrPut(t) { "h${hinweisSchluessel.size + 1}" }
                mapOf("datei" to h.getValue("datei"), "text" to k)
            }
            bibliotheken += mapOf(
                "gruppe" to id.group,
                "artefakt" to id.module,
                "fassung" to id.version,
                "name" to (p?.name?.takeIf { it.isNotBlank() } ?: id.module),
                "url" to (p?.url ?: ""),
                "lizenzen" to lizenzen,
                "hinweise" to verweise,
            )
        }
        val texte = benutzt.associateWith { File(texteOrdner, lizenzDateien.getValue(it)).readText() }
        val ziel = ausgabe.get().asFile
        ziel.deleteRecursively()
        ziel.mkdirs()
        File(ziel, "drittsoftware.json").writeText(
            JsonOutput.toJson(mapOf("bibliotheken" to bibliotheken, "lizenztexte" to texte,
                "hinweistexte" to hinweisSchluessel.entries.associate { (t, k) -> k to t })))
        logger.info("drittsoftware: ${bibliotheken.size} Bibliotheken, Lizenztexte $benutzt")
    }
}

val artefaktArt = Attribute.of("artifactType", String::class.java)

// Die Klassen des Android-Plugins sieht dieses Skript nicht; darum ruft
// das Bauskript der App diese Funktion je Variante auf (androidComponents
// › onVariants) und hängt die Ausgabe an die Assets:
//
//     val t = (extra["drittsoftwareTask"] as (String, Configuration) -> TaskProvider<Task>)(v.name, v.runtimeConfiguration)
//     v.sources.assets?.addGeneratedSourceDirectory(t) { it.property("ausgabe") as DirectoryProperty }
val drittsoftwareTask: (String, Configuration) -> TaskProvider<Task> = { variante, laufzeit ->
    val name = variante.replaceFirstChar { it.uppercase() }
    // Die Bibliotheken so, wie sie veröffentlicht sind: erst die AARs,
    // dann die JARs (darunter steht für jede AAR auch ihre classes.jar —
    // die übergeht der Task, weil er die AAR schon hat).
    fun ansicht(art: String) = laufzeit.incoming.artifactView {
        attributes { attribute(artefaktArt, art) }
        componentFilter { it is ModuleComponentIdentifier }
        lenient(true)
    }
    val aars = ansicht("aar")
    val jars = ansicht("jar")
    // Die Entzuckerung (desugar_jdk_libs, GPL-2.0 mit Classpath-Ausnahme)
    // steckt als eigener Dex in der App, steht aber nicht im
    // Laufzeit-Klassenpfad.
    val entzuckerung = configurations.findByName("coreLibraryDesugaring")?.let { k ->
        configurations.detachedConfiguration(*k.dependencies.toTypedArray()).incoming.artifactView {
            // Nur die Bibliothek selbst; desugar_jdk_libs_configuration
            // braucht nur der Bau, in der App landet davon nichts.
            componentFilter { it is ModuleComponentIdentifier && it.module == "desugar_jdk_libs" }
            lenient(true)
        }
    }
    val abhaengigkeiten = project.dependencies
    val cache = File(gradle.gradleUserHomeDir, "caches/modules-2/files-2.1")
    @Suppress("UNCHECKED_CAST")
    tasks.register("drittsoftware$name", DrittsoftwareSammeln::class.java) {
        artefakte.addAll(aars.artifacts.resolvedArtifacts)
        artefakte.addAll(jars.artifacts.resolvedArtifacts)
        artefaktDateien.from(aars.files, jars.files)
        if (entzuckerung != null) {
            artefakte.addAll(entzuckerung.artifacts.resolvedArtifacts)
            artefaktDateien.from(entzuckerung.files)
        }
        lizenztexte.set(rootProject.layout.projectDirectory.dir("../lizenztexte"))
        pomLeser = { gav ->
            val (g, a, v) = gav.split(":")
            // Zuerst im Gradle-Cache: Dort liegt die POM jeder aufgelösten
            // Bibliothek (und ihrer Eltern) schon, auch wenn Gradle sie nur
            // als Metadaten gelesen hat — die Abfrage unten fände sie
            // offline dann nicht.
            File(cache, "$g/$a/$v").listFiles()?.asSequence()
                ?.mapNotNull { File(it, "$a-$v.pom").takeIf(File::isFile) }?.firstOrNull()
                ?: abhaengigkeiten.createArtifactResolutionQuery()
                    .forModule(g, a, v)
                    .withArtifacts(MavenModule::class.java, MavenPomArtifact::class.java)
                    .execute()
                    .resolvedComponents
                    .flatMap { it.getArtifacts(MavenPomArtifact::class.java) }
                    .filterIsInstance<ResolvedArtifactResult>()
                    .firstOrNull()?.file
        }
    } as TaskProvider<Task>
}
extra["drittsoftwareTask"] = drittsoftwareTask
