package app.styli.ink

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp

/**
 * The Nexus as a list (DESIGN.md, Nexus list): one folding group per topic, biggest first, each with the icon the
 * atrium's AI picked, its name and how many notes it holds, then the notes with no link. An open topic shows its notes
 * as a grid of small covers, each showing it on the map with its card, as tapping it there does; a topic's "Show only
 * this topic on the map" dims the rest of the chart.
 */

/** The first [max] notes linked to [i], strongest first, and how many further notes the map links to it. */
internal fun relatedShown(m: NexusMap, i: Int, max: Int = 6): Pair<List<Int>, Int> {
    val all = m.near(i)
    return all.take(max).map { it.first } to (all.size - minOf(all.size, max))
}

@Composable
internal fun NexusList(m: NexusMap, local: Map<String, NoteFile>?, open: Set<Int>, onToggle: (Int) -> Unit,
                       onPick: (Int) -> Unit, onOnlyTopic: (Int) -> Unit, modifier: Modifier) {
    val sty = LocalSty.current
    val card = RoundedCornerShape(StySize.radiusLg)
    LazyColumn(modifier.padding(StySize.space4), contentPadding = PaddingValues(top = StySize.touch + StySize.space3)) { // clear of the Map button above
        item {
            Column(Modifier.fillMaxWidth().background(sty.surface, card).border(1.dp, sty.border, card).padding(vertical = StySize.space1)) {
                for ((k, g) in m.groups().withIndex()) {
                    val t = g.first; val notes = g.second
                    if (k > 0) HorizontalDivider(color = sty.border)
                    NexusGroupHeader(m, t, notes.size, t in open) { onToggle(t) }
                    if (t in open) {
                        if (t >= 0) OutlinedButton({ onOnlyTopic(t) }, Modifier.padding(horizontal = StySize.space4).padding(bottom = StySize.space2)) {
                            Text("Show only this topic on the map", style = MaterialTheme.typography.labelLarge)
                        }
                        for (row in notes.chunked(5)) {
                            Row(
                                Modifier.fillMaxWidth().padding(horizontal = StySize.space4),
                                horizontalArrangement = Arrangement.spacedBy(StySize.space2),
                            ) {
                                for (i in row) NexusTile(m, i, local, Modifier.weight(1f)) { onPick(i) }
                                repeat(5 - row.size) { Spacer(Modifier.weight(1f)) }
                            }
                            Spacer(Modifier.height(StySize.space3))
                        }
                        Spacer(Modifier.height(StySize.space2))
                    }
                }
            }
        }
    }
}

/** A group's heading: its icon, its name, how many notes it holds, and its chevron (turned while it is open). */
@Composable
private fun NexusGroupHeader(m: NexusMap, t: Int, count: Int, shown: Boolean, onToggle: () -> Unit) {
    val sty = LocalSty.current
    val name = if (t < 0) "Not linked yet" else m.topicName.getOrElse(t) { "" }.let { if (it.isEmpty()) "Topic ${t + 1}" else it }
    val icon = if (t >= 0) m.icon(t) else ""
    Row(
        Modifier.fillMaxWidth().heightIn(min = StySize.touch).clickable(onClick = onToggle)
            .semantics { contentDescription = "$name, $count ${if (count == 1) "note" else "notes"}" }
            .padding(horizontal = StySize.space4),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3),
    ) {
        if (icon.isNotEmpty()) SvgIcon(icon, sty.inkMuted) else StyIcon(Ic.NEXUS, sty.inkMuted, 20.dp)
        Text(name, Modifier.weight(1f), color = sty.ink, style = MaterialTheme.typography.titleMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text("$count", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
        Box(Modifier.rotate(if (shown) 90f else 0f)) { StyIcon(Ic.CHEVRON, sty.inkMuted, 16.dp) }
    }
}

/** A note as a small card: its cover when this tablet has it, else the Nexus mark, with its title under it. */
@Composable
private fun NexusTile(m: NexusMap, i: Int, local: Map<String, NoteFile>?, modifier: Modifier, onPick: () -> Unit) {
    val sty = LocalSty.current
    val file = local?.get(m.ids[i])
    val md = RoundedCornerShape(StySize.radiusMd)
    Column(
        modifier.clickable(onClick = onPick).semantics { contentDescription = m.titles[i] },
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        BoxWithConstraints(
            Modifier.fillMaxWidth().aspectRatio(0.75f).clip(md).background(sty.bg, md).border(1.dp, sty.border, md),
            contentAlignment = Alignment.Center,
        ) {
            if (file != null) Cover(file, maxWidth, maxHeight, Modifier) else StyIcon(Ic.NEXUS, sty.inkMuted, 16.dp)
        }
        Text(
            m.titles[i], Modifier.padding(top = StySize.space1), color = sty.ink, style = MaterialTheme.typography.labelSmall,
            maxLines = 2, overflow = TextOverflow.Ellipsis, textAlign = TextAlign.Center,
        )
    }
}
