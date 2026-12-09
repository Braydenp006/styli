package app.styli.ink

import android.content.Context
import android.net.wifi.WifiManager
import android.os.Build
import android.util.Log
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import app.styli.core.mobile.ChangeListener
import app.styli.core.mobile.Core
import app.styli.core.mobile.Logger
import app.styli.core.mobile.Mobile
import app.styli.core.mobile.NotebookKeeper
import app.styli.core.mobile.PairListener
import java.io.File
import kotlinx.coroutines.channels.Channel
import org.json.JSONObject

/** What the Sync settings show about this device's atrium. */
data class SyncStatus(val paired: Boolean = false, val device: String = "", val atrium: String = "", val lastSync: String = "", val error: String = "", val waiting: Int = 0, val notebooks: Boolean = false)

/** How far the atrium's reading of a notebook is: [converting] while it is read or next, [waiting] while it is left for later; [done] of [total] pages. */
data class Conversion(val reader: Boolean, val converting: Boolean, val waiting: Boolean, val done: Int, val total: Int, val failed: Int, val retrying: Boolean = false)

/** Where pairing is: nothing going on, waiting for the atrium, the emoji to check, or why it stopped. */
sealed interface PairState {
    object Idle : PairState
    object Working : PairState
    class Emoji(val chars: String, val names: String) : PairState
    class Failed(val code: String, val message: String) : PairState
}

/**
 * This device's sync with its atrium, through the Go core inside the app (see core/mobile). The core scans the notes
 * folder and syncs it; this class starts it when the app is in front, stops it when it is not, holds the Wi-Fi lock
 * the network search needs, and keeps what the Settings screen shows. Everything that can block runs off the UI thread.
 */
class SyncCore(private val context: Context, private val root: File, private val lock: NotebookLock) : CoreTrash {
    var status by mutableStateOf(SyncStatus())
        private set
    var pairing by mutableStateOf<PairState>(PairState.Idle)
        private set
    /** Names and addresses of atriums found on the network (empty until a search). */
    var found by mutableStateOf<List<Pair<String, String>>>(emptyList())
        private set
    var openError by mutableStateOf<String?>(null)
        private set
    var syncing by mutableStateOf(false)
        private set
    /** Gets a signal when the core changed notes on its own (a pull), so the library can look at the folder again. */
    val changes = Channel<Unit>(Channel.CONFLATED)

    companion object {
        /** The one in use (made by the library screen), so the editor screen can tell it a file was saved and count itself as in front. */
        @Volatile var current: SyncCore? = null
        private var running: SyncCore? = null // only one core at a time may be at the folder (the screen can be made anew before the last one is closed)
        private val one = Any()
    }

    private var core: Core? = null
    private var multicast: WifiManager.MulticastLock? = null
    private val log = object : Logger { override fun log(line: String) { Log.d("StyliCore", line) } }

    private val configDir get() = File(context.filesDir, "core")

    /** Opens the core on this folder. Call off the UI thread; false (and [openError]) if it cannot. */
    fun open(): Boolean = synchronized(one) {
        running?.takeIf { it !== this }?.close()
        running = this
        openAlone()
    }

    /** The app's side of the lock on the notebooks' folders. The core is locked while it calls these, so they only note what it says. */
    private val keeper = object : NotebookKeeper {
        override fun free(dir: String) = lock.free(dir)
        override fun hold(dir: String) = lock.hold(dir)
        override fun release(from: String, to: String) { lock.release(from, to); changes.trySend(Unit) }
    }

    private var closed = false

    @Synchronized private fun openAlone(): Boolean {
        if (closed) return false
        if (core != null) return true
        return try {
            configDir.mkdirs()
            val name = Build.MODEL.filter { !it.isISOControl() }.take(100).ifBlank { "Tablet" }
            val c = Mobile.open(root.path, configDir.path, name, log, keeper)
            c.setChangeListener(object : ChangeListener { override fun onChanged() { changes.trySend(Unit) } })
            core = c
            refresh()
            true
        } catch (e: Exception) { openError = e.message ?: "could not open the sync core"; false }
    }

    private var visible = 0 // screens of the app showing now (the library, the Markdown editor)

    /** A screen of the app came to the front: scan and sync. Pair with [leave]. */
    @Synchronized fun enter() { visible++; start() }

    /** A screen left the front. Sync stops a few seconds later if no other screen of the app took its place (moving from the library to the editor must not stop it). */
    fun leave() {
        synchronized(this) { visible-- }
        Thread {
            Thread.sleep(3000)
            synchronized(this) { if (visible <= 0) stop() }
        }.start()
    }

    /** The app is in front: scan and sync. */
    @Synchronized fun start() {
        val c = core ?: return
        val wifi = context.applicationContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager
        if (multicast == null && wifi != null) runCatching { multicast = wifi.createMulticastLock("styli-discovery").apply { setReferenceCounted(false); acquire() } } // finding the atrium by name needs it; sync works without it
        c.start()
    }

    /** The app left the front: stop, and let the Wi-Fi lock go. */
    @Synchronized fun stop() {
        core?.stop()
        multicast?.let { if (it.isHeld) it.release() }
        multicast = null
    }

    /** Something in the folder changed (the app saved or moved a file): have the core look. */
    fun rescan() { core?.rescan() }

    /** The app let a notebook go: what waited for it can come. */
    fun notebookClosed() { core?.notebookClosed() }

    /** Reads the core's status into [status]. Call off the UI thread. */
    fun refresh() {
        val c = core ?: return
        runCatching {
            val j = JSONObject(c.status())
            status = SyncStatus(j.optBoolean("paired"), j.optString("device"), j.optString("atrium"), j.optString("last_sync"), j.optString("error"), j.optJSONArray("waiting")?.length() ?: 0, j.optBoolean("notebooks"))
        }
    }

    /** One sync pass now. Returns what went wrong, or null. Call off the UI thread. */
    fun syncNow(): String? {
        val c = core ?: return "the sync core is not open"
        syncing = true
        return try { c.syncNow(); null } catch (e: Exception) { e.message ?: "could not sync" } finally { syncing = false; refresh() }
    }

    /** Looks for atriums on the network for two seconds. Call off the UI thread. */
    fun search() {
        found = runCatching {
            val a = org.json.JSONArray(Mobile.findAtriums())
            (0 until a.length()).mapNotNull { i -> a.getJSONObject(i).let { o -> o.optJSONArray("addrs")?.optString(0)?.takeIf { it.isNotEmpty() }?.let { addr -> o.optString("name") to addr } } }
        }.getOrDefault(emptyList())
    }

    /** What is wrong with the typed words, or "" if they are four of the magic words. */
    fun checkWords(words: String): String = Mobile.checkWords(words)

    /** Starts pairing; [typed] says the address was typed rather than found. Progress shows in [pairing]. */
    fun pair(addr: String, words: String, typed: Boolean) {
        val c = core ?: return
        pairing = PairState.Working
        try {
            c.pair(addr, words, typed, object : PairListener {
                override fun onEmoji(chars: String, names: String) { pairing = PairState.Emoji(chars, names) }
                override fun onFinished(code: String, message: String) { pairing = if (code.isEmpty()) PairState.Idle else PairState.Failed(code, message); refresh(); if (code.isEmpty()) start() }
            })
        } catch (e: Exception) { pairing = PairState.Failed("error", e.message ?: "could not start pairing") }
    }

    fun confirmEmoji(match: Boolean) { core?.confirmEmoji(match); pairing = PairState.Working }
    fun cancelPairing() { core?.cancelPair(); pairing = PairState.Idle }
    fun dismissFailure() { if (pairing is PairState.Failed) pairing = PairState.Idle }
    /** After "revoked_key": make this device a new key (the old one is kept aside). */
    fun newKey(): String? = try { core?.newKey(); null } catch (e: Exception) { e.message }

    // ---- Deleting synced notes (see CoreTrash and core/mobile/trash.go). Not on the UI thread: they scan and may use the network. ----

    private fun <T> asked(what: () -> T): T = try { what() } catch (e: java.io.IOException) { throw e } catch (e: Exception) { throw java.io.IOException(e.message ?: "the sync core refused") }

    override fun idFor(rel: String): String? { val c = core ?: if (openError != null) return null else throw java.io.IOException("sync is still starting; try again in a moment"); return if (!c.paired()) null else asked { c.idForPath(rel) }.ifEmpty { null } }
    override fun deleteEverywhere(id: String) { asked { core!!.deleteEverywhere(id) } }
    override fun clearHere(id: String) { asked { core!!.clearHere(id) } }
    override fun restore(id: String): String = asked { core!!.restoreTrashed(id) }
    override fun forever(id: String) { asked { core!!.deleteForever(id) } }
    override fun list(): List<CoreTrashed> {
        val c = core ?: return emptyList()
        return asked {
            val a = org.json.JSONArray(c.trashJSON())
            (0 until a.length()).map { i ->
                val o = a.getJSONObject(i)
                CoreTrashed(o.getString("id"), o.getString("name"), o.optString("folder"), runCatching { java.time.Instant.parse(o.getString("deleted_at")).toEpochMilli() }.getOrDefault(0L), o.optBoolean("local_only"), o.optString("dir").ifEmpty { null })
            }
        }
    }

    // ---- Settling conflicts (see ClashScreen and core/mobile/clash.go). Not on the UI thread. ----

    private fun theCore() = core ?: throw java.io.IOException(openError ?: "sync is still starting; try again in a moment")

    /** What is left to settle in the notebook at [rel] (a path inside the notes folder, with slashes). */
    fun clashes(rel: String): Clashes = asked { Clashes.parse(theCore().clashesJSON(rel)) }
    fun merged(id: String, c: Clash): ByteArray = asked { theCore().mergedPage(id, c.copy, c.copyVersion, c.page, c.pageVersion) }
    fun settle(id: String, c: Clash, choice: String) { asked { theCore().settleClash(id, c.copy, c.copyVersion, c.page, c.pageVersion, choice) } }
    fun markSettled(id: String) { asked { theCore().markSettled(id) } }

    // ---- Converting a notebook (see core/mobile/convert.go). Not on the UI thread: they use the network. They throw an IOException that says why, for the person. ----

    /** Syncs, and has the atrium's reader read the notebook now. */
    fun convertNow(id: String): Conversion = asked { conversion(theCore().convertNow(id)) }
    /** How far the reading of the notebook is. */
    fun conversionOf(id: String): Conversion = asked { conversion(theCore().conversion(id)) }
    /** Stops the reading; the reader comes back once the notebook has been left alone. */
    fun convertLater(id: String): Conversion = asked { conversion(theCore().convertLater(id)) }
    // ---- Related notes the atrium's AI found (see core/mobile/convert.go). Read only; not on the UI thread. ----

    /** A note the AI found to be about the same thing as another: [id] is the atrium's id for it. */
    data class RelatedNote(val id: String, val title: String, val folder: String, val reason: String)
    /** The related notes of [id], best first, and how many pairs the atrium still has to look at. */
    fun relatedTo(id: String): Pair<List<RelatedNote>, Int> = asked {
        val o = JSONObject(theCore().related(id))
        val a = o.optJSONArray("related")
        val list = (0 until (a?.length() ?: 0)).map { i -> a!!.getJSONObject(i).let { RelatedNote(it.getString("id"), it.optString("title"), it.optString("folder"), it.optString("reason")) } }
        list to o.optInt("waiting")
    }
    /** The atrium's Nexus map as its JSON (see core/mobile/convert.go Nexus). Read only; not on the UI thread. */
    fun nexus(): String = asked { theCore().nexus() }
    // ---- The AI's switches on a notebook, and "not related" (see core/mobile/convert.go). Not on the UI thread. ----

    /** Whether the AI is kept out of the notebook, and whether it is kept in its folder. */
    fun aiFlags(id: String): AiFlags = asked { flags(theCore().aiFlags(id)) }
    /** Flips one switch ([AiFlagsState.word]) and answers with both as they are now. */
    fun setAiFlag(id: String, to: String): AiFlags = asked { flags(theCore().setAiFlag(id, to)) }
    /** Tells the atrium the two notes are not related, so it never suggests them again. */
    fun dismissRelated(id: String, other: String) { asked { theCore().dismissRelated(id, other) } }
    // ---- A note's saved versions on the atrium (see core/mobile/convert.go), as the core's JSON. Not on the UI thread. ----

    fun history(id: String): VersionsInfo = asked { versions(theCore().history(id)) }
    fun version(id: String, vid: String): String = asked { JSONObject(theCore().version(id, vid)).optString("text") }
    fun setHistory(id: String, to: String): VersionsInfo = asked { versions(theCore().setHistory(id, to)) }
    private fun versions(json: String) = JSONObject(json).let { o ->
        val a = o.optJSONArray("versions")
        VersionsInfo((0 until (a?.length() ?: 0)).map { i -> a!!.getJSONObject(i).let { VersionRow(it.getString("id"), it.optString("time")) } }, o.optBoolean("enabled"))
    }
    fun restore(id: String, vid: String) { asked { theCore().restore(id, vid) } }
    private fun flags(json: String) = JSONObject(json).let { AiFlags(it.optBoolean("locked"), it.optBoolean("pinned")) }
    private fun conversion(json: String) = JSONObject(json).let { Conversion(it.optBoolean("reader"), it.optBoolean("converting"), it.optBoolean("waiting"), it.optInt("done"), it.optInt("total"), it.optInt("failed"), it.optBoolean("retrying")) }

    @Synchronized fun close() { closed = true; stop(); core?.close(); core = null; if (current === this) current = null }
}
