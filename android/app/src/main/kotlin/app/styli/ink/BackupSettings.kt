package app.styli.ink

import android.content.Context
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext

/**
 * Opt-in preference for Android app backup (docs/ANDROID-ATRIUM.md, step 7).
 * Backup is off by default so this device's private key never leaves the tablet
 * without explicit consent.
 */
object AppBackupPrefs {
    private fun prefs(c: Context) = c.getSharedPreferences("app_backup", Context.MODE_PRIVATE)
    fun isEnabled(c: Context): Boolean = prefs(c).getBoolean("enabled", false)
    fun setEnabled(c: Context, on: Boolean) = prefs(c).edit().putBoolean("enabled", on).apply()
}

@Composable
internal fun AppBackupSettings() {
    val sty = LocalSty.current
    val context = LocalContext.current
    var enabled by remember { mutableStateOf(AppBackupPrefs.isEnabled(context)) }
    var askConfirm by remember { mutableStateOf(false) }

    if (askConfirm) {
        AlertDialog(
            onDismissRequest = { askConfirm = false },
            title = { Text("Turn on app backup?") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
                    Note("App backup is off by default for security.")
                    Note("Turning this on allows Android to back up Styli's private app data — including this device's key and, on an atrium, sync metadata for every note — to your Google account.")
                    Note("Your notes themselves live in shared storage and are backed up separately.")
                }
            },
            confirmButton = {
                Button({
                    askConfirm = false
                    enabled = true
                    AppBackupPrefs.setEnabled(context, true)
                }) { Text("Turn on backup") }
            },
            dismissButton = { TextButton({ askConfirm = false }) { Text("Cancel") } },
        )
    }

    Text("App backup", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(top = StySize.space3))
    Row(
        Modifier.fillMaxWidth().stySoft(StyShapes.Md).clickable {
            if (enabled) {
                enabled = false
                AppBackupPrefs.setEnabled(context, false)
            } else {
                askConfirm = true
            }
        }.padding(StySize.space3),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(StySize.space3),
    ) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
            Text("Allow Android app backup", color = sty.ink, style = MaterialTheme.typography.titleSmall)
            Note(if (enabled) "On: this device's key and private settings may be backed up to your Google account." else "Off (recommended): this device's key stays only on this tablet.")
        }
        Switch(enabled, { v ->
            if (!v) {
                enabled = false
                AppBackupPrefs.setEnabled(context, false)
            } else {
                askConfirm = true
            }
        }, colors = styleSwitchColors())
    }
}
