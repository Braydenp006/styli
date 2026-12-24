package app.styli.ink

import androidx.compose.foundation.background
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectHorizontalDragGestures
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.offset
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.util.VelocityTracker
import androidx.compose.ui.unit.IntOffset
import kotlinx.coroutines.launch
import kotlin.math.roundToInt
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.clickable
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp

/**
 * The folder panel on the left: the whole tree like a file manager. Tap a folder to go there (the arrow beside it folds
 * or unfolds it), tap a file to open it. Press and hold a folder or file to drag it onto a folder, or onto the bin;
 * held and let go without moving, it opens its menu (rename, move, colour, pin, delete). This is where folders are managed.
 */
@Composable
internal fun FolderPanel(
    lib: Library, ui: LibUi, drag: DragState, hover: Folder?, here: Folder,
    onOpen: (NoteFile) -> Unit, onAction: (Action) -> Unit, onTrash: (Dragged) -> Unit,
    covers: Boolean, // it lies over the page (a phone): going anywhere puts it away
    width: Dp,
    startPad: Dp = 0.dp, // the width the glass section pill covers at the panel's edge (tablet landscape): the surface runs under it, the rows do not
    bottomPad: Dp = 0.dp, // keeps the last rows clear of the glass section pill along the bottom
    inNote: Boolean = false, // over an open note: rows have no menu and are not dragged (the Tabularium holds those)
    onClose: () -> Unit = { ui.panelOpen = false },
    onFolder: () -> Unit = {}, // a folder was gone to
) {
    val sty = LocalSty.current
    val context = androidx.compose.ui.platform.LocalContext.current
    @Suppress("UNUSED_EXPRESSION") ui.version
    fun dropped(item: Dragged, to: Folder) = ui.attempt(context, "move it") {
        if (!drop(lib, item, to)) android.widget.Toast.makeText(context, "A folder cannot go inside itself", android.widget.Toast.LENGTH_SHORT).show()
    }

    fun went() { if (covers) onClose() }
    fun goTo(f: Folder?) { ui.openFolder = f; f?.let { ui.expanded[it] = true }; onFolder(); went() }
    // Whatever folder is open shows unfolded, with the ones above it.
    androidx.compose.runtime.LaunchedEffect(here) { generateSequence(here) { it.parent }.forEach { ui.expanded[it] = true } }

    @Composable
    fun FileRow(folder: Folder, file: NoteFile, depth: Int) {
        var menu by remember(file) { mutableStateOf(false) }
        val item = Dragged(null, file, folder, file.name)
        Box {
            Row(
                Modifier.fillMaxWidth().heightIn(min = StySize.touch).clip(StyShapes.Md)
                    .then(if (inNote) Modifier.clickable { onOpen(file); went() } else Modifier.dragSource(drag, item, { onOpen(file); went() }, { menu = true }, { to -> dropped(item, to) }, onTrash = { onTrash(item) }))
                    .padding(start = (depth * 20 + 40).dp, end = StySize.space2),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(file.name, Modifier.weight(1f), color = sty.ink, style = MaterialTheme.typography.bodyLarge, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
                if (file.pinned) PinBadge(18.dp)
            }
            DropdownMenu(menu, { menu = false }) {
                DropdownMenuItem({ Text(if (file.pinned) "Unpin" else "Pin") }, { menu = false; lib.setPinned(file, !file.pinned); ui.changed() })
                DropdownMenuItem({ Text("Rename") }, { menu = false; onAction(Action.RenameFile(folder, file)) })
                DropdownMenuItem({ Text("Move to folder") }, { menu = false; onAction(Action.MoveFile(folder, file)) })
                DropdownMenuItem({ Text("Delete") }, { menu = false; onAction(Action.DeleteFile(folder, file)) }, danger = true)
            }
        }
    }

    @Composable
    fun Branch(folder: Folder, depth: Int) {
        var menu by remember(folder) { mutableStateOf(false) }
        val open = ui.expanded[folder] == true
        val item = Dragged(folder, null, null, folder.name)
        val has = folder.folders.isNotEmpty() || folder.files.isNotEmpty()
        val turn by androidx.compose.animation.core.animateFloatAsState(if (open) 90f else 0f, label = "folder arrow")
        Box {
            Row(
                Modifier.fillMaxWidth().heightIn(min = StySize.touch).clip(StyShapes.Md)
                    .background(if (hover === folder) sty.honeyTint else if (here === folder) sty.honeyTint.copy(alpha = sty.honeyTint.alpha * 0.5f) else Color.Transparent)
                    .dropTarget(drag, folder, key = "panel" to folder)
                    .then(if (inNote) Modifier.clickable { goTo(folder) } else Modifier.dragSource(drag, item, { goTo(folder) }, { menu = true }, { to -> dropped(item, to) }, onTrash = { onTrash(item) }))
                    .padding(start = (depth * 20).dp, end = StySize.space2),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                // The arrow folds and unfolds without going there.
                Box(
                    Modifier.size(StySize.touch).clip(StyShapes.Md).clickable(enabled = has) { ui.expanded[folder] = !open }.rotate(turn),
                    contentAlignment = Alignment.Center,
                ) { if (has) StyIcon(Ic.CHEVRON, sty.inkMuted, 18.dp) }
                FolderIcon(folder.color?.let { Color(it) } ?: sty.borderStrong, Modifier.size(width = 24.dp, height = 19.dp))
                Text(folder.name, Modifier.padding(start = StySize.space2).weight(1f), color = if (here === folder) sty.honeyText else sty.ink, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyLarge)
                if (folder.pinned) PinBadge(18.dp)
            }
            DropdownMenu(menu, { menu = false }) {
                DropdownMenuItem({ Text(if (folder.pinned) "Unpin" else "Pin") }, { menu = false; lib.setPinned(folder, !folder.pinned); ui.changed() })
                DropdownMenuItem({ Text("New folder inside") }, { menu = false; ui.expanded[folder] = true; onAction(Action.NewFolder(folder)) })
                DropdownMenuItem({ Text("Change colour") }, { menu = false; onAction(Action.ColourFolder(folder)) })
                DropdownMenuItem({ Text("Rename folder") }, { menu = false; onAction(Action.RenameFolder(folder)) })
                DropdownMenuItem({ Text("Move to folder") }, { menu = false; onAction(Action.MoveFolder(folder)) })
                DropdownMenuItem({ Text("Delete folder") }, { menu = false; onAction(Action.DeleteFolder(folder)) }, danger = true)
            }
        }
        Reveal(open) {
            folder.folders.sortedBy { it.name.lowercase() }.forEach { Branch(it, depth + 1) }
            lib.sorted(folder.files, ui.sort).forEach { FileRow(folder, it, depth) }
        }
    }

    Column(Modifier.width(width + startPad).fillMaxHeight().styDepth(Depth.Card, androidx.compose.ui.graphics.RectangleShape).background(sty.bg).statusBarsPadding().padding(top = StySize.space3, start = startPad + StySize.space2, end = StySize.space2)) {
        Row(Modifier.fillMaxWidth().padding(start = StySize.space2, end = StySize.space2, bottom = StySize.space3), verticalAlignment = Alignment.CenterVertically) {
            Text("Folders", Modifier.weight(1f), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineLarge)
            Box(
                Modifier.size(StySize.touch).stySoft(StyShapes.Md).clickable(onClickLabel = "Close the folders", onClick = onClose).semantics { contentDescription = "Close the folders" },
                contentAlignment = Alignment.Center,
            ) { MenuIcon(true, sty.ink) }
        }
        Column(Modifier.fillMaxWidth().weight(1f).verticalScroll(rememberScrollState()).padding(bottom = bottomPad)) {
            // The top level: tap to go there, and a place to drop things too.
            Row(
                Modifier.fillMaxWidth().heightIn(min = StySize.touch).clip(StyShapes.Md)
                    .background(if (hover === lib.root) sty.honeyTint else if (here === lib.root) sty.honeyTint.copy(alpha = sty.honeyTint.alpha * 0.5f) else Color.Transparent)
                    .dropTarget(drag, lib.root, key = "panel" to lib.root).clickable { goTo(null) }.padding(start = StySize.space3),
                verticalAlignment = Alignment.CenterVertically,
            ) { Text("Tabularium", color = if (here === lib.root) sty.honeyText else sty.ink, style = MaterialTheme.typography.bodyLarge) }
            lib.root.folders.sortedBy { it.name.lowercase() }.forEach { Branch(it, 0) }
            lib.sorted(lib.root.files, ui.sort).forEach { FileRow(lib.root, it, -1) }
            Text(
                if (inNote) "Tap a folder to go there, or a note to open it."
                else if (covers) "Tap a folder to go there, or a note to open it. Hold one for more, or drag it onto a folder to move it."
                else "Tap a folder to go there. Hold and drag a folder or file onto a folder to move it, or onto the bin to delete it. Let go without dragging for more.",
                Modifier.padding(StySize.space3).padding(top = StySize.space4), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall,
            )
        }
    }
}

/** The folders arrow of an open note on a phone: honey, and turned to point back while the folders are out ([back]). */
@Composable
internal fun FolderArrow(back: Boolean, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val sty = LocalSty.current
    val turn by androidx.compose.animation.core.animateFloatAsState(if (back) 180f else 0f, label = "folders arrow")
    Box(
        modifier.size(StySize.touch).styDepth(Depth.Card, StyShapes.Crumb).clip(StyShapes.Crumb).background(sty.bg.copy(alpha = 0.7f)).background(sty.honeyTint)
            .border(2.dp, sty.honeyText, StyShapes.Crumb).clickable(onClick = onClick).semantics { contentDescription = if (back) "Close the folders" else "Folders" },
        contentAlignment = Alignment.Center,
    ) { Box(Modifier.rotate(turn)) { StyIcon(Ic.CHEVRON, sty.ink, 22.dp) } }
}

/**
 * The folders over an open note on a phone, across the whole screen (FolderPanel.swift with inNote): they slide in from the left, follow a
 * swipe left, and the arrow stays where it stood in the note ([arrowAt], in the root) and only turns round.
 */
@Composable
internal fun NoteFolders(lib: Library, ui: LibUi, shown: Boolean, arrowAt: Offset, onClose: () -> Unit, onFolder: () -> Unit, onOpen: (NoteFile) -> Unit) {
    val slide = remember { Animatable(0f) }
    val scope = rememberCoroutineScope()
    val glide = spring<Float>(dampingRatio = 1f, stiffness = Spring.StiffnessMediumLow)
    LaunchedEffect(shown) { slide.animateTo(if (shown) 1f else 0f, glide) }
    val out by remember { derivedStateOf { slide.value > 0f } }
    if (!shown && !out) return
    androidx.activity.compose.BackHandler(shown) { onClose() }
    val drag = remember { DragState() } // the panel asks for one; nothing is dragged here
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val w = constraints.maxWidth.toFloat()
        val wide = maxWidth
        Box(
            Modifier.graphicsLayer { translationX = (slide.value - 1f) * w }.pointerInput(w) {
                val flick = VelocityTracker()
                fun settle(open: Boolean) { if (!open) onClose(); scope.launch { slide.animateTo(if (open) 1f else 0f, glide) } }
                detectHorizontalDragGestures(
                    onDragStart = { flick.resetTracking(); scope.launch { slide.stop() } },
                    onDragCancel = { settle(true) },
                    onDragEnd = { settle(slide.value > 0.75f && flick.calculateVelocity().x > -1200f) },
                ) { change, d ->
                    flick.addPosition(change.uptimeMillis, change.position)
                    change.consume()
                    scope.launch { slide.snapTo((slide.value + d / w).coerceIn(0f, 1f)) }
                }
            },
        ) {
            FolderPanel(lib, ui, drag, null, ui.openFolder ?: lib.root, onOpen, {}, {}, covers = true, width = wide, bottomPad = 72.dp, inNote = true, onClose = onClose, onFolder = onFolder)
        }
        if (arrowAt != Offset.Zero) FolderArrow(shown, Modifier.offset { IntOffset(arrowAt.x.roundToInt(), arrowAt.y.roundToInt()) }, onClose)
    }
}
