package app.styli.ink

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.style.TextOverflow

// Notes on the atrium that are not on this tablet (see "Storage states in phase 5" in DESIGN.md). They are not in the
// Library: nothing of theirs is on the disk, so nothing here can ever write them. They are shown as rows, from the
// core's list, until they are downloaded and the library finds their files.

/** The folder names of a note's [path] (slashes), such as ["Maths"] for "Maths/Algebra.ink"; empty at the top. */
internal fun notHereFolder(path: String): List<String> = path.split('/').dropLast(1)

/** The name a note at [path] shows as: its last part without .ink, .md or .pdf. */
internal fun notHereName(path: String): String {
    val last = path.substringAfterLast('/')
    for (ext in listOf(".ink", ".md", ".pdf")) if (last.endsWith(ext, ignoreCase = true)) return last.dropLast(ext.length)
    return last
}

/** The entries of [list] that are directly in the folder [folder] (names from the top down, as [Library.path]). */
internal fun notHereIn(list: List<SyncCore.NotHere>, folder: List<String>) = list.filter { notHereFolder(it.path) == folder }

/** The library's file at [path] (a note's path inside the notes folder), once it is there. */
internal fun fileAtPath(lib: Library, path: String): NoteFile? {
    val folder = notHereFolder(path); val name = notHereName(path)
    return lib.root.allFiles().firstOrNull { (f, file) -> file.name == name && lib.path(f) == folder }?.second
}

private fun kindWord(kind: String) = when (kind) { "ink" -> "Ink"; "pdf" -> "PDF"; else -> "Markdown" }

/** One note not on this tablet: tap to open it (it comes here as cached), or keep it here for good. */
@Composable
internal fun NotHereRow(n: SyncCore.NotHere, showFolder: Boolean, onOpen: () -> Unit, onDownload: () -> Unit) {
    val sty = LocalSty.current
    val folder = notHereFolder(n.path).joinToString(" / ")
    val sub = buildList {
        add(kindWord(n.kind))
        if (showFolder && folder.isNotEmpty()) add(folder)
        add(if (n.downloading) "Downloading at the next sync" else "Not on this device")
    }.joinToString(" · ")
    Row(
        Modifier.fillMaxWidth().clip(StyShapes.Md).clickable(onClick = onOpen).padding(horizontal = StySize.space2, vertical = StySize.space1),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(StySize.space3),
    ) {
        Column(Modifier.weight(1f)) {
            Text(notHereName(n.path), color = sty.inkMuted, style = MaterialTheme.typography.bodyLarge, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(sub, color = sty.inkMuted, style = MaterialTheme.typography.bodySmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        if (!n.downloading) TextButton(onClick = onDownload) { Text("Download to this device", color = sty.ink) }
    }
}
