package app.styli.ink

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.height
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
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

/**
 * A note on the atrium that is not on this tablet, as the desktop shows it (decided 2026-12-11): the same cover card as a
 * note here, dimmed, with a dashed page that names its kind, since nothing of it is on this device to draw. A tap opens it
 * (downloading it for now); the button at the top right keeps it on this device.
 */
@Composable
internal fun NotHereCard(n: SyncCore.NotHere, w: Dp, showFolder: Boolean, onOpen: () -> Unit, onDownload: () -> Unit) {
    val sty = LocalSty.current
    val folder = notHereFolder(n.path).joinToString(" / ")
    val sub = if (n.downloading) "Downloading at the next sync" else listOfNotNull(kindWord(n.kind), folder.takeIf { showFolder && it.isNotEmpty() }).joinToString(" · ")
    Box(Modifier.width(w)) {
        Column(
            Modifier.fillMaxWidth().styDepth(Depth.Raised, StyShapes.Lg).clip(StyShapes.Lg).border(1.dp, sty.border, StyShapes.Lg)
                .background(sty.surface).clickable(onClickLabel = "Open ${notHereName(n.path)}", onClick = onOpen).padding(StySize.space3),
        ) {
            // The page: dashed and faded, like the desktop's (opacity .55, dashed border).
            Box(
                Modifier.padding(top = StySize.space2).width(w - StySize.space3 * 2).height(w * 1.1f - StySize.space2).alpha(0.55f)
                    .drawBehind {
                        val inset = 0.5.dp.toPx()
                        drawRoundRect(
                            sty.borderStrong, topLeft = androidx.compose.ui.geometry.Offset(inset, inset),
                            size = androidx.compose.ui.geometry.Size(size.width - inset * 2, size.height - inset * 2),
                            cornerRadius = androidx.compose.ui.geometry.CornerRadius(StySize.radiusMd.toPx()),
                            style = Stroke(1.dp.toPx(), pathEffect = PathEffect.dashPathEffect(floatArrayOf(4.dp.toPx(), 3.dp.toPx()))),
                        )
                    },
                contentAlignment = Alignment.Center,
            ) { Text(kindWord(n.kind), color = sty.inkMuted, style = MaterialTheme.typography.bodyMedium) }
            Text(notHereName(n.path), Modifier.padding(top = StySize.space2), color = sty.inkMuted, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyLarge)
            Text(sub, color = sty.inkMuted, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodySmall)
        }
        if (!n.downloading) Box(
            Modifier.align(Alignment.TopEnd).padding(StySize.space3).clip(StyShapes.Md).background(sty.surface)
                .border(1.dp, sty.border, StyShapes.Md),
        ) { IconBtn("Download to this device", Icons24.DOWNLOAD, onClick = onDownload) }
    }
}
