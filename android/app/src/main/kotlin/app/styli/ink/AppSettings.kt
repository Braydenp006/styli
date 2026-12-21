package app.styli.ink

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue

/**
 * The settings the Settings tab changes and the canvas follows. In memory only for now (nothing is saved to disk
 * yet), so they go back to these defaults when the app closes. Levels run 0 off, 1 low, 2 medium, 3 high.
 */
class AppSettings {
    var pLines by mutableIntStateOf(2) // penmanship: how forgiving to be about lines, shapes, and level and upright
    var pShapes by mutableIntStateOf(2)
    var pLevel by mutableIntStateOf(2)
    var pHold by mutableIntStateOf(1) // hold time index into [HOLD_MS]
    var solid by mutableStateOf(false) // selection outline: solid, or dashed
    var gridScroll by mutableStateOf(true) // scrolling over pages: locked to the grid, or seamless
    var section by mutableStateOf(SettingsSection.PENMANSHIP) // which group the Settings tab shows (the Trash screen links to one)
    // The pens: the ones to start with (set in Settings), and as last used. [pens] says which a note opens with.
    var pens by mutableIntStateOf(0) // 0 carry on from the last note, 1 each note keeps its own, 2 always the defaults
    var defPenColor by mutableIntStateOf(0xFF000000.toInt())
    var defPenWidth by mutableIntStateOf(40)
    var defHighlighterColor by mutableIntStateOf(0x99FFEB3B.toInt())
    var defHighlighterWidth by mutableIntStateOf(400)
    var snapToPdfText by mutableStateOf(true) // the highlighter takes in the words of a PDF page instead of drawing freely
    val sidebar = androidx.compose.runtime.mutableStateListOf<String>().apply { addAll(SidebarItems.DEFAULT) } // what is on the tool rail, in order
    val penSaved = androidx.compose.runtime.mutableStateListOf<Int>() // colours kept for the pen
    val highSaved = androidx.compose.runtime.mutableStateListOf<Int>() // colours kept for the highlighter
    val inkSlots = androidx.compose.runtime.mutableStateListOf(*RAIL_INKS.toTypedArray()) // the three colours on the rail
    var clipSamples by mutableStateOf(false) // the test clips were added once
    var penClick by mutableIntStateOf(PenAction.PREVIOUS.ordinal) // what a click of the pen's side button does (index into [PenAction])
    var penHold by mutableIntStateOf(PenAction.NONE.ordinal) // the tool the pen becomes while the button is held
    var doubleTap by mutableIntStateOf(PenAction.UNDO.ordinal) // what double-tapping the page does (index into [PenAction])
    var scribbleErase by mutableStateOf(true) // scribbling back and forth over ink erases it
    var fingerDraw by mutableIntStateOf(0) // drawing with a finger: 0 as the device suits (on for a phone, off for a tablet with a pen), 1 on, 2 off
    var rail by mutableIntStateOf(0) // where the tool rail sits: index into [RailSide]
    var newTemplate by mutableIntStateOf(Paper.NEW_NOTE.number) // what a new note starts on (set from the page settings): paper style, size, orientation
    var newPaper by mutableIntStateOf(PageSizes.Paper.A4.ordinal)
    var newLandscape by mutableStateOf(false)
    var newColor by mutableIntStateOf(0) // the paper colour of a new note; 0 is the default
    var startFit by mutableStateOf(false) // open every note at the top, fitted to the page, instead of where it was left
    var dailyNotes by mutableStateOf(true) // the plus button opens today's note, and a long press of the quick note button does too
    var dailyKind by mutableIntStateOf(0) // what today's note is: 0 like a quick note, 1 handwritten, 2 Markdown
    var penColor by mutableIntStateOf(0xFF000000.toInt())
    var penWidth by mutableIntStateOf(40)
    var highlighterColor by mutableIntStateOf(0x99FFEB3B.toInt())
    var highlighterWidth by mutableIntStateOf(400)
    var scroll by mutableIntStateOf(2) // how far a scroll carries on, index into [GLIDE]
    var nexusPalette by mutableIntStateOf(0) // the Nexus topic colours: index into [NexusPalette.ALL]
    var nexusFade by mutableIntStateOf(1) // how faint notes off a picked path are: index into [FADES]
    var pathSuggestions by mutableStateOf(true) // the Paths section offers suggested paths

    /** The values to keep on disk (the group the screen shows is not one of them). */
    fun snapshot(): Map<String, Any?> = mapOf("pLines" to pLines, "pShapes" to pShapes, "pLevel" to pLevel, "pHold" to pHold, "solid" to solid, "gridScroll" to gridScroll, "scroll" to scroll,
        "pens" to pens, "defPenColor" to defPenColor, "defPenWidth" to defPenWidth, "defHighlighterColor" to defHighlighterColor, "defHighlighterWidth" to defHighlighterWidth, "snapPdf" to snapToPdfText, "newTemplate" to newTemplate, "newPaper" to newPaper, "newLandscape" to newLandscape, "newColor" to newColor, "startFit" to startFit, "dailyNotes" to dailyNotes, "dailyKind" to dailyKind, "rail" to rail, "penClick" to penClick, "penHold" to penHold, "doubleTap" to doubleTap, "scribbleErase" to scribbleErase, "fingerDraw" to fingerDraw, "sidebarV" to 2, "inkSlots" to inkSlots.map { it.toString() }, "clipSamples" to clipSamples, "sidebar" to sidebar.toList(), "penSaved" to penSaved.map { it.toString() }, "highSaved" to highSaved.map { it.toString() },
        "penColor" to penColor, "penWidth" to penWidth, "highlighterColor" to highlighterColor, "highlighterWidth" to highlighterWidth, "nexusPalette" to nexusPalette, "nexusFade" to nexusFade, "pathSuggestions" to pathSuggestions)

    /** Takes back what [snapshot] made; a missing or out-of-range value keeps the default. */
    fun restore(m: Map<String, Any?>) {
        fun level(k: String, size: Int = 4) = (m[k] as? Long)?.toInt()?.takeIf { it in 0 until size }
        level("pLines")?.let { pLines = it }; level("pShapes")?.let { pShapes = it }; level("pLevel")?.let { pLevel = it }
        level("pHold")?.let { pHold = it }; level("scroll")?.let { scroll = it }
        level("nexusPalette", NexusPalette.ALL.size)?.let { nexusPalette = it }
        level("nexusFade", FADES.size)?.let { nexusFade = it }
        (m["pathSuggestions"] as? Boolean)?.let { pathSuggestions = it }
        level("pens", 3)?.let { pens = it }; level("rail")?.let { rail = it }
        level("penClick", PenAction.entries.size)?.let { penClick = it }; level("penHold", PenAction.entries.size)?.let { penHold = it.takeIf { h -> PenAction.entries[h] in PenAction.HOLD } ?: 0 }
        level("doubleTap", PenAction.entries.size)?.let { doubleTap = it }
        (m["scribbleErase"] as? Boolean)?.let { scribbleErase = it }
        level("fingerDraw", 3)?.let { fingerDraw = it }
        (m["inkSlots"] as? List<*>)?.mapNotNull { (it as? String)?.toIntOrNull() }?.takeIf { it.size == 3 }?.let { for (i in 0..2) inkSlots[i] = it[i] }
        (m["clipSamples"] as? Boolean)?.let { clipSamples = it }
        (m["sidebar"] as? List<*>)?.filterIsInstance<String>()?.filter { SidebarItems.def(it) != null }?.let { sidebar.clear(); sidebar.addAll(it) }
        if ((m["sidebarV"] as? Long ?: 0L) < 2L && "lock" !in sidebar) sidebar.add("lock") // the lock button arrived after the first layouts were saved
        (m["penSaved"] as? List<*>)?.mapNotNull { (it as? String)?.toIntOrNull() }?.let { penSaved.clear(); penSaved.addAll(it.take(MAX_SAVED)) }
        (m["highSaved"] as? List<*>)?.mapNotNull { (it as? String)?.toIntOrNull() }?.let { highSaved.clear(); highSaved.addAll(it.take(MAX_SAVED)) }
        (m["startFit"] as? Boolean)?.let { startFit = it }
        (m["dailyNotes"] as? Boolean)?.let { dailyNotes = it }; (m["dailyKind"] as? Long)?.toInt()?.takeIf { it in 0..2 }?.let { dailyKind = it }
        (m["newTemplate"] as? Long)?.toInt()?.takeIf { n -> Paper.STYLES.any { it.number == n } }?.let { newTemplate = it }
        level("newPaper", PageSizes.Paper.entries.size)?.let { newPaper = it }; (m["newLandscape"] as? Boolean)?.let { newLandscape = it }; (m["newColor"] as? Long)?.let { newColor = it.toInt() }
        (m["snapPdf"] as? Boolean)?.let { snapToPdfText = it }
        (m["defPenColor"] as? Long)?.let { defPenColor = it.toInt() }; (m["defHighlighterColor"] as? Long)?.let { defHighlighterColor = it.toInt() }
        (m["defPenWidth"] as? Long)?.toInt()?.takeIf { it in 1..4000 }?.let { defPenWidth = it }
        (m["defHighlighterWidth"] as? Long)?.toInt()?.takeIf { it in 1..4000 }?.let { defHighlighterWidth = it }
        (m["penColor"] as? Long)?.let { penColor = it.toInt() }; (m["highlighterColor"] as? Long)?.let { highlighterColor = it.toInt() }
        (m["penWidth"] as? Long)?.toInt()?.takeIf { it in 1..4000 }?.let { penWidth = it }
        (m["highlighterWidth"] as? Long)?.toInt()?.takeIf { it in 1..4000 }?.let { highlighterWidth = it }
        (m["solid"] as? Boolean)?.let { solid = it }; (m["gridScroll"] as? Boolean)?.let { gridScroll = it }
    }

    /** Whether a finger draws ([fingerDraw]): as chosen, else on for a phone and off for a tablet, which has a pen. */
    fun fingerDraws(context: android.content.Context): Boolean =
        if (fingerDraw == 0) context.resources.configuration.smallestScreenWidthDp < 600 else fingerDraw == 1

    /** Gives a new canvas these settings (it starts with its own defaults). */
    fun applyTo(c: InkCanvasView, file: NoteFile? = null) {
        c.penmanship = penmanship()
        c.scribbleErase = scribbleErase
        c.fingerDraws = fingerDraws(c.context)
        c.snapToText = snapToPdfText
        c.scrollMode = if (gridScroll) ScrollMode.GRID else ScrollMode.SEAMLESS
        c.scrollIntensity = GLIDE[scroll]
        c.solidOutline = solid
        // Which pens a note opens with: the defaults, its own (if it has any yet), or the ones last used.
        val own = if (pens == 1) file?.view else null
        fun mine(k: String) = (own?.get(k) as? Long)?.toInt()
        when {
            pens == 2 || (pens == 1 && own == null) -> { c.penColor = defPenColor; c.penWidth = defPenWidth; c.highlighterColor = defHighlighterColor; c.highlighterWidth = defHighlighterWidth }
            pens == 1 -> {
                c.penColor = mine("penColor") ?: defPenColor; c.penWidth = mine("penWidth") ?: defPenWidth
                c.highlighterColor = mine("highlighterColor") ?: defHighlighterColor; c.highlighterWidth = mine("highlighterWidth") ?: defHighlighterWidth
            }
            else -> { c.penColor = penColor; c.penWidth = penWidth; c.highlighterColor = highlighterColor; c.highlighterWidth = highlighterWidth }
        }
        // And where it was left, unless Settings say to start at the top (fitted, which is how a new view begins).
        if (!startFit) c.startView = NoteView.view(file?.view)
        NoteView.tool(file?.view)?.let { c.tool = it }
    }

    /** Takes the pens as the canvas has them now (they are changed from the tool menus), so they are kept. */
    fun captureFrom(c: InkCanvasView) {
        penColor = c.penColor; penWidth = c.penWidth; highlighterColor = c.highlighterColor; highlighterWidth = c.highlighterWidth
    }

    fun penmanship() = ShapeGeometry.Settings(STRENGTH[pLines], STRENGTH[pShapes], STRENGTH[pLevel], HOLD_MS[pHold])

    companion object {
        /** The settings the app runs with, for parts that have no other way to reach them (the tour's app picker). */
        var current: AppSettings? = null
        val STRENGTH = listOf(0f, 0.25f, 1f, 2.5f)
        val HOLD_MS = listOf(300L, 500L, 800L, 1200L)
        val GLIDE = listOf(0.0, 0.5, 1.0, 2.0)
        val LEVELS = listOf("Off", "Low", "Medium", "High")
        /** How faint notes and links off a picked path are drawn, by [nexusFade]: their opacity, and the words Settings shows. */
        val FADES = listOf(0.35f, 0.15f, 0.05f)
        val FADE_NAMES = listOf("A little", "Faint", "Almost hidden")
    }
}
