package app.styli.ink

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp

/** "Write it as": every kind of note a recording can become, each a card that shows how it is formatted (WriteItAs.swift). */
@Composable
fun WriteItAs(kinds: List<SpeakKind>, note: String, recommended: String = "", current: String = "", onDismiss: () -> Unit, onPick: (String) -> Unit) {
    val sty = LocalSty.current
    val ordered = remember(kinds, recommended) {
        val first = kinds.firstOrNull { it.name == recommended }
        if (first == null) kinds else listOf(first) + kinds.filter { it.name != recommended }
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = {}, dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
        modifier = Modifier.widthIn(max = 560.dp),
        title = { Text("Write it as") },
        text = {
            Column(
                Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(StySize.space4),
                horizontalAlignment = Alignment.Start,
            ) {
                Text(note, style = MaterialTheme.typography.bodySmall, color = sty.inkMuted)
                WriteCard(
                    name = "Let Styli choose",
                    recommended = recommended.isEmpty(),
                    onClick = { onPick("") },
                ) {
                    Text(
                        "Listens to what you say and picks the kind that fits.",
                        style = MaterialTheme.typography.bodySmall,
                        color = sty.inkMuted,
                    )
                }
                ordered.forEach { kind ->
                    WriteCard(
                        name = kind.name,
                        own = kind.own,
                        recommended = kind.name == recommended,
                        inUse = kind.name == current,
                        onClick = { onPick(kind.name) },
                    ) {
                        ExamplePreview(kind.example)
                    }
                }
            }
        },
    )
}

@Composable
private fun WriteCard(
    name: String,
    own: Boolean = false,
    recommended: Boolean = false,
    inUse: Boolean = false,
    onClick: () -> Unit,
    under: @Composable () -> Unit,
) {
    val sty = LocalSty.current
    val label = name + (if (recommended) ", recommended" else "") + (if (inUse) ", in use now" else "")
    Column(
        Modifier
            .fillMaxWidth()
            .defaultMinSize(minHeight = StySize.touch)
            .clip(StyShapes.Lg)
            .background(sty.surface)
            .border(1.dp, sty.border, StyShapes.Lg)
            .clickable(role = Role.Button, onClick = onClick)
            .clearAndSetSemantics { contentDescription = label }
            .padding(StySize.space4),
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
        horizontalAlignment = Alignment.Start,
    ) {
        Row(
            Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(StySize.space2),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                name,
                style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.SemiBold),
                color = sty.ink,
                modifier = Modifier.weight(1f),
            )
            if (own) Text("Yours", style = MaterialTheme.typography.labelMedium, color = sty.inkMuted)
            if (recommended) {
                Text(
                    "Recommended",
                    style = MaterialTheme.typography.labelMedium,
                    color = sty.honeyText,
                    modifier = Modifier
                        .clip(CircleShape)
                        .background(sty.honeyTint)
                        .padding(horizontal = StySize.space2, vertical = StySize.space1),
                )
            }
            if (inUse) SvgIcon("M5 12l5 5L20 7", sty.honeyText, 18.dp)
        }
        under()
    }
}

@Composable
private fun ExamplePreview(markdown: String) {
    val sty = LocalSty.current
    val blocks = remember(markdown) { Audire.exampleBlocks(markdown).take(7) }
    Column(
        Modifier
            .fillMaxWidth()
            .clip(StyShapes.Md)
            .background(sty.bg)
            .padding(StySize.space3),
        verticalArrangement = Arrangement.spacedBy(StySize.space3),
        horizontalAlignment = Alignment.Start,
    ) {
        blocks.forEach { block -> ExampleBlockView(block) }
    }
}

@Composable
private fun ExampleBlockView(block: ExampleBlock) {
    val sty = LocalSty.current
    when (block) {
        is ExampleBlock.Heading -> Text(
            block.text,
            style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.SemiBold),
            color = sty.ink,
        )
        is ExampleBlock.Plain -> Text(
            block.text,
            style = MaterialTheme.typography.bodySmall,
            color = sty.ink,
        )
        is ExampleBlock.Task -> Row(
            horizontalArrangement = Arrangement.spacedBy(StySize.space2),
            verticalAlignment = Alignment.Top,
        ) {
            Box(Modifier.padding(top = 2.dp)) {
                SvgIcon(
                    if (block.done) "M5 3h14a2 2 0 012 2v14a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2zM9 12l2 2 4-4"
                    else "M5 3h14a2 2 0 012 2v14a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2z",
                    sty.honeyText,
                    14.dp,
                )
            }
            Text(block.text, style = MaterialTheme.typography.bodySmall, color = sty.ink)
        }
        is ExampleBlock.Bullet -> Row(
            horizontalArrangement = Arrangement.spacedBy(StySize.space2),
            verticalAlignment = Alignment.Top,
        ) {
            Text("•", style = MaterialTheme.typography.bodySmall, color = sty.inkMuted)
            Text(block.text, style = MaterialTheme.typography.bodySmall, color = sty.ink)
        }
        is ExampleBlock.Numbered -> Row(
            horizontalArrangement = Arrangement.spacedBy(StySize.space2),
            verticalAlignment = Alignment.Top,
        ) {
            Text(block.mark, style = MaterialTheme.typography.bodySmall, color = sty.inkMuted)
            Text(block.text, style = MaterialTheme.typography.bodySmall, color = sty.ink)
        }
        is ExampleBlock.Table -> {
            val colCount = block.rows.firstOrNull()?.size ?: 0
            Row(Modifier.horizontalScroll(rememberScrollState())) {
                for (c in 0 until colCount) {
                    Column(Modifier.width(IntrinsicSize.Max)) {
                        for (r in block.rows.indices) {
                            Text(
                                block.rows[r][c],
                                style = if (r == 0) MaterialTheme.typography.labelMedium.copy(fontWeight = FontWeight.SemiBold) else MaterialTheme.typography.labelMedium,
                                color = if (r == 0) sty.inkMuted else sty.ink,
                                maxLines = 1,
                                modifier = Modifier.padding(
                                    end = if (c < colCount - 1) StySize.space3 else 0.dp,
                                    top = if (r > 0) StySize.space2 else 0.dp,
                                    bottom = if (r < block.rows.lastIndex) StySize.space2 else 0.dp,
                                ),
                            )
                            if (r < block.rows.lastIndex) {
                                Box(Modifier.fillMaxWidth().height(0.5.dp).background(sty.border))
                            }
                        }
                    }
                }
            }
        }
    }
}
