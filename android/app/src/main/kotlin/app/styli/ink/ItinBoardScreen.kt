package app.styli.ink

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Checkbox
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshots.SnapshotStateList
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlin.math.roundToInt

// The board of a path on the tablet (its Arrange view), drawn as the web draws it (views/itinboard.js): the stops on a
// track, in path order, and the cards placed around them. Every change edits [board] and calls save(), which saves the
// whole path through the shared core. The rules (places, ties, parts of notes) are in ItinBoardModel.kt.

private const val PAD = 48 // room around everything, in dp
private const val STOP_W = 200 // keep in step with the web's STOP_W
private const val STOP_H = 72 // where a tie meets a stop: the middle of its title bar
private const val CARD_W = 240 // keep in step with the web's CARD_W

/** Everything a card needs from the path it is on. */
private class BoardCtx(
    val pathFile: String, val stops: List<SyncCore.PathEntry>, val local: Map<String, NoteFile>, val locked: Boolean,
    val onOpen: (NoteFile) -> Unit, val update: (String, (BoardCard) -> BoardCard) -> Unit,
) {
    val stopIds = stops.map { it.id }
    /** The note on this tablet that [n] links to, or null. */
    fun fileOf(n: BoardNote): NoteFile? = if (n.state != "here") null else itinTarget(pathFile, n.path)?.let { local[it] }
}

@Composable
internal fun ItinBoardView(
    pathId: String, pathFile: String, stops: List<SyncCore.PathEntry>, board: SnapshotStateList<BoardCard>,
    local: Map<String, NoteFile>, locked: Boolean, hereNote: String,
    onOpenStop: (SyncCore.PathEntry, NoteFile) -> Unit, onOpen: (NoteFile) -> Unit, save: () -> Unit,
    // The ending and the quizzes: onQuiz(i) quizzes at stop i, or on the whole path with null; onShowEnding goes to Read.
    ending: PathEnding? = null, onQuiz: (Int?) -> Unit = {}, lastScore: (String) -> QuizScore? = { null }, onShowEnding: () -> Unit = {},
) {
    val sty = LocalSty.current
    val density = LocalDensity.current
    val h = rememberScrollState()
    val v = rememberScrollState()
    var viewW by remember { mutableStateOf(0) }
    var drag by remember { mutableStateOf<Pair<String, Offset>?>(null) } // a card being dragged, and how far, in dp
    var deleted by remember { mutableStateOf<Pair<Int, BoardCard>?>(null) }
    LaunchedEffect(deleted) { if (deleted != null) { delay(8000); deleted = null } }

    val ctx = BoardCtx(pathFile, stops, local, locked, onOpen) { id, change ->
        val i = board.indexOfFirst { it.id == id }
        if (i >= 0) { board[i] = change(board[i]); save() }
    }
    val places = board.map { c ->
        val p = ItinBoard.cardPlace(c, ctx.stopIds)
        val d = drag?.takeIf { it.first == c.id }?.second ?: Offset.Zero
        Offset(p.x + d.x, p.y + d.y)
    }
    // Board places can be negative (a card left of or above the first stop), so everything is shifted onto the canvas.
    val minX = minOf(0f, places.minOfOrNull { it.x } ?: 0f)
    val minY = minOf(0f, places.minOfOrNull { it.y } ?: 0f)
    val shift = Offset(PAD - minX, PAD - minY)
    val lastStop = ItinBoard.stopPlace(stops.size).x + STOP_W // Finis sits after the last stop
    val w = shift.x + maxOf(lastStop.toFloat(), places.maxOfOrNull { it.x + CARD_W } ?: 0f) + 600
    val ht = shift.y + maxOf(STOP_H * 3f, places.maxOfOrNull { it.y + 320 } ?: 0f) + 400

    fun add(kind: String) {
        // Tied to the stop nearest the middle of what is on screen, under it, as on the web.
        val mid = (h.value + viewW / 2f) / density.density - shift.x
        val s = if (stops.isEmpty()) -1 else ((mid - STOP_W / 2f) / ItinBoard.STOP_STEP).roundToInt().coerceIn(0, stops.size - 1)
        val on = if (s >= 0) stops[s].id else ""
        val below = board.count { it.on == on }
        val card = if (on.isNotEmpty()) BoardCard(ItinBoard.newCardId(), kind, on, 0, 140 + below * 32)
        else BoardCard(ItinBoard.newCardId(), kind, "", mid.roundToInt(), 140 + below * 32)
        board.add(card); save()
    }

    Column(Modifier.fillMaxSize()) {
        if (!locked) Row(
            Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(vertical = StySize.space2),
            horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalAlignment = Alignment.CenterVertically,
        ) {
            ItinBoard.KINDS.forEach { (kind, label) ->
                OutlinedButton({ add(kind) }) { Text(addLabel(label)) }
            }
            deleted?.let { (i, card) ->
                Text("Card deleted.", Modifier.padding(start = StySize.space3), color = sty.inkMuted)
                TextButton({ board.add(minOf(i, board.size), card); save(); deleted = null }) { Text("Undo") }
            }
        }
        if (stops.isEmpty()) Text("Add notes to the path in Read to put stops on the board.", Modifier.padding(vertical = StySize.space2), color = sty.inkMuted)
        // The board is honey wax in a wooden frame, like the logo's tablet (decided 2026-12-11), as the web's .itin-board.
        Box(
            Modifier.fillMaxWidth().weight(1f).clip(StyShapes.Lg).background(sty.boardFrame).padding(10.dp).waxGroove(sty, 10.dp)
                .onSizeChanged { viewW = it.width }.horizontalScroll(h).verticalScroll(v),
        ) {
            Box(Modifier.size(w.dp, ht.dp)) {
                // The track scored into the wax behind the stops (a shaded groove with a light lower edge), and a dashed
                // groove from each tied card to its stop.
                Canvas(Modifier.fillMaxSize()) {
                    val k = density.density
                    if (stops.isNotEmpty()) { // on to Finis
                        val y = (shift.y + STOP_H / 2f) * k
                        val x0 = (shift.x + STOP_W / 2f) * k
                        val x1 = (shift.x + ItinBoard.stopPlace(stops.size).x + STOP_W / 2f) * k
                        drawLine(sty.boardGrooveLight, Offset(x0, y + 1.5f * k), Offset(x1, y + 1.5f * k), 2f * k, StrokeCap.Round)
                        drawLine(sty.boardGroove, Offset(x0, y), Offset(x1, y), 3f * k, StrokeCap.Round)
                    }
                    board.forEachIndexed { i, c ->
                        val s = if (c.on.isEmpty()) -1 else ctx.stopIds.indexOf(c.on)
                        if (s < 0) return@forEachIndexed
                        val from = Offset((shift.x + ItinBoard.stopPlace(s).x + STOP_W / 2f) * k, (shift.y + STOP_H / 2f) * k)
                        val to = Offset((shift.x + places[i].x + CARD_W / 2f) * k, (shift.y + places[i].y) * k)
                        drawLine(sty.boardGroove, from, to, 1.5f * k, pathEffect = PathEffect.dashPathEffect(floatArrayOf(4f * k, 4f * k)))
                    }
                }
                stops.forEachIndexed { i, e ->
                    val at = ItinBoard.stopPlace(i)
                    val canQuiz = ItinQuiz.quizNotes(stops, i).second.isNotEmpty()
                    StopBox(
                        e, i, ctx, e.id == hereNote, Modifier.offset((shift.x + at.x).dp, (shift.y + at.y).dp),
                        onQuiz = if (canQuiz) ({ onQuiz(i) }) else null, last = if (canQuiz) lastScore(e.id) else null,
                    ) { f -> onOpenStop(e, f) }
                }
                if (stops.isNotEmpty()) {
                    val at = ItinBoard.stopPlace(stops.size)
                    FinisBox(
                        ending, ItinQuiz.endingNotes(stops).isNotEmpty(), lastScore(ItinQuiz.END),
                        Modifier.offset((shift.x + at.x).dp, (shift.y + at.y).dp), { onQuiz(null) }, onShowEnding,
                    )
                }
                board.forEachIndexed { i, c ->
                    val at = places[i]
                    androidx.compose.runtime.key(c.id) {
                        CardBox(
                            c, ctx,
                            Modifier.offset((shift.x + at.x).dp, (shift.y + at.y).dp).zIndex(if (drag?.first == c.id) 1f else 0f),
                            onDrag = { d -> drag = c.id to ((drag?.takeIf { it.first == c.id }?.second ?: Offset.Zero) + d / density.density) },
                            onDragEnd = {
                                // Where it was let go: its saved place plus how far it was dragged, read now (the last
                                // move may not have been drawn yet).
                                val moved = drag?.takeIf { it.first == c.id }?.second ?: Offset.Zero
                                drag = null
                                val now = board.indexOfFirst { it.id == c.id }
                                if (now >= 0) {
                                    val from = ItinBoard.cardPlace(board[now], ctx.stopIds)
                                    val to = ItinBoard.Place((from.x + moved.x).roundToInt(), (from.y + moved.y).roundToInt())
                                    board[now] = ItinBoard.placeCard(board[now], to, ctx.stopIds); save()
                                }
                            },
                            onDelete = {
                                val now = board.indexOfFirst { it.id == c.id }
                                if (now >= 0) { deleted = now to board.removeAt(now); save() }
                            },
                        )
                    }
                }
            }
        }
    }
}

/** "Add a sticky note", "Add an overview". */
internal fun addLabel(label: String): String {
    val word = label.replaceFirstChar { it.lowercase() }
    return (if (word.first() in "aeiou") "Add an " else "Add a ") + word
}

/** A stop pressed into the wax: its number in Roman numerals and its title, which opens the note when it is here, a
 *  handwritten note's cover, and where this tablet is. */
@Composable
private fun StopBox(
    e: SyncCore.PathEntry, i: Int, ctx: BoardCtx, here: Boolean, modifier: Modifier,
    onQuiz: (() -> Unit)? = null, last: QuizScore? = null, open: (NoteFile) -> Unit,
) {
    val sty = LocalSty.current
    val file = if (e.state == "here") itinTarget(ctx.pathFile, e.path)?.let { ctx.local[it] } else null
    Column(
        modifier.width(STOP_W.dp).clip(StyShapes.Lg).waxGroove(sty, 4.dp)
            .then(if (here) Modifier.border(2.dp, sty.boardLink, StyShapes.Lg) else Modifier).padding(StySize.space3),
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        // A screen reader hears "Stop 3", not "I I I".
        Text(
            ItinBoard.roman(i + 1), Modifier.semantics { contentDescription = "Stop ${i + 1}" },
            color = sty.ink, fontFamily = DisplayFont, fontSize = 24.sp, lineHeight = 28.sp,
        )
        Text(
            e.title, if (file != null) Modifier.clickable { open(file) } else Modifier,
            color = if (file != null) sty.boardLink else sty.ink, maxLines = 2, overflow = TextOverflow.Ellipsis,
            textAlign = TextAlign.Center, style = MaterialTheme.typography.titleSmall,
        )
        if (here) BoardChip("You are here", sty.boardLink, sty.surface)
        stateText(e.state)?.let { BoardChip(it, if (e.state == "missing") sty.danger else sty.inkMuted, sty.surface) }
        if (file != null && file.kind != FileKind.MARKDOWN) Cover(file, (STOP_W - 24).dp, 120.dp, Modifier)
        if (onQuiz != null) TextButton(onQuiz) { Text("Quiz me", color = sty.boardLink) }
        last?.let { Text(ItinQuiz.scoreText(it), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall) }
    }
}

/** Finis, the path's end, after the last stop: the start of the ending, if there is one, and a quiz on the whole path. */
@Composable
private fun FinisBox(ending: PathEnding?, canQuiz: Boolean, last: QuizScore?, modifier: Modifier, onQuiz: () -> Unit, onShowEnding: () -> Unit) {
    val sty = LocalSty.current
    val first = ending?.text?.lines()?.firstOrNull { it.isNotBlank() }.orEmpty()
    Column(
        modifier.width(STOP_W.dp).clip(StyShapes.Lg).waxGroove(sty, 4.dp).padding(StySize.space3),
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Text("Finis", color = sty.ink, fontFamily = DisplayFont, fontSize = 20.sp, lineHeight = 28.sp)
        Text(
            first.ifEmpty { "No ending yet" }, color = sty.inkMuted, maxLines = 3, overflow = TextOverflow.Ellipsis,
            textAlign = TextAlign.Center, style = MaterialTheme.typography.bodySmall,
        )
        TextButton(onShowEnding) { Text(if (first.isEmpty()) "Write the ending" else "Read the ending", color = sty.boardLink) }
        if (canQuiz) TextButton(onQuiz) { Text("Quiz me", color = sty.boardLink) }
        last?.let { Text(ItinQuiz.scoreText(it), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall) }
    }
}

/** What a note's state says, as the web's stateText; null for a note that is here. */
private fun stateText(state: String): String? = when (state) {
    "not_here" -> "Not on this tablet"
    "trash" -> "In the trash"
    "missing" -> "Not found"
    else -> null
}

/** Wax with a groove's shade along its top, fading over [depth], and a light line along its bottom: pressed in. */
private fun Modifier.waxGroove(sty: StyColors, depth: androidx.compose.ui.unit.Dp): Modifier = drawBehind {
    drawRect(sty.boardWax)
    drawRect(Brush.verticalGradient(listOf(sty.boardGroove, Color.Transparent), endY = depth.toPx()), size = Size(size.width, depth.toPx()))
    drawRect(sty.boardGrooveLight, Offset(0f, size.height - 1.dp.toPx()), Size(size.width, 1.dp.toPx()))
}

@Composable
private fun BoardChip(text: String, color: Color, background: Color = LocalSty.current.honeyTint) {
    Text(
        text, Modifier.clip(StyShapes.Badge).background(background).padding(horizontal = StySize.space2, vertical = 2.dp),
        color = color, style = MaterialTheme.typography.labelMedium,
    )
}

/** One card: a handle to move it, its kind, the stop it is tied to, its body and a delete button. */
@Composable
private fun CardBox(card: BoardCard, ctx: BoardCtx, modifier: Modifier, onDrag: (Offset) -> Unit, onDragEnd: () -> Unit, onDelete: () -> Unit) {
    val sty = LocalSty.current
    val label = ItinBoard.KINDS[card.kind] ?: "Card"
    // The drag handler below lives as long as the card, so it reads the newest callbacks through these: the first ones
    // would save the place the card had before the drag, and it would jump back when let go.
    val dragNow by rememberUpdatedState(onDrag)
    val dragEndNow by rememberUpdatedState(onDragEnd)
    Column(
        modifier.width(CARD_W.dp).styDepth(Depth.Raised, StyShapes.Lg).clip(StyShapes.Lg)
            .background(if (card.kind == "sticky") sty.honeyTint.compositeOver(sty.surface) else sty.surface)
            .border(1.dp, sty.border, StyShapes.Lg).padding(StySize.space3),
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(
                Modifier.size(32.dp).semantics { contentDescription = "Move this ${label.lowercase()}" }
                    .then(if (ctx.locked) Modifier else Modifier.pointerInput(card.id) {
                        detectDragGestures(onDragEnd = { dragEndNow() }, onDragCancel = { dragEndNow() }) { change, d -> change.consume(); dragNow(d) }
                    }),
                contentAlignment = Alignment.Center,
            ) { StyIcon(Ic.GRIP, sty.inkMuted, 18.dp) }
            Text(label, Modifier.weight(1f), color = sty.inkMuted, style = MaterialTheme.typography.labelLarge)
            if (!ctx.locked) IconBtn("Delete this ${label.lowercase()}", Icons24.CLOSE, onClick = onDelete)
        }
        TieChoice(card, ctx)
        when (card.kind) {
            "sticky" -> StickyBody(card, ctx)
            "todo" -> TodoBody(card, ctx)
            "group" -> GroupBody(card, ctx)
            "piece" -> PieceBody(card, ctx)
            "overview" -> OverviewBody(card, ctx)
            else -> Text("A newer version of Styli made this card. It is kept as it is.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        }
    }
}

private fun Color.compositeOver(under: Color): Color = Color(
    red = red * alpha + under.red * (1 - alpha), green = green * alpha + under.green * (1 - alpha),
    blue = blue * alpha + under.blue * (1 - alpha), alpha = 1f,
)

@Composable
private fun TieChoice(card: BoardCard, ctx: BoardCtx) {
    val sty = LocalSty.current
    var open by remember { mutableStateOf(false) }
    val s = if (card.on.isEmpty()) -1 else ctx.stopIds.indexOf(card.on)
    Box {
        TextButton({ open = true }, enabled = !ctx.locked) {
            Text(if (s < 0) "Not tied to a stop" else "Tied to ${s + 1}. ${ctx.stops[s].title}", maxLines = 1, overflow = TextOverflow.Ellipsis, color = sty.honeyText)
        }
        DropdownMenu(open, { open = false }) {
            DropdownMenuItem({ Text("Not tied to a stop") }, { open = false; ctx.update(card.id) { ItinBoard.retie(it, "", ctx.stopIds) } })
            ctx.stops.forEachIndexed { i, e ->
                DropdownMenuItem({ Text("Tied to ${i + 1}. ${e.title}") }, { open = false; ctx.update(card.id) { ItinBoard.retie(it, e.id, ctx.stopIds) } })
            }
        }
    }
}

/** A text box saved when it loses focus; text that would read back as a link or a to-do is refused with [problem]. */
@Composable
private fun CardText(value: String, placeholder: String, ctx: BoardCtx, problem: String, singleLine: Boolean = true, minLines: Int = 1, save: (String) -> Unit) {
    val sty = LocalSty.current
    var text by remember(value) { mutableStateOf(value) }
    var wrong by remember { mutableStateOf(false) }
    OutlinedTextField(
        text, { text = it; wrong = false },
        Modifier.fillMaxWidth().onFocusLost {
            if (text == value) return@onFocusLost
            if (ItinBoard.readsAsMarkup(text)) { wrong = true; return@onFocusLost }
            save(if (singleLine) text.trim() else text)
        },
        readOnly = ctx.locked, singleLine = singleLine, minLines = minLines, isError = wrong,
        placeholder = { Text(placeholder, color = sty.inkMuted) },
        supportingText = if (wrong) { { Text(problem, color = sty.danger) } } else null,
        textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
    )
}

private fun Modifier.onFocusLost(then: () -> Unit): Modifier = this.then(
    Modifier.onFocusChanged { if (!it.isFocused) then() },
)

@Composable
private fun StickyBody(card: BoardCard, ctx: BoardCtx) =
    CardText(card.text, "Sticky note", ctx, "A line here reads like a link or a to-do item. Reword it, or use a to-do list.", singleLine = false, minLines = 3) { t ->
        ctx.update(card.id) { it.copy(text = t) }
    }

@Composable
private fun TodoBody(card: BoardCard, ctx: BoardCtx) {
    val sty = LocalSty.current
    CardText(card.text, "Title", ctx, "This title reads like a link or a to-do item. Reword it.") { t -> ctx.update(card.id) { it.copy(text = t) } }
    card.items.forEachIndexed { n, item ->
        Row(verticalAlignment = Alignment.CenterVertically) {
            Checkbox(item.done, { done -> ctx.update(card.id) { c -> c.copy(items = c.items.mapIndexed { k, x -> if (k == n) x.copy(done = done) else x }) } }, enabled = !ctx.locked)
            Text(item.text, Modifier.weight(1f), color = if (item.done) sty.inkMuted else sty.ink, style = MaterialTheme.typography.bodyMedium)
            if (!ctx.locked) IconBtn("Remove ${item.text}", Icons24.CLOSE, onClick = { ctx.update(card.id) { c -> c.copy(items = c.items.filterIndexed { k, _ -> k != n }) } })
        }
    }
    if (!ctx.locked) {
        var add by remember { mutableStateOf("") }
        OutlinedTextField(
            add, { add = it }, Modifier.fillMaxWidth(), singleLine = true,
            placeholder = { Text("Add an item", color = sty.inkMuted) },
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = {
                val t = add.trim()
                if (t.isNotEmpty() && !ItinBoard.readsAsMarkup(t)) { ctx.update(card.id) { c -> c.copy(items = c.items + BoardItem(false, t)) }; add = "" }
            }),
            textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
        )
    }
}

/** A note's line on a card: its title, which opens the note when it is here, and a remove button. */
@Composable
private fun NoteLine(n: BoardNote, ctx: BoardCtx, onRemove: (() -> Unit)?) {
    val sty = LocalSty.current
    val file = ctx.fileOf(n)
    Row(verticalAlignment = Alignment.CenterVertically) {
        Column(Modifier.weight(1f)) {
            Text(
                n.title, Modifier.then(if (file != null) Modifier.clickable { ctx.onOpen(file) } else Modifier),
                color = if (file != null) sty.honeyText else sty.ink, maxLines = 1, overflow = TextOverflow.Ellipsis,
                style = MaterialTheme.typography.bodyMedium,
            )
            stateText(n.state)?.let { Text(it, color = sty.inkMuted, style = MaterialTheme.typography.bodySmall) }
        }
        if (onRemove != null && !ctx.locked) IconBtn("Take ${n.title} off this card", Icons24.CLOSE, onClick = onRemove)
    }
}

/** "Add a note": search this tablet and the atrium, as the path's own Add does, and give back the note as a card's note. */
@Composable
private fun AddNote(ctx: BoardCtx, label: String, taken: (String) -> Boolean, onPick: (BoardNote) -> Unit) {
    val sty = LocalSty.current
    val scope = rememberCoroutineScope()
    var picking by remember { mutableStateOf(false) }
    var problem by remember { mutableStateOf<String?>(null) }
    TextButton({ picking = true }) { Text(label) }
    problem?.let { Text(it, color = sty.danger, style = MaterialTheme.typography.bodySmall) }
    if (picking) ItinAddDialog(ctx.local.mapValues { it.value.name }, ctx.pathFile, sty, { picking = false }) { e ->
        picking = false
        scope.launch {
            val rel = itinTarget(ctx.pathFile, e.path)
            val here = rel != null && ctx.local.containsKey(rel)
            // A note found on this tablet carries no ID yet; the core has it from its records.
            val id = e.id.ifEmpty { rel?.let { r -> runCatching { withContext(Dispatchers.IO) { SyncCore.current?.noteId(r) } }.getOrNull() }.orEmpty() }
            when {
                id.isEmpty() -> problem = "That note hasn't been seen by sync yet. Try again in a moment."
                taken(id) -> problem = "That note is already on this card."
                else -> { problem = null; onPick(BoardNote(e.title, e.path, id, if (here) "here" else "not_here")) }
            }
        }
    }
}

@Composable
private fun GroupBody(card: BoardCard, ctx: BoardCtx) {
    CardText(card.text, "Name", ctx, "This name reads like a link or a to-do item. Reword it.") { t -> ctx.update(card.id) { it.copy(text = t) } }
    card.notes.forEachIndexed { k, n ->
        NoteLine(n, ctx) { ctx.update(card.id) { c -> c.copy(notes = c.notes.filterIndexed { j, _ -> j != k }) } }
    }
    if (!ctx.locked) AddNote(ctx, "Add a note", { id -> card.notes.any { it.id == id } }) { n -> ctx.update(card.id) { c -> c.copy(notes = c.notes + n) } }
}

// ---- a piece: one part of one note, live ----

@Composable
private fun PieceBody(card: BoardCard, ctx: BoardCtx) {
    val sty = LocalSty.current
    val note = card.notes.firstOrNull()
    if (note == null) {
        Text("Pick a note, then the part of it to show here.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        if (!ctx.locked) AddNote(ctx, "Pick a note", { false }) { n -> ctx.update(card.id) { c -> c.copy(notes = listOf(n)) } }
        return
    }
    val set = { patch: (BoardNote) -> BoardNote -> ctx.update(card.id) { c -> c.copy(notes = listOf(patch(c.notes.first()))) } }
    NoteLine(note, ctx) { ctx.update(card.id) { c -> c.copy(notes = emptyList()) } }
    val file = ctx.fileOf(note)
    if (file == null) {
        Text("This part shows once the note is on this tablet.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        return
    }
    if (file.kind == FileKind.MARKDOWN) HeadingPiece(note, file, ctx, set) else PagePiece(note, file, ctx, set)
}

@Composable
private fun HeadingPiece(note: BoardNote, file: NoteFile, ctx: BoardCtx, set: ((BoardNote) -> BoardNote) -> Unit) {
    val sty = LocalSty.current
    val (kind, chosen) = ItinBoard.piecePart(note.part)
    val heading = if (kind == "heading") chosen else ""
    val headings by produceState<List<Pair<Int, String>>?>(null, note.id, file.modified) {
        value = runCatching { withContext(Dispatchers.IO) { SyncCore.current?.noteHeadings(note.id) } }.getOrNull() ?: emptyList()
    }
    val list = headings ?: return
    if (list.isEmpty()) {
        Text("This note has no headings yet. Add one to show a part of it.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        return
    }
    val gone = heading.isNotEmpty() && list.none { it.second.equals(heading, ignoreCase = true) }
    Choice(
        if (heading.isEmpty()) "Pick a heading" else heading + if (gone) " (gone)" else "", ctx.locked,
        list.distinctBy { it.second.lowercase() }.map { (level, text) -> " ".repeat(maxOf(0, level - 1)) + text to text },
    ) { text -> set { it.copy(part = "heading:$text", area = "") } }
    if (heading.isEmpty()) return
    val section by produceState<Result<String?>?>(null, note.id, heading, file.modified) {
        value = runCatching { withContext(Dispatchers.IO) { SyncCore.current?.noteSection(note.id, heading) } }
    }
    when (val r = section) {
        null -> {}
        else -> r.fold(
            { text ->
                when {
                    text == null -> Text("The heading \"$heading\" isn't in this note anymore. Pick another.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                    text.isBlank() -> Text("Nothing is written under this heading yet.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                    else -> PieceText(text)
                }
            },
            { Text(it.message ?: "This part could not be read.", color = sty.danger, style = MaterialTheme.typography.bodySmall) },
        )
    }
}

/** The part of a typed note, as plain lines, scrolling inside the card so a long section never makes a tall card. */
@Composable
private fun PieceText(md: String) {
    val sty = LocalSty.current
    Column(
        Modifier.fillMaxWidth().heightIn(max = 280.dp).clip(StyShapes.Md).background(sty.bg).border(1.dp, sty.border, StyShapes.Md)
            .verticalScroll(rememberScrollState()).padding(horizontal = StySize.space3, vertical = StySize.space2),
        verticalArrangement = Arrangement.spacedBy(2.dp),
    ) {
        for (l in ItinBoard.pieceLines(md)) when (l.kind) {
            "heading" -> Text(l.text, color = sty.ink, fontWeight = FontWeight.SemiBold, style = MaterialTheme.typography.bodyMedium)
            "bullet" -> Text("• " + l.text, color = sty.ink, style = MaterialTheme.typography.bodyMedium)
            "code" -> Text(l.text, color = sty.ink, fontFamily = FontFamily.Monospace, style = MaterialTheme.typography.bodySmall)
            else -> Text(l.text, color = sty.ink, style = MaterialTheme.typography.bodyMedium)
        }
    }
}

@Composable
private fun PagePiece(note: BoardNote, file: NoteFile, ctx: BoardCtx, set: ((BoardNote) -> BoardNote) -> Unit) {
    val sty = LocalSty.current
    val (kind, chosen) = ItinBoard.piecePart(note.part)
    val name = if (kind == "page") chosen else ""
    val nb = file.notebook
    if (nb == null) {
        Text(if (file.loadError != null) "This notebook could not be read." else "Reading the notebook…", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        return
    }
    val pages = nb.pages.mapNotNull { p -> file.pageNames[p]?.let { it to p } }
    val at = pages.indexOfFirst { it.first == name }
    Choice(
        when { name.isEmpty() -> "Pick a page"; at < 0 -> "A page that is gone"; else -> "Page ${at + 1}" }, ctx.locked,
        pages.mapIndexed { i, (n, _) -> "Page ${i + 1}" to n },
    ) { n -> set { it.copy(part = "page:$n", area = "") } }
    if (name.isEmpty()) return
    if (at < 0) {
        Text("That page isn't in this notebook anymore. Pick another.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        return
    }
    PagePicture(pages[at].second, ItinBoard.parseArea(note.area), ctx.locked) { area -> set { it.copy(area = area) } }
}

/** A page of a notebook, or just the box [area] of it; on the whole page, a drag picks the box to keep. */
@Composable
private fun PagePicture(page: PageModel, area: ItinBoard.Area?, locked: Boolean, setArea: (String) -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val bmp by produceState<ImageBitmap?>(null, page, page.revision) {
        value = try { InkCanvasView(context, Notebook(page)).snapshot(900, 1.5f).asImageBitmap() } catch (_: Exception) { null }
    }
    val pic = bmp
    if (pic == null) { Box(Modifier.fillMaxWidth().aspectRatio(0.75f).background(Color.White).border(1.dp, sty.border)); return }
    if (area != null) {
        Canvas(Modifier.fillMaxWidth().aspectRatio((area.w * pic.width) / (area.h * pic.height)).clip(StyShapes.Md).border(1.dp, sty.border, StyShapes.Md)) {
            drawImage(
                pic, srcOffset = IntOffset((area.x * pic.width).roundToInt(), (area.y * pic.height).roundToInt()),
                srcSize = IntSize((area.w * pic.width).roundToInt().coerceAtLeast(1), (area.h * pic.height).roundToInt().coerceAtLeast(1)),
                dstSize = IntSize(size.width.roundToInt(), size.height.roundToInt()),
            )
        }
        if (!locked) TextButton({ setArea("") }) { Text("Show the whole page") }
        return
    }
    var from by remember { mutableStateOf<Offset?>(null) }
    var to by remember { mutableStateOf<Offset?>(null) }
    var box by remember { mutableStateOf(IntSize.Zero) }
    Box(
        Modifier.fillMaxWidth().aspectRatio(pic.width.toFloat() / pic.height).clip(StyShapes.Md).border(1.dp, sty.border, StyShapes.Md)
            .onSizeChanged { box = it }
            .then(if (locked) Modifier else Modifier.pointerInput(page) {
                detectDragGestures(
                    onDragStart = { from = it; to = it },
                    onDragEnd = {
                        val a = from; val b = to
                        from = null; to = null
                        if (a != null && b != null && box.width > 0) {
                            ItinBoard.areaText(a.x / box.width, a.y / box.height, b.x / box.width, b.y / box.height)?.let(setArea)
                        }
                    },
                    onDragCancel = { from = null; to = null },
                ) { change, d -> change.consume(); to = (to ?: change.position) + d }
            }),
    ) {
        Image(pic, null, Modifier.fillMaxSize(), contentScale = ContentScale.FillBounds)
        val a = from; val b = to
        if (a != null && b != null) Canvas(Modifier.fillMaxSize()) {
            val tl = Offset(minOf(a.x, b.x), minOf(a.y, b.y))
            val sz = Size(kotlin.math.abs(a.x - b.x), kotlin.math.abs(a.y - b.y))
            drawRect(sty.honeyTint, tl, sz)
            drawRect(sty.honey, tl, sz, style = Stroke(2.dp.toPx()))
        }
    }
    if (!locked) Text("Drag over the page to show only part of it.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
}

/** A button that shows [shown] and opens a menu of (label, value) to pick from. */
@Composable
private fun Choice(shown: String, locked: Boolean, options: List<Pair<String, String>>, pick: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box {
        OutlinedButton({ open = true }, enabled = !locked) { Text(shown, maxLines = 1, overflow = TextOverflow.Ellipsis) }
        DropdownMenu(open, { open = false }) {
            options.forEach { (label, value) -> DropdownMenuItem({ Text(label) }, { open = false; pick(value) }) }
        }
    }
}

// ---- an overview: a few lines the reader wrote from the notes it lists ----

@Composable
private fun OverviewBody(card: BoardCard, ctx: BoardCtx) {
    val sty = LocalSty.current
    val scope = rememberCoroutineScope()
    var busy by remember { mutableStateOf(false) }
    var problem by remember { mutableStateOf<String?>(null) }
    val state = ItinBoard.overviewState(card)
    if (state != "empty") Column(
        Modifier.fillMaxWidth().clip(StyShapes.Md).background(sty.bg).padding(horizontal = StySize.space3, vertical = StySize.space2),
        verticalArrangement = Arrangement.spacedBy(StySize.space1),
    ) { card.text.lines().filter { it.isNotBlank() }.forEach { Text(it, color = sty.ink, style = MaterialTheme.typography.bodyMedium) } }
    if (state == "stale") BoardChip("Notes changed since this was written", sty.honeyText)
    Text(if (card.notes.isEmpty()) "Add the notes to sum up." else "Written from", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
    card.notes.forEachIndexed { k, n ->
        // The text no longer fits a changed list of notes.
        NoteLine(n, ctx) { ctx.update(card.id) { c -> c.copy(notes = c.notes.filterIndexed { j, _ -> j != k }, stale = c.made.isNotEmpty()) } }
    }
    if (!ctx.locked) {
        if (card.notes.size < ItinBoard.MAX_OVERVIEW_NOTES) {
            AddNote(ctx, "Add a note", { id -> card.notes.any { it.id == id } }) { n -> ctx.update(card.id) { c -> c.copy(notes = c.notes + n, stale = c.made.isNotEmpty()) } }
        } else Text("An overview takes up to ${ItinBoard.MAX_OVERVIEW_NOTES} notes.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        if (card.notes.isNotEmpty()) {
            val label = when { busy -> "Writing…"; state == "empty" -> "Write an overview"; else -> "Write it again" }
            OutlinedButton({
                busy = true; problem = null
                val ids = card.notes.map { it.id }
                scope.launch {
                    try {
                        val core = SyncCore.current ?: throw java.io.IOException("Sync is still starting. Try again in a moment.")
                        val (text, made) = withContext(Dispatchers.IO) { core.overview(ids) }
                        ctx.update(card.id) { it.copy(text = text, made = made, stale = false) }
                    } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
                        problem = (e.message ?: "The overview could not be written.").replaceFirstChar { it.uppercase() } + "."
                    } finally { busy = false }
                }
            }, enabled = !busy) { Text(label) }
        }
    }
    problem?.let { Text(it, color = sty.danger, style = MaterialTheme.typography.bodySmall) }
}
