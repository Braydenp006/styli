package app.styli.ink

import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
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

private data class LocalTaskMeta(val id: String, val title: String, val help: String)

private val LOCAL_TASKS = listOf(
    LocalTaskMeta("vision", "Handwriting reading", "Convert handwritten pages and diagrams when you tap Convert."),
    LocalTaskMeta("fillout", "Audire note write-up", "Write up meeting notes from transcripts when you tap Write it up. Transcribing already runs on-device."),
    LocalTaskMeta("embedding", "Node linking", "Links your notes on this device, with no atrium: the Nexus, related notes and search by meaning. Each note is read once, when you open one of them, never in the background."),
)

private fun fmtBytes(bytes: Long): String {
    if (bytes <= 0L) return "0 MB"
    val gb = bytes / (1024.0 * 1024.0 * 1024.0)
    return if (gb >= 1.0) String.format("%.1f GB", gb) else "${(bytes / (1024L * 1024L)).coerceAtLeast(1)} MB"
}

/**
 * Settings -> On-device AI (docs/LOCAL-AI.md): per-task overrides to run AI locally
 * on-click with RAM-matched GGUF recommendations, download size warnings, Delete model,
 * and custom GGUF file overrides.
 */
@Composable
internal fun LocalAISettings(sync: SyncCore) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val ramMB = remember { LocalLlamaEngine.deviceRamMB(context) }
    var snap by remember { mutableStateOf<JSONObject?>(null) }
    var askDownload by remember { mutableStateOf<JSONObject?>(null) }
    var askDelete by remember { mutableStateOf<JSONObject?>(null) }
    var pickingForTask by remember { mutableStateOf<String?>(null) }

    fun reload() {
        scope.launch {
            snap = withContext(Dispatchers.IO) { runCatching { JSONObject(sync.localAIJson(ramMB)) }.getOrNull() }
        }
    }

    val pickGguf = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        val task = pickingForTask
        pickingForTask = null
        if (uri == null || task == null) return@rememberLauncherForActivityResult
        scope.launch {
            val err = withContext(Dispatchers.IO) {
                runCatching {
                    val file = LocalLlamaEngine.copyCustomModel(context, uri, task)
                    sync.useCustomLocalModel(task, file.path, "")
                }.getOrElse { it.message ?: "Could not use that file" }
            }
            if (err != null) Toast.makeText(context, err, Toast.LENGTH_LONG).show()
            else Toast.makeText(context, "Custom GGUF model selected.", Toast.LENGTH_SHORT).show()
            reload()
        }
    }

    LaunchedEffect(Unit) {
        while (true) {
            val got = withContext(Dispatchers.IO) { runCatching { JSONObject(sync.localAIJson(ramMB)) }.getOrNull() }
            snap = got
            val dl = got?.optJSONObject("download")
            delay(if (got == null) 200 else if (dl != null && dl.optString("error").isEmpty()) 800 else 4000) // the core may still be opening: ask again soon
        }
    }

    // Download size warning dialog before downloading any model.
    askDownload?.let { m ->
        val total = m.optLong("total_bytes")
        val free = LocalLlamaEngine.freeStorageBytes(context)
        val estRam = m.optLong("est_ram_mb")
        val lowSpace = free > 0 && free < total + (512L shl 20)
        AlertDialog(
            onDismissRequest = { askDownload = null },
            title = { Text("Download ${m.optString("name")}?") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
                    Note("Download size: ${fmtBytes(total)} (stored privately in Styli on this device).")
                    if (free > 0) Note("Available storage on this device: ${fmtBytes(free)}.")
                    if (estRam > 0) Note("Estimated memory while running: ~${String.format("%.1f", estRam / 1024.0)} GB RAM.")
                    if (lowSpace) Note("Warning: this device may not have enough free storage for this model.", special = true)
                    Note("You can delete this model at any time to free up the space.")
                }
            },
            confirmButton = {
                Button({
                    val id = m.optString("id")
                    askDownload = null
                    scope.launch {
                        val err = withContext(Dispatchers.IO) { sync.downloadLocalModel(id) }
                        if (err != null) Toast.makeText(context, err, Toast.LENGTH_LONG).show()
                        reload()
                    }
                }) { Text("Download (${fmtBytes(total)})") }
            },
            dismissButton = { TextButton({ askDownload = null }) { Text("Cancel") } },
        )
    }

    // Delete model confirmation dialog.
    askDelete?.let { m ->
        AlertDialog(
            onDismissRequest = { askDelete = null },
            title = { Text("Delete ${m.optString("name")}?") },
            text = { Note("This removes the model file (${fmtBytes(m.optLong("disk_bytes"))}) from this device. You can download it again later.") },
            confirmButton = {
                Button({
                    val id = m.optString("id")
                    askDelete = null
                    scope.launch {
                        val err = withContext(Dispatchers.IO) { sync.deleteLocalModel(id) }
                        if (err != null) Toast.makeText(context, err, Toast.LENGTH_LONG).show()
                        reload()
                    }
                }) { Text("Delete model") }
            },
            dismissButton = { TextButton({ askDelete = null }) { Text("Cancel") } },
        )
    }

    val s = snap
    val tasksObj = s?.optJSONObject("tasks") ?: JSONObject()
    val recsObj = s?.optJSONObject("recommendations") ?: JSONObject()
    val modelsArr = s?.optJSONArray("models") ?: JSONArray()
    val dl = s?.optJSONObject("download")

    SettingsCard {
        Text("On-device AI", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
        val ramLabel = if (ramMB > 0) String.format("%.1f GB RAM detected.", ramMB / 1024.0) else ""
        Note("Run AI locally on this device on demand (no background scanning). $ramLabel Recommended models adapt to your device's memory.")
    }

    for (meta in LOCAL_TASKS) {
        val tc = tasksObj.optJSONObject(meta.id) ?: JSONObject()
        val enabled = tc.optBoolean("enabled", false)
        val activeModelId = tc.optString("model_id")
        val customPath = tc.optString("custom_path")
        val rec = recsObj.optJSONObject(meta.id)
        val warning = rec?.optString("warning").orEmpty()
        val taskModels = (0 until modelsArr.length()).map { modelsArr.getJSONObject(it) }.filter { it.optString("task") == meta.id }

        SettingsCard {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                Column(Modifier.weight(1f)) {
                    Text(meta.title, color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
                    Note(meta.help)
                }
                Switch(enabled, { on ->
                    scope.launch {
                        val err = withContext(Dispatchers.IO) {
                            sync.setLocalAITask(meta.id, on, "inapp", activeModelId, "", "")
                        }
                        if (err != null) Toast.makeText(context, err, Toast.LENGTH_LONG).show()
                        reload()
                    }
                }, colors = styleSwitchColors())
            }
            if (warning.isNotEmpty()) Note(warning, special = true)
            if (customPath.isNotEmpty()) {
                Note("Using custom GGUF: ${customPath.substringAfterLast('/')}")
            }
            for (m in taskModels) {
                val id = m.optString("id")
                val downloaded = m.optBoolean("downloaded")
                val recommended = m.optBoolean("recommended")
                val inUse = activeModelId == id && customPath.isEmpty()
                val isDownloading = dl != null && dl.optString("model_id") == id && dl.optString("error").isEmpty()

                Column(
                    Modifier.fillMaxWidth().stySoft(StyShapes.Md, sunk = inUse).padding(StySize.space3),
                    verticalArrangement = Arrangement.spacedBy(StySize.space1),
                ) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                        Text(m.optString("name"), color = sty.ink, style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
                        if (recommended) Text("Recommended", color = sty.honeyText, style = MaterialTheme.typography.labelSmall)
                    }
                    Note("${m.optString("description")} Size: ${fmtBytes(m.optLong("total_bytes"))}.")
                    if (isDownloading) {
                        val done = dl.optLong("downloaded")
                        val tot = dl.optLong("total").coerceAtLeast(1L)
                        LinearProgressIndicator(progress = { (done.toFloat() / tot.toFloat()).coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth())
                        Note("Downloading ${fmtBytes(done)} of ${fmtBytes(tot)}…")
                    } else {
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
                            if (!downloaded) {
                                Button({ askDownload = m }) { Text("Download (${fmtBytes(m.optLong("total_bytes"))})") }
                            } else {
                                if (!inUse) {
                                    Button({
                                        scope.launch {
                                            withContext(Dispatchers.IO) { sync.setLocalAITask(meta.id, true, "inapp", id, "", "") }
                                            reload()
                                        }
                                    }) { Text("Use model") }
                                } else {
                                    Text("In use", color = sty.honeyText, style = MaterialTheme.typography.labelMedium, modifier = Modifier.padding(vertical = StySize.space2))
                                }
                                OutlinedButton({ askDelete = m }) { Text("Delete model") }
                            }
                        }
                    }
                }
            }
            OutlinedButton({
                pickingForTask = meta.id
                pickGguf.launch(arrayOf("*/*"))
            }) { Text("Choose my own GGUF file…") }
        }
    }

    VoiceSettings(sync)
}
