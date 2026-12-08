package app.styli.ink

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import java.io.File
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** The AI's two switches on a notebook, kept on the atrium (not in the note): [locked] keeps the AI out, [pinned] keeps it in its folder. */
data class AiFlags(val locked: Boolean, val pinned: Boolean)

/** The decisions behind the AI switches, as plain functions so they can be tested without a device. The words match the web's. */
object AiFlagsState {
    const val LOCK = "Keep the AI out"
    const val LOCK_HINT = "Nothing in it is read, written, filed or linked."
    const val PIN = "Keep in this folder"
    const val PIN_HINT = "The AI never moves a notebook that is kept here. Moving it yourself keeps it too."
    const val NOT_RELATED = "Not related"

    /** What the core is told for a switch: lock or unlock the AI, pin or unpin the folder. */
    fun word(lock: Boolean, on: Boolean): String = if (lock) (if (on) "lock" else "unlock") else (if (on) "pin" else "unpin")

    /** An atrium too old for the switches, or with no AI at all, hides them quietly; anything else is said, and they wait. */
    fun errorHides(message: String?): Boolean = message.orEmpty().let { it.contains("too old") || it.contains("no reader") }

    /** Why the switches cannot be flipped now, in words, or null when they can. */
    fun whyNot(flags: AiFlags?, error: String?): String? = when {
        error != null -> "Needs the atrium: $error"
        flags == null -> "Asking the atrium…"
        else -> null
    }
}

/**
 * The AI's switches on the open notebook, asked of the atrium when the note opens and when the panel is shown: never on a loop. A flip waits for the
 * atrium's answer and shows what it says; nothing is kept on this tablet, and nothing is queued for later when the atrium cannot be reached.
 */
class AiFlagsController(private val scope: CoroutineScope, root: File, folder: () -> File?) {
    private val note = AtriumNote(root, folder)
    var flags by mutableStateOf<AiFlags?>(null); private set
    var error by mutableStateOf<String?>(null); private set
    var busy by mutableStateOf(false); private set
    var supported by mutableStateOf(true); private set

    private fun run(work: suspend () -> AiFlags) {
        if (busy || !supported) return
        busy = true
        scope.launch {
            try { flags = work(); error = null } catch (e: CancellationException) { throw e } catch (e: Exception) {
                if (AiFlagsState.errorHides(e.message)) supported = false else error = e.message ?: "the switches could not be read"
            } finally { busy = false }
        }
    }

    fun load() { if (SyncCore.current?.status?.paired == true) run { note.ask { s, id -> s.aiFlags(id) } } }

    fun set(lock: Boolean, on: Boolean) = run { note.ask { s, id -> s.setAiFlag(id, AiFlagsState.word(lock, on)) } }
}

/** The open note as the atrium knows it: asks the core about it off the UI thread, finding its id once. */
class AtriumNote(private val root: File, private val folder: () -> File?) { // the note's folder now (the core may have moved it), never kept
    @Volatile private var id: String? = null

    suspend fun <T> ask(op: (SyncCore, String) -> T): T {
        val core = SyncCore.current?.takeIf { it.status.paired } ?: throw IOException("this tablet is not paired with an atrium")
        val rel = folder()?.let { ConvertState.relPath(root, it) } ?: throw IOException("this notebook could not be found")
        return withContext(Dispatchers.IO) { op(core, id ?: core.idFor(rel)?.also { id = it } ?: throw IOException("this notebook is not synced yet")) }
    }
}

/** The two switches, each with its hint; dimmed, with the reason, while they cannot be flipped. */
@Composable
fun AiFlagsPanel(c: AiFlagsController) {
    val sty = LocalSty.current
    val why = AiFlagsState.whyNot(c.flags, c.error)
    val f = c.flags ?: AiFlags(locked = false, pinned = false)
    Column(Modifier.fillMaxWidth().padding(top = 4.dp)) {
        AiSwitchRow(AiFlagsState.LOCK, AiFlagsState.LOCK_HINT, f.locked, why == null && !c.busy) { c.set(lock = true, on = it) }
        AiSwitchRow(AiFlagsState.PIN, AiFlagsState.PIN_HINT, f.pinned, why == null && !c.busy) { c.set(lock = false, on = it) }
        if (why != null) Text(why, Modifier.padding(top = 6.dp), color = if (c.error != null) sty.danger else sty.inkMuted, fontSize = 13.sp)
    }
}

@Composable
fun AiSwitchRow(label: String, hint: String?, on: Boolean, enabled: Boolean, onChange: (Boolean) -> Unit) {
    val sty = LocalSty.current
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).clip(StyShapes.Md).alpha(if (enabled) 1f else 0.5f)
            .toggleable(value = on, enabled = enabled, role = Role.Checkbox, onValueChange = onChange).padding(vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Box(
            Modifier.size(22.dp).clip(StyShapes.Sm).background(if (on) sty.honey else Color.Transparent).border(1.5.dp, if (on) sty.honeyText else sty.borderStrong, StyShapes.Sm),
            contentAlignment = Alignment.Center,
        ) { if (on) SvgIcon("M20 6L9 17l-5-5", sty.onHoney, 16.dp) }
        Column(Modifier.weight(1f)) {
            Text(label, color = sty.ink, fontSize = 14.sp, fontWeight = FontWeight.Medium)
            if (hint != null) Text(hint, color = sty.inkMuted, fontSize = 12.sp, maxLines = 2)
        }
    }
}
