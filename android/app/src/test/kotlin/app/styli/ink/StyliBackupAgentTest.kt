package app.styli.ink

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

// Settings only: the backup must never list the preference files that point at the notes or anything of the core's.
class StyliBackupAgentTest {
    @Test fun backsUpSettingsOnly() {
        for (f in listOf("styli", "notify", "styli.paths")) assertFalse(f, f in StyliBackupAgent.FILES)
        assertTrue("app_backup" in StyliBackupAgent.FILES) // the switch comes back on with the settings it sent
    }
}
