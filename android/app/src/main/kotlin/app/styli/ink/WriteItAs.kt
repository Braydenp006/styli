package app.styli.ink

import androidx.compose.animation.AnimatedVisibility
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
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp

/**
 * "Write it as": the kinds a recording can be written up as, one chosen at a time — Let Styli choose, or a kind picked
 * from the list the accordion opens — with the picked kind's formatting shown under the list (WriteItAs.swift).
 * [note] is the line above the choice, [action] the confirm button's words; [recommended] and [current] come from the
 * recording. [onPick] is called by that button alone, with the kind chosen, or "" for Let Styli choose.
 */
@Composable
fun WriteItAs(kinds: List<SpeakKind>, note: String, action: String, recommended: String = "", current: String = "", onDismiss: () -> Unit, onPick: (String) -> Unit) {
    val sty = LocalSty.current
    val calm = StyA11y.calm(LocalContext.current)
    val ordered = remember(kinds, recommended) {
        val first = kinds.firstOrNull { it.name == recommended }
        if (first == null) kinds else listOf(first) + kinds.filter { it.name != recommended }
    }
    var selected by remember(kinds, recommended) {
        mutableStateOf(if (kinds.any { it.name == recommended }) recommended else "")
    }
    var open by remember { mutableStateOf(false) }
    val picked = kinds.firstOrNull { it.name == selected }
    AlertDialog(
        onDismissRequest = onDismiss,
        confirmButton = { Button({ onPick(selected) }) { Text(action) } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
        modifier = Modifier.widthIn(max = 560.dp),
        title = { Text("Write it as") },
        text = {
            Column(
                Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(StySize.space4),
                horizontalAlignment = Alignment.Start,
            ) {
                Text(note, style = MaterialTheme.typography.bodySmall, color = sty.inkMuted)
                LetStyliCard(
                    recommended = recommended.isEmpty(),
                    isSelected = selected.isEmpty(),
                    onClick = { selected = ""; open = false },
                )
                Text(
                    "Pick yourself",
                    style = MaterialTheme.typography.titleMedium,
                    color = sty.ink,
                    modifier = Modifier.semantics { heading() },
                )
                KindPicker(
                    kinds = ordered,
                    recommended = recommended,
                    current = current,
                    selected = selected,
                    open = open,
                    calm = calm,
                    onToggle = { open = !open },
                    onPick = { name -> selected = name; open = false },
                )
                if (picked != null) ExamplePreview(picked.example)
            }
        },
    )
}

/** "Let Styli choose", with what it does under the name: honey-tinted while it is the choice. */
@Composable
private fun LetStyliCard(recommended: Boolean, isSelected: Boolean, onClick: () -> Unit) {
    val sty = LocalSty.current
    val label = "Let Styli choose" + (if (recommended) ", recommended" else "")
    Column(
        Modifier
            .fillMaxWidth()
            .defaultMinSize(minHeight = StySize.touch)
            .clip(StyShapes.Lg)
            .background(if (isSelected) sty.honeyTint else sty.surface)
            .border(1.dp, if (isSelected) sty.honeyText else sty.border, StyShapes.Lg)
            .clickable(role = Role.Button, onClick = onClick)
            .clearAndSetSemantics { contentDescription = label; selected = isSelected }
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
                "Let Styli choose",
                style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.SemiBold),
                color = sty.ink,
                modifier = Modifier.weight(1f),
            )
            if (recommended) RecommendedChip()
        }
        Text(
            "Listens to what you say and picks the kind that fits.",
            style = MaterialTheme.typography.bodySmall,
            color = sty.inkMuted,
        )
    }
}

/** One card: the kind picked, or "Choose a kind", and the list of every kind under it once it is opened. */
@Composable
private fun KindPicker(
    kinds: List<SpeakKind>,
    recommended: String,
    current: String,
    selected: String,
    open: Boolean,
    calm: Boolean,
    onToggle: () -> Unit,
    onPick: (String) -> Unit,
) {
    val sty = LocalSty.current
    val picked = kinds.firstOrNull { it.name == selected }
    val summary = picked?.name ?: "Choose a kind"
    Column(
        Modifier
            .fillMaxWidth()
            .clip(StyShapes.Lg)
            .background(sty.surface)
            .border(1.dp, sty.border, StyShapes.Lg),
    ) {
        Row(
            Modifier
                .fillMaxWidth()
                .defaultMinSize(minHeight = StySize.touch)
                .clickable(onClickLabel = if (open) "Close the list" else "Open the list", role = Role.Button, onClick = onToggle)
                .clearAndSetSemantics {
                    contentDescription = "Pick yourself"
                    stateDescription = summary
                }
                .padding(horizontal = StySize.space4, vertical = StySize.space3),
            horizontalArrangement = Arrangement.spacedBy(StySize.space2),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                summary,
                style = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.SemiBold),
                color = if (picked == null) sty.inkMuted else sty.ink,
                modifier = Modifier.weight(1f),
            )
            Box(Modifier.rotate(if (open) 180f else 0f)) { SvgIcon("M6 9l6 6 6-6", sty.inkMuted, 18.dp) }
        }
        val rows: @Composable () -> Unit = {
            kinds.forEachIndexed { i, kind ->
                if (i > 0) Box(Modifier.fillMaxWidth().height(0.5.dp).background(sty.border))
                KindRow(
                    name = kind.name,
                    own = kind.own,
                    recommended = kind.name == recommended,
                    inUse = kind.name == current,
                    isSelected = kind.name == selected,
                ) { onPick(kind.name) }
            }
        }
        if (calm) {
            if (open) rows()
        } else {
            AnimatedVisibility(visible = open) { Column { rows() } } // it stacks its children, so the rows need a column
        }
    }
}

/** One kind in the opened list, checked when it is the choice. */
@Composable
private fun KindRow(name: String, own: Boolean, recommended: Boolean, inUse: Boolean, isSelected: Boolean, onClick: () -> Unit) {
    val sty = LocalSty.current
    val label = name + (if (recommended) ", recommended" else "") + (if (inUse) ", in use now" else "")
    Row(
        Modifier
            .fillMaxWidth()
            .defaultMinSize(minHeight = StySize.touch)
            .clickable(role = Role.Button, onClick = onClick)
            .clearAndSetSemantics { contentDescription = label; selected = isSelected }
            .padding(horizontal = StySize.space4, vertical = StySize.space2),
        horizontalArrangement = Arrangement.spacedBy(StySize.space2),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            name,
            style = MaterialTheme.typography.bodyMedium.copy(fontWeight = if (isSelected) FontWeight.SemiBold else FontWeight.Normal),
            color = sty.ink,
            modifier = Modifier.weight(1f),
        )
        if (own) Text("Yours", style = MaterialTheme.typography.labelMedium, color = sty.inkMuted)
        if (recommended) RecommendedChip()
        if (inUse) Text("In use now", style = MaterialTheme.typography.labelMedium, color = sty.inkMuted)
        if (isSelected) SvgIcon("M5 12l5 5L20 7", sty.honeyText, 18.dp)
    }
}

@Composable
private fun RecommendedChip() {
    val sty = LocalSty.current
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

/** The picked kind's example, every block of it, so the choice shows how that kind is written up. */
@Composable
private fun ExamplePreview(markdown: String) {
    val sty = LocalSty.current
    val blocks = remember(markdown) { Audire.exampleBlocks(markdown) }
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
