package app.styli.ink

import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.unit.IntSize

enum class Size3(val label: String) { SMALL("Small"), MEDIUM("Medium"), LARGE("Large") }

/** What the Tabularium screens share: view options, the kind filter, the folder being looked at, and a change counter. */
class LibUi {
    var noteSize by mutableStateOf(Size3.SMALL) // small by default (2026-12-13): more notes in view, closer together
    var folderSize by mutableStateOf(Size3.SMALL)
    var sort by mutableStateOf(Sort.EDITED)
    var filter by mutableStateOf<FileKind?>(null) // null shows every kind
    var openFolder by mutableStateOf<Folder?>(null) // null is the top level
    val expanded = androidx.compose.runtime.mutableStateMapOf<Folder, Boolean>() // folders unfolded in the folder panel
    var panelOpen by mutableStateOf(false) // is the folder panel on the left showing?
    var pinnedOpen by mutableStateOf(true) // the Pinned and Recent sections fold up like an accordion
    var recentOpen by mutableStateOf(true)
    var selecting by mutableStateOf(false) // select mode: taps pick notes and folders instead of opening them
    val selected = androidx.compose.runtime.mutableStateListOf<Any>() // NoteFile or Folder
    var notice by mutableStateOf<String?>(null) // bottom message card text
    var undo by mutableStateOf<(() -> Unit)?>(null) // optional Undo action on the message card
    var noticeId by mutableIntStateOf(0) // bumped on each message so the 8s timer resets even for identical text
    private var tick by mutableIntStateOf(0)

    fun startSelect(first: Any? = null) { selecting = true; selected.clear(); first?.let { selected.add(it) } }
    fun toggle(x: Any) { if (!selected.remove(x)) selected.add(x) }
    fun stopSelect() { selecting = false; selected.clear() }

    /** Shows [text] on the bottom message card, with an optional Undo button. */
    fun say(text: String, onUndo: (() -> Unit)? = null) {
        notice = text
        undo = onUndo
        noticeId++
    }

    fun clearNotice() { notice = null; undo = null }

    /**
     * Runs changes to the library that touch the disk. If the disk refuses one, it says so in plain words and that change did
     * not happen (the library only changes after the disk has). True if everything went through.
     */
    fun attempt(context: android.content.Context, what: String, block: () -> Unit): Boolean = try {
        block(); true
    } catch (e: java.io.IOException) {
        say("Could not $what: ${e.message}"); false
    } finally { changed() }

    /** Held while the disk and the library are being brought in line (a rescan, a delete), so two never interleave. */
    val disk = kotlinx.coroutines.sync.Mutex()
    /** A delete or restore is going on: the screen waits behind a box, so nothing else changes the same files. */
    var working by androidx.compose.runtime.mutableStateOf(false)
    /** Files being deleted in the background: held from view at once (the page believes the delete; the work catches up),
     * until the library itself has them in the trash. A rescan cannot land mid-way: the delete holds the disk lock. */
    val hidden = androidx.compose.runtime.mutableStateListOf<NoteFile>()

    /** Call after changing the library, so lists redraw. Read [version] in a composable to depend on it. */
    fun changed() { tick++ }
    val version: Int get() = tick
}

/** What is being dragged: a folder, or a file with the folder it is in. */
class Dragged(val folder: Folder?, val file: NoteFile?, val from: Folder?, val label: String, val preview: (@Composable () -> Unit)? = null)

/** One drag at a time, across the whole screen: where the finger is and which folders could take the drop. */
class DragState {
    var item by mutableStateOf<Dragged?>(null)
    var pos by mutableStateOf(Offset.Zero) // in the root's coordinates
    var grab by mutableStateOf(Offset.Zero) // where on the tile the finger took hold, so the lifted copy does not jump
    var size by mutableStateOf(IntSize.Zero) // the tile's size
    // Every place a drop can land, by a key of the place's own (a folder can be on screen twice: its tile and its row in the panel).
    // Plain data, not snapshot state: it changes on every scroll frame, but hover is driven by the finger's position.
    val targets = HashMap<Any, Pair<Folder, Rect>>()
    var trashBox: Rect? = null // the trash bin that shows while dragging, once it is on screen

    /** Is the finger over the trash bin? */
    fun overTrash(): Boolean = item != null && trashBox?.let { pos in it } == true

    /** The smallest folder box under the finger, never the folder being dragged. */
    fun over(): Folder? {
        if (item == null) return null
        return targets.values.filter { pos in it.second && it.first !== item?.folder }.minByOrNull { it.second.width * it.second.height }?.first
    }
}

/** Moves what was dragged into [to]. False if that is not allowed (a folder into itself or below itself). */
fun drop(lib: Library, d: Dragged, to: Folder): Boolean = when {
    d.file != null -> { lib.moveFile(d.from!!, d.file, to); true }
    d.folder != null -> lib.moveFolder(d.folder, to)
    else -> false
}

/** Makes this a place a drag can end. Call from a composable, but no child composition is needed. */
@Composable
fun Modifier.dropTarget(drag: DragState, folder: Folder, key: Any = folder): Modifier {
    DisposableEffect(key) { onDispose { drag.targets.remove(key) } }
    return this.onGloballyPositioned { drag.targets[key] = folder to it.boundsInRoot() }
}

/** Geometry is read when a long press starts, not by composition, so keep it out of snapshot state. */
private class DragGeometry {
    var origin = Offset.Zero
    var tile = IntSize.Zero
}

/**
 * A tile or row that is tapped to open, or pressed and held to be dragged. Held and let go without moving, it asks
 * for its menu instead (so one gesture does both).
 */
@Composable
fun Modifier.dragSource(drag: DragState, item: Dragged, onTap: () -> Unit, onMenu: () -> Unit, onDrop: (Folder) -> Unit, enabled: Boolean = true, onTrash: () -> Unit = {}): Modifier {
    val geometry = remember { DragGeometry() }
    val tap = rememberUpdatedState(onTap); val menu = rememberUpdatedState(onMenu); val dropped = rememberUpdatedState(onDrop); val trashed = rememberUpdatedState(onTrash)
    val dragged = rememberUpdatedState(item)
    return this.onGloballyPositioned { geometry.origin = it.positionInRoot(); geometry.tile = it.size }
        .pointerInput(Unit) { detectTapGestures(onTap = { tap.value() }) }
        .pointerInput(enabled) {
            if (!enabled) return@pointerInput // select mode: tapping picks, nothing is held or dragged
            var travel = 0f
            detectDragGesturesAfterLongPress(
                onDragStart = { off -> travel = 0f; drag.item = dragged.value; drag.pos = geometry.origin + off; drag.grab = off; drag.size = geometry.tile },
                onDrag = { change, amount -> change.consume(); drag.pos += amount; travel += amount.getDistance() },
                onDragEnd = {
                    val target = drag.over(); val bin = drag.overTrash()
                    drag.item = null
                    if (travel < 24f) menu.value() else if (bin) trashed.value() else if (target != null) dropped.value(target)
                },
                onDragCancel = { drag.item = null },
            )
        }
}
