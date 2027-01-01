package app.styli.ink

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import app.styli.core.mobile.Mobile
import java.io.File
import org.json.JSONObject

/**
 * Notifications from the atrium (docs/NOTIFICATIONS.md, local mode): about every 15 minutes, even with the app closed,
 * [NotifyJob] asks the core what happened on the atrium since the last look and shows one notification per kind the
 * person left on. Nothing goes through Google: the device asks its own atrium over the paired connection.
 */
object Notify {
    /** The atrium's event kinds, what a notification of each is called, and whether it starts on. */
    class Kind(val id: String, val title: String, val many: String, val on: Boolean)
    val KINDS = listOf(
        Kind("conflict", "Conflict", "notes need settling", true),
        Kind("failed", "Failed change", "changes failed", true),
        Kind("rollback", "Rollback", "rollback events", true),
        Kind("aiaddress", "AI address changed", "AI addresses changed", true),
        Kind("device", "Devices", "device events", false),
        Kind("ai", "AI reading", "readings finished", false),
        Kind("zombie", "Zombie files", "deleted files came back", false),
        Kind("maid", "Cleanup", "cleanup events", false),
    )
    private const val CHANNEL = "atrium"
    private const val JOB = 7301

    enum class Mode { LOCAL, CLOUD }

    /** Cloud stays hidden until the app gets a push token (no Firebase yet), so it would only fall back to local. */
    const val CLOUD_READY = false

    private fun prefs(c: Context) = c.getSharedPreferences("notify", Context.MODE_PRIVATE)
    fun isOn(c: Context, k: Kind) = prefs(c).getBoolean(k.id, k.on)
    fun setOn(c: Context, k: Kind, on: Boolean) = prefs(c).edit().putBoolean(k.id, on).apply()
    fun mode(c: Context): Mode = if (CLOUD_READY && prefs(c).getString("mode", "local") == "cloud") Mode.CLOUD else Mode.LOCAL
    fun cloudFallback(c: Context): Boolean = prefs(c).getBoolean("cloud_fallback", false)
    fun setCloudFallback(c: Context, fallback: Boolean) = prefs(c).edit().putBoolean("cloud_fallback", fallback).apply()

    /** Switches between Local and Cloud mode. Local keeps the 15-minute check; Cloud registers when a token is available and falls back to Local if the relay can't be reached. */
    fun setMode(c: Context, m: Mode) {
        prefs(c).edit().putString("mode", if (m == Mode.CLOUD) "cloud" else "local").apply()
        if (m == Mode.LOCAL) {
            setCloudFallback(c, false)
            val root = prefs(c).getString("root", null) ?: return
            Thread { runCatching { Mobile.registerPush(root, File(c.filesDir, "core").path, "android", "") } }.start()
        } else {
            refreshCloudStatus(c)
        }
    }

    /** Checks whether the atrium's push relay is reachable; sets [cloudFallback] if not. Off the UI thread. */
    fun refreshCloudStatus(c: Context, onDone: (() -> Unit)? = null) {
        if (mode(c) != Mode.CLOUD) {
            setCloudFallback(c, false)
            onDone?.invoke()
            return
        }
        val root = prefs(c).getString("root", null)
        if (root == null) {
            setCloudFallback(c, true)
            onDone?.invoke()
            return
        }
        Thread {
            val out = runCatching { JSONObject(Mobile.pushStatus(root, File(c.filesDir, "core").path)) }.getOrNull()
            val ok = out != null && out.optBoolean("relay", false) && !out.optBoolean("offline", true)
            setCloudFallback(c, !ok)
            onDone?.invoke()
        }.start()
    }

    /** The notes folder, kept so the check can find this device's settings with the app closed. */
    fun rememberRoot(c: Context, root: File) = prefs(c).edit().putString("root", root.path).apply()

    /** Starts the check every 15 minutes (Android's shortest); doing it again changes nothing. */
    fun schedule(c: Context) {
        val js = c.getSystemService(JobScheduler::class.java) ?: return
        if (js.getPendingJob(JOB) != null) return
        js.schedule(JobInfo.Builder(JOB, ComponentName(c, NotifyJob::class.java))
            .setPeriodic(15 * 60 * 1000L).setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY).setPersisted(true).build())
    }

    /** Asks the atrium and shows what is new. Off the UI thread. */
    fun check(c: Context) {
        val root = prefs(c).getString("root", null) ?: return
        val out = runCatching { JSONObject(Mobile.newEvents(root, File(c.filesDir, "core").path)) }.getOrNull() ?: return
        val groups = out.optJSONArray("groups") ?: return
        for (i in 0 until groups.length()) {
            val g = groups.getJSONObject(i)
            val k = KINDS.firstOrNull { it.id == g.optString("kind") } ?: continue
            if (isOn(c, k)) post(c, k, g.optInt("count", 1), g.optString("text"))
        }
    }

    private fun post(c: Context, k: Kind, count: Int, text: String) {
        if (Build.VERSION.SDK_INT >= 33 && c.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) return
        val nm = c.getSystemService(NotificationManager::class.java) ?: return
        if (nm.getNotificationChannel(CHANNEL) == null) nm.createNotificationChannel(NotificationChannel(CHANNEL, "Atrium", NotificationManager.IMPORTANCE_DEFAULT))
        val open = PendingIntent.getActivity(c, 0, Intent(c, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP), PendingIntent.FLAG_IMMUTABLE)
        val body = if (count > 1) "$count ${k.many}. The newest: $text" else text
        nm.notify(k.id.hashCode(), android.app.Notification.Builder(c, CHANNEL)
            .setSmallIcon(android.R.drawable.ic_popup_reminder).setContentTitle(k.title).setContentText(body)
            .setStyle(android.app.Notification.BigTextStyle().bigText(body)).setContentIntent(open).setAutoCancel(true).build())
    }
}

/** The 15-minute check, run by Android even while the app is closed. */
class NotifyJob : JobService() {
    override fun onStartJob(p: JobParameters): Boolean {
        Thread { Notify.check(applicationContext); jobFinished(p, false) }.start()
        return true
    }
    override fun onStopJob(p: JobParameters) = true
}

/** Settings, Notifications: how they are sent, and a switch per kind. */
@Composable
internal fun NotificationSettings() {
    val sty = LocalSty.current
    val context = LocalContext.current
    var tick by remember { mutableStateOf(0) } // redraws after a switch changes the saved value
    var askCloud by remember { mutableStateOf(false) }
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { tick++ }
    val mode = remember(tick) { Notify.mode(context) }
    val fallback = remember(tick) { Notify.cloudFallback(context) }
    LaunchedEffect(mode) {
        if (mode == Notify.Mode.CLOUD) Notify.refreshCloudStatus(context) { tick++ }
    }
    if (askCloud) {
        AlertDialog(
            onDismissRequest = { askCloud = false },
            title = { Text("Switch to Cloud notifications?") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
                    Note("Your atrium sends an empty wake-up through Google's push service, and this device then fetches what happened from your atrium.")
                    Note("• Arrives within seconds, even with Styli closed")
                    Note("• The wake-up carries no text and no note content; Google only learns that your device was woken, and when")
                    Note("• Needs internet on your atrium and Google Play services on this device")
                    Note("• Falls back to local checks automatically if the relay can't be reached")
                }
            },
            confirmButton = {
                Button({
                    askCloud = false
                    Notify.setMode(context, Notify.Mode.CLOUD)
                    tick++
                }) { Text("Use Cloud") }
            },
            dismissButton = { TextButton({ askCloud = false }) { Text("Cancel") } },
        )
    }
    if (Notify.CLOUD_READY) {
    Text("How it's sent", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
    SendWay(
        "Local", mode == Notify.Mode.LOCAL,
        "This tablet asks your atrium itself, about every 15 minutes, even with Styli closed.",
        listOf("Nothing goes through Google or anyone else; works on your own network with no internet", "No account or setup", "Can arrive up to about 15 minutes late"),
        onClick = { if (mode != Notify.Mode.LOCAL) { Notify.setMode(context, Notify.Mode.LOCAL); tick++ } },
    )
    SendWay(
        "Cloud", mode == Notify.Mode.CLOUD,
        "Your atrium sends a wake-up through Google's push service, and this device fetches what happened from your atrium.",
        listOf("Arrives within seconds", "The wake-up carries no text; the words come from your atrium", "Needs internet on the atrium and Google Play services here"),
        onClick = { if (mode != Notify.Mode.CLOUD) askCloud = true },
    )
    }
    Text("What to tell you about", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, modifier = if (Notify.CLOUD_READY) Modifier.padding(top = StySize.space3) else Modifier)
    Note(when {
        mode == Notify.Mode.LOCAL -> "Checked about every 15 minutes."
        fallback -> "Cloud isn't reachable right now — falling back to local checks about every 15 minutes."
        else -> "Sent as it happens."
    })
    for (k in Notify.KINDS) {
        val on = remember(tick) { Notify.isOn(context, k) }
        val set = { v: Boolean ->
            Notify.setOn(context, k, v); tick++
            if (v && Build.VERSION.SDK_INT >= 33 && context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) ask.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
        Row(
            Modifier.fillMaxWidth().stySoft(StyShapes.Md).clickable { set(!on) }.padding(StySize.space3),
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3),
        ) {
            Text(k.title, color = sty.ink, style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
            Switch(on, { set(it) }, colors = styleSwitchColors())
        }
    }
}

@Composable
private fun SendWay(name: String, chosen: Boolean, what: String, points: List<String>, onClick: () -> Unit) {
    val sty = LocalSty.current
    Column(
        Modifier.fillMaxWidth().stySoft(StyShapes.Md, sunk = chosen).clickable(onClick = onClick).padding(StySize.space3),
        verticalArrangement = Arrangement.spacedBy(StySize.space1),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(name, color = if (chosen) sty.ink else sty.inkMuted, style = MaterialTheme.typography.titleSmall, modifier = Modifier.weight(1f))
            if (chosen) Text("In use", color = sty.honeyText, style = MaterialTheme.typography.labelSmall)
        }
        Note(what)
        points.forEach { Note("• $it") }
    }
}
