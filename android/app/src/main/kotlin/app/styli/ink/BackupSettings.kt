package app.styli.ink

import android.content.Context
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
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

/**
 * The switch for Android app backup (docs/ANDROID-ATRIUM.md, step 7): off by default, and when on, settings only
 * (StyliBackupAgent). Notes and this device's key never go to Google.
 */
object AppBackupPrefs {
    private fun prefs(c: Context) = c.getSharedPreferences("app_backup", Context.MODE_PRIVATE)
    fun isEnabled(c: Context): Boolean = prefs(c).getBoolean("enabled", false)
    fun setEnabled(c: Context, on: Boolean) { prefs(c).edit().putBoolean("enabled", on).commit(); StyliBackupAgent.changed(c) } // commit: the agent may read it at once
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
            title = { Text("Back up settings to Google?") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
                    Note("Android will back up Styli's settings on this tablet, such as accessibility, to your Google account, so a new tablet can get them back.")
                    Note("Your notes, this device's key and its pairing are never backed up. After a restore, pair this tablet again.")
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
            Text("Back up settings to Google", color = sty.ink, style = MaterialTheme.typography.titleSmall)
            Note(if (enabled) "On: settings only go to your Google account. Notes and this device's key never do." else "Off: nothing of Styli's goes to your Google account.")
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
