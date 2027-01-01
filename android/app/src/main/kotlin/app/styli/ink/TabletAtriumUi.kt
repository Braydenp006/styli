package app.styli.ink

import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

/** Agreed limits text (docs/ANDROID-ATRIUM.md, 2026-12-15). */
private val ATRIUM_LIMITS = listOf(
    "Syncing while this tablet is off, asleep for long or away from home: your other devices can't sync with each other then.",
    "The web UI, so no iPhone browser access and no admin from a browser.",
    "AI reading on the atrium itself: it needs a computer on your network to read handwriting, and pages wait while that computer is off.",
    "Steady background running: Android may pause Styli to save battery.",
    "Moving the atrium here from a tablet that already has notes (start with an empty tablet instead).",
)

@Composable
private fun TabletAtriumLimits() {
    Column(verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
        Note("It's recommended to use a computer as the atrium to get full functionality out of Styli. With a tablet as the atrium you miss out on:")
        ATRIUM_LIMITS.forEach { Note("• $it") }
    }
}

/**
 * Setup card shown in Settings, Atrium when this tablet is neither paired as a device nor running as an atrium yet.
 */
@Composable
internal fun BecomeAtriumCard(sync: SyncCore, onStarted: () -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var askConfirm by remember { mutableStateOf(false) }
    var working by remember { mutableStateOf(false) }

    if (askConfirm) {
        AlertDialog(
            onDismissRequest = { askConfirm = false },
            title = { Text("Use this tablet as your atrium?") },
            text = { TabletAtriumLimits() },
            confirmButton = {
                Button({
                    askConfirm = false
                    working = true
                    scope.launch {
                        val err = withContext(Dispatchers.IO) { sync.enableAtriumMode() }
                        working = false
                        if (err != null) {
                            Toast.makeText(context, err, Toast.LENGTH_LONG).show()
                        } else {
                            AtriumService.start(context)
                            AtriumService.requestBatteryExemption(context)
                            onStarted()
                        }
                    }
                }) { Text("Make this the atrium") }
            },
            dismissButton = { TextButton({ askConfirm = false }) { Text("Cancel") } },
        )
    }

    SettingsCard {
        Text("Use this tablet as the atrium", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
        TabletAtriumLimits()
        Button({ askConfirm = true }, enabled = !working) {
            Text(if (working) "Starting…" else "Use this tablet as the atrium…")
        }
    }
}

/**
 * Native Settings, Atrium screen when this tablet IS the atrium (docs/ANDROID-ATRIUM.md, step 6):
 * status + battery exemption, native magic-words/emoji pairing, and paired devices list.
 */
@Composable
internal fun TabletAtriumPanel(sync: SyncCore, onStopped: () -> Unit) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var pairStatus by remember { mutableStateOf<JSONObject?>(null) }
    var devices by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var askStop by remember { mutableStateOf(false) }
    var trusting by remember { mutableStateOf<JSONObject?>(null) } // a device the notes folder brought
    var removing by remember { mutableStateOf<JSONObject?>(null) } // a device that changed the AI's address: undo that too?

    fun reloadDevices() {
        scope.launch {
            val arr = withContext(Dispatchers.IO) {
                runCatching { JSONObject(sync.atriumDevicesJson()).optJSONArray("devices") }.getOrNull() ?: JSONArray()
            }
            devices = List(arr.length()) { i -> arr.getJSONObject(i) }
        }
    }

    fun change(vararg steps: () -> String?) {
        scope.launch {
            val err = withContext(Dispatchers.IO) { steps.firstNotNullOfOrNull { it() } }
            if (err != null) Toast.makeText(context, err, Toast.LENGTH_LONG).show()
            reloadDevices()
        }
    }

    trusting?.let { d ->
        val id = d.optString("id")
        AlertDialog(
            onDismissRequest = { trusting = null },
            title = { Text("Trust “${d.optString("name").ifBlank { id.take(8) }}”?") },
            text = { Text("It gets to read and change every note here. Only trust a device that is yours and still with you. If you don't know it, or you removed it before, don't trust it.") },
            confirmButton = { Button({ trusting = null; change({ sync.atriumTrustDevice(id) }) }) { Text("Trust it") } },
            dismissButton = { TextButton({ trusting = null }) { Text("Cancel") } },
        )
    }

    removing?.let { d ->
        val id = d.optString("id")
        AlertDialog(
            onDismissRequest = { removing = null },
            title = { Text("Remove “${d.optString("name").ifBlank { id.take(8) }}”?") },
            text = { Text("It changed where the AI reads your notes. Undoing that would ${d.optString("ai_undo")}.") },
            confirmButton = { Button({ removing = null; change({ sync.atriumRevokeDevice(id) }, { sync.atriumUndoAI(id) }) }) { Text("Remove and undo") } },
            dismissButton = { TextButton({ removing = null; change({ sync.atriumRevokeDevice(id) }) }) { Text("Only remove") } },
        )
    }

    LaunchedEffect(Unit) {
        reloadDevices()
        while (true) {
            val st = withContext(Dispatchers.IO) { runCatching { JSONObject(sync.atriumPairingStatus()) }.getOrNull() }
            pairStatus = st
            val phase = st?.optString("phase") ?: "idle"
            if (phase == "done") reloadDevices()
            delay(if (phase == "waiting" || phase == "emoji" || phase == "vouching") 1000 else 3000)
        }
    }

    if (askStop) {
        AlertDialog(
            onDismissRequest = { askStop = false },
            title = { Text("Turn off atrium mode?") },
            text = { Note("Other devices won't be able to sync with this tablet until you turn it back on. Your notes stay where they are.") },
            confirmButton = {
                Button({
                    askStop = false
                    scope.launch {
                        withContext(Dispatchers.IO) { sync.disableAtriumMode() }
                        AtriumService.stop(context)
                        onStopped()
                    }
                }) { Text("Turn off") }
            },
            dismissButton = { TextButton({ askStop = false }) { Text("Cancel") } },
        )
    }

    // Status card
    SettingsCard {
        Text("This tablet is your atrium", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
        val port = sync.atriumPort()
        Note(if (port > 0) "Running on port $port. You can keep writing on this tablet while your other devices sync." else "Starting the atrium service…")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
            if (!AtriumService.isIgnoringBatteryOptimizations(context)) {
                OutlinedButton({ AtriumService.requestBatteryExemption(context) }) { Text("Allow background running") }
            }
            OutlinedButton({ askStop = true }) { Text("Turn off atrium mode") }
        }
        TabletAtriumLimits()
    }

    // Pairing card
    SettingsCard {
        Text("Pair a new device", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
        val phase = pairStatus?.optString("phase") ?: "idle"
        when (phase) {
            "waiting" -> {
                val words = pairStatus?.optString("words") ?: ""
                Note("Type these four magic words on the other device:")
                Text(words, color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineSmall)
                OutlinedButton({ scope.launch { withContext(Dispatchers.IO) { sync.atriumCancelPairing() } } }) { Text("Cancel") }
            }
            "emoji" -> {
                val devName = pairStatus?.optString("device_name").orEmpty().ifBlank { "Your other device" }
                val emojiArr = pairStatus?.optJSONArray("emoji") ?: JSONArray()
                val chars = (0 until emojiArr.length()).joinToString(" ") { emojiArr.getJSONObject(it).optString("char") }
                val names = (0 until emojiArr.length()).joinToString(", ") { emojiArr.getJSONObject(it).optString("name") }
                Note("Check that $devName shows these exact emoji:")
                Text(chars, style = MaterialTheme.typography.headlineMedium)
                Note(names)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                    Button({
                        scope.launch {
                            val err = withContext(Dispatchers.IO) { sync.atriumApprovePairing(true) }
                            if (err != null) Toast.makeText(context, err, Toast.LENGTH_LONG).show()
                            reloadDevices()
                        }
                    }) { Text("They match") }
                    OutlinedButton({
                        scope.launch { withContext(Dispatchers.IO) { sync.atriumApprovePairing(false) } }
                    }) { Text("They don't match") }
                }
            }
            "done" -> {
                val devName = pairStatus?.optString("device_name").orEmpty().ifBlank { "The device" }
                Note("$devName is now paired with this tablet.")
                Button({
                    scope.launch {
                        val err = withContext(Dispatchers.IO) { sync.atriumOpenPairing() }
                        if (err != null) Toast.makeText(context, err, Toast.LENGTH_LONG).show()
                    }
                }) { Text("Pair another device") }
            }
            else -> {
                if (phase == "failed") {
                    Note(pairStatus?.optString("error").orEmpty().ifBlank { "Pairing didn't finish." })
                } else {
                    Note("Open a pairing code to connect a laptop, phone, or another tablet to this atrium.")
                }
                Button({
                    scope.launch {
                        val err = withContext(Dispatchers.IO) { sync.atriumOpenPairing() }
                        if (err != null) Toast.makeText(context, err, Toast.LENGTH_LONG).show()
                    }
                }) { Text("Pair new device") }
            }
        }
    }

    // Paired devices card
    SettingsCard {
        Text("Paired devices", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
        if (devices.isEmpty()) {
            Note("No devices paired yet.")
        } else {
            for (d in devices) {
                val id = d.optString("id")
                val name = d.optString("name").ifBlank { id.take(8) }
                val revoked = d.optBoolean("revoked")
                val pending = d.optBoolean("pending")
                val seen = d.optString("last_seen")
                val aiUndo = d.optString("ai_undo")
                Row(
                    Modifier.fillMaxWidth().stySoft(StyShapes.Md).padding(StySize.space3),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(StySize.space2),
                ) {
                    Column(Modifier.weight(1f)) {
                        Text(if (revoked) "$name (removed)" else name, color = if (revoked) sty.inkMuted else sty.ink, style = MaterialTheme.typography.titleSmall)
                        if (seen.isNotEmpty()) Note("Last seen ${relativeTimeText(seen)}")
                        if (pending) Note("Came with this folder. It can't sync unless you trust it.")
                        if (aiUndo.isNotEmpty()) Note("It changed where the AI reads your notes.")
                        if (aiUndo.isNotEmpty() && revoked) TextButton({ change({ sync.atriumUndoAI(id) }) }) { Text("Undo its AI change") }
                    }
                    if (pending) Button({ trusting = d }) { Text("Trust…") }
                    OutlinedButton({
                        when {
                            revoked -> change({ sync.atriumUnrevokeDevice(id) })
                            aiUndo.isNotEmpty() -> removing = d
                            else -> change({ sync.atriumRevokeDevice(id) })
                        }
                    }) { Text(if (revoked) "Restore" else if (pending) "Don't trust" else "Remove") }
                }
            }
        }
    }
}
