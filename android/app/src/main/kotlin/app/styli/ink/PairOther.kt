package app.styli.ink

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

// Pairing a new device from this tablet, when the atrium lets it ("Can pair new devices", see "Pairing from an app
// already paired" in DESIGN.md): the tablet stands in for the atrium's screen. It shows the words, then the emoji to
// compare, and approves for the atrium. The new device does its own side as always.

/** How the atrium's side of a pairing stands, from Core.pairOther. */
data class OtherPairing(
    val phase: String, val words: String, val expires: String, val deviceName: String,
    val emoji: List<Pair<String, String>>, val atriumApproved: Boolean, val reason: String, val turnedAway: List<String>,
) {
    /** A pairing whose words or emoji are still up. */
    val underway get() = phase == "waiting" || phase == "checking" || phase == "comparing"

    companion object {
        val IDLE = OtherPairing("idle", "", "", "", emptyList(), false, "", emptyList())

        /** The start of the core's answer to a device without "Can pair new devices": the section then stays hidden. */
        const val NOT_ALLOWED = "this device can't pair new devices"

        fun parse(json: String): OtherPairing {
            val m = MiniJson.parse(json)
            val emoji = (m["emoji"] as? List<*>).orEmpty().mapNotNull { e -> (e as? Map<*, *>)?.let { (it["char"] as? String ?: "") to (it["name"] as? String ?: "") } }
            return OtherPairing(m["phase"] as? String ?: "idle", (m["words"] as? String ?: "").replace('-', ' '), m["expires"] as? String ?: "",
                m["device_name"] as? String ?: "", emoji, m["atrium_approved"] == true, m["reason"] as? String ?: "",
                (m["turned_away"] as? List<*>).orEmpty().filterIsInstance<String>())
        }
    }
}

/** Settings, Sync on a paired tablet that may pair new devices: Pair new device. Hidden when the atrium says it may not. */
@Composable
internal fun PairOtherSettings(sync: SyncCore, shown: Boolean) {
    val sty = LocalSty.current
    val scope = rememberCoroutineScope()
    var allowed by remember { mutableStateOf<Boolean?>(null) } // null: not asked yet, or the atrium couldn't be reached
    var st by remember { mutableStateOf(OtherPairing.IDLE) }
    var error by remember { mutableStateOf<String?>(null) }
    suspend fun ask(step: String) {
        val r = withContext(Dispatchers.IO) { runCatching { sync.pairOther(step) } }
        r.onSuccess { st = it; allowed = true; error = null }
        r.onFailure { e -> if (e.message.orEmpty().startsWith(OtherPairing.NOT_ALLOWED)) allowed = false else error = e.message }
    }
    // Asks once when shown; then every second while the words or emoji are up (a tap that opens one restarts this).
    LaunchedEffect(sync, shown, st.underway) {
        if (!shown) return@LaunchedEffect
        if (allowed == null || !st.underway) ask("")
        while (st.underway) { delay(1000); ask("") }
    }
    if (allowed != true) return
    val act = { step: String -> scope.launch { ask(step) }; Unit }

    Text("Pair new device", color = sty.ink, style = MaterialTheme.typography.titleMedium)
    st.turnedAway.forEach { Text("Something at $it also tried to pair and was turned away. If that wasn't you, cancel and start again.", color = sty.honeyText) }
    when (st.phase) {
        "waiting" -> {
            Note("On the new device, choose Join my atrium and type these magic words:")
            Text(st.words, color = sty.ink, style = MaterialTheme.typography.headlineSmall)
            Note("They work once, for five minutes. You need the new device next to you.")
            OutlinedButton({ act("cancel") }) { Text("Cancel") }
        }
        "checking" -> {
            Note("A device typed the words. Checking…")
            OutlinedButton({ act("cancel") }) { Text("Cancel") }
        }
        "comparing" -> {
            Note("The words matched. Check that “${st.deviceName}” shows these six symbols, in this order:")
            Text(st.emoji.joinToString("  ") { it.first }, style = MaterialTheme.typography.displaySmall)
            Text(st.emoji.joinToString(", ") { it.second }, color = sty.inkMuted)
            if (st.atriumApproved) Note("Approved here. Waiting for “${st.deviceName}” to approve too…")
            else Row(horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
                Button({ act("approve") }) { Text("They match") }
                OutlinedButton({ act("cancel") }) { Text("They don't match") }
            }
        }
        else -> {
            when (st.phase) {
                "paired" -> Note("“${st.deviceName}” is paired and can sync with your atrium.")
                "idle" -> Note("Let another device sync with your atrium. You need it next to you.")
                else -> Text(st.reason.ifEmpty { "Pairing stopped. Nothing was saved." }, color = sty.honeyText)
            }
            OutlinedButton({ act("open") }) { Text(if (st.phase == "paired") "Pair another device" else "Pair new device") }
        }
    }
    error?.let { Text("Couldn't reach the atrium: $it", color = sty.honeyText) }
}
