package app.styli.ink

import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.KeyboardType
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

// Moving the atrium, and replacing one that is gone (docs/ATRIUM-HANDOVER.md), as the tablet sees it. A move the old
// atrium signed is followed by the core without asking; while the atrium moves, what changes here waits. An atrium
// that replaces a lost one is confirmed once on one device with its words (this tablet can be that device), and every
// other device follows only after the person's tap.

/** Where the atrium stands, from the core's status: [moving] while it moves to [movingTo], and a new atrium to follow. */
data class AtriumMove(val moving: Boolean, val movingTo: String, val offer: Offer?) {
    /** A new atrium, confirmed by another of this person's devices ([by]), that this tablet follows after a tap. */
    data class Offer(val name: String, val by: String, val at: String, val handover: Boolean)

    /** The line Settings, Sync shows, or "" when there is nothing to say. */
    fun line(): String = when {
        moving -> "Your atrium is moving to $movingTo. What you change here waits, and syncs once it has."
        offer != null && !offer.handover -> followText(offer)
        else -> ""
    }

    /** Whether to ask the person to follow a new atrium. A signed move is followed without asking. */
    val asks get() = !moving && offer != null && !offer.handover

    companion object {
        val NONE = AtriumMove(false, "", null)

        /** Reads the core's status JSON (Core.status): its "handover" and "moved" parts. */
        fun parse(json: String): AtriumMove {
            val m = MiniJson.parse(json)
            val h = m["handover"] as? Map<*, *>
            val phase = h?.get("phase") as? String ?: ""
            return AtriumMove(phase == "moving" || phase == "copying", h?.get("to_name") as? String ?: "", offer(m["moved"]))
        }

        /** Reads Core.movedAtrium's answer, {"moved": offer or null}. */
        fun parseOffer(json: String): Offer? = offer(MiniJson.parse(json)["moved"])

        private fun offer(v: Any?): Offer? {
            val o = v as? Map<*, *> ?: return null
            return Offer(o["name"] as? String ?: "", o["by"] as? String ?: "", o["at"] as? String ?: "", o["handover"] == true)
        }

        fun followText(o: Offer): String {
            val by = o.by.ifEmpty { "another of your devices" }
            val at = o.at.takeIf { it.isNotEmpty() && !it.startsWith("0001-") }?.let { " ${relativeTimeText(it)}" } ?: ""
            return "Your atrium moved to ${o.name}, confirmed by $by$at. Follow it?"
        }
    }
}

/** Settings, Sync on a paired tablet: the atrium's move, a new atrium to follow, and confirming a new atrium here. */
@Composable
internal fun AtriumMoveSettings(sync: SyncCore, shown: Boolean) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var move by remember { mutableStateOf(AtriumMove.NONE) }
    var busy by remember { mutableStateOf(false) }
    LaunchedEffect(sync, shown) { while (shown) { move = withContext(Dispatchers.IO) { sync.atriumMove() }; delay(3000) } }

    move.line().takeIf { it.isNotEmpty() }?.let { Note(it, special = true) }
    if (move.asks) Row(horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
        Button({
            busy = true
            scope.launch {
                val err = withContext(Dispatchers.IO) { sync.followMovedAtrium() }
                Toast.makeText(context, err?.let { "Not followed: $it" } ?: "This tablet now syncs with the new atrium.", Toast.LENGTH_LONG).show()
                move = withContext(Dispatchers.IO) { sync.atriumMove() }
                busy = false
            }
        }, enabled = !busy) { Text("Follow") }
    }

    var open by rememberSaveable { mutableStateOf(false) }
    Text("My atrium is gone", color = sty.ink, style = MaterialTheme.typography.titleMedium)
    Note("If your atrium can't be started again, start a new one on a computer (in Styli's setup: My atrium is gone). Then type the words it shows here to confirm it. Your other devices then offer to follow it.")
    if (!open) { OutlinedButton({ open = true }) { Text("Confirm a new atrium") }; return }
    ConfirmAtriumForm(sync, shown) { open = false }
}

/** The address and words of a new atrium that replaces a lost one, like the pairing form; the emoji are compared after. */
@Composable
private fun ConfirmAtriumForm(sync: SyncCore, shown: Boolean, onClose: () -> Unit) {
    val sty = LocalSty.current
    val scope = rememberCoroutineScope()
    var addr by remember { mutableStateOf("") }
    var words by remember { mutableStateOf("") }
    var typed by remember { mutableStateOf(true) }
    LaunchedEffect(shown) { if (shown) {
        withContext(Dispatchers.IO) { sync.search() }
        // The tablet's own atrium is gone, so the only atrium on the network is likely the new one.
        loneAtrium(sync.found, addr)?.let { addr = it; typed = false }
    } }
    OutlinedTextField(addr, { addr = it.trim(); typed = true }, label = { Text("New atrium's address (for example 192.168.2.178:7879)") }, singleLine = true, modifier = Modifier.fillMaxWidth())
    Row(horizontalArrangement = Arrangement.spacedBy(StySize.space3), verticalAlignment = Alignment.CenterVertically) {
        OutlinedButton({ scope.launch { withContext(Dispatchers.IO) { sync.search() }; loneAtrium(sync.found, addr)?.let { addr = it; typed = false } } },
            enabled = !sync.searching) { Text(if (sync.searching) "Looking on this network…" else "Look again") }
        sync.found.forEach { (name, a) -> OutlinedButton({ addr = a; typed = false }) { Text("$name at $a") } }
    }
    // A one-time secret, as when pairing: no autocorrect, and a password-type field so the keyboard does not learn it.
    OutlinedTextField(words, { words = it }, label = { Text("The four magic words") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
        keyboardOptions = KeyboardOptions(autoCorrectEnabled = false, keyboardType = KeyboardType.Password))
    val reading = if (words.isBlank()) WordReading.EMPTY else sync.readWords(words)
    if (reading.suggest.isNotEmpty()) Row(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
        reading.suggest.forEach { w -> OutlinedButton({ words = completeLastWord(words, w) }) { Text(w) } }
    }
    if (reading.problem.isNotEmpty()) Text(reading.problem, color = sty.honeyText)
    else reading.readsAs(words).takeIf { it.isNotEmpty() }?.let { Text(it, color = sty.inkMuted) }
    val ready = addr.isNotEmpty() && reading.ready && sync.pairing is PairState.Idle
    Row(horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
        Button({ val a = if (':' in addr) addr else "$addr:7879"; scope.launch { withContext(Dispatchers.IO) { sync.confirmAtrium(a, words, typed) } } }, enabled = ready) { Text("Confirm") }
        TextButton({ sync.cancelPairing(); onClose() }) { Text("Cancel") }
    }
    when (val p = sync.pairing) {
        is PairState.Working -> Text("Talking to the new atrium…", color = sty.inkMuted)
        is PairState.Failed -> Row(horizontalArrangement = Arrangement.spacedBy(StySize.space3), verticalAlignment = Alignment.CenterVertically) {
            Text(p.message, color = sty.honeyText)
            OutlinedButton({ sync.dismissFailure() }) { Text("OK") }
        }
        else -> {}
    }
    (sync.pairing as? PairState.Emoji)?.let { e ->
        AlertDialog(
            onDismissRequest = {}, title = { Text("Do these match the new atrium?") },
            text = { Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                Text(e.chars, style = MaterialTheme.typography.displaySmall)
                Text(e.names, color = sty.inkMuted)
                Text("Check that the new atrium shows the same six symbols in the same order. This tablet then confirms it and syncs with it, and your other devices offer to follow it.")
            } },
            confirmButton = { Button({ scope.launch { withContext(Dispatchers.IO) { sync.confirmEmoji(true) } } }) { Text("They match") } },
            dismissButton = { TextButton({ scope.launch { withContext(Dispatchers.IO) { sync.confirmEmoji(false) } } }) { Text("They don't match") } },
        )
    }
}

/** On the library: asks once a run whether to follow a new atrium that another device confirmed. */
@Composable
internal fun AtriumMovedPrompt(sync: SyncCore) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var move by remember { mutableStateOf(AtriumMove.NONE) }
    var notNow by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(sync.status.paired, sync.status.lastSync, sync.status.error) {
        if (sync.status.paired) move = withContext(Dispatchers.IO) { sync.atriumMove() }
    }
    val offer = move.offer
    if (notNow || !move.asks || offer == null) return
    AlertDialog(
        onDismissRequest = { notNow = true },
        title = { Text("Follow your new atrium?") },
        text = { Text(AtriumMove.followText(offer) + " This tablet keeps its notes and sends the new atrium anything it lacks.") },
        confirmButton = { Button({
            notNow = true
            scope.launch {
                val err = withContext(Dispatchers.IO) { sync.followMovedAtrium() }
                Toast.makeText(context, err?.let { "Not followed: $it. Try again in Settings, Sync." } ?: "This tablet now syncs with the new atrium.", Toast.LENGTH_LONG).show()
            }
        }) { Text("Follow") } },
        dismissButton = { TextButton({ notNow = true }) { Text("Not now") } },
    )
}
