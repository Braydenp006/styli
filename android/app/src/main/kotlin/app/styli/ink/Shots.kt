package app.styli.ink

import android.app.Activity
import android.content.pm.ApplicationInfo

/**
 * CI's screenshots (.github/workflows/screenshots.yml), as `-styliShots YES -styliSection …` on the iPhone: a debug build
 * started with `--ez styliShots true --ei styliTab N` takes the default notes folder (with its sample notes), asks nothing,
 * and opens on tab N (0 Tabularium, 1 Nexus, 2 Audire, 3 Trash, 4 Settings). A release build ignores both.
 */
object Shots {
    var on = false
        private set
    var tab = 0
        private set

    fun read(a: Activity) {
        if (a.applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE == 0) return
        on = a.intent.getBooleanExtra("styliShots", false)
        tab = if (on) a.intent.getIntExtra("styliTab", 0).coerceIn(0, 4) else 0
    }
}
