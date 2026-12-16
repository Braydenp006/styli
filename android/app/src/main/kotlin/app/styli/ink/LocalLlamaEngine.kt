package app.styli.ink

import android.app.ActivityManager
import android.content.Context
import android.os.StatFs
import app.styli.core.mobile.NativeAIRunner
import java.io.File

/**
 * In-app llama.cpp JNI bridge for Android (docs/LOCAL-AI.md).
 * Enforces a strict load -> run -> unload lifecycle on every on-click call and
 * checks Android's low-memory flag before loading a GGUF model.
 */
class LocalLlamaEngine(private val context: Context) : NativeAIRunner {
    private val lock = Any()

    override fun complete(modelPath: String?, mmprojPath: String?, systemPrompt: String?, userPrompt: String?, imageBase64: String?): String = synchronized(lock) {
        ensureReady()
        val image = imageBase64?.takeIf { it.isNotEmpty() }?.let { android.util.Base64.decode(it, android.util.Base64.DEFAULT) }
        nativeComplete(modelPath.orEmpty(), mmprojPath.orEmpty(), systemPrompt.orEmpty(), userPrompt.orEmpty(), image)
    }

    override fun embed(modelPath: String?, text: String?): String = synchronized(lock) {
        ensureReady()
        nativeEmbed(modelPath.orEmpty(), text.orEmpty()).joinToString(",", "[", "]") // the core reads a JSON array
    }

    private fun ensureReady() {
        val am = context.getSystemService(ActivityManager::class.java)
        if (am != null) {
            val mi = ActivityManager.MemoryInfo()
            am.getMemoryInfo(mi)
            if (mi.lowMemory) error("This device is low on memory right now. Close other apps or use your atrium.")
        }
        if (!nativeLoaded) error("On-device AI could not start on this device.")
    }

    // In native/llama/styli_llama.cpp, through android/llama's llama_jni.c. A failure comes back as an IOException.
    private external fun nativeComplete(modelPath: String, mmprojPath: String, systemPrompt: String, userPrompt: String, image: ByteArray?): String
    private external fun nativeEmbed(modelPath: String, text: String): FloatArray

    companion object {
        private val nativeLoaded: Boolean = runCatching { System.loadLibrary("styli_llama"); true }.getOrDefault(false)

        fun deviceRamMB(context: Context): Long {
            val am = context.getSystemService(ActivityManager::class.java) ?: return 0L
            val mi = ActivityManager.MemoryInfo()
            am.getMemoryInfo(mi)
            return mi.totalMem / (1024L * 1024L)
        }

        fun freeStorageBytes(context: Context): Long = runCatching {
            val sf = StatFs(context.filesDir.path)
            sf.availableBytes
        }.getOrDefault(0L)

        /** Copies a user-picked GGUF Uri into private app storage so llama.cpp can mmap it directly. */
        fun copyCustomModel(context: Context, uri: android.net.Uri, task: String): File {
            val dir = File(File(context.filesDir, "core"), "custom-models").apply { mkdirs() }
            val dst = File(dir, "$task-custom.gguf")
            val tmp = File(dir, "$task-custom.gguf.tmp")
            context.contentResolver.openInputStream(uri)?.use { input ->
                tmp.outputStream().use { out -> input.copyTo(out) }
            } ?: error("Could not read the selected file")
            if (!tmp.renameTo(dst)) {
                tmp.copyTo(dst, overwrite = true)
                tmp.delete()
            }
            return dst
        }
    }
}
