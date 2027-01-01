package app.styli.ink

import android.content.Context
import android.content.pm.ApplicationInfo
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
data class SyncStatus(val paired: Boolean = false, val device: String = "", val atrium: String = "", val lastSync: String = "", val error: String = "", val waiting: Int = 0, val notebooks: Boolean = false, val waitingWhy: List<String> = emptyList())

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
    var isAtrium by mutableStateOf(false)
        private set
    /** Gets a signal when the core changed notes on its own (a pull), so the library can look at the folder again. */
    val changes = Channel<Unit>(Channel.CONFLATED)

    companion object {
        /** The one in use (made by the library screen), so the editor screen can tell it a file was saved and count itself as in front. */
        @Volatile var current: SyncCore? = null
        /** Why searching by meaning can't run: no atrium and no on-device linking model. */
        const val MEANING_NEEDS = "Search by meaning on your atrium, or get the on-device linking model in Settings, On-device AI to search on this device."
        private var running: SyncCore? = null // only one core at a time may be at the folder (the screen can be made anew before the last one is closed)
        private val one = Any()
    }

    @Volatile private var core: Core? = null // read on many threads
    private var multicast: WifiManager.MulticastLock? = null
    /** The core's log lines name notes, folders and the atrium's address, so only a debuggable build sends them to logcat (and so to bug reports). */
    private val debuggable = context.applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0
    private val log = object : Logger { override fun log(line: String) { if (debuggable) Log.d("StyliCore", line) } }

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
            c.setNativeAIRunner(LocalLlamaEngine(context.applicationContext))
            c.setSpeakerEmbedder(VoiceEmbedder())
            isAtrium = c.isAtrium
            Notify.rememberRoot(context, root); Notify.schedule(context)
            if (isAtrium) runCatching { AtriumService.start(context) }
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

    /** The app is in front: scan and sync (skipped when this tablet is the atrium). */
    @Synchronized fun start() {
        val c = core ?: return
        if (c.isAtrium) return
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
            status = SyncStatus(j.optBoolean("paired"), j.optString("device"), j.optString("atrium"), j.optString("last_sync"), j.optString("error"), j.optJSONArray("waiting")?.length() ?: 0, j.optBoolean("notebooks"),
                j.optJSONArray("waiting")?.let { a -> (0 until a.length()).map { i -> a.getJSONObject(i).let { "${it.optString("path")}: ${it.optString("reason")}" } } } ?: emptyList())
        }
    }

    /** One sync pass now. Returns what went wrong, or null. Call off the UI thread. */
    fun syncNow(): String? {
        val c = core ?: return "the sync core is not open"
        syncing = true
        return try { c.syncNow(); null } catch (e: Exception) { e.message ?: "could not sync" } finally { syncing = false; refresh() }
    }

    /** True while [search] is looking. */
    var searching by mutableStateOf(false)
        private set

    /** Looks for atriums on the network for two seconds. Call off the UI thread. */
    fun search() {
        searching = true
        try { found = runCatching {
            val a = org.json.JSONArray(Mobile.findAtriums())
            (0 until a.length()).mapNotNull { i -> a.getJSONObject(i).let { o -> o.optJSONArray("addrs")?.optString(0)?.takeIf { it.isNotEmpty() }?.let { addr -> o.optString("name") to addr } } }
        }.getOrDefault(emptyList()) } finally { searching = false }
    }

    /** How the magic words being typed read so far: see [WordReading]. */
    fun readWords(words: String): WordReading = runCatching { WordReading.parse(Mobile.readWords(words)) }.getOrDefault(WordReading.EMPTY)


    /** Starts pairing; [typed] says the address was typed rather than found. Progress shows in [pairing]. */
    fun pair(addr: String, words: String, typed: Boolean) {
        val c = core ?: return
        pairing = PairState.Working
        try {
            c.pair(addr, words, typed, object : PairListener {
                override fun onEmoji(chars: String, names: String) { pairing = PairState.Emoji(chars, names) }
                override fun onFinished(code: String, message: String) { pairing = if (code.isEmpty()) PairState.Idle else PairState.Failed(code, message); refresh(); if (code.isEmpty()) { GettingStarted.complete(null, StartBranch.PAIR); start() } }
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
    override fun deleteEverywhere(id: String) { asked { theCore().deleteEverywhere(id) } }
    override fun clearHere(id: String) { asked { theCore().clearHere(id) } }
    override fun restore(id: String): String = asked { theCore().restoreTrashed(id) }
    override fun forever(id: String) { asked { theCore().deleteForever(id) } }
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

    /** Keeps the tour's first notes, at these paths in the notes folder, as a path called [title]. Not on the UI thread: it waits for them to be written. */
    fun joinFirstNotes(title: String, paths: List<String>) { asked { theCore().joinFirstNotes(title, org.json.JSONArray(paths).toString()) } }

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
    /** The note's id at [rel] for on-device AI: known here even with no atrium. Not on the UI thread. */
    fun idHere(rel: String): String? = core?.let { c -> asked { c.idForPath(rel) }.ifEmpty { null } }
    /** Convert reads notebooks on this tablet (Settings, On-device AI), so it works with no atrium. */
    fun convertsHere(): Boolean = runCatching { core?.convertsHere() ?: false }.getOrDefault(false)
    /** Related notes are found on this tablet: asked for only when the person opens them, never by themselves. */
    fun relatedHere(): Boolean = runCatching { core?.relatedHere() ?: false }.getOrDefault(false)
    /** How far the notes are being read by the on-device linking model, as done to total, or null while nothing is read. Quick. */
    fun linkingProgress(): Pair<Int, Int>? = runCatching {
        val o = JSONObject(core?.nexusHereProgress() ?: return null)
        if (o.optBoolean("reading") && o.optInt("total") > 0) o.optInt("done") to o.optInt("total") else null
    }.getOrNull()
    /** The atrium's Nexus map as its JSON (see core/mobile/convert.go Nexus). Read only; not on the UI thread. */
    fun nexus(): String = asked { theCore().nexus() }
    /** The map kept on this device, or "" when none is: read at once, never asking the atrium. Off the main thread. */
    fun nexusKept(): String = theCore().nexusKept()
    /** The atrium's side of pairing a new device from this one (PairOther.kt): step "" for how it stands, or "open", "approve" or "cancel". Not on the UI thread. */
    fun pairOther(step: String): OtherPairing = asked { OtherPairing.parse(theCore().pairOther(step)) }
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

    // ---- Storage states (see core/mobile/storage.go): notes on the atrium that are not on this tablet, the storage and maid settings, and searching the atrium. Not on the UI thread. ----

    /** A note on the atrium that is not on this tablet: [path] is a notebook's folder (Folder/Name.ink) or the file's path, with slashes; [kind] is "markdown", "ink" or "pdf"; [downloading] says it was asked for and is not here yet. */
    data class NotHere(val id: String, val path: String, val kind: String, val downloading: Boolean)
    /** The notes not on this tablet (none while unpaired). */
    /** The ID of every note on this tablet, by its path in the notes folder (a notebook's by its folder): [idFor] for many files at once. Not for the UI thread. */
    fun idsByPath(): Map<String, String> {
        val c = core ?: return emptyMap()
        return asked { val o = JSONObject(c.noteIDsJSON()); o.keys().asSequence().associateWith { o.getString(it) } }
    }

    fun notHere(): List<NotHere> = notHereJson()?.let(::parseNotHere).orEmpty()
    /** The same as the core gives it; null while it is still opening. */
    fun notHereJson(): String? = core?.let { asked { it.notHereJSON() } }
    fun parseNotHere(json: String): List<NotHere> {
        val a = org.json.JSONArray(json)
        return (0 until a.length()).map { i -> a.getJSONObject(i).let { NotHere(it.getString("id"), it.getString("path"), it.optString("kind"), it.optBoolean("downloading")) } }
    }

    // ---- What a page last read from the core (LastShown.swift): shown at once the next time, until the fresh answer takes
    // its place. In the cache folder, and only ever used for the notes folder it was read for. ----

    private fun lastFile(what: String) = java.io.File(context.cacheDir, "last-$what.txt")
    fun lastShown(what: String): String? = runCatching { lastFile(what).readText() }.getOrNull()?.takeIf { it.startsWith("${root.path}\n") }?.substringAfter('\n')
    /** Keeps [json] for [lastShown]. Not on the UI thread. */
    @Synchronized fun keepShown(what: String, json: String) {
        runCatching {
            val tmp = java.io.File(context.cacheDir, "last-$what.tmp")
            tmp.writeText("${root.path}\n$json")
            tmp.renameTo(lastFile(what))
        }
    }
    /** "Download to this device": kept here for good. False means it could not come now and comes at a later sync. */
    fun download(id: String): Boolean = asked { theCore().download(id) }.also { changes.trySend(Unit) }
    /** Opening a note: one not on this tablet comes here as cached (it may be cleared again to make room). False means it comes at a later sync. A note already here is only marked as opened. */
    fun openNote(id: String): Boolean = asked { theCore().openNote(id) }.also { changes.trySend(Unit) }

    /** A note already here was opened: a cached one counts as opened now, so it is cleared last. Errors are dropped (it only orders the cache). */
    fun opened(rel: String) { runCatching { val c = core ?: return; if (c.paired()) c.idForPath(rel).takeIf { it.isNotEmpty() }?.let { c.openNote(it) } } }

    /** Version-history settings (as the core's settings.History). Zero limits are off; [period] is "", "day", "week" or "month". */
    data class History(val on: Boolean, val windowMinutes: Int, val maxVersions: Int, val maxAgeDays: Int, val perPeriod: Int, val period: String)
    /**
     * This tablet's storage and maid settings. [onlineOnly] holds the kinds kept on the atrium only: all three is the default, "ink" and "pdf" is
     * Keep text on this device, none is Full sync. [cacheLimitMb] 0 is no limit. [trashDays] and [history] null mean the atrium's, shown in
     * [atriumTrashDays] and [atriumHistory] (only shown, never saved).
     */
    data class Storage(val onlineOnly: Set<String>, val cacheLimitMb: Int, val maidOff: Boolean, val trashDays: Int?, val history: History?, val atriumTrashDays: Int, val atriumHistory: History, val fullSyncPending: Boolean = false)
    fun storage(): Storage = asked {
        val o = JSONObject(theCore().storageJSON())
        val kinds = o.optJSONArray("online_only")
        Storage((0 until (kinds?.length() ?: 0)).map { kinds!!.getString(it) }.toSet(), o.optInt("cache_limit_mb"), o.optBoolean("maid_off"),
            if (o.isNull("trash_retention_days")) null else o.optInt("trash_retention_days"),
            o.optJSONObject("history")?.let(::history), o.optInt("atrium_trash_retention_days"), history(o.optJSONObject("atrium_history") ?: JSONObject()), o.optBoolean("full_sync_pending"))
    }
    /** Queues every note not here to download when a switch to Full sync did not finish ([Storage.fullSyncPending]), and syncs. Not for the UI thread. */
    fun continueFullSync() { asked { theCore().continueFullSync() }; changes.trySend(Unit) }

    /** A note whose files were all removed from the notes folder outside the app: [paths] are where they were. */
    data class Missing(val id: String, val paths: List<String>)
    /** The notes missing from the notes folder; empty when not paired. Not for the UI thread. */
    fun missing(): List<Missing> {
        val c = core ?: return emptyList()
        if (!c.paired()) return emptyList()
        return asked {
            val a = org.json.JSONArray(c.missingJSON())
            (0 until a.length()).map { i -> a.getJSONObject(i).let { o -> val p = o.getJSONArray("paths"); Missing(o.getString("id"), (0 until p.length()).map(p::getString)) } }
        }
    }
    /** Brings a missing note back from the atrium, on the sync this starts. Throws an IOException that says why not. Not for the UI thread. */
    fun getBack(id: String) { asked { theCore().getBack(id) }; changes.trySend(Unit) }
    /** Deletes a missing note everywhere (to the trash, as every delete). Throws an IOException that says why not. Not for the UI thread. */
    fun deleteMissing(id: String) { asked { theCore().deleteMissing(id) }; changes.trySend(Unit) }
    /** Saves and applies [s]; switching to Full sync starts downloading every note not here. Throws an IOException that says why a value was refused (nothing is saved then). */
    fun setStorage(s: Storage) {
        val o = JSONObject()
        o.put("online_only", org.json.JSONArray(s.onlineOnly.toList()))
        o.put("cache_limit_mb", s.cacheLimitMb)
        o.put("maid_off", s.maidOff)
        o.put("trash_retention_days", s.trashDays ?: JSONObject.NULL)
        o.put("history", s.history?.let { h -> JSONObject().put("on", h.on).put("window_minutes", h.windowMinutes).put("max_versions", h.maxVersions).put("max_age_days", h.maxAgeDays).put("per_period", h.perPeriod).put("period", h.period) } ?: JSONObject.NULL)
        asked { theCore().setStorage(o.toString()) }
        changes.trySend(Unit)
    }
    private fun history(o: JSONObject) = History(o.optBoolean("on"), o.optInt("window_minutes"), o.optInt("max_versions"), o.optInt("max_age_days"), o.optInt("per_period"), o.optString("period"))

    /** A match from the atrium's search: [snippet] marks each matched word between \u0001 and \u0002; [page] is 1-based for a notebook hit. */
    data class AtriumHit(val id: String, val title: String, val path: String, val snippet: String, val page: Int = 0)
    /** Searches the atrium, so notes not on this tablet are found too. Null when it cannot be asked (offline, unpaired, an older atrium): search only what is here then. */
    fun searchAtrium(q: String): List<AtriumHit>? {
        val c = core ?: return null
        if (!c.paired()) return null
        return runCatching {
            val a = JSONObject(c.searchAtrium(q)).optJSONArray("hits")
            (0 until (a?.length() ?: 0)).map { i -> a!!.getJSONObject(i).let { AtriumHit(it.getString("id"), it.optString("title"), it.optString("path"), it.optString("snippet"), it.optInt("page", 0)) } }
        }.getOrNull()
    }

    /** Asks the atrium, or the on-device linking model, for the notes closest in meaning to [q], best first. Fails with a message for the person (no linking reader, offline, unpaired). */
    fun searchMeaning(q: String): Result<List<AtriumHit>> {
        val c = core ?: return Result.failure(java.io.IOException(MEANING_NEEDS))
        if (!c.paired() && !relatedHere()) return Result.failure(java.io.IOException(MEANING_NEEDS))
        return runCatching {
            val a = JSONObject(c.searchMeaning(q)).optJSONArray("hits")
            (0 until (a?.length() ?: 0)).map { i -> a!!.getJSONObject(i).let { AtriumHit(it.getString("id"), it.optString("title"), it.optString("path"), "") } }
        }.recoverCatching { e ->
            throw java.io.IOException(when {
                relatedHere() -> e.message ?: "The on-device linking model could not search your notes."
                e.message.orEmpty().startsWith("no_reader:") -> "Searching by meaning needs a linking reader on the atrium (Settings, AI), or the on-device linking model (Settings, On-device AI)."
                else -> "Can't reach the atrium to search by meaning right now. Get the on-device linking model in Settings, On-device AI to search on this device."
            })
        }
    }

    // ---- Paths through notes, shown in the Nexus (see core/mobile/paths.go). Not on the UI thread: they scan the folder. They throw an IOException that says why, for the person. ----

    /** A path in the list: [path] is its file, with slashes; [modified] in epoch milliseconds; [about] its description's first line. */
    data class PathListed(val id: String, val title: String, val path: String, val modified: Long, val stops: Int = 0, val about: String = "")
    /** One stop of a path. [path] is the link as written, relative to the path's own folder. [state] is "here", "not_here" (Download), "trash" (Restore) or "missing"; it is only shown, never saved. */
    data class PathEntry(val title: String, val path: String, val id: String, val comment: String, val state: String = "", val from: List<String> = emptyList())
    /** An opened path; [path] is its own file, with slashes, which its links are relative to. Save it with [version] as the base. A path with [conflict] can't be saved here: it is settled in the Markdown editor. */
    data class PathDoc(val id: String, val path: String, val version: String, val conflict: Boolean, val title: String, val description: String, val entries: List<PathEntry>, val overview: PathOverview? = null)

    /** The paths on this device, by title. */
    fun paths(): List<PathListed> = asked {
        val a = org.json.JSONArray(theCore().pathsJSON())
        (0 until a.length()).map { i -> a.getJSONObject(i).let { PathListed(it.getString("id"), it.optString("title"), it.optString("path"), runCatching { java.time.Instant.parse(it.getString("modified")).toEpochMilli() }.getOrDefault(0L), it.optInt("stops"), it.optString("about")) } }
    }
    /** Opens a path; links to notes moved or renamed since are fixed and saved. */
    fun openPath(id: String): PathDoc = asked {
        val o = JSONObject(theCore().pathJSON(id))
        val a = o.optJSONArray("entries")
        PathDoc(o.getString("id"), o.optString("path"), o.getString("version"), o.optBoolean("conflict"), o.optString("title"), o.optString("description"),
            (0 until (a?.length() ?: 0)).map { i ->
                a!!.getJSONObject(i).let {
                    val f = it.optJSONArray("from")
                    val from = (0 until (f?.length() ?: 0)).map { j -> f!!.getString(j) }
                    PathEntry(it.optString("title"), it.optString("path"), it.optString("id"), it.optString("comment"), it.optString("state"), from)
                }
            },
            o.optJSONObject("overview")?.let { e ->
                val skip = e.optJSONArray("skip")
                PathOverview(e.optString("text"), e.optString("made"), (0 until (skip?.length() ?: 0)).map { skip!!.getString(it) }, e.optString("extra"), e.optBoolean("stale"))
            })
    }
    /** Saves the whole path against [base] (the version it was opened at) and returns the new version. If the file changed since, nothing is written: open it again. */
    /** [overview] null leaves the file's overview as it is; an overview with no text removes it. */
    fun savePath(id: String, title: String, description: String, entries: List<PathEntry>, base: String, overview: PathOverview? = null): String {
        val a = org.json.JSONArray()
        entries.forEach { e ->
            val obj = JSONObject().put("title", e.title).put("path", e.path).put("id", e.id).put("comment", e.comment)
            if (e.from.isNotEmpty()) obj.put("from", org.json.JSONArray(e.from))
            a.put(obj)
        }
        val o = JSONObject().put("title", title).put("description", description).put("entries", a).put("base", base)
        if (overview != null) o.put("overview", JSONObject().put("text", overview.text).put("made", overview.made).put("skip", org.json.JSONArray(overview.skip)).put("extra", overview.extra))
        return asked { theCore().savePath(id, o.toString()) }.also { changes.trySend(Unit) }
    }
    /** The core's ID of the note at [rel] (with slashes, from the top of the notes folder), or "" when it has none yet. Works unpaired. */
    fun noteId(rel: String): String = asked { theCore().idForPath(rel) }

    /** The atrium's reader's overview of a path whose stops are [ids], in order. Slow: it may take minutes. */
    fun pathOverview(ids: List<String>): PathOverview = asked {
        val o = JSONObject(theCore().pathOverviewJSON(org.json.JSONArray(ids).toString()))
        val skip = o.optJSONArray("skip")
        PathOverview(o.optString("text"), o.optString("made"), (0 until (skip?.length() ?: 0)).map { skip!!.getString(it) })
    }

    /** Makes a new, empty path called [title] in the Paths folder and returns its id. */
    fun newPath(title: String): String = asked { theCore().newPath(title) }.also { changes.trySend(Unit) }

    // ---- A note's sticky notes and to-dos (see core/mobile/cards.go). Not on the UI thread. ----

    /** The cards of the note [id]. */
    fun cards(id: String): NoteCardsLoaded = asked { NoteCards.parse(theCore().cardsJSON(id)) }
    /** Puts [card] into the note [id] (a new one at [at], or at the end when [at] is below 0; one with the id of a card there replaces it). */
    fun putCard(id: String, card: NoteCard, at: Int = -1): NoteCardsLoaded = asked { NoteCards.parse(theCore().putCard(id, NoteCards.toJson(card), at.toLong())) }.also { changes.trySend(Unit) }
    /** Takes the card [cardId] away from the note [id]. */
    fun removeCard(id: String, cardId: String): NoteCardsLoaded = asked { NoteCards.parse(theCore().removeCard(id, cardId)) }.also { changes.trySend(Unit) }

    /** A path the atrium suggests: [steps] in order, each a note's id, title, path on the atrium (with slashes) and the AI's note about it. */
    data class SuggestedPath(val key: String, val title: String, val about: String, val steps: List<SuggestedStep>)
    data class SuggestedStep(val id: String, val title: String, val path: String, val note: String)
    /** The paths the atrium suggests; empty when it can't be asked (unpaired, offline, an older atrium) or suggests none. */
    fun suggestedPaths(): List<SuggestedPath> {
        val c = core ?: return emptyList()
        if (!c.paired()) return emptyList()
        return runCatching {
            val a = JSONObject(c.suggestedJSON()).optJSONArray("suggested")
            (0 until (a?.length() ?: 0)).map { i ->
                a!!.getJSONObject(i).let { o ->
                    val s = o.optJSONArray("steps")
                    SuggestedPath(o.getString("key"), o.optString("title"), o.optString("about"),
                        (0 until (s?.length() ?: 0)).map { j -> s!!.getJSONObject(j).let { SuggestedStep(it.getString("id"), it.optString("title"), it.optString("path"), it.optString("note")) } })
                }
            }
        }.getOrDefault(emptyList())
    }
    /** Not now: the atrium does not offer it again while its notes stay the same. */
    fun dismissSuggested(key: String) { asked { theCore().dismissSuggested(key) } }
    /** Makes the suggested path here, in the Paths folder, and returns its id. */
    fun acceptSuggested(key: String): String = asked { theCore().acceptSuggested(key) }.also { changes.trySend(Unit) }

    /** A preset for adding a PDF: [kind] is "slides", "textbook" or "none"; [folder] is where the notebook goes, with slashes from the top ("" for the folder the person is in); [manual] is read only when asked. */
    data class PdfPreset(val id: String, val name: String, val kind: String, val folder: String, val manual: Boolean)
    /** The atrium's PDF presets, the default first; empty when they can't be asked (unpaired, offline, an older atrium): add the PDF as before then. */
    fun pdfPresets(): List<PdfPreset> {
        val c = core ?: return emptyList()
        if (!c.paired()) return emptyList()
        return runCatching {
            val o = JSONObject(c.pdfPresetsJSON())
            val a = o.optJSONArray("presets")
            val all = (0 until (a?.length() ?: 0)).map { i -> a!!.getJSONObject(i).let { PdfPreset(it.getString("id"), it.optString("name"), it.optString("kind"), it.optString("folder"), it.optBoolean("manual")) } }
            val def = o.optString("default")
            all.sortedBy { if (it.id == def) 0 else 1 }
        }.getOrDefault(emptyList())
    }

    // ---- Moving the atrium, and replacing one that is gone (see AtriumMove.kt). Not on the UI thread. ----

    /** Whether the atrium is moving, and a new atrium to follow. */
    fun atriumMove(): AtriumMove = core?.let { c -> runCatching { AtriumMove.parse(c.status()) }.getOrNull() } ?: AtriumMove.NONE
    /** Follows the new atrium another device confirmed, after the person's tap. Returns what went wrong, or null. */
    fun followMovedAtrium(): String? = try { theCore().followMovedAtrium(); refresh(); null } catch (e: Exception) { e.message ?: "could not follow it" }
    /** Confirms, from this paired tablet, a new atrium that replaces a lost one, with its words; then follows it. Progress shows in [pairing], as when pairing. */
    fun confirmAtrium(addr: String, words: String, typed: Boolean) {
        val c = core ?: return
        pairing = PairState.Working
        try {
            c.confirmAtrium(addr, words, typed, object : PairListener {
                override fun onEmoji(chars: String, names: String) { pairing = PairState.Emoji(chars, names) }
                override fun onFinished(code: String, message: String) { pairing = if (code.isEmpty()) PairState.Idle else PairState.Failed(code, message); refresh() }
            })
        } catch (e: Exception) { pairing = PairState.Failed("error", e.message ?: "could not start") }
    }

    // ---- Audire: recordings in notes (see AudireScreen.kt). Not on the UI thread. ----

    /** Every recording on this device, newest first, and the Audire settings. */
    fun recordings(): Pair<List<AudireListed>, AudireSettings> = asked { Audire.parseList(theCore().audireJSON()) }
    /** The same with the folders inside the Audire folder ("Audire/Work"), made ones and ones holding a recording. */
    fun recordingsAndFolders(json: String): Triple<List<AudireListed>, AudireSettings, List<String>> = asked {
        val (l, s) = Audire.parseList(json)
        Triple(l, s, Audire.parseFolders(json, l))
    }
    /** What [recordingsAndFolders] reads. */
    fun audireJson(): String = asked { theCore().audireJSON() }
    /** Makes a folder inside the Audire folder and returns its path. */
    fun makeAudireFolder(parent: String, name: String): String = asked { theCore().makeAudireFolder(parent, name) }.also { changes.trySend(Unit) }
    /** Moves a note, with its recordings and transcripts, into [folder] ("Audire" or "Audire/Work"); returns its new path. */
    fun moveNote(id: String, folder: String): String = asked { theCore().moveNote(id, folder) }.also { changes.trySend(Unit) }
    /** Deletes a recording's note everywhere: to the trash here, and on the atrium and other devices when they sync. */
    fun deleteRecordingNote(id: String) { asked { theCore().deleteEverywhere(id) }; changes.trySend(Unit) }
    /** A note's recordings, transcripts and filled-out section. */
    fun recordingsOf(id: String): AudireNote = asked { Audire.parseNote(theCore().recordingsJSON(id)) }
    /** Makes a note for a new recording in [folder] ("Audire/Work"; "" is the Audire folder) and returns its id. [kind] is what to write it up as; "" lets Styli choose. */
    fun newRecording(kind: String = "", folder: String = ""): String = asked { theCore().newRecording(kind, folder) }.also { changes.trySend(Unit) }
    /** Copies the finished recording [file] (Ogg Opus) into note [id] and returns the recording's name. */
    fun addRecording(id: String, file: java.io.File): String = asked { theCore().addRecordingFile(id, file.path) }.also { changes.trySend(Unit) }
    /** Saves the transcript; returns whether filling out started by itself. */
    /** Saves a transcript; with no [speaker], the lines are told apart by voice from [raw], the recording's raw audio. */
    fun putTranscript(id: String, audio: String, cues: List<AudireCue>, raw: String, speaker: String = ""): Boolean =
        asked { theCore().putTranscriptCues(id, audio, Audire.cuesJson(cues), speaker, raw) }.also { changes.trySend(Unit) }
    /** The recording's audio file on this device, to play or transcribe again. */
    fun recordingFile(id: String, audio: String): java.io.File = java.io.File(asked { theCore().recordingFile(id, audio) })
    /** Names the speakers of a recording ("you", "1".. to a name; "" puts back You or Speaker N). */
    fun setSpeakers(id: String, audio: String, names: Map<String, String>) { asked { theCore().setSpeakers(id, audio, Audire.namesJson(names)) }; changes.trySend(Unit) }
    /** Renames a recording's note (its file in the Audire folder); returns its new path. The audio keeps its name. */
    fun renameNote(id: String, name: String): String = asked { theCore().renameNote(id, name) }.also { changes.trySend(Unit) }
    /** "Fill out my notes": returns when the section is in the note. [replace] agrees to replace a section edited by hand. */
    fun fillOut(id: String, replace: Boolean) { asked { theCore().fillOut(id, replace) }; changes.trySend(Unit) }

    /** Every kind a recording can be written up as, each with an example. */
    fun speakKinds(): List<SpeakKind> = asked { Audire.kinds(theCore().speakTemplatesJSON()) }

    /** Writes the note's recordings up as [kind]; "" lets Styli choose. Returns when it's in the note. */
    fun writeAs(id: String, kind: String, replace: Boolean) { asked { theCore().writeSpoken(id, "", kind, replace) }; changes.trySend(Unit) }
    fun setAudireTapOnly(tapOnly: Boolean) { asked { theCore().setAudireTapOnly(tapOnly) } }
    /** Settings, Atrium (AtriumSettings.kt): each answers {"hub","reader_keys","ask_password","confirmed","offline"}, or {"need_password":true}. Not on the UI thread. */
    fun atriumSettings(): String = asked { theCore().atriumSettingsJSON() }
    fun setAtriumSettings(patch: String): String = asked { theCore().setAtriumSettings(patch) }
    fun setAtriumReaderKey(task: String, key: String): String = asked { theCore().setAtriumReaderKey(task, key) }
    fun confirmAtriumPassword(password: String): String = asked { theCore().confirmAtriumPassword(password) }
    fun setAudireReader(here: Boolean, server: String, model: String) { asked { theCore().setAudireReader(here, server, model) } }
    /** The speech models, the one in use and a download in progress. */
    fun speech(): SpeechState = asked { Audire.parseSpeech(theCore().speechJSON()) }
    fun downloadSpeechModel(key: String) { asked { theCore().downloadSpeechModel(key) } }
    fun useSpeechModel(path: String) { asked { theCore().useSpeechModel(path) } }
    fun audireNoticeSeen() { asked { theCore().audireNoticeSeen() } }

    // ---- Android as the atrium (docs/ANDROID-ATRIUM.md) ----

    fun enableAtriumMode(): String? = runCatching {
        val c = core ?: error("sync core is not open")
        c.setAtriumMode(true)
        isAtrium = true
    }.exceptionOrNull()?.message

    fun disableAtriumMode(): String? = runCatching {
        val c = core ?: error("sync core is not open")
        c.setAtriumMode(false)
        isAtrium = false
    }.exceptionOrNull()?.message

    fun startAtriumServer(): String? = runCatching {
        val c = core ?: error("sync core is not open")
        val cache = File(context.cacheDir, "atrium-index").apply { mkdirs() }
        c.startAtrium(cache.path, "")
    }.exceptionOrNull()?.message

    fun stopAtriumServer() {
        runCatching { core?.stopAtrium() }
    }

    fun atriumPort(): Int = runCatching { core?.atriumPort()?.toInt() ?: 0 }.getOrDefault(0)
    fun atriumKeyId(): String = runCatching { core?.atriumKeyID().orEmpty() }.getOrDefault("")
    fun atriumName(): String = runCatching { core?.atriumName().orEmpty() }.getOrDefault("Styli")

    fun atriumOpenPairing(): String? = runCatching {
        val c = core ?: error("atrium is not running")
        c.atriumOpenPairing()
    }.exceptionOrNull()?.message

    fun atriumPairingStatus(): String = runCatching { core?.atriumPairingStatus() ?: """{"phase":"idle"}""" }.getOrDefault("""{"phase":"idle"}""")

    fun atriumApprovePairing(match: Boolean): String? = runCatching {
        val c = core ?: error("atrium is not running")
        c.atriumApprovePairing(match)
    }.exceptionOrNull()?.message

    fun atriumCancelPairing() { runCatching { core?.atriumCancelPairing() } }

    fun atriumDevicesJson(): String = runCatching { core?.atriumDevicesJSON() ?: """{"devices":[]}""" }.getOrDefault("""{"devices":[]}""")

    fun atriumRevokeDevice(id: String): String? = runCatching {
        val c = core ?: error("atrium is not running")
        c.atriumRevokeDevice(id)
    }.exceptionOrNull()?.message

    /** Lets a device the notes folder brought ("pending" in [atriumDevicesJson]) sync. */
    fun atriumTrustDevice(id: String): String? = runCatching {
        val c = core ?: error("atrium is not running")
        c.atriumTrustDevice(id)
    }.exceptionOrNull()?.message

    /** Puts back the AI addresses a device changed ("ai_undo" in [atriumDevicesJson] says what that does). */
    fun atriumUndoAI(id: String): String? = runCatching {
        val c = core ?: error("atrium is not running")
        c.atriumUndoAI(id)
    }.exceptionOrNull()?.message

    fun atriumUnrevokeDevice(id: String): String? = runCatching {
        val c = core ?: error("atrium is not running")
        c.atriumUnrevokeDevice(id)
    }.exceptionOrNull()?.message

    // ---- On-device local AI (docs/LOCAL-AI.md) ----

    fun localAIJson(ramMB: Long): String = runCatching { core?.localAIJSON(ramMB) ?: "{}" }.getOrDefault("{}")

    fun setLocalAITask(task: String, enabled: Boolean, backend: String, modelId: String, serverUrl: String, serverModel: String): String? = runCatching {
        val c = core ?: error("sync core is not open")
        c.setLocalAITask(task, enabled, backend, modelId, serverUrl, serverModel)
    }.exceptionOrNull()?.message

    fun downloadLocalModel(modelId: String): String? = runCatching {
        val c = core ?: error("sync core is not open")
        c.downloadLocalModel(modelId)
    }.exceptionOrNull()?.message

    fun deleteLocalModel(modelId: String): String? = runCatching {
        val c = core ?: error("sync core is not open")
        c.deleteLocalModel(modelId)
    }.exceptionOrNull()?.message

    fun useCustomLocalModel(task: String, ggufPath: String, mmprojPath: String): String? = runCatching {
        val c = core ?: error("sync core is not open")
        c.useCustomLocalModel(task, ggufPath, mmprojPath)
    }.exceptionOrNull()?.message

    fun linkNoteHere(noteId: String): String = asked { theCore().linkNoteHere(noteId) }

    /** Whether Audire can tell speakers apart here: the voice model is downloaded (core/mobile/voiceprint.go). */
    fun voiceModelHere(): Boolean = runCatching { org.json.JSONObject(core?.voiceModelJSON() ?: "{}").optBoolean("here") }.getOrDefault(false)
    /** Downloads the voice model (about 30 MB), checked by SHA-256; an error message, or null. Not on the UI thread. */
    fun downloadVoiceModel(): String? = runCatching { theCore().downloadVoiceModel() }.exceptionOrNull()?.message
    fun deleteVoiceModel(): String? = runCatching { theCore().deleteVoiceModel() }.exceptionOrNull()?.message
    fun hasVoiceprint(): Boolean = runCatching { core?.hasVoiceprint() ?: false }.getOrDefault(false)
    fun enrollVoice(wavPath: String): String? = runCatching {
        val c = core ?: error("sync core is not open")
        c.enrollVoice(wavPath)
    }.exceptionOrNull()?.message
    fun deleteVoiceprint(): String? = runCatching {
        val c = core ?: error("sync core is not open")
        c.deleteVoiceprint()
    }.exceptionOrNull()?.message

    /** No call may reach the core from here on: one that did while it closes could start its readers again. A call already in it finishes. */
    @Synchronized fun close() { closed = true; val c = core; core = null; stop(); c?.close(); if (current === this) current = null }
}
