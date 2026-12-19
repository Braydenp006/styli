package app.styli.ink

import androidx.compose.foundation.background
import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONObject

/**
 * Settings, Atrium: the atrium's own settings, read and changed on the atrium (DESIGN.md, "Atrium settings from any
 * device"). Each change is sent at once, alone; while the atrium is away the last settings heard are shown, greyed.
 * The same rows, in the same words, as the web page's Atrium sections and the iPhone's (AtriumSettingsView.swift).
 */
private sealed class AtriumRow(val path: String, val label: String, val help: String) {
    class Toggle(path: String, label: String, help: String = "", val inverted: Boolean = false) : AtriumRow(path, label, help)
    class Number(path: String, label: String, help: String = "") : AtriumRow(path, label, help)
    class Words(path: String, label: String, help: String = "") : AtriumRow(path, label, help)
    class Key(val task: String, label: String) : AtriumRow("", label, "Set here, never shown again. Leave empty and set to forget it.")
}

private val ATRIUM_CARDS: List<Pair<String, List<AtriumRow>>> = listOf(
    "This Atrium" to listOf(AtriumRow.Words("name", "Atrium name", "Shown at the top of the Atrium dashboard.")),
    "AI" to listOf(
        AtriumRow.Toggle("ai.filer_on", "Let the AI file notes"),
        AtriumRow.Toggle("ai.quick_notes_stay", "File quick notes", "Quick notes wait in the Quick notes folder until the reader files them. Off, they stay in Quick notes.", inverted = true),
        AtriumRow.Toggle("ai.linker_on", "Find related notes", "Looks for notes about the same thing and lists them under each note. It changes nothing in your notes."),
        AtriumRow.Toggle("ai.link_nightly", "Find related notes every night"),
        AtriumRow.Number("ai.link_hour", "Hour to start, 0 to 23"),
        AtriumRow.Number("ai.idle_minutes", "Wait before converting, in minutes", "0 means 20 minutes."),
    ),
    "Readers" to listOf(
        AtriumRow.Words("ai.conversion.server", "Reader address", "An OpenAI-compatible server, such as localhost:11434/v1 for Ollama."),
        AtriumRow.Words("ai.conversion.model", "Model"),
        AtriumRow.Key("conversion", "Reader API key"),
        AtriumRow.Words("ai.filing.server", "Filing reader address"),
        AtriumRow.Words("ai.filing.model", "Filing model"),
        AtriumRow.Key("filing", "Filing API key"),
        AtriumRow.Words("ai.linking.server", "Linking reader address"),
        AtriumRow.Words("ai.linking.model", "Linking model"),
        AtriumRow.Key("linking", "Linking API key"),
    ),
    "Version history" to listOf(
        AtriumRow.Toggle("history.on", "Keep older versions of notes"),
        AtriumRow.Number("history.window_minutes", "Combine saves made within, in minutes", "0 keeps every save as its own version."),
        AtriumRow.Number("history.max_versions", "Keep at most this many versions of each note"),
        AtriumRow.Number("history.max_age_days", "Delete versions older than, in days"),
    ),
    "Time check" to listOf(
        AtriumRow.Toggle("time_check.on", "Check the clock before deleting anything", "It sends none of your notes to the time server."),
        AtriumRow.Words("time_check.server", "Time server", "Like pool.ntp.org, or your router's address."),
    ),
)

/** Atrium settings shown on another page of Settings, not under Atrium: the trash's days on Trash, the suggested paths'
 *  order on Nexus (Brayden's settings fixes, 2026-12-19). */
private val ELSEWHERE_CARDS: List<Pair<String, List<AtriumRow>>> = listOf(
    "Trash" to listOf(AtriumRow.Number("trash_retention_days", "Keep notes in the trash for, in days", "0 keeps everything until you delete it yourself. Your atrium clears the rest.")),
    "Paths" to listOf(AtriumRow.Toggle("ai.path_order_by_ai", "Let the AI choose the order of suggested paths", "Off, a suggested path goes from the oldest note to the newest.")),
)

/** The value at a dotted path of the hub's JSON, or null. */
private fun JSONObject.at(path: String): Any? {
    var o: JSONObject = this
    val parts = path.split('.')
    for (p in parts.dropLast(1)) o = o.optJSONObject(p) ?: return null
    return o.opt(parts.last())
}

/** {"a":{"b":value}} for the path "a.b". */
private fun patchOf(path: String, value: Any): String {
    val parts = path.split('.')
    var o: Any = value
    for (p in parts.reversed()) o = JSONObject().put(p, o)
    return o.toString()
}

@Composable
internal fun AtriumSettings(sync: SyncCore, only: String? = null) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var modeTick by remember { mutableStateOf(0) }
    val runningAsAtrium = remember(modeTick, sync.isAtrium) { sync.isAtrium }
    if (only != null && !runningAsAtrium && !sync.status.paired) {
        SettingsCard { Note(if (only == "Trash") "Once you pair with an atrium, set here how long the trash keeps notes." else "Once you pair with an atrium, its AI can choose the order of suggested paths here.") }
        return
    }
    if (!runningAsAtrium && !sync.status.paired) {
        BecomeAtriumCard(sync) { modeTick++ }
        return
    }
    var state by remember { mutableStateOf<JSONObject?>(null) }
    var failed by remember { mutableStateOf<String?>(null) }
    var askPassword by remember { mutableStateOf<(() -> Unit)?>(null) } // the change to send again once the password is given
    var outside by remember { mutableStateOf<Pair<String, () -> Unit>?>(null) } // a reader outside the person's network, waiting on the one-time question

    LaunchedEffect(Unit) {
        withContext(Dispatchers.IO) { runCatching { JSONObject(sync.atriumSettings()) } }
            .onSuccess { state = it }.onFailure { failed = it.message ?: "The atrium's settings couldn't be read" }
    }
    /** Sends one change; the atrium's answer becomes what is shown. */
    fun send(call: () -> String) {
        lateinit var attempt: () -> Unit
        attempt = {
            scope.launch {
                withContext(Dispatchers.IO) { runCatching { JSONObject(call()) } }
                    .onSuccess { if (it.optBoolean("need_password")) askPassword = attempt else state = it }
                    .onFailure { Toast.makeText(context, it.message ?: "That didn't change", Toast.LENGTH_LONG).show() }
            }
        }
        attempt()
    }

    // One group at a time, picked in a row above: the page ran to six cards (the web lists its Atrium sections the same way).
    // A tablet that is the atrium starts on its own pairing and devices, and changes its other settings here as well.
    val groups = (if (runningAsAtrium) listOf("This tablet") else emptyList()) + ATRIUM_CARDS.map { it.first }
    var picked by rememberSaveable { mutableStateOf(0) }
    val at = picked.coerceIn(0, groups.lastIndex)
    if (only == null) androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
        groups.forEachIndexed { i, g -> SoftChip(i == at, g) { picked = i } }
    }
    if (only == null && runningAsAtrium && at == 0) {
        TabletAtriumPanel(sync) { modeTick++ }
        return
    }
    val s = state
    if (s == null) {
        SettingsCard { Note(failed ?: "Asking your atrium…") }
        return
    }
    val offline = s.optBoolean("offline")
    val hub = s.optJSONObject("hub") ?: JSONObject()
    val keys = s.optJSONObject("reader_keys") ?: JSONObject()
    if (only == null || offline) Note(when {
        offline -> "Can't reach your atrium. These are the settings this device last heard; connect to change them."
        runningAsAtrium -> "These are this atrium's own settings: every paired device follows them."
        else -> "These are your atrium's settings: a change here applies to every device."
    }, special = offline)
    run {
        val (title, rows) = only?.let { o -> ELSEWHERE_CARDS.first { it.first == o } } ?: ATRIUM_CARDS[at - (groups.size - ATRIUM_CARDS.size)]
        key(title) {
            SettingsCard {
                if (title == "Readers") ReadersNotice()
                for (row in rows) key(row.path + row.label) {
                    when (row) {
                        is AtriumRow.Toggle -> {
                            val on = (hub.at(row.path) as? Boolean ?: false) != row.inverted
                            Row(Modifier.fillMaxWidth().heightIn(min = StySize.touch), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
                                Column(Modifier.weight(1f)) {
                                    Text(row.label, color = sty.ink, style = MaterialTheme.typography.titleSmall)
                                    if (row.help.isNotEmpty()) Note(row.help)
                                }
                                Switch(on, { v -> send { sync.setAtriumSettings(patchOf(row.path, v != row.inverted)) } }, enabled = !offline, colors = styleSwitchColors())
                            }
                        }
                        is AtriumRow.Number, is AtriumRow.Words -> {
                            val number = row is AtriumRow.Number
                            val now = hub.at(row.path)?.toString() ?: (if (number) "0" else "")
                            AtriumField(row.label, row.help, now, number, !offline) { typed ->
                                if (number) {
                                    val n = typed.trim().toIntOrNull()
                                    if (n == null) Toast.makeText(context, "${row.label}: a whole number", Toast.LENGTH_LONG).show()
                                    else send { sync.setAtriumSettings(patchOf(row.path, n)) }
                                } else {
                                    val address = typed.trim()
                                    val go = { send { sync.setAtriumSettings(patchOf(row.path, address)) } }
                                    // A reader's address on someone else's server: asked about once, before notes can go there.
                                    val host = if (row.path.startsWith("ai.") && row.path.endsWith(".server")) outsideHost(address) else null
                                    if (host != null && !context.getSharedPreferences("styli_readers", 0).getBoolean("outside_ok", false)) outside = host to go
                                    else go()
                                }
                            }
                        }
                        is AtriumRow.Key -> {
                            val set = keys.optBoolean(row.task)
                            AtriumField(row.label + if (set) " (set)" else " (not set)", row.help, "", false, !offline, secret = true) { typed ->
                                send { sync.setAtriumReaderKey(row.task, typed.trim()) }
                            }
                        }
                    }
                }
            }
        }
    }

    outside?.let { (host, go) ->
        AlertDialog(
            onDismissRequest = { outside = null },
            title = { Text("Send notes to this address?") },
            text = { Text("$host isn't on your own network. The notes this reader reads will be sent to it, under its owner's privacy policy. You're asked once.", color = sty.inkMuted) },
            confirmButton = {
                Button({
                    context.getSharedPreferences("styli_readers", 0).edit().putBoolean("outside_ok", true).apply()
                    outside = null
                    go()
                }) { Text("Send notes there") }
            },
            dismissButton = { OutlinedButton({ outside = null }) { Text("Cancel") } },
        )
    }

    askPassword?.let { retry ->
        var pw by remember { mutableStateOf("") }
        AlertDialog(
            onDismissRequest = { askPassword = null },
            title = { Text("Enter the atrium's password") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                    Text("Your atrium asks for it before its settings change from a device. You won't be asked again for 10 minutes.", color = sty.inkMuted)
                    OutlinedTextField(pw, { pw = it }, label = { Text("Password") }, singleLine = true, visualTransformation = PasswordVisualTransformation(),
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password), modifier = Modifier.fillMaxWidth())
                }
            },
            confirmButton = {
                Button({
                    val typed = pw
                    askPassword = null
                    scope.launch {
                        withContext(Dispatchers.IO) { runCatching { sync.confirmAtriumPassword(typed) } }
                            .onSuccess { retry() }
                            .onFailure { Toast.makeText(context, it.message ?: "That password isn't right", Toast.LENGTH_LONG).show() }
                    }
                }, enabled = pw.isNotEmpty()) { Text("Continue") }
            },
            dismissButton = { OutlinedButton({ askPassword = null }) { Text("Cancel") } },
        )
    }
}

/** What the Readers card says first: where the notes go (the privacy policy, The AI reader). */
@Composable
private fun ReadersNotice() {
    val sty = LocalSty.current
    Column(Modifier.fillMaxWidth().background(sty.honeyTint, StyShapes.Md).padding(StySize.space3), verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
        Text("Where your notes go", color = sty.ink, style = MaterialTheme.typography.titleSmall)
        Note("A reader reads your notes to convert handwriting, file notes and find related ones. Your notes go only to the addresses you enter here, usually a program on your own atrium or computer. If an address belongs to a service run by someone else, the notes it reads are sent to that service, under its own privacy policy.")
    }
}

/**
 * The host of a reader address when it is outside the person's own network: not this device, a private range, a
 * Tailscale address or a local name. null for an empty or local address (outsideHost in AtriumSettingsView.swift).
 */
internal fun outsideHost(address: String): String? {
    val a = address.trim()
    if (a.isEmpty()) return null
    val host = runCatching { java.net.URI(if ("://" in a) a else "http://$a").host }.getOrNull()?.lowercase()?.trim('[', ']') ?: return null
    if (host.isEmpty() || host == "localhost" || host == "::1" || ('.' !in host && ':' !in host)) return null
    if (listOf(".local", ".lan", ".home", ".home.arpa", ".internal", ".ts.net").any { host.endsWith(it) }) return null
    val p = host.split('.').mapNotNull { it.toIntOrNull() }
    if (p.size == 4) {
        val (a0, a1) = p[0] to p[1]
        if (a0 == 10 || a0 == 127 || (a0 == 192 && a1 == 168) || (a0 == 172 && a1 in 16..31) || (a0 == 100 && a1 in 64..127) || (a0 == 169 && a1 == 254)) return null
    }
    if (host.startsWith("fd") || host.startsWith("fe80")) return null
    return host
}

/** A text box saved when done is pressed or it loses focus, and only if it changed. */
@Composable
private fun AtriumField(label: String, help: String, now: String, number: Boolean, enabled: Boolean, secret: Boolean = false, save: (String) -> Unit) {
    var typed by remember(now) { mutableStateOf(now) }
    var focused by remember { mutableStateOf(false) }
    fun commit() { if (typed != now) save(typed) }
    Column(Modifier.fillMaxWidth()) {
        OutlinedTextField(
            typed, { typed = it }, label = { Text(label) }, singleLine = true, enabled = enabled,
            visualTransformation = if (secret) PasswordVisualTransformation() else androidx.compose.ui.text.input.VisualTransformation.None,
            keyboardOptions = KeyboardOptions(keyboardType = if (number) KeyboardType.Number else if (secret) KeyboardType.Password else KeyboardType.Uri, imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = { commit() }),
            modifier = Modifier.fillMaxWidth().onFocusChanged { if (focused && !it.isFocused) commit(); focused = it.isFocused },
        )
        if (help.isNotEmpty()) Note(help)
    }
}
