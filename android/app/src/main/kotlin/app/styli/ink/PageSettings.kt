package app.styli.ink

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import app.styli.ink.proto.Template

/**
 * The look of a page, chosen from small pictures: fixed pages or a canvas, the paper style (each drawn by [Paper.draw], so the picture is
 * what the page will be), the paper size and the way up. A change is made at once, to this page or to every page of the note ("Apply to").
 * "Use for new notes" keeps the choice in the settings for the next note.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PageSettingsDialog(
    template: Template, paper: PageSizes.Paper?, landscape: Boolean, infinite: Boolean, color: Int, dark: Boolean, coverMode: Boolean,
    saved: androidx.compose.runtime.snapshots.SnapshotStateList<Int>,
    onChange: (template: Template, paper: PageSizes.Paper?, landscape: Boolean, infinite: Boolean, color: Int, all: Boolean) -> Unit,
    onUseForNew: () -> Unit, onEyedropper: () -> Unit, onDismiss: () -> Unit,
) {
    val sty = LocalSty.current
    var all by remember { mutableStateOf(false) }
    var savedNote by remember { mutableStateOf(false) }
    var picking by remember { mutableStateOf(false) }
    val paperFill = Paper.fill(color, dark) // what the paper looks like now, for the pictures below
    val paperDark = Paper.isDark(paperFill)
    Dialog(onDismissRequest = onDismiss) {
        Surface(shape = StyShapes.Lg, color = sty.surface, border = BorderStroke(1.dp, sty.border)) {
            Column(Modifier.verticalScroll(rememberScrollState()).padding(20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text("Page settings", color = sty.ink, style = MaterialTheme.typography.titleLarge)
                if (!coverMode) Chips("Pages", listOf("Fixed pages", "Infinite canvas"), if (infinite) 1 else 0) { onChange(template, paper, landscape, it == 1, color, all) }
                Text("Paper style", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    for (t in Paper.STYLES) StyleTile(t, t == template, paperFill, paperDark) { onChange(t, paper, landscape, infinite, color, all) }
                }
                if (!infinite && !coverMode) {
                    Chips("Paper size", PageSizes.Paper.entries.map { it.label }, paper?.ordinal ?: -1) { onChange(template, PageSizes.Paper.entries[it], landscape, infinite, color, all) }
                    Chips("Orientation", listOf("Portrait", "Landscape"), if (landscape) 1 else 0) { onChange(template, paper, it == 1, infinite, color, all) }
                }
                Text("Page colour", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Box(Modifier.size(40.dp).clip(StyShapes.Md).background(Color(paperFill)).border(if (picking) 2.dp else 1.dp, if (picking) sty.honey else sty.border, StyShapes.Md).clickable { picking = !picking })
                    Text(if (color == 0) "Default" else "#%06X".format(color and 0xFFFFFF), color = sty.ink, style = MaterialTheme.typography.bodyMedium)
                    Spacer(Modifier.weight(1f))
                    if (color != 0) TextButton({ onChange(template, paper, landscape, infinite, 0, all) }) { Text("Back to default") }
                }
                if (picking) {
                    ColorPicker(if (color == 0) paperFill else color, { onChange(template, paper, landscape, infinite, it or 0xFF000000.toInt(), all) }, onEyedropper)
                    SavedColours(saved, if (color == 0) paperFill else color) { onChange(template, paper, landscape, infinite, it or 0xFF000000.toInt(), all) }
                }
                if (!coverMode) Chips("Apply to", listOf("This page", "All pages"), if (all) 1 else 0) { all = it == 1; if (all) onChange(template, paper, landscape, infinite, color, true) }
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    if (!coverMode) TextButton({ onUseForNew(); savedNote = true }) { Text("Use for new notes") }
                    if (savedNote) Text("Saved", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
                    Spacer(Modifier.weight(1f))
                    TextButton(onDismiss) { Text("Done") }
                }
            }
        }
    }
}

/** One paper style as a small picture of the page (the top left corner of a sheet, so the lines show) with its name under it. */
@Composable
private fun StyleTile(t: Template, chosen: Boolean, fill: Int, dark: Boolean, onClick: () -> Unit) {
    val sty = LocalSty.current
    val paint = remember { android.graphics.Paint() }
    Column(
        Modifier.width(84.dp).clip(StyShapes.Md).background(if (chosen) sty.honeyTint else Color.Transparent)
            .clickable(onClick = onClick).padding(vertical = 6.dp, horizontal = 4.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Canvas(Modifier.size(72.dp, 96.dp).border(if (chosen) 2.dp else 1.dp, if (chosen) sty.honey else sty.border)) {
            drawRect(Color(fill))
            drawIntoCanvas { c ->
                val pageW = 7000; val pageH = 9333 // the top left corner of a sheet at about the size you will write at, so even the 5 mm lines show
                c.nativeCanvas.save(); c.nativeCanvas.clipRect(0f, 0f, size.width, size.height)
                Paper.draw(c.nativeCanvas, t, pageW, pageH, false, 0.0, 0.0, pageW.toDouble(), pageH.toDouble(), 0.0, 0.0, size.width / pageW.toDouble(), dark, paint)
                c.nativeCanvas.restore()
            }
        }
        Text(Paper.label(t), Modifier.padding(top = 4.dp), color = sty.ink, style = MaterialTheme.typography.labelSmall, maxLines = 2)
    }
}
