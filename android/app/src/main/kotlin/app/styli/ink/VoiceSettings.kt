package app.styli.ink

import android.Manifest
import android.content.pm.PackageManager
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File

/** What the person reads aloud for "Remember my voice": about ten seconds in a normal voice. */
internal const val VOICE_SENTENCE = "I'm reading this so Styli knows my voice. In meetings I take notes, ask a few questions, and read back what we decided before we finish."
internal const val VOICE_SECONDS = 10

/**
 * Settings, On-device AI, "Your voice": the voice model that tells Audire's speakers apart (Speaker 1, Speaker 2…),
 * and "Remember my voice", which keeps a voiceprint so the person's own lines show as You (core/mobile/voiceprint.go).
 * Only the voiceprint is kept, on this tablet; the recording of the sentence is deleted once it is read.
 */
@Composable
internal fun VoiceSettings(sync: SyncCore) {
    val sty = LocalSty.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var model by remember { mutableStateOf(false) }
    var voice by remember { mutableStateOf(false) }
    var busy by remember { mutableStateOf<String?>(null) }
    var reading by remember { mutableStateOf(false) }
    var left by remember { mutableIntStateOf(0) }
    fun reload() = scope.launch {
        model = withContext(Dispatchers.IO) { sync.voiceModelHere() }
        voice = withContext(Dispatchers.IO) { sync.hasVoiceprint() }
    }
    LaunchedEffect(Unit) { reload() }
    fun say(msg: String) = Toast.makeText(context, msg, Toast.LENGTH_LONG).show()

    fun listen() = scope.launch {
        val raw = File(context.cacheDir, "my-voice.raw")
        busy = "Listening"
        val err = withContext(Dispatchers.IO) {
            runCatching { recordRaw(raw, VOICE_SECONDS) { left = it } }.exceptionOrNull()?.message ?: sync.enrollVoice(raw.path)
        }
        raw.delete()
        busy = null; reading = false
        say(err ?: "Your voice is remembered on this tablet. Your lines will show as You.")
        reload()
    }
    val askMic = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { ok ->
        if (ok) listen() else say("Styli needs the microphone to hear your voice")
    }

    SettingsCard {
        Text("Your voice", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
        if (!model) {
            Note("Audire can tell the people in a recording apart, as Speaker 1, Speaker 2 and so on, on this tablet. It needs the CAM++ voice model, run by sherpa-onnx, about 30 MB.")
            Button({
                busy = "Downloading"
                scope.launch {
                    val err = withContext(Dispatchers.IO) { sync.downloadVoiceModel() }
                    busy = null
                    if (err != null) say(err)
                    reload()
                }
            }, enabled = busy == null) { SteadyText(if (busy == "Downloading") "Downloading…" else "Download voice model", listOf("Downloading…", "Download voice model")) }
            return@SettingsCard
        }
        Note(if (voice) "Audire tells speakers apart on this tablet with the CAM++ voice model, and knows your voice: your lines show as You."
             else "Audire tells speakers apart on this tablet with the CAM++ voice model. Read a sentence aloud once and your own lines will show as You. Only a voiceprint is kept, on this tablet; the recording is deleted.")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
            if (voice) OutlinedButton({
                scope.launch { withContext(Dispatchers.IO) { sync.deleteVoiceprint() }?.let { say(it) } ?: say("Your voice is forgotten on this tablet"); reload() }
            }) { Text("Forget my voice") }
            else Button({ reading = true }) { Text("Remember my voice") }
            OutlinedButton({
                scope.launch { withContext(Dispatchers.IO) { sync.deleteVoiceModel() }?.let { say(it) }; reload() }
            }, enabled = busy == null) { Text("Remove voice model") }
        }
    }

    if (reading) AlertDialog(
        onDismissRequest = { if (busy == null) reading = false },
        title = { Text("Remember my voice") },
        text = {
            androidx.compose.foundation.layout.Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                Text(if (busy == null) "Tap Start, then read this aloud in your normal voice:" else if (left > 0) "Listening… $left s" else "Remembering…", color = sty.inkMuted)
                Text(VOICE_SENTENCE, color = sty.ink, style = MaterialTheme.typography.titleMedium)
            }
        },
        confirmButton = {
            Button({
                if (context.checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED) listen()
                else askMic.launch(Manifest.permission.RECORD_AUDIO)
            }, enabled = busy == null) { Text("Start") }
        },
        dismissButton = { TextButton({ reading = false }, enabled = busy == null) { Text("Cancel") } },
    )
}

/** Records [seconds] of the microphone into [out] as 16 kHz, 16-bit, mono PCM, telling [left] each second. Off the UI thread. */
@android.annotation.SuppressLint("MissingPermission") // asked for before this is called
private suspend fun recordRaw(out: File, seconds: Int, left: (Int) -> Unit) = kotlinx.coroutines.coroutineScope {
    val rate = 16000
    val min = AudioRecord.getMinBufferSize(rate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT)
    val rec = AudioRecord(MediaRecorder.AudioSource.MIC, rate, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, maxOf(min, rate))
    check(rec.state == AudioRecord.STATE_INITIALIZED) { "The microphone could not be opened" }
    try {
        rec.startRecording()
        val buf = ByteArray(rate / 5 * 2) // a fifth of a second
        var got = 0L
        val want = rate.toLong() * 2 * seconds
        out.outputStream().use { o ->
            while (got < want && isActive) {
                val n = rec.read(buf, 0, buf.size)
                if (n <= 0) error("The microphone stopped")
                o.write(buf, 0, n)
                got += n
                left(seconds - (got / (rate * 2)).toInt())
            }
        }
    } finally {
        rec.stop(); rec.release()
    }
}
