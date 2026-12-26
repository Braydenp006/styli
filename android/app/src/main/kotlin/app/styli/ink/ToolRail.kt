package app.styli.ink

import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.layout.boundsInWindow
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.draggable
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.disabled
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/** Where the tool rail sits (a setting; left is the default). */
enum class RailSide(val label: String) { LEFT("Left"), RIGHT("Right"), TOP("Top"), BOTTOM("Bottom") }

/** The 24-grid line icons of the mockup (Lucide style), as SVG path strings. */
object Icons24 {
    const val DOWNLOAD = "M12 4v11M7 10l5 5 5-5M5 20h14" // the web UI's download icon
    const val PEN = "M12 20h9M16.5 3.5a2.1 2.1 0 013 3L7 19l-4 1 1-4z"
    const val HIGHLIGHTER = "M9 11l-6 6v3h9l3-3M22 12l-4.6 4.6a2 2 0 01-2.8 0l-5.2-5.2a2 2 0 010-2.8L14 4"
    const val ERASER = "M7 21l-4.3-4.3a1 1 0 010-1.4l10-10a1 1 0 011.4 0l5.6 5.6a1 1 0 010 1.4L11 21M22 21H7M5 11l9 9"
    const val LINE = "M4 20L20 4"
    const val LASSO = "M7 22a5 5 0 01-2-4M3.3 14A7 7 0 013 12c0-4.4 4-8 9-8s9 3.6 9 8-4 8-9 8a10 10 0 01-3-.5M5 18a2 2 0 1 0 0 -4a2 2 0 0 0 0 4z"
    const val TEXT = "M4 7V4h16v3M9 20h6M12 4v16"
    const val UNDO = "M9 14L4 9l5-5M4 9h11a5 5 0 010 10h-3"
    const val REDO = "M15 14l5-5-5-5M20 9H9a5 5 0 000 10h3"
    const val FULL = "M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7"
    const val EXIT_FULL = "M4 14h6v6M20 10h-6V4M14 10l7-7M3 21l7-7"
    const val BACK = "M15 18l-6-6 6-6"
    const val NEXT = "M9 18l6-6-6-6"
    const val UP = "M6 15l6-6 6 6"
    const val LOCK = "M6 11h12a2 2 0 012 2v6a2 2 0 01-2 2H6a2 2 0 01-2-2v-6a2 2 0 012-2zM8 11V7a4 4 0 018 0v4"
    const val GRID = "M4 3h5a1 1 0 011 1v7a1 1 0 01-1 1H4a1 1 0 01-1-1V4a1 1 0 011-1zM15 3h5a1 1 0 011 1v7a1 1 0 01-1 1h-5a1 1 0 01-1-1V4a1 1 0 011-1zM4 15h5a1 1 0 011 1v4a1 1 0 01-1 1H4a1 1 0 01-1-1v-4a1 1 0 011-1zM15 15h5a1 1 0 011 1v4a1 1 0 01-1 1h-5a1 1 0 01-1-1v-4a1 1 0 011-1z"
    const val SHAPES = "M12 3l5 8H7zM5 14h6v6H5zM17.5 14a3.5 3.5 0 1 0 0 7a3.5 3.5 0 0 0 0 -7z"
    const val CLIPBOARD = "M9 3h6v3H9zM9 4.5H6a1 1 0 00-1 1V20a1 1 0 001 1h12a1 1 0 001-1V5.5a1 1 0 00-1-1h-3"
    const val RULER = "M3 17L17 3l4 4L7 21zM7 13l2 2M10 10l2 2M13 7l2 2"
    const val ASSIST = "M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8zM19 16l.7 2.3L22 19l-2.3.7L19 22l-.7-2.3L16 19l2.3-.7z"
    const val PAGE = "M6 3h8l4 4v14H6zM14 3v4h4"
    const val SHAPE = "M3 3h10v10H3zM17 11a4 4 0 1 0 0 8a4 4 0 0 0 0 -8z"
    const val TABLE = "M5 3h14a2 2 0 012 2v14a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2zM3 10h18M3 15h18M9 3v18"
    const val CONNECTOR = "M3 4h5v5H3zM16 15h5v5h-5zM8 6.5h4a4 4 0 014 4V15"
    const val BUCKET = "M19 11l-8-8-8.6 8.6a2 2 0 000 2.8l5.2 5.2a2 2 0 002.8 0zM5 2l5 5M2 13h15M22 20a2 2 0 11-4 0c0-1.6 1.7-2.4 2-4 .3 1.6 2 2.4 2 4z"
    const val CHART = "M3 3v18h18M7 16v-5M12 16V7M17 16v-3"
    const val LASER = "M10 12a2 2 0 1 0 4 0a2 2 0 1 0 -4 0M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.1 2.1M16.3 16.3l2.1 2.1M18.4 5.6l-2.1 2.1M7.7 16.3l-2.1 2.1"
    const val IMAGE = "M5 3h14a2 2 0 012 2v14a2 2 0 01-2 2H5a2 2 0 01-2-2V5a2 2 0 012-2zM8.5 10a1.5 1.5 0 1 0 0 -3a1.5 1.5 0 0 0 0 3zM21 15l-5-5L5 21"
    const val DOTTED_PEN = "M12 20h.01M15 20h.01M18 20h.01M21 20h.01M16.5 3.5a2.1 2.1 0 013 3L7 19l-4 1 1-4z"
    const val DOTTED_LINE = "M4 20h.01M8 16h.01M12 12h.01M16 8h.01M20 4h.01"
    const val LINE_HIGHLIGHTER = "M5 19L19 5M3 15L15 3M9 21L21 9"
    const val ERASER_WHOLE = "M7 21l-4.3-4.3a1 1 0 010-1.4l10-10a1 1 0 011.4 0l5.6 5.6a1 1 0 010 1.4L11 21M22 21H7"
    const val MORE = "M12 5h.01M12 12h.01M12 19h.01"
    const val DELETE = "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6"
    const val CROP = "M6 2v14a2 2 0 002 2h14M2 6h14a2 2 0 012 2v14"
    const val RESET = "M3 12a9 9 0 1 0 9 -9a9 9 0 0 0 -6.7 3L3 8M3 3v5h5"
    const val LAYERS = "M12 3l9 5-9 5-9-5zM3 13l9 5 9-5M3 17.5l9 5 9-5"
    const val TO_FRONT = "M12 17V5M6 11l6-6 6 6M5 21h14"
    const val TO_BACK = "M12 7v12M6 13l6 6 6-6M5 3h14"
    const val FORWARD = "M12 19V5M5 12l7-7 7 7"
    const val BACKWARD = "M12 5v14M19 12l-7 7-7-7"
    const val ROUTE_STRAIGHT = "M4 20L20 4"
    const val ROUTE_ELBOW = "M4 20h8V4h8"
    const val ROUTE_CURVE = "M4 20C4 6 20 18 20 4"
    const val HEAD_NONE = "M4 12h16"
    const val HEAD_OPEN = "M4 12h16M14 6l6 6-6 6"
    const val HEAD_FILLED = "M4 12h9M12 6l8 6-8 6z"
    const val HEAD_DOT = "M4 12h10M14 12a3 3 0 1 0 6 0a3 3 0 1 0 -6 0"
    const val CAMERA = "M4 7h3l2-3h6l2 3h3a1 1 0 011 1v11a1 1 0 01-1 1H4a1 1 0 01-1-1V8a1 1 0 011-1zM12 10a3.5 3.5 0 1 0 0 7a3.5 3.5 0 0 0 0 -7z"
    const val SEARCH = "M11 4a7 7 0 1 0 0 14a7 7 0 1 0 0 -14M20 20l-4.3-4.3"
    const val PLUS = "M12 5v14M5 12h14"
    const val CLOSE = "M18 6L6 18M6 6l12 12"
    const val DOWN = "M6 9l6 6 6-6"
    const val DIVIDER = "M4 12h16"
    const val SPACER = "M12 4v16M8 8l4-4 4 4M8 16l4 4 4-4"
    const val MIC = "M12 2.5l3.5 2v7.5L12 15l-3.5-3V4.5zM5 10.5c0 4 3 7.5 7 7.5s7-3.5 7-7.5M12 18v3.5" // a microphone whose head is a cell of honeycomb
}

/** The rail icon of each tool. */
fun toolIcon(t: InkCanvasView.Tool): String = when (t) {
    InkCanvasView.Tool.PEN -> Icons24.PEN
    InkCanvasView.Tool.HIGHLIGHTER -> Icons24.HIGHLIGHTER
    InkCanvasView.Tool.ERASER_STROKE -> Icons24.ERASER_WHOLE
    InkCanvasView.Tool.ERASER_PART -> Icons24.ERASER
    InkCanvasView.Tool.LASSO -> Icons24.LASSO
    InkCanvasView.Tool.LINE -> Icons24.LINE
    InkCanvasView.Tool.LINE_HIGHLIGHTER -> Icons24.LINE_HIGHLIGHTER
    InkCanvasView.Tool.DOTTED -> Icons24.DOTTED_PEN
    InkCanvasView.Tool.LINE_DOTTED -> Icons24.DOTTED_LINE
    InkCanvasView.Tool.LASER -> Icons24.LASER
    InkCanvasView.Tool.TEXT -> Icons24.TEXT
    InkCanvasView.Tool.TABLE -> Icons24.TABLE
    InkCanvasView.Tool.SHAPE -> Icons24.SHAPE
    InkCanvasView.Tool.BUCKET -> Icons24.BUCKET
    InkCanvasView.Tool.CONNECTOR -> Icons24.CONNECTOR
    InkCanvasView.Tool.CHART -> Icons24.CHART
}

/** The ink colours on the rail (black, blue and red, as in the mockup). */
val RAIL_INKS = listOf(0xFF000000.toInt(), 0xFF2F4FA8.toInt(), 0xFFB3261E.toInt())

// Paths are read-only after parsing, so share the parsed result for each path string. The tool rail and Settings
// draw the same handful of icons many times; parsing them all again was the Toolbar hitch.
private val svgPaths = HashMap<String, Path>()
private fun svgPath(d: String): Path = svgPaths.getOrPut(d) { PathParser().parsePathString(d).toPath() }

@Composable
fun SvgIcon(d: String, color: Color, size: Dp = 20.dp) {
    val path = remember(d) { svgPath(d) }
    Canvas(Modifier.size(size)) {
        scale(this.size.width / 24f, Offset.Zero) { drawPath(path, color, style = Stroke(1.5f, cap = StrokeCap.Round, join = StrokeJoin.Round)) }
    }
}

/** A 44 dp button; the chosen one has the honey tint behind it (the icon stays ink). */
@Composable
fun IconBtn(label: String, chosen: Boolean = false, enabled: Boolean = true, height: Dp = StySize.touch, onClick: () -> Unit, content: @Composable () -> Unit) {
    val sty = LocalSty.current
    Box(
        Modifier.size(StySize.touch, height).alpha(if (enabled) 1f else 0.4f).clip(StyShapes.Md).background(if (chosen) sty.honeyTint else Color.Transparent)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick).semantics { contentDescription = label },
        contentAlignment = Alignment.Center,
    ) { content() }
}

@Composable
fun IconBtn(label: String, d: String, chosen: Boolean = false, enabled: Boolean = true, height: Dp = StySize.touch, onClick: () -> Unit) =
    IconBtn(label, chosen, enabled, height, onClick) { SvgIcon(d, LocalSty.current.ink) }

/** One thing on the rail. */
sealed class RailEntry {
    class Btn(val label: String, val icon: String, val chosen: Boolean, val key: String = label, val onClick: () -> Unit) : RailEntry()
    class Ink(val color: Int, val chosen: Boolean, val key: String, val onClick: () -> Unit) : RailEntry()
    object Sep : RailEntry()
    object Gap : RailEntry()
}

/** The tool rail: a docked bar along one edge of the page, centred, and scrolling if it does not fit. */
@Composable
fun ToolRail(side: RailSide, entries: List<RailEntry>, modifier: Modifier = Modifier, onPos: (String, androidx.compose.ui.geometry.Rect) -> Unit = { _, _ -> }) {
    val sty = LocalSty.current
    val vertical = side == RailSide.LEFT || side == RailSide.RIGHT
    val btnH = if (vertical) StySize.touch else 34.dp // a top or bottom toolbar stays thin: its buttons are shorter than elsewhere too
    val body: @Composable () -> Unit = {
        for (e in entries) when (e) {
            is RailEntry.Btn -> Box(Modifier.onGloballyPositioned { onPos(e.key, it.boundsInWindow()) }) { IconBtn(e.label, e.icon, e.chosen, height = btnH, onClick = e.onClick) }
            is RailEntry.Ink -> Box(Modifier.onGloballyPositioned { onPos(e.key, it.boundsInWindow()) }) {
                IconBtn("Ink colour (tap the chosen one to change it)", e.chosen, height = btnH, onClick = e.onClick) {
                    Box(Modifier.size(20.dp).clip(CircleShape).background(Color(e.color)).border(1.dp, sty.inkMuted, CircleShape))
                }
            }
            RailEntry.Gap -> Box(if (vertical) Modifier.height(28.dp) else Modifier.width(28.dp))
            RailEntry.Sep -> Box(Modifier.padding(6.dp).background(sty.border).let { if (vertical) it.width(28.dp).height(1.dp) else it.width(1.dp).height(20.dp) })
        }
    }
    val hairline = if (vertical) Modifier.width(1.dp).fillMaxHeight() else Modifier.height(1.dp).fillMaxWidth()
    val align = when (side) { RailSide.LEFT -> Alignment.CenterEnd; RailSide.RIGHT -> Alignment.CenterStart; RailSide.TOP -> Alignment.BottomCenter; RailSide.BOTTOM -> Alignment.TopCenter }
    Box(modifier.background(sty.surface), contentAlignment = Alignment.Center) {
        if (vertical) Column(Modifier.padding(8.dp).verticalScroll(rememberScrollState()), horizontalAlignment = Alignment.CenterHorizontally) { body() }
        else Row(Modifier.padding(horizontal = 8.dp, vertical = 1.dp).horizontalScroll(rememberScrollState()), verticalAlignment = Alignment.CenterVertically) { body() }
        Box(Modifier.align(align).then(hairline).background(sty.border))
    }
}

/** The bar over the page: back to the library, the note's name, and the buttons that are planned but not built. */
@Composable
fun NoteHeader(title: String, subtitle: String, onBack: () -> Unit, onFull: () -> Unit, onMenu: () -> Unit, onAdd: () -> Unit, coverActions: (@Composable androidx.compose.foundation.layout.RowScope.() -> Unit)? = null, modifier: Modifier = Modifier,
    status: String? = null, convertWhyNot: String? = null, onConvert: () -> Unit = {}, onConvertBlocked: (String) -> Unit = {}, onRename: (() -> Unit)? = null) {
    val sty = LocalSty.current
    // A phone has room for the name, Add, Convert now and the menu: the conversion's status takes the subtitle's line, Full screen
    // moves into the menu, and the lock that is not built yet is left out.
    val phone = isPhone()
    Column(modifier.background(sty.surface)) {
        Row(Modifier.fillMaxWidth().height(48.dp).padding(horizontal = if (phone) 4.dp else 12.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(if (phone) 4.dp else 8.dp)) {
            IconBtn("Back to the Tabularium", Icons24.BACK, onClick = onBack)
            Column(Modifier.weight(1f).then(if (onRename == null) Modifier else Modifier.clickable(remember { androidx.compose.foundation.interaction.MutableInteractionSource() }, null, onClickLabel = "Rename the note", onClick = onRename))) {
                Text(title, color = sty.ink, fontFamily = DisplayFont, fontSize = 17.sp, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
                val under = if (phone && status != null && coverActions == null) status else subtitle
                if (under.isNotEmpty()) Text(under, color = sty.inkMuted, fontSize = 12.sp, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
            }
            if (coverActions != null) coverActions() else {
            if (status != null && !phone) Text(status, color = sty.inkMuted, fontSize = 12.sp, fontWeight = FontWeight.Medium)
            Box(Modifier.tourTarget("ink.add")) { IconBtn("Add an image or a photo", Icons24.PLUS, onClick = onAdd) }
            if (!phone) IconBtn("Full screen", Icons24.FULL, onClick = onFull)
            // The one honey button of the screen. When it cannot be used it says why (a tap shows the reason too).
            Box(
                Modifier.height(StySize.touch).tourTarget("ink.convert").alpha(if (convertWhyNot == null) 1f else 0.4f).clip(StyShapes.Md).background(sty.honey)
                    .clickable(role = Role.Button, onClick = { if (convertWhyNot == null) onConvert() else onConvertBlocked(convertWhyNot) })
                    .semantics { contentDescription = if (convertWhyNot == null) "Convert now" else "Convert now, not available: $convertWhyNot"; if (convertWhyNot != null) disabled() }
                    .padding(horizontal = 16.dp),
                contentAlignment = Alignment.Center,
            ) { Text("Convert now", color = sty.onHoney, fontSize = 14.sp, fontWeight = FontWeight.Medium) }
            }
            IconBtn("Note menu", Icons24.MORE, onClick = onMenu)
        }
        Box(Modifier.fillMaxWidth().height(1.dp).background(sty.border))
    }
}

/** "The reader is converting this notebook": a small card under the header with the progress and Cancel. Drawing stays possible; it takes input only inside itself. */
@Composable
fun ConvertBar(c: Conversion, canCancel: Boolean, onCancel: () -> Unit, modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    Surface(modifier.widthIn(max = 520.dp).styDepth(Depth.Card, StyShapes.Md), shape = StyShapes.Md, color = sty.surface, border = BorderStroke(1.dp, sty.edge)) {
        Row(Modifier.padding(start = StySize.space4, end = StySize.space2, top = StySize.space2, bottom = StySize.space2), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(ConvertState.barTitle(), color = sty.ink, fontSize = 14.sp, fontWeight = FontWeight.Medium)
                androidx.compose.material3.LinearProgressIndicator(
                    progress = { ConvertState.barFraction(c) }, color = sty.honey, trackColor = sty.border,
                    modifier = Modifier.fillMaxWidth().padding(vertical = StySize.space2).semantics { contentDescription = "Converting: ${ConvertState.barCount(c)}" },
                )
                Text(ConvertState.barCount(c), color = sty.inkMuted, fontSize = 12.sp)
            }
            TextButton(onCancel, enabled = canCancel) { Text("Cancel", color = sty.ink, fontSize = 14.sp) }
        }
    }
}

/** One page on the map of the grid. */
class MapCell(val col: Int, val row: Int, val landscape: Boolean)

/** Previous page, a little map of where the pages sit on the grid (the page in view is lit; tap one to go there), next page, and all pages. */
@Composable
fun PageBar(cells: List<MapCell>, current: Int, onPick: (Int) -> Unit, onPrev: () -> Unit, onNext: () -> Unit, onAll: () -> Unit, modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    val minC = cells.minOf { it.col }; val minR = cells.minOf { it.row }
    val cols = cells.maxOf { it.col } - minC + 1; val rows = cells.maxOf { it.row } - minR + 1
    val slot = 28.dp
    val k = minOf(1f, 36.dp / (slot * rows), (if (isPhone()) 120.dp else 240.dp) / (slot * cols)) // a phone has room for half the map beside the buttons
    Row(modifier.fillMaxWidth().height(44.dp).background(sty.bg).pointerInput(Unit) {}, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.Center) {
        IconBtn("Previous page", Icons24.BACK, enabled = current > 0, onClick = onPrev)
        Canvas(
            Modifier.padding(horizontal = 12.dp).size(slot * cols * k, slot * rows * k).semantics { contentDescription = "Pages on the grid, ${cells.size} pages" }
                .pointerInput(cells) {
                    detectTapGestures { at ->
                        val s = size.width / cols.toFloat()
                        val c = (at.x / s).toInt() + minC; val r = (at.y / (size.height / rows.toFloat())).toInt() + minR
                        cells.indexOfFirst { it.col == c && it.row == r }.takeIf { it >= 0 }?.let(onPick)
                    }
                },
        ) {
            val sw = size.width / cols; val sh = size.height / rows
            for ((i, c) in cells.withIndex()) {
                val w = (if (c.landscape) 0.9f else 0.68f) * sw; val h = (if (c.landscape) 0.68f else 0.9f) * sh
                val x = (c.col - minC) * sw + (sw - w) / 2; val y = (c.row - minR) * sh + (sh - h) / 2
                val r = androidx.compose.ui.geometry.CornerRadius(3f, 3f)
                drawRoundRect(if (i == current) sty.honey else sty.surface, Offset(x, y), androidx.compose.ui.geometry.Size(w, h), r)
                drawRoundRect(if (i == current) sty.honeyText else sty.borderStrong, Offset(x, y), androidx.compose.ui.geometry.Size(w, h), r, style = Stroke(2f))
            }
        }
        IconBtn("Next page", Icons24.NEXT, enabled = current < cells.size - 1, onClick = onNext)
        IconBtn("All pages", Icons24.GRID, onClick = onAll)
    }
}

/**
 * The converted text under the page ([text], read from the note's Markdown; a placeholder when there is none). It has three heights ([SheetHeight]):
 * drag its bar, or step through them with the arrow. A "Highlights" button (shown only when the note has some) swaps the text for the list of the note's
 * PDF highlights; tapping a row goes to its page. A "Note" button opens the sheet tall on what the web shows in its side panel: the note's sticky notes
 * and to-dos ([cards]), the related notes the atrium's AI found ([related]), its versions, then the AI switches ([ai]).
 */
@Composable
fun ConvertedSheet(height: SheetHeight, onHeight: (SheetHeight) -> Unit, highlights: List<HighlightRow>, modifier: Modifier = Modifier, text: String? = null, ended: Boolean = false, related: RelatedUi? = null, onOpenRelated: (RelatedRow) -> Unit = {}, onDismissRelated: (RelatedRow) -> Unit = {}, ai: AiFlagsController? = null, versions: VersionsController? = null, cards: CardStore? = null, cardsKey: Any? = null, onNotice: (String) -> Unit = {}, onTuck: (() -> Unit)? = null, onGo: (HighlightRow) -> Unit) {
    val sty = LocalSty.current
    var list by remember { mutableStateOf(0) } // 0: the converted text, 1: the highlights, 2: the note (sticky notes and to-dos, related notes, versions, AI switches)
    val rel = related?.takeIf { it !is RelatedUi.None }
    val paired = SyncCore.current?.status?.paired == true
    val showAi = ai != null && ai.supported && paired
    val showVersions = versions != null && versions.supported && paired
    val listing = list == 1 && highlights.isNotEmpty()
    val hasNote = cards != null || rel != null || showAi || showVersions
    val noting = list == 2 && hasNote
    val open = height != SheetHeight.CLOSED
    val screenDp = androidx.compose.ui.platform.LocalConfiguration.current.screenHeightDp.toFloat()
    val density = androidx.compose.ui.platform.LocalDensity.current.density
    var dragDp by remember { mutableStateOf<Float?>(null) } // the height while the bar is being dragged
    val moved = remember { androidx.compose.animation.core.Animatable(SheetState.dp(height, screenDp)) } // glides to each new height
    LaunchedEffect(height, screenDp) { moved.animateTo(SheetState.dp(height, screenDp), androidx.compose.animation.core.spring(dampingRatio = 1f, stiffness = androidx.compose.animation.core.Spring.StiffnessMediumLow)) }
    val shownDp = dragDp ?: moved.value
    val drag = androidx.compose.foundation.gestures.rememberDraggableState { px ->
        dragDp = ((dragDp ?: SheetState.dp(height, screenDp)) - px / density).coerceIn(SheetState.CLOSED_DP, SheetState.dp(SheetHeight.TALL, screenDp))
    }
    fun show(view: Int, tall: Boolean = false) {
        list = view
        if (tall) onHeight(SheetHeight.TALL) else if (!open) onHeight(SheetHeight.HALF)
    }
    Surface(
        modifier.fillMaxWidth().height(shownDp.dp).styDepth(Depth.Card, SheetShape), shape = SheetShape,
        color = sty.surface, border = BorderStroke(1.dp, sty.edge),
    ) {
        Column(Modifier.padding(start = 28.dp, end = 12.dp)) {
            Column(
                Modifier.fillMaxWidth().draggable(drag, androidx.compose.foundation.gestures.Orientation.Vertical, onDragStopped = { v ->
                    val at = dragDp ?: moved.value
                    moved.snapTo(at) // the glide starts where the finger let go
                    dragDp = null
                    onHeight(SheetState.settle(at, -v / density, screenDp))
                }),
            ) {
                // The grab handle: a short bar that says the sheet can be pulled.
                Box(Modifier.align(Alignment.CenterHorizontally).padding(top = 4.dp).size(width = 36.dp, height = 4.dp).clip(CircleShape).background(sty.borderStrong))
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text(if (noting) "Note" else if (listing) "Highlights" else "Converted text", color = sty.ink, fontSize = 14.sp, fontWeight = FontWeight.SemiBold,
                        modifier = Modifier.weight(1f).clickable(enabled = !open) { onHeight(SheetHeight.HALF) })
                    if (highlights.isNotEmpty()) OutlinedButton({ if (listing) list = 0 else show(1) }) {
                        SteadyText(if (listing) "Converted text" else "Highlights (${highlights.size})", listOf("Converted text", "Highlights (${highlights.size})"), sty.ink, 14.sp)
                    }
                    if (hasNote) OutlinedButton({ if (noting) list = 0 else { ai?.load(); versions?.load(); show(2, tall = true) } }) {
                        SteadyText(if (noting) "Converted text" else "Note", listOf("Converted text", "Note"), sty.ink, 14.sp)
                    }
                    // Always points down: open, it folds the sheet to its bar; folded, it tucks the bar away, leaving one arrow.
                    IconBtn(if (open) "Fold converted text" else "Hide this bar", onClick = { if (open) onHeight(SheetHeight.CLOSED) else onTuck?.invoke() }) {
                        Box(Modifier.rotate(180f)) { SvgIcon(Icons24.UP, sty.ink) }
                    }
                }
            }
            if (!open && dragDp == null && !moved.isRunning) return@Column
            if (noting && versions?.reading != null) Column(Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState())) { VersionView(versions, onNotice) }
            else if (noting) Column(Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState())) {
                if (cards != null) {
                    NoteHeading("Sticky notes and to-dos")
                    NoteCardsSection(cards, cardsKey ?: cards, heading = "")
                }
                if (rel != null) {
                    NoteHeading(RelatedState.buttonLabel(rel) ?: "Related")
                    RelatedSection(rel, onOpenRelated, onDismissRelated)
                }
                if (showVersions) {
                    NoteHeading(VersionsState.HEADING)
                    VersionsSection(versions!!)
                }
                if (showAi) {
                    NoteHeading("AI")
                    AiFlagsPanel(ai!!)
                }
            } else if (listing) androidx.compose.foundation.lazy.LazyColumn(Modifier.fillMaxWidth()) {
                items(highlights.size) { i ->
                    val h = highlights[i]
                    Row(Modifier.fillMaxWidth().clickable { onGo(h) }.padding(vertical = 6.dp), verticalAlignment = Alignment.Top) {
                        Box(Modifier.padding(top = 4.dp).size(12.dp).background(Color(h.color).copy(alpha = 1f), CircleShape))
                        Text("Page ${h.number}", Modifier.padding(horizontal = 10.dp).width(64.dp), color = sty.inkMuted, fontSize = 13.sp)
                        Text(h.text, Modifier.weight(1f), color = sty.ink, style = MaterialTheme.typography.bodyMedium)
                    }
                }
            } else Column(Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState()).padding(top = 4.dp)) {
                if (ended) Text(ConvertState.CLOSE_TO_BRING_IN, Modifier.padding(bottom = 8.dp), color = sty.honeyText, fontSize = 13.sp, fontWeight = FontWeight.Medium)
                Text(text ?: ConvertState.NO_TEXT, color = if (text == null) sty.inkMuted else sty.ink, style = MaterialTheme.typography.bodyMedium)
            }
        }
    }
}

/** The title of a part of the sheet's note view, in line with its rows. */
@Composable
private fun NoteHeading(text: String) = Text(text, Modifier.padding(top = 12.dp, bottom = 2.dp), color = LocalSty.current.inkMuted, fontSize = 12.sp, fontWeight = FontWeight.Medium)

/** The header buttons of the cover editor: save the design, full screen, Done (the one honey button) and the page settings. */
@Composable
fun androidx.compose.foundation.layout.RowScope.CoverHeaderActions(onTemplate: () -> Unit, onFull: () -> Unit, onDone: () -> Unit) {
    OutlinedButton(onTemplate) { Text("Save as template") }
    if (!isPhone()) IconBtn("Full screen", Icons24.FULL, onClick = onFull) // on a phone it is in the menu
    Button(onDone) { Text("Done") }
}

/** The note sheet's shape: rounded at the top only, since it rises from the bottom edge. */
private val SheetShape = RoundedCornerShape(topStart = 16.dp, topEnd = 16.dp)

/**
 * Hold the tool bar and drag it to another edge (as Samsung Notes): [onStart] once the hold is long enough, [onMove] with
 * the finger in the window's root, [onEnd] where it was let go (null if the gesture was taken away). Watched on the way in,
 * so the bar's own buttons still take an ordinary tap; once the hold starts a drag, the buttons get nothing.
 */
fun Modifier.railDrag(onStart: (androidx.compose.ui.geometry.Offset) -> Unit, onMove: (androidx.compose.ui.geometry.Offset) -> Unit, onEnd: (androidx.compose.ui.geometry.Offset?) -> Unit): Modifier {
    var origin = androidx.compose.ui.geometry.Offset.Zero
    return this
        .onGloballyPositioned { origin = it.boundsInRoot().topLeft }
        .pointerInput(Unit) {
            awaitEachGesture {
                val down = awaitFirstDown(requireUnconsumed = false, pass = androidx.compose.ui.input.pointer.PointerEventPass.Initial)
                // Let go or moved off before the hold is long enough: an ordinary tap or scroll, left to the bar.
                val early = withTimeoutOrNull(viewConfiguration.longPressTimeoutMillis) {
                    var over = false
                    while (!over) {
                        val e = awaitPointerEvent(androidx.compose.ui.input.pointer.PointerEventPass.Initial)
                        val c = e.changes.firstOrNull { it.id == down.id }
                        over = c == null || !c.pressed || (c.position - down.position).getDistance() > viewConfiguration.touchSlop
                    }
                    true
                }
                if (early != null) return@awaitEachGesture
                var last = origin + down.position
                onStart(last)
                while (true) {
                    val e = awaitPointerEvent(androidx.compose.ui.input.pointer.PointerEventPass.Initial)
                    val c = e.changes.firstOrNull { it.id == down.id }
                    if (c == null) { onEnd(null); break }
                    c.consume()
                    if (!c.pressed) { onEnd(last); break }
                    last = origin + c.position
                    onMove(last)
                }
            }
        }
}

/** The edge nearest [at] inside [box]: a phone's bar goes only to the top or the bottom. */
fun nearestRailEdge(at: androidx.compose.ui.geometry.Offset, box: androidx.compose.ui.geometry.Rect, phone: Boolean): RailSide {
    if (phone) return if (at.y < box.center.y) RailSide.TOP else RailSide.BOTTOM
    val d = listOf(RailSide.LEFT to at.x - box.left, RailSide.RIGHT to box.right - at.x, RailSide.TOP to at.y - box.top, RailSide.BOTTOM to box.bottom - at.y)
    return d.minBy { it.second }.first
}

/** While the bar is dragged: each edge it can go to, the nearest one lit in honey, and a small bar under the finger. */
@Composable
fun RailDropHints(at: androidx.compose.ui.geometry.Offset, box: androidx.compose.ui.geometry.Rect, phone: Boolean) {
    val sty = LocalSty.current
    val target = nearestRailEdge(at, box, phone)
    androidx.compose.foundation.Canvas(Modifier.fillMaxSize()) {
        val local = at - box.topLeft
        val t = 56.dp.toPx(); val r = androidx.compose.ui.geometry.CornerRadius(12.dp.toPx()); val inset = 6.dp.toPx()
        val edges = if (phone) listOf(RailSide.TOP, RailSide.BOTTOM) else RailSide.entries
        for (e in edges) {
            val rect = when (e) {
                RailSide.LEFT -> androidx.compose.ui.geometry.Rect(inset, inset, inset + t, size.height - inset)
                RailSide.RIGHT -> androidx.compose.ui.geometry.Rect(size.width - inset - t, inset, size.width - inset, size.height - inset)
                RailSide.TOP -> androidx.compose.ui.geometry.Rect(inset, inset, size.width - inset, inset + t)
                RailSide.BOTTOM -> androidx.compose.ui.geometry.Rect(inset, size.height - inset - t, size.width - inset, size.height - inset)
            }
            val on = e == target
            drawRoundRect(if (on) sty.honey.copy(alpha = 0.28f) else sty.ink.copy(alpha = 0.06f), rect.topLeft, rect.size, r)
            drawRoundRect(if (on) sty.honey else sty.borderStrong, rect.topLeft, rect.size, r, style = androidx.compose.ui.graphics.drawscope.Stroke(if (on) 2.dp.toPx() else 1.dp.toPx()))
        }
        val w = 120.dp.toPx(); val h = 36.dp.toPx()
        drawRoundRect(sty.surface, androidx.compose.ui.geometry.Offset(local.x - w / 2, local.y - h / 2), androidx.compose.ui.geometry.Size(w, h), androidx.compose.ui.geometry.CornerRadius(h / 2))
        drawRoundRect(sty.honey, androidx.compose.ui.geometry.Offset(local.x - w / 2, local.y - h / 2), androidx.compose.ui.geometry.Size(w, h), androidx.compose.ui.geometry.CornerRadius(h / 2), style = androidx.compose.ui.graphics.drawscope.Stroke(2.dp.toPx()))
    }
}
