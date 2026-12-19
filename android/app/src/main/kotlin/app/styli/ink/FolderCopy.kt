package app.styli.ink

import android.content.Context
import android.net.Uri
import android.provider.DocumentsContract
import java.io.File

/**
 * Copies between Styli's own notes folder and a folder the person picked with the system's folder picker (Storage).
 * Neither way deletes anything: [copyIn] only adds what Styli's folder does not have yet, and [copyOut] only adds or
 * brings up to date, so a note removed in Styli stays in the picked folder until the person removes it there.
 */
object FolderCopy {
    class Result(val copied: Int, val skipped: Int, val failed: List<String>)

    private class Child(val id: String, val name: String, val dir: Boolean, val size: Long, val modified: Long)

    private fun children(context: Context, tree: Uri, parentId: String): List<Child> {
        val uri = DocumentsContract.buildChildDocumentsUriUsingTree(tree, parentId)
        val cols = arrayOf(
            DocumentsContract.Document.COLUMN_DOCUMENT_ID, DocumentsContract.Document.COLUMN_DISPLAY_NAME,
            DocumentsContract.Document.COLUMN_MIME_TYPE, DocumentsContract.Document.COLUMN_SIZE, DocumentsContract.Document.COLUMN_LAST_MODIFIED,
        )
        val out = mutableListOf<Child>()
        context.contentResolver.query(uri, cols, null, null, null)?.use { c ->
            while (c.moveToNext()) {
                out += Child(
                    c.getString(0), c.getString(1) ?: continue, c.getString(2) == DocumentsContract.Document.MIME_TYPE_DIR,
                    if (c.isNull(3)) -1 else c.getLong(3), if (c.isNull(4)) 0 else c.getLong(4),
                )
            }
        }
        return out
    }

    /**
     * Brings the notes in [tree] into [dest]: every folder and file Styli's folder does not have yet, byte for byte, each
     * checked against its size once written. A file already there is left as it is (counted as skipped).
     */
    fun copyIn(context: Context, tree: Uri, dest: File): Result {
        var copied = 0; var skipped = 0
        val failed = mutableListOf<String>()
        fun walk(parentId: String, into: File, path: String) {
            into.mkdirs()
            for (ch in children(context, tree, parentId)) {
                if (ch.name.contains('/') || ch.name == "." || ch.name == "..") continue
                val target = File(into, ch.name)
                val where = if (path.isEmpty()) ch.name else "$path/${ch.name}"
                if (ch.dir) { walk(ch.id, target, where); continue }
                if (target.exists()) { skipped++; continue }
                try {
                    val part = File(into, ".${ch.name}.copying")
                    context.contentResolver.openInputStream(DocumentsContract.buildDocumentUriUsingTree(tree, ch.id))!!.use { i -> part.outputStream().use { o -> i.copyTo(o) } }
                    if (ch.size >= 0 && part.length() != ch.size) { part.delete(); failed += where; continue }
                    if (ch.modified > 0) part.setLastModified(ch.modified)
                    if (!part.renameTo(target)) { part.delete(); failed += where; continue }
                    copied++
                } catch (_: Exception) { failed += where }
            }
        }
        walk(DocumentsContract.getTreeDocumentId(tree), dest, "")
        return Result(copied, skipped, failed)
    }

    /**
     * Brings the copy in [tree] up to date with [src]: a file is written there when it is new, or when it changed in Styli
     * since it was last written there. Files being written (".copying", ".tmp") are left out.
     */
    fun copyOut(context: Context, src: File, tree: Uri): Result {
        var copied = 0; var skipped = 0
        val failed = mutableListOf<String>()
        val resolver = context.contentResolver
        fun walk(dir: File, parentId: String, path: String) {
            val there = children(context, tree, parentId).associateBy { it.name }
            for (f in dir.listFiles().orEmpty().sortedBy { it.name }) {
                if (f.name.endsWith(".copying") || f.name.endsWith(".tmp")) continue
                val where = if (path.isEmpty()) f.name else "$path/${f.name}"
                try {
                    val have = there[f.name]
                    if (f.isDirectory) {
                        val id = if (have != null && have.dir) have.id else DocumentsContract.createDocument(
                            resolver, DocumentsContract.buildDocumentUriUsingTree(tree, parentId), DocumentsContract.Document.MIME_TYPE_DIR, f.name,
                        )?.let(DocumentsContract::getDocumentId) ?: run { failed += where; null }
                        if (id != null) walk(f, id, where)
                        continue
                    }
                    if (have != null && !have.dir && have.size == f.length() && have.modified >= f.lastModified()) { skipped++; continue }
                    val uri = if (have != null && !have.dir) DocumentsContract.buildDocumentUriUsingTree(tree, have.id)
                              else DocumentsContract.createDocument(resolver, DocumentsContract.buildDocumentUriUsingTree(tree, parentId), "application/octet-stream", f.name)
                    if (uri == null) { failed += where; continue }
                    resolver.openOutputStream(uri, "wt")!!.use { o -> f.inputStream().use { i -> i.copyTo(o) } }
                    copied++
                } catch (_: Exception) { failed += where }
            }
        }
        walk(src, DocumentsContract.getTreeDocumentId(tree), "")
        return Result(copied, skipped, failed)
    }
}
