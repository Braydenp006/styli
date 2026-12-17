package app.styli.ink.wear

import android.content.Context
import android.net.Uri
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.google.android.gms.wearable.Channel
import com.google.android.gms.wearable.Wearable
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.tasks.await
import kotlinx.coroutines.withContext

/**
 * Hands finished recordings to the phone over the Wear OS Data Layer.
 *
 * A recording leaves the watch only when the phone has taken the whole file: it is deleted after
 * [com.google.android.gms.wearable.ChannelClient.sendFile] succeeds and kept in
 * `filesDir/watch-recordings/` otherwise, so [flushPending] can try again later.
 */
object WearTransfer {
    /** The channel path the phone opens a listener for. */
    private const val PATH = "/styli/watch-recording"

    /** How many recordings are still on the watch, waiting for the phone. */
    var pendingCount by mutableIntStateOf(0)
        private set

    /** What the last attempt did, for the caption under the record button. */
    var lastStatus by mutableStateOf("")
        private set

    /** The file being recorded right now: never sent, never counted as pending. */
    @Volatile
    var recordingInProgress: File? = null

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private fun folder(context: Context): File =
        File(context.filesDir, "watch-recordings").apply { mkdirs() }

    private fun waiting(context: Context): List<File> {
        val recording = recordingInProgress
        return folder(context).listFiles().orEmpty()
            .filter { it.isFile && it != recording && it.length() > 0L }
            .sortedBy { it.lastModified() }
    }

    /** Hands one finished recording to the phone, in the background. */
    fun send(context: Context, file: File) {
        scope.launch {
            val sent = sendNow(context, file)
            lastStatus = if (sent) "Sent to the phone" else "Kept on the watch"
            pendingCount = waiting(context).size
        }
    }

    /** Retries everything still waiting; the phone may have been out of reach when it was recorded. */
    fun flushPending(context: Context) {
        scope.launch {
            val files = waiting(context)
            pendingCount = files.size
            if (files.isEmpty()) {
                if (lastStatus.isEmpty()) lastStatus = "Nothing to send"
                return@launch
            }
            var sent = 0
            for (file in files) if (sendNow(context, file)) sent++
            lastStatus = when {
                sent == files.size -> if (files.size == 1) "Sent to the phone" else "${files.size} recordings sent"
                sent == 0 -> "Kept on the watch"
                else -> "$sent of ${files.size} sent"
            }
            pendingCount = waiting(context).size
        }
    }

    /** True only when the phone took the whole file; the file is deleted then and only then. */
    private suspend fun sendNow(context: Context, file: File): Boolean = withContext(Dispatchers.IO) {
        if (!file.isFile) return@withContext true
        val nodes = runCatching { Wearable.getNodeClient(context).connectedNodes.await() }
            .getOrNull()
            .orEmpty()
        val node = nodes.firstOrNull { it.isNearby } ?: nodes.firstOrNull() ?: return@withContext false
        val client = Wearable.getChannelClient(context)
        var channel: com.google.android.gms.wearable.ChannelClient.Channel? = null
        try {
            channel = client.openChannel(node.id, PATH).await()
            client.sendFile(channel, Uri.fromFile(file)).await()
            file.delete()
            true
        } catch (e: Exception) {
            false
        } finally {
            channel?.let { open -> runCatching { client.close(open).await() } }
        }
    }
}
