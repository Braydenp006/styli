package app.styli.ink

import android.app.Activity
import android.content.pm.ApplicationInfo

/**
 * CI's screenshots (.github/workflows/screenshots.yml), as `-styliShots YES -styliSection …` on the iPhone: a debug build
 * started with `--ez styliShots true --ei styliTab N` takes the default notes folder, asks nothing, and opens on tab N
 * (0 Tabularium, 1 Nexus, 2 Audire, 3 Trash, 4 Settings). It starts empty: the sample notes went on 2026-12-29, so the
 * library's pictures show the tour's first start. A release build ignores both.
 */
object Shots {
    var on = false
        private set
    var tab = 0
        private set
    var note = false // open a note on the canvas (`--ez styliNote true`)
        private set
    var panel = false // on the Tabularium with the folder panel open (`--ez styliPanel true`)
        private set
    var audireOpen = false // on the made-up Audire note (`--ez styliAudireOpen true`)
        private set
    var tour: String? = null // one step of the first-run tour (`--es styliTour first`)
        private set
    var settingsSection: String? = null // "localAI" for Settings' On-device AI (`--es styliSettingsSection localAI`)
        private set

    /** The tour's sample notes, for the Nexus in CI's pictures: the store shows the map filled, as the iPhone's does (-styliSample). */
    val sample: TourFeed? by lazy { if (on) runCatching { TourFeed.make(app.styli.core.mobile.Mobile.tourSample()) }.getOrNull() else null }

    fun read(a: Activity) {
        if (a.applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE == 0) return
        on = a.intent.getBooleanExtra("styliShots", false)
        tab = if (on) a.intent.getIntExtra("styliTab", 0).coerceIn(0, 4) else 0
        note = on && a.intent.getBooleanExtra("styliNote", false)
        panel = on && a.intent.getBooleanExtra("styliPanel", false)
        audireOpen = on && a.intent.getBooleanExtra("styliAudireOpen", false)
        tour = if (on) a.intent.getStringExtra("styliTour") else null
        settingsSection = if (on) a.intent.getStringExtra("styliSettingsSection") else null
    }
}
