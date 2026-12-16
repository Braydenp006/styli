package app.styli.ink

import android.app.backup.BackupAgentHelper
import android.app.backup.BackupDataOutput
import android.app.backup.BackupManager
import android.app.backup.SharedPreferencesBackupHelper
import android.content.Context
import android.os.ParcelFileDescriptor

/**
 * Android's app backup, settings only (decided 2026-12-15, docs/ANDROID-ATRIUM.md step 7): when the switch in Settings is on,
 * the preference files in [FILES] go to the person's Google account. Notes, the device key, pairing and the core's files
 * (filesDir) are never listed, and the manifest's rules keep Android's own Auto Backup off, so only this agent runs.
 */
class StyliBackupAgent : BackupAgentHelper() {
    override fun onCreate() {
        addHelper(HELPER, SharedPreferencesBackupHelper(this, *FILES.toTypedArray()))
    }

    override fun onBackup(oldState: ParcelFileDescriptor?, data: BackupDataOutput, newState: ParcelFileDescriptor) {
        if (AppBackupPrefs.isEnabled(this)) { super.onBackup(oldState, data, newState); return }
        // Off: take back whatever an earlier backup sent (a size of -1 deletes the entry), so nothing stays with Google.
        for (f in FILES) data.writeEntityHeader("$HELPER:$f", -1)
    }

    companion object {
        const val HELPER = "prefs"
        /** Settings only: accessibility, whether the tour was seen, and this switch. Never "styli" (the notes folder) or "notify" (it holds that folder's path). */
        val FILES = listOf("styli_a11y", "styli_tour", "app_backup")

        /** Asks Android for a backup soon: after the switch changes (to send or to take back), and at start while it is on. */
        fun changed(c: Context) = BackupManager(c).dataChanged()
    }
}
