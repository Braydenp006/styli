package app.styli.ink

import java.io.File

/**
 * Where the notes are. For Google Play (no "all files" access, 2026-12-19) they live in Styli's own folder on the device,
 * where the core can reach them as ordinary files, and a copy of them goes to a folder the person picks with the system's
 * folder picker (FolderCopy), so they stay visible to other apps and outlast Styli. Notes from before, in
 * Documents/Tabularium, are copied in from that folder once the person picks it; the old files are never deleted.
 * What is in the folder is [Vault]'s business.
 */
object Storage {
    private const val PREFS = "styli"
    private const val KEY = "root"
    private const val COPY = "copyTree"
    private const val IMPORT_OFFERED = "importOffered"

    /** Styli's own folder for the notes. */
    fun default(context: android.content.Context): File = File(context.getExternalFilesDir(null) ?: context.filesDir, "Tabularium")

    /** The notes' folder, once it is Styli's own; null at the first start, and while notes from before still wait to be brought over. */
    fun saved(context: android.content.Context): File? =
        context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE).getString(KEY, null)?.let(::File)?.takeIf { isOwn(context, it) }

    /** A notes folder an older Styli kept in shared storage (Documents/Tabularium), whose notes have not been brought over yet. */
    fun before(context: android.content.Context): File? =
        context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE).getString(KEY, null)?.let(::File)?.takeIf { !isOwn(context, it) }

    private fun isOwn(context: android.content.Context, f: File): Boolean = f.absoluteFile.path.startsWith(default(context).absoluteFile.parentFile!!.path)

    fun save(context: android.content.Context, dir: File) {
        context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE).edit().putString(KEY, dir.absolutePath).commit()
    }

    /** The folder picked for the copy of the notes, as the picker gave it; null until one is picked. */
    fun copyTree(context: android.content.Context): android.net.Uri? =
        context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE).getString(COPY, null)?.let(android.net.Uri::parse)
            ?.takeIf { u -> context.contentResolver.persistedUriPermissions.any { it.uri == u && it.isWritePermission } }

    /** Keeps the picked folder, and Styli's leave to write to it after a restart. */
    fun saveCopyTree(context: android.content.Context, tree: android.net.Uri) {
        val flags = android.content.Intent.FLAG_GRANT_READ_URI_PERMISSION or android.content.Intent.FLAG_GRANT_WRITE_URI_PERMISSION
        runCatching { context.contentResolver.takePersistableUriPermission(tree, flags) }
        context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE).edit().putString(COPY, tree.toString()).commit()
    }

    /** A picked folder's name for people to read, like Documents/Tabularium. */
    fun treeName(tree: android.net.Uri): String = runCatching {
        val id = android.provider.DocumentsContract.getTreeDocumentId(tree)
        id.substringAfter(':').ifEmpty { id }
    }.getOrDefault("the folder you picked")

    /** True once the offer to import notes from another app has been shown (it shows once, after the folder is chosen). */
    fun importOffered(context: android.content.Context): Boolean =
        context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE).getBoolean(IMPORT_OFFERED, false)

    fun markImportOffered(context: android.content.Context) {
        context.getSharedPreferences(PREFS, android.content.Context.MODE_PRIVATE).edit().putBoolean(IMPORT_OFFERED, true).apply()
    }

    /** A folder picked with the system's folder picker, as an ordinary path (only phone and SD card storage can be one). */
    fun fromTree(uri: android.net.Uri): File? = try {
        treeIdToFile(android.provider.DocumentsContract.getTreeDocumentId(uri), android.os.Environment.getExternalStorageDirectory())
    } catch (_: Exception) { null }

    /** "primary:Documents/Notes" is Documents/Notes on the phone's storage; "1A2B-3C4D:Notes" is Notes on that card. Anything else (a cloud drive) is null. */
    fun treeIdToFile(docId: String, primary: File, volumes: File = File("/storage")): File? {
        val colon = docId.indexOf(':')
        if (colon <= 0) return null
        val volume = docId.substring(0, colon); val path = docId.substring(colon + 1)
        if (path.split('/').any { it == ".." }) return null
        val base = if (volume == "primary") primary else File(volumes, volume).takeIf { volume.matches(Regex("[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}")) } ?: return null
        return if (path.isEmpty()) base else File(base, path)
    }

    /** True if one folder is the other or inside it (moving notes into themselves would never end). */
    fun overlaps(a: File, b: File): Boolean {
        val x = a.canonicalFile.path + File.separator; val y = b.canonicalFile.path + File.separator
        return x.startsWith(y) || y.startsWith(x)
    }

    /** A path for people to read: Documents/Tabularium rather than /storage/emulated/0/Documents/Tabularium. */
    fun shortName(f: File): String = f.path.removePrefix(android.os.Environment.getExternalStorageDirectory().path + "/")
}
