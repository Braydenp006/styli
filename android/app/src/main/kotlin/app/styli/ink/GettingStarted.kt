package app.styli.ink

import android.content.Context
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp

// The first things to try, offered after the tour and under every help button until each is done (GettingStarted.swift).

enum class StartBranch(val key: String, val title: String) {
    MARKDOWN("markdown", "See the Markdown editor"),
    INK("ink", "See the ink editor"),
    FOLDER("folder", "Make your first folder"),
    DAILY("daily", "Open today's daily note"),
    IMPORT("importNotes", "Import notes from another app"),
    RECORD("record", "Record your first meeting"),
}

/** Which branches are done (kept on this device), and the one asked for now: the Tabularium carries it out. */
object GettingStarted {
    private const val PREFS = "styli_start"
    private const val KEY_DONE = "done"

    var done by mutableStateOf<Set<String>>(emptySet())
        private set
    private var loaded = false
    var request by mutableStateOf<StartBranch?>(null)
    var showing by mutableStateOf(false) // the list as a card over the app, after the tour

    val open: List<StartBranch> get() = StartBranch.entries.filter { it.key !in done }

    fun load(context: Context) {
        if (loaded) return
        loaded = true
        done = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getStringSet(KEY_DONE, emptySet())?.toSet() ?: emptySet()
    }

    fun go(b: StartBranch) {
        showing = false
        // The editors count as seen once their own tour has run (EditorTour.end); the rest once they are opened.
        when (b) {
            StartBranch.INK -> EditorTour.expect(EditorTourKind.INK)
            StartBranch.MARKDOWN -> EditorTour.expect(EditorTourKind.MARKDOWN)
            else -> complete(null, b)
        }
        request = b
    }

    fun complete(context: Context?, b: StartBranch) {
        if (b.key in done) return
        done = done + b.key
        save(context)
    }

    fun reset(context: Context) {
        done = emptySet()
        save(context)
    }

    private var appContext: Context? = null
    fun attach(context: Context) { appContext = context.applicationContext; load(context) }

    private fun save(context: Context?) {
        val c = context ?: appContext ?: return
        c.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putStringSet(KEY_DONE, done).apply()
    }
}

/** The phone's tool bar: top or bottom, kept apart from the tablet's (Settings, Toolbar), as on the iPhone. */
object PhoneRail {
    private const val PREFS = "styli_ui"
    private const val KEY = "phone_rail"
    var side by mutableStateOf(RailSide.BOTTOM)
        private set
    private var loaded = false

    fun load(context: Context) {
        if (loaded) return
        loaded = true
        side = if (context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString(KEY, "bottom") == "top") RailSide.TOP else RailSide.BOTTOM
    }

    fun set(context: Context, s: RailSide) {
        side = if (s == RailSide.TOP) RailSide.TOP else RailSide.BOTTOM
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putString(KEY, if (side == RailSide.TOP) "top" else "bottom").apply()
    }
}

/** The app someone used before Styli: the tour asks, and Styli's defaults are set to feel like it. */
enum class ComingFrom(val key: String, val label: String) {
    NOTABILITY("notability", "Notability"), GOODNOTES("goodnotes", "GoodNotes"), SAMSUNG("samsung", "Samsung Notes"),
    ONENOTE("oneNote", "OneNote"), APPLE_NOTES("appleNotes", "Apple Notes"), OBSIDIAN("obsidian", "Obsidian"),
    NOTION("notion", "Notion"), EVERNOTE("evernote", "Evernote"), OTHER("other", "Something else");

    /** Notes from these can be brought in by Import notes. */
    val canImport: Boolean get() = this != ONENOTE && this != OTHER

    /**
     * Handwriting apps: pages scroll on without stopping at each one, the tools sit along the top, and today's note is
     * handwritten. Typing apps: today's note is Markdown. Apple Notes keeps its tools at the bottom.
     */
    fun apply(context: Context) {
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putString(KEY, key).apply()
        val s = AppSettings.current ?: return
        when (this) {
            NOTABILITY, GOODNOTES, SAMSUNG -> {
                s.gridScroll = false; s.rail = RailSide.TOP.ordinal; s.dailyKind = 1; s.scribbleErase = true
                PhoneRail.set(context, RailSide.TOP)
            }
            ONENOTE -> { s.gridScroll = false; s.rail = RailSide.TOP.ordinal; s.dailyKind = 2; PhoneRail.set(context, RailSide.TOP) }
            APPLE_NOTES -> { s.rail = RailSide.BOTTOM.ordinal; s.dailyKind = 2; PhoneRail.set(context, RailSide.BOTTOM) }
            OBSIDIAN, NOTION, EVERNOTE -> { s.dailyKind = 2; s.dailyNotes = true }
            OTHER -> {}
        }
    }

    companion object {
        private const val PREFS = "styli_start"
        private const val KEY = "coming_from"
        fun chosen(context: Context): ComingFrom? =
            context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getString(KEY, null)?.let { k -> entries.firstOrNull { it.key == k } }
    }
}

/** The getting-started list: each branch a row, done ones ticked. */
@Composable
fun GettingStartedList(showDone: Boolean = true) {
    val sty = LocalSty.current
    val context = LocalContext.current
    GettingStarted.load(context)
    val rows = StartBranch.entries.filter { showDone || it.key !in GettingStarted.done }
    Column {
        rows.forEachIndexed { i, b ->
            if (i > 0) HorizontalDivider(color = sty.border)
            val isDone = b.key in GettingStarted.done
            Row(
                Modifier.fillMaxWidth().heightIn(min = StySize.touch).clickable(role = Role.Button) { GettingStarted.go(b) },
                verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3),
            ) {
                Text(if (isDone) "✓" else "•", Modifier.width(20.dp), color = if (isDone) sty.honeyText else sty.inkMuted, style = MaterialTheme.typography.titleMedium)
                Text(b.title, Modifier.weight(1f), color = if (isDone) sty.inkMuted else sty.ink, style = MaterialTheme.typography.bodyLarge)
                StyIcon(Ic.CHEVRON, sty.inkMuted, 16.dp)
            }
        }
    }
}

/** After the tour: what to try first. */
@Composable
fun GettingStartedCard() {
    if (!GettingStarted.showing || GettingStarted.open.isEmpty()) return
    val sty = LocalSty.current
    androidx.compose.material3.AlertDialog(
        onDismissRequest = { GettingStarted.showing = false },
        title = { Text("Where to next?", fontFamily = DisplayFont) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                Text("Pick one to try. The help buttons keep this list until each is done.", color = sty.inkMuted)
                GettingStartedList(showDone = false)
            }
        },
        confirmButton = { TextButton({ GettingStarted.showing = false }) { Text("Later", color = sty.ink) } },
        containerColor = sty.surface,
    )
}

/** The welcome step's question: which app they used before. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ComingFromPicker() {
    val sty = LocalSty.current
    val context = LocalContext.current
    var picked by remember { mutableStateOf(ComingFrom.chosen(context)) }
    Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
        Text("Which app are you coming from?", color = sty.ink, style = MaterialTheme.typography.titleSmall)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
            for (c in ComingFrom.entries) {
                val on = picked == c
                Text(
                    c.label,
                    Modifier.heightIn(min = 36.dp)
                        .background(if (on) sty.honeyTint else sty.raise, CircleShape)
                        .border(1.dp, if (on) sty.honey.copy(alpha = 0.5f) else sty.border, CircleShape)
                        .clickable(role = Role.Button) { picked = c; c.apply(context) }
                        .semantics { selected = on }
                        .padding(horizontal = StySize.space3, vertical = StySize.space2),
                    color = if (on) sty.honeyText else sty.ink, style = MaterialTheme.typography.labelLarge,
                )
            }
        }
        val p = picked
        if (p != null && p != ComingFrom.OTHER) {
            Text(
                if (p.canImport) "Styli's settings now feel like ${p.label}. You can bring your notes in from Import notes in Settings."
                else "Styli's settings now feel like ${p.label}. You can change any of them in Settings.",
                color = sty.inkMuted, style = MaterialTheme.typography.bodySmall,
            )
        }
    }
}

