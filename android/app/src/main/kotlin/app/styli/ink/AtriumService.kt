package app.styli.ink

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.Uri
import android.net.wifi.WifiManager
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.provider.Settings
import java.io.File

/**
 * Foreground service keeping the Android atrium server alive on the local network (docs/ANDROID-ATRIUM.md, step 4).
 * Uses foregroundServiceType="specialUse" (Android 15 caps dataSync at 6 hours/day), holds a Wi-Fi lock, announces
 * _styli._tcp via [AtriumAnnounce], and restarts after reboot via [AtriumBootReceiver].
 */
class AtriumService : Service() {
    private var wifiLock: WifiManager.WifiLock? = null
    private var announce: AtriumAnnounce? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        startForegroundCompat()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        startForegroundCompat()
        acquireWifiLock()
        Thread {
            val sync = SyncCore.current
            if (sync != null) {
                if (sync.startAtriumServer() == null) {
                    val port = sync.atriumPort()
                    if (port > 0) {
                        val ann = announce ?: AtriumAnnounce(this).also { announce = it }
                        ann.start(sync.atriumName(), sync.atriumKeyId(), port)
                    }
                }
            } else {
                // Started after boot before the UI opened: remember root from Notify prefs and open a standalone core.
                val rootPath = getSharedPreferences("notify", Context.MODE_PRIVATE).getString("root", null)
                if (rootPath != null) {
                    val root = File(rootPath)
                    if (root.isDirectory) {
                        val sc = SyncCore(applicationContext, root, NotebookLock(root))
                        SyncCore.current = sc
                        if (sc.open() && sc.isAtrium && sc.startAtriumServer() == null) {
                            val port = sc.atriumPort()
                            if (port > 0) {
                                val ann = announce ?: AtriumAnnounce(this).also { announce = it }
                                ann.start(sc.atriumName(), sc.atriumKeyId(), port)
                            }
                        }
                    }
                }
            }
        }.start()
        return START_STICKY
    }

    override fun onDestroy() {
        announce?.stop()
        announce = null
        runCatching { wifiLock?.takeIf { it.isHeld }?.release() }
        wifiLock = null
        SyncCore.current?.stopAtriumServer()
        super.onDestroy()
    }

    private fun startForegroundCompat() {
        val nm = getSystemService(NotificationManager::class.java)
        if (nm != null && nm.getNotificationChannel(CHANNEL_ID) == null) {
            nm.createNotificationChannel(
                NotificationChannel(CHANNEL_ID, "Styli atrium", NotificationManager.IMPORTANCE_LOW).apply {
                    description = "Keeps Styli running as your atrium on this network"
                },
            )
        }
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_IMMUTABLE,
        )
        val n = Notification.Builder(this, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.stat_notify_sync)
            .setContentTitle("Styli atrium is running")
            .setContentText("Syncing with your devices on this network")
            .setContentIntent(open)
            .setOngoing(true)
            .build()
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(NOTIF_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        } else {
            startForeground(NOTIF_ID, n)
        }
    }

    @Suppress("DEPRECATION")
    private fun acquireWifiLock() {
        if (wifiLock?.isHeld == true) return
        val wm = applicationContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager ?: return
        val mode = if (Build.VERSION.SDK_INT >= 29) WifiManager.WIFI_MODE_FULL_LOW_LATENCY else WifiManager.WIFI_MODE_FULL_HIGH_PERF
        runCatching {
            wifiLock = wm.createWifiLock(mode, "styli-atrium").apply {
                setReferenceCounted(false)
                acquire()
            }
        }
    }

    companion object {
        private const val CHANNEL_ID = "styli_atrium"
        private const val NOTIF_ID = 7302

        fun start(context: Context) {
            val intent = Intent(context, AtriumService::class.java)
            context.startForegroundService(intent)
        }

        fun stop(context: Context) {
            context.stopService(Intent(context, AtriumService::class.java))
        }

        fun isIgnoringBatteryOptimizations(context: Context): Boolean {
            val pm = context.getSystemService(PowerManager::class.java) ?: return true
            return pm.isIgnoringBatteryOptimizations(context.packageName)
        }

        fun requestBatteryExemption(context: Context) {
            if (isIgnoringBatteryOptimizations(context)) return
            runCatching {
                val intent = Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS).apply {
                    data = Uri.parse("package:${context.packageName}")
                    addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                }
                context.startActivity(intent)
            }
        }
    }
}

/** Restarts [AtriumService] after the tablet reboots and is unlocked, if atrium mode is enabled. */
class AtriumBootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent?) {
        val action = intent?.action ?: return
        if (action != Intent.ACTION_BOOT_COMPLETED && action != Intent.ACTION_USER_UNLOCKED) return
        val modeFile = File(File(context.filesDir, "core"), "atrium-mode")
        if (modeFile.exists()) {
            runCatching { AtriumService.start(context) }
        }
    }
}
