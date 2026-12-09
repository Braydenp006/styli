package app.styli.ink

import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.unit.dp

/**
 * The Nexus as a list, for reading it rather than seeing it: every note in map order, its folder, and the few notes it
 * links to most strongly. A note the tablet has opens from here; one it does not is named but not tappable.
 */

/** The first [max] notes linked to [i], strongest first, and how many further notes the map links to it. */
internal fun relatedShown(m: NexusMap, i: Int, max: Int = 6): Pair<List<Int>, Int> {
    val all = m.near(i)
    return all.take(max).map { it.first } to (all.size - minOf(all.size, max))
}

@Composable
internal fun NexusList(m: NexusMap, local: Map<String, NoteFile>?, onOpen: (NoteFile) -> Unit, modifier: Modifier) {
    LazyColumn(modifier.padding(StySize.space4), contentPadding = PaddingValues(top = StySize.touch)) {
        items(m.size, key = { it }) { i -> NexusListRow(m, i, local, onOpen) }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun NexusListRow(m: NexusMap, i: Int, local: Map<String, NoteFile>?, onOpen: (NoteFile) -> Unit) {
    val sty = LocalSty.current
    val file = local?.get(m.ids[i])
    Column(Modifier.fillMaxWidth().padding(vertical = StySize.space2)) {
        Text(
            m.titles[i], if (file != null) Modifier.pointerInput(file) { detectTapGestures { onOpen(file) } } else Modifier,
            color = if (file != null) sty.honeyText else sty.ink, style = MaterialTheme.typography.titleMedium,
        )
        if (file == null) Text(if (local == null) "Finding it on this tablet…" else "Not on this tablet", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        if (m.folders[i].isNotEmpty() && m.folders[i] != ".") Text(m.folders[i], color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        val (near, more) = relatedShown(m, i)
        if (near.isNotEmpty()) {
            Text("Related", Modifier.padding(top = StySize.space1), color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space3), verticalArrangement = Arrangement.spacedBy(StySize.space3)) {
                for (j in near) {
                    val linked = local?.get(m.ids[j])
                    Text(
                        m.titles[j], Modifier.heightIn(min = 28.dp).then(if (linked != null) Modifier.pointerInput(linked) { detectTapGestures { onOpen(linked) } } else Modifier),
                        color = if (linked != null) sty.honeyText else sty.inkMuted, style = MaterialTheme.typography.bodyMedium,
                    )
                }
                if (more > 0) Text("+$more more", Modifier.heightIn(min = 28.dp), color = sty.inkMuted, style = MaterialTheme.typography.bodyMedium)
            }
        }
        HorizontalDivider(Modifier.padding(top = StySize.space3), color = sty.border)
    }
}
