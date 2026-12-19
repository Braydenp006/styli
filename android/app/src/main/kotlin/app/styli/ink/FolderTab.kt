package app.styli.ink

import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.systemGestureExclusion
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp

/** A wish to see the Tabularium with its folders out, from the Markdown editor's folder tab: LibraryScreen answers it. */
object FolderAsk {
    var open by mutableStateOf(false)
}

/**
 * The Tabularium's folder tab (LibraryScreen's drawer), over the Markdown editor: the same narrow raised squircle, at the
 * same place on the left edge (Brayden, Dec 19). The editor is a screen of its own, so a tap, or a drag to the right, saves
 * the note and goes back to the Tabularium with the folders out ([onFolders]).
 */
@Composable
fun FolderTabButton(onFolders: () -> Unit) {
    val sty = LocalSty.current
    var pulled by remember { mutableStateOf(0f) }
    Box(
        Modifier.size(50.dp, 56.dp)
            .systemGestureExclusion() // gesture navigation's back swipe leaves the tab to the drag
            .pointerInput(Unit) {
                detectHorizontalDragGestures(
                    onDragStart = { pulled = 0f },
                    onDragEnd = { if (pulled > 24.dp.toPx()) onFolders() },
                ) { change, d -> change.consume(); pulled += d }
            }
            .clickable(remember { MutableInteractionSource() }, null) { onFolders() }
            .semantics { contentDescription = "Folders" },
        contentAlignment = Alignment.CenterStart,
    ) {
        Box(Modifier.padding(start = 6.dp).size(34.dp, 56.dp).stySoft(StyShapes.Md), contentAlignment = Alignment.Center) {
            StyIcon(Ic.CHEVRON, sty.ink, 20.dp)
        }
    }
}
