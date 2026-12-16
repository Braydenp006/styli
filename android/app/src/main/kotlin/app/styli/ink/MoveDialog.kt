package app.styli.ink

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp

/**
 * Pick a folder, as the side folder panel shows them: fold arrows, the coloured folder icons and names (MoveDialog in
 * LibraryDialogs.swift is the same). A tap picks a folder, "Show notes" lists what is already in it (to look at, not to
 * tap), and "Move here" moves. [exclude] and what is inside it are left out (a folder cannot move into itself).
 */
@Composable
/** [top]: where the tree starts (Audire's own folder, named [topName]); the root otherwise. */
internal fun MoveDialog(lib: Library, exclude: Folder?, onDismiss: () -> Unit, top: Folder? = null, topName: String = "Tabularium", onPick: (Folder) -> Unit) {
    val sty = LocalSty.current
    val skip = remember(exclude) { exclude?.allFolders() ?: emptyList() }
    var picked by remember { mutableStateOf<Folder?>(null) }
    val open = remember { mutableStateListOf<Folder>() }
    var showNotes by remember { mutableStateOf(false) }

    @Composable
    fun Branch(folder: Folder, depth: Int) {
        if (skip.any { it === folder }) return
        val isRoot = folder === (top ?: lib.root)
        val unfolded = isRoot || open.any { it === folder }
        val kids = folder.folders.filter { f -> skip.none { it === f } }.sortedBy { it.name.lowercase() }
        val on = picked === folder
        Row(
            Modifier.fillMaxWidth().heightIn(min = StySize.touch).clip(StyShapes.Md)
                .background(if (on) sty.honeyTint else Color.Transparent)
                .semantics { selected = on }
                .clickable(role = Role.Button) { picked = folder; showNotes = false }
                .padding(start = (depth * 20).dp, end = StySize.space2),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            // The arrow folds and unfolds without picking.
            val has = !isRoot && kids.isNotEmpty()
            val turn by androidx.compose.animation.core.animateFloatAsState(
                if (unfolded) 90f else 0f,
                androidx.compose.animation.core.spring(dampingRatio = 1f, stiffness = androidx.compose.animation.core.Spring.StiffnessMedium),
                label = "move folder arrow",
            )
            Box(
                Modifier.size(StySize.touch).clip(StyShapes.Md)
                    .clickable(enabled = has) { if (unfolded) open.removeAll { it === folder } else open.add(folder) }
                    .rotate(turn),
                contentAlignment = Alignment.Center,
            ) { if (has) StyIcon(Ic.CHEVRON, sty.inkMuted, 18.dp) }
            FolderIcon(folder.color?.let { Color(it) } ?: sty.borderStrong, Modifier.size(width = 24.dp, height = 19.dp))
            Text(
                if (isRoot) topName else folder.name, Modifier.padding(start = StySize.space2).weight(1f),
                color = if (on) sty.honeyText else sty.ink, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyLarge,
            )
        }
        if (isRoot) kids.forEach { Branch(it, depth + 1) }
        else Reveal(unfolded) { kids.forEach { Branch(it, depth + 1) } }
    }

    AlertDialog(
        onDismissRequest = onDismiss, title = { Text("Move to which folder?") },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                Branch(top ?: lib.root, 0)
                picked?.let { p ->
                    TextButton({ showNotes = !showNotes }) { Text(if (showNotes) "Hide notes" else "Show notes") }
                    // The notes already in the picked folder, in grey: to see what is there, not to open.
                    Reveal(showNotes) {
                        Column(Modifier.padding(start = StySize.space3)) {
                            val files = p.files.sortedBy { it.name.lowercase() }
                            if (files.isEmpty()) Text("No notes in this folder", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                            files.forEach { Text(it.name, color = sty.inkMuted, style = MaterialTheme.typography.bodySmall, maxLines = 1, overflow = TextOverflow.Ellipsis) }
                        }
                    }
                }
            }
        },
        confirmButton = { Button({ picked?.let(onPick) }, enabled = picked != null) { Text("Move here") } },
        dismissButton = { OutlinedButton(onDismiss) { Text("Cancel") } },
    )
}
