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
        Kind("device", "Devices", "device events", false),
        Kind("ai", "AI reading", "readings finished", false),
        Kind("zombie", "Zombie files", "deleted files came back", false),
        Kind("maid", "Cleanup", "cleanup events", false),
    )
    private const val CHANNEL = "atrium"
    private const val JOB = 7301

    private fun prefs(c: Context) = c.getSharedPreferences("notify", Context.MODE_PRIVATE)
    fun isOn(c: Context, k: Kind) = prefs(c).getBoolean(k.id, k.on)
    fun setOn(c: Context, k: Kind, on: Boolean) = prefs(c).edit().putBoolean(k.id, on).apply()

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
    val ask = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { tick++ }
    Text("How it's sent", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
    SendWay("Local", true, "This tablet asks your atrium itself, about every 15 minutes, even with Styli closed.",
        listOf("Nothing goes through Google or anyone else; works on your own network with no internet", "No account or setup", "Can arrive up to about 15 minutes late"))
    SendWay("Cloud", false, "Not available yet: it needs the Styli relay, which is still being built.",
        listOf("Arrives within seconds", "The wake-up carries no text; the words come from your atrium", "Needs internet on the atrium and Google Play services here"))
    Text("What to tell you about", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(top = StySize.space3))
    Note("Checked about every 15 minutes.")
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
private fun SendWay(name: String, chosen: Boolean, what: String, points: List<String>) {
    val sty = LocalSty.current
    Column(
        Modifier.fillMaxWidth().stySoft(StyShapes.Md, sunk = chosen).padding(StySize.space3),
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
