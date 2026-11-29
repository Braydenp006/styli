package app.styli.ink

import app.styli.ink.proto.Tool
import java.io.File
import java.nio.file.Files
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

// What a notebook on disk must promise before two devices' logs can be merged (DESIGN.md, Sync protocol).
class VaultMergeReadyTest {
    private lateinit var dir: File
    @Before fun setUp() { dir = Files.createTempDirectory("mr").toFile() }
    @After fun tearDown() { dir.deleteRecursively() }
    private fun ink(n: Notebook, x: Int) { n.current.add(Tool.TOOL_PEN, -0x1000000, 40, listOf(Pt(x.toFloat(), 1f, 0, 1f), Pt(x + 50f, 90f, 10, 1f))) }
    private fun pages() = File(dir, "N.ink").listFiles()!!.filter { it.name.startsWith("page-") }.sortedBy { it.name }

    @Test fun inkWrittenAfterACrashCutTheLastRecordIsNotLost() {
        Vault(dir).let { v -> val l = v.load(); ink(l.newFile(l.root, "N").notebook!!, 1); ink(l.root.files.single().notebook!!, 200); v.save(l) }
        val log = pages().single()
        log.writeBytes(log.readBytes().dropLast(3).toByteArray()) // the crash
        for (later in listOf(true, false)) {
            val v = Vault(dir); val l = v.load(); val f = l.root.files.single()
            ink(f.notebook!!, 400)
            if (later) { v.autosave(l, f); assertTrue(v.flush().isEmpty()) } else assertTrue(v.save(l).isEmpty())
        }
        val back = Vault(dir); val l = back.load()
        assertEquals(emptyList<String>(), back.problems)
        assertEquals(3, l.root.files.single().notebook!!.pages.single().items.size) // the first, and the two after the crash
    }

    @Test fun twoPagesInOneCellAreBothReachableAndPushNoOtherPageOut() {
        Vault(dir).let { v -> val l = v.load(); val nb = l.newFile(l.root, "N").notebook!!; ink(nb, 1); nb.add(nb.current, Dir.DOWN); v.save(l) }
        val (first, below) = pages()
        first.copyTo(File(dir, "N.ink/page-001-ffffffffffffffff.stylog")) // the other device's page, in the first one's cell
        val before = pages().associate { it.name to it.readBytes().toList() }
        val v = Vault(dir); val l = v.load(); val nb = l.root.files.single().notebook!!
        assertEquals(setOf(0 to 0, 0 to 1, 0 to 2), nb.pages.map { it.page.col to it.page.row }.toSet())
        assertTrue(nb.at(0, 1)!!.items.isEmpty()) // the page that was there ([below]) still is
        v.save(l)
        assertEquals(before, pages().associate { it.name to it.readBytes().toList() })
        assertTrue(below.exists())
    }

    @Test fun everyOpeningWritesUnderItsOwnNameAndPagesNeverShareAFileName() {
        val copy = Files.createTempDirectory("mr2").toFile()
        try {
            Vault(dir).let { v -> val l = v.load(); ink(l.newFile(l.root, "N").notebook!!, 1); v.save(l) }
            dir.copyRecursively(copy, overwrite = true) // the same folder on two devices, with the same next number
            fun addPage(root: File) { val v = Vault(root); val l = v.load(); val nb = l.root.files.single().notebook!!; ink(nb, 300); nb.add(nb.current, Dir.DOWN); v.save(l) }
            addPage(dir); addPage(copy)
            fun names(root: File) = File(root, "N.ink").list()!!.filter { it.startsWith("page-") }.sorted()
            assertEquals(2, names(dir).size); assertEquals(names(dir)[0], names(copy)[0])
            assertTrue(names(dir)[1] != names(copy)[1] && names(dir)[1].startsWith("page-002-"))
            fun writers(root: File) = InkLogReader.read(File(root, "N.ink/" + names(root)[0]).readBytes()).lastSeq.keys
            assertEquals(1, (writers(dir) intersect writers(copy)).size) // only the one that wrote before they parted
            assertEquals(2, writers(dir).size)
        } finally { copy.deleteRecursively() }
    }

    @Test fun oldPageNamesStillLoadAndKeepTheirOrder() {
        Vault(dir).let { v -> val l = v.load(); val nb = l.newFile(l.root, "N").notebook!!; ink(nb, 1); v.save(l) }
        val old = File(dir, "N.ink/page-001.stylog"); assertTrue(pages().single().renameTo(old))
        val v = Vault(dir); val l = v.load(); val nb = l.root.files.single().notebook!!
        nb.add(nb.current, Dir.LEFT); v.save(l)
        assertTrue(pages()[0] == old && pages()[1].name.startsWith("page-002-"))
        assertEquals(1, Vault(dir).load().root.files.single().notebook!!.pages.first().items.size) // the first page is still the first
    }

    @Test fun aDamagedLogIsNeverCut() {
        for (bad in listOf(ByteArray(0), byteArrayOf(50, 1, 2), ByteArray(9) { -1 })) {
            val f = File(dir, "x").apply { writeBytes(bad) }
            assertTrue(runCatching { java.io.RandomAccessFile(f, "r").use { InkLogReader.wholeLength(it) } }.exceptionOrNull() is java.io.IOException)
        }
    }
}

/** The page file whose name starts with [path] in [root] (its name ends in a random part); one that does not exist if there is none. */
fun pageFile(root: File?, path: String): File {
    val f = File(root, path)
    return f.parentFile.listFiles()?.firstOrNull { it.name.startsWith(f.name) && it.name.endsWith(".stylog") } ?: File(root, "$path.stylog")
}
