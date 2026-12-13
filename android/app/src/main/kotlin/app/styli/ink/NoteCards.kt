@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package app.styli.ink

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Checkbox
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import java.io.File
import java.io.FileOutputStream
import java.io.IOException

// A note's sticky notes and to-dos (DESIGN.md, Nexus paths): cards that belong to the note and show wherever it is. A typed
// note keeps them at the end of its Markdown, after a marker; a notebook in a file of its own, styli-cards.md. The core
// reads and writes them (core/mobile/cards.go); this file has the model and the part of a screen that shows them.

/** One line of a to-do list. */
data class CardItem(val done: Boolean, val text: String)

/** A card: [kind] "sticky" (its [text] is a few lines) or "todo" ([text] an optional title, and [items]). A kind this version
 * does not know is kept as it came. [extra] is header settings a newer Styli wrote, sent back as they came. */
data class NoteCard(val id: String, val kind: String, val text: String = "", val items: List<CardItem> = emptyList(), val extra: String = "")

/** A note's cards as read. [readonly]: the note is marked as a conflict, settled in the editor first. [open] counts the
 * to-do items not ticked. */
data class NoteCardsLoaded(val cards: List<NoteCard>, val version: String = "", val readonly: Boolean = false, val open: Int = 0)

object NoteCards {
    const val STICKY = "sticky"
    const val TODO = "todo"
    /** The hidden line a typed note's cards block starts with (notecards.Marker in the core). */
    const val MARKER = "<!-- styli:cards -->"

    /** The core's JSON, {"cards":[{"id","kind","text","items":[{"done","text"}],"extra"}],"version","readonly","open"}. */
    @Suppress("UNCHECKED_CAST")
    fun parse(json: String): NoteCardsLoaded {
        val o = MiniJson.parse(json)
        fun s(m: Map<String, Any?>, k: String) = m[k] as? String ?: ""
        val cards = (o["cards"] as? List<Any?>).orEmpty().mapNotNull { it as? Map<String, Any?> }.map { c ->
            NoteCard(
                s(c, "id"), s(c, "kind"), s(c, "text"),
                (c["items"] as? List<Any?>).orEmpty().mapNotNull { it as? Map<String, Any?> }.map { CardItem(it["done"] == true, s(it, "text")) },
                s(c, "extra"),
            )
        }
        return NoteCardsLoaded(cards, s(o, "version"), o["readonly"] == true, (o["open"] as? Number)?.toInt() ?: openCount(cards))
    }

    /** One card as the core takes it. */
    fun toJson(c: NoteCard): String = MiniJson.write(linkedMapOf<String, Any?>(
        "id" to c.id, "kind" to c.kind, "text" to c.text,
        "items" to c.items.map { linkedMapOf<String, Any?>("done" to it.done, "text" to it.text) },
    ).apply { if (c.extra.isNotEmpty()) put("extra", c.extra) })

    /** How many to-do items are not ticked yet. */
    fun openCount(cards: List<NoteCard>): Int = cards.filter { it.kind == TODO }.sumOf { c -> c.items.count { !it.done } }

    /** "2 to-dos" for a cover or a card; "" for none. */
    fun openText(n: Int): String = if (n <= 0) "" else "$n ${if (n == 1) "to-do" else "to-dos"}"

    private val fence = Regex("^ {0,3}(`{3,}|~{3,})")

    /** A note's Markdown as (its own text, its cards block), as the core's notecards.Split: the block is the marker line and
     * everything after it, trimmed, or "" when there is none. A marker inside a code block is only text. */
    fun split(md: String): Pair<String, String> {
        val lines = md.split("\n")
        var open = ""
        for ((i, line) in lines.withIndex()) {
            val m = fence.find(line)
            if (m != null) {
                val mark = m.groupValues[1]
                if (open.isEmpty()) open = mark.substring(0, 1) else if (mark.startsWith(open)) open = ""
                continue
            }
            if (open.isEmpty() && line.trim() == MARKER) {
                return lines.subList(0, i).joinToString("\n") to lines.subList(i, lines.size).joinToString("\n").trimEnd(' ', '\t', '\r', '\n')
            }
        }
        return md to ""
    }

    /** The text and the block back together, as the core's notecards.Join. */
    fun join(body: String, block: String): String {
        if (block.isBlank()) return body
        val b = body.trimEnd(' ', '\t', '\r', '\n')
        return if (b.isEmpty()) block + "\n" else b + "\n\n" + block + "\n"
    }
}

/** Where a note's cards are read and written: through the core, or, for the notebook open in this app, in its own folder. */
interface CardStore {
    fun load(): NoteCardsLoaded
    fun put(card: NoteCard, at: Int): NoteCardsLoaded
    fun remove(id: String): NoteCardsLoaded
}

/** The cards of the note [noteId], through the core. The core refuses a notebook that is open in the app. */
class CoreCards(private val noteId: String) : CardStore {
    private fun core() = SyncCore.current ?: throw IOException("sync is still starting; try again in a moment")
    override fun load() = core().cards(noteId)
    override fun put(card: NoteCard, at: Int) = core().putCard(noteId, card, at)
    override fun remove(id: String) = core().removeCard(noteId, id)
}

/** The cards of the notebook open here, whose folder only the app writes while it is open: its styli-cards.md, changed with
 * the core's own rules (Mobile.editCardsText) and written whole. */
class FolderCards(private val folder: () -> File?) : CardStore {
    private fun file(): File {
        val dir = folder()?.takeIf { it.isDirectory } ?: throw IOException("this notebook could not be found")
        return File(dir, app.styli.core.mobile.Mobile.cardsFileName())
    }
    private fun text(f: File) = if (f.isFile) f.readText() else ""
    private fun read(text: String) = NoteCards.parse(app.styli.core.mobile.Mobile.cardsTextJSON(text))
    private fun write(f: File, text: String): NoteCardsLoaded {
        if (text.isEmpty()) f.delete() else {
            val tmp = File(f.parentFile, ".${f.name}.tmp")
            try {
                FileOutputStream(tmp).use { it.write(text.toByteArray(Charsets.UTF_8)); it.fd.sync() }
                if (!tmp.renameTo(f)) throw IOException("could not write ${f.name}")
            } catch (e: IOException) { tmp.delete(); throw e }
        }
        SyncCore.current?.rescan()
        return read(text)
    }
    override fun load() = read(text(file()))
    override fun put(card: NoteCard, at: Int): NoteCardsLoaded = file().let { f -> write(f, edit(text(f), NoteCards.toJson(card), at, "")) }
    override fun remove(id: String): NoteCardsLoaded = file().let { f -> write(f, edit(text(f), "", -1, id)) }
    private fun edit(text: String, card: String, at: Int, remove: String): String = try {
        app.styli.core.mobile.Mobile.editCardsText(text, card, at.toLong(), remove)
    } catch (e: Exception) { throw IOException(e.message ?: "the card could not be saved") }
}

/** Every place that shows a note's cards reloads when this moves, so a change in one shows in the others. */
object CardsSeen {
    var version by mutableIntStateOf(0)
}

/**
 * A note's sticky notes and to-dos, with "Add a sticky note" and "Add a to-do": the same part on the Nexus card, a path
 * stop's card and the note sheet. Each change is saved at once; a removal offers Undo for a few seconds.
 */
@Composable
fun NoteCardsSection(store: CardStore, key: Any, modifier: Modifier = Modifier, heading: String = "Sticky notes and to-dos") {
    val sty = LocalSty.current
    val scope = rememberCoroutineScope()
    val saving = remember(key) { Mutex() }
    var loaded by remember(key) { mutableStateOf<NoteCardsLoaded?>(null) }
    var problem by remember(key) { mutableStateOf("") }
    var undo by remember(key) { mutableStateOf<Pair<NoteCard, Int>?>(null) }
    var focusId by remember(key) { mutableStateOf("") } // a card just added, so its text field opens ready to type

    LaunchedEffect(key, CardsSeen.version) {
        try { loaded = withContext(Dispatchers.IO) { store.load() }; problem = "" } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
            problem = e.message ?: "The sticky notes and to-dos could not be read."
        }
    }
    LaunchedEffect(undo) { if (undo != null) { delay(6000); undo = null } }

    fun change(work: () -> NoteCardsLoaded, then: (NoteCardsLoaded) -> Unit = {}) {
        scope.launch {
            saving.withLock {
                try {
                    val next = withContext(Dispatchers.IO) { work() }
                    loaded = next; problem = ""; then(next)
                    CardsSeen.version++
                } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (e: Exception) {
                    problem = e.message ?: "That could not be saved."
                }
            }
        }
    }
    fun put(card: NoteCard) = change({ store.put(card, -1) })
    fun add(kind: String) = change({ store.put(NoteCard("", kind), -1) }) { next -> focusId = next.cards.lastOrNull()?.id.orEmpty() }
    fun remove(card: NoteCard, at: Int) = change({ store.remove(card.id) }) { undo = card to at }

    Column(modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
        if (heading.isNotEmpty()) Text(heading, color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
        val l = loaded
        val locked = l?.readonly == true
        if (locked) Text("This note was changed on two devices. Settle it in the editor first.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
        l?.cards?.forEachIndexed { i, card ->
            androidx.compose.runtime.key(card.id) {
                when (card.kind) {
                    NoteCards.STICKY -> StickyCard(card, locked, card.id == focusId, { put(it) }) { remove(card, i) }
                    NoteCards.TODO -> TodoCard(card, locked, card.id == focusId, { put(it) }) { remove(card, i) }
                    else -> Text(card.text.ifBlank { "A card this version can't show" }, color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                }
            }
        }
        undo?.let { (card, at) ->
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(if (card.kind == NoteCards.TODO) "To-do removed." else "Sticky note removed.", Modifier.weight(1f), color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
                TextButton({ undo = null; change({ store.put(card, at) }) }) { Text("Undo") }
            }
        }
        if (problem.isNotEmpty()) Text(problem, color = sty.danger, style = MaterialTheme.typography.bodySmall)
        if (l != null && !locked) androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
            OutlinedButton({ add(NoteCards.STICKY) }) { Text("Add a sticky note") }
            OutlinedButton({ add(NoteCards.TODO) }) { Text("Add a to-do") }
        }
    }
}

@Composable
private fun StickyCard(card: NoteCard, locked: Boolean, focus: Boolean, save: (NoteCard) -> Unit, onRemove: () -> Unit) {
    val sty = LocalSty.current
    var text by remember(card.id, card.text) { mutableStateOf(card.text) }
    val ask = remember { androidx.compose.ui.focus.FocusRequester() }
    LaunchedEffect(focus) { if (focus) runCatching { ask.requestFocus() } }
    Column(Modifier.fillMaxWidth().padding(vertical = StySize.space1)) {
        OutlinedTextField(
            text, { text = it },
            Modifier.fillMaxWidth().focusRequester(ask).onFocusChanged { if (!it.isFocused && text != card.text) save(card.copy(text = text)) },
            readOnly = locked, minLines = 2, textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
            placeholder = { Text("Sticky note", color = sty.inkMuted) },
        )
        if (!locked) TextButton(onRemove, Modifier.align(Alignment.End)) { Text("Remove") }
    }
}

@Composable
private fun TodoCard(card: NoteCard, locked: Boolean, focus: Boolean, save: (NoteCard) -> Unit, onRemove: () -> Unit) {
    val sty = LocalSty.current
    var title by remember(card.id, card.text) { mutableStateOf(card.text) }
    var adding by remember(card.id) { mutableStateOf("") }
    val ask = remember { androidx.compose.ui.focus.FocusRequester() }
    LaunchedEffect(focus) { if (focus) runCatching { ask.requestFocus() } }
    fun addItem() {
        val t = adding.trim()
        if (t.isEmpty()) return
        adding = ""
        save(card.copy(text = title, items = card.items + CardItem(false, t)))
    }
    Column(Modifier.fillMaxWidth().padding(vertical = StySize.space1)) {
        OutlinedTextField(
            title, { title = it },
            Modifier.fillMaxWidth().onFocusChanged { if (!it.isFocused && title != card.text) save(card.copy(text = title)) },
            readOnly = locked, singleLine = true, textStyle = MaterialTheme.typography.titleSmall.copy(color = sty.ink),
            placeholder = { Text("To-do list", color = sty.inkMuted) },
        )
        card.items.forEachIndexed { i, item ->
            var line by remember(card.id, i, item.text) { mutableStateOf(item.text) }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Checkbox(item.done, { on -> save(card.copy(text = title, items = card.items.mapIndexed { j, it -> if (j == i) it.copy(done = on) else it })) },
                    Modifier.semantics { contentDescription = if (item.done) "Done: ${item.text}" else "Not done: ${item.text}" }, enabled = !locked)
                OutlinedTextField(
                    line, { line = it },
                    Modifier.weight(1f).onFocusChanged {
                        if (!it.isFocused && line != item.text) save(card.copy(text = title, items = card.items.mapIndexed { j, x -> if (j == i) x.copy(text = line) else x }))
                    },
                    readOnly = locked, singleLine = true, textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
                )
                if (!locked) TextButton({ save(card.copy(text = title, items = card.items.filterIndexed { j, _ -> j != i })) }) { Text("Remove") }
            }
        }
        if (!locked) OutlinedTextField(
            adding, { adding = it },
            Modifier.fillMaxWidth().padding(top = StySize.space1).focusRequester(ask),
            singleLine = true, textStyle = MaterialTheme.typography.bodyMedium.copy(color = sty.ink),
            placeholder = { Text("Add an item", color = sty.inkMuted) },
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = { addItem() }),
        )
        if (!locked) TextButton(onRemove, Modifier.align(Alignment.End).padding(top = 2.dp)) { Text("Remove to-do") }
    }
}
