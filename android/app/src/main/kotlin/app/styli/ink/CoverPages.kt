package app.styli.ink

import app.styli.ink.proto.PageSet
import app.styli.ink.proto.Template

/**
 * A note's own cover: one extra page drawn in the page editor, kept in the note's folder as `cover.stylog` (a whole-state log of one page,
 * the same format as a page). Without it the Tabularium shows the note's first page. Pictures are not allowed on a cover, so the file
 * stands alone. Covers are always 3:4 portrait so every template fits every note.
 */
object CoverPage {
    const val WIDTH = 15000 // 150 mm
    const val HEIGHT = 20000 // 200 mm

    fun blank(): PageModel = PageModel(PageSet.newBuilder().setWidth(WIDTH).setHeight(HEIGHT).setTemplate(Template.TEMPLATE_BLANK).build())

    /** Everything on [p], as events that rebuild it from nothing, back to front. */
    fun wholeEvents(p: PageModel): List<Ev> = ArrayList<Ev>().apply {
        add(Ev.PageChanged(p.page))
        p.items.forEach { add(Ev.Added(it)) }; p.texts.forEach { add(Ev.TextSet(it)) }; p.tables.forEach { add(Ev.TableSet(it)) }
        p.shapes.forEach { add(Ev.ShapeSet(it)) }; p.connectors.forEach { add(Ev.ConnectorSet(it)) }; p.fills.forEach { add(Ev.FillSet(it)) }
        p.pictures.forEach { add(Ev.PictureSet(it)) }; p.charts.forEach { add(Ev.ChartSet(it)) }; p.highlights.forEach { add(Ev.HighlightSet(it)) }
        p.order.forEachIndexed { i, id -> add(Ev.ZMoved(id, if (i == 0) null else p.order[i - 1])) }
    }

    fun encode(p: PageModel, w: InkLogWriter): ByteArray = w.header() + w.encode(wholeEvents(p))

    fun decode(bytes: ByteArray): PageModel = InkLogReader.read(bytes).page

    /** A separate page with the same content (a cover taken from a template must not be the template). */
    fun copy(p: PageModel): PageModel = decode(encode(p, InkLogWriter("cover")))
}

/** A cover design the person saved to use again. */
class CoverTemplate(val name: String, val page: PageModel)

/** The saved cover designs of this device, kept in `.styli/covers/` (see [Vault.saveCovers]); [version] goes up on every change so it is saved again. */
class CoverShelf(templates: List<CoverTemplate> = emptyList()) {
    var templates: List<CoverTemplate> = templates
        private set
    var version = 0
        private set

    /** Keeps a copy of [page] as a new design called [name] (or "Cover 1", "Cover 2" ... when blank). */
    fun add(name: String, page: PageModel): CoverTemplate {
        val t = CoverTemplate(name.trim().ifEmpty { "Cover ${templates.size + 1}" }, CoverPage.copy(page))
        templates = templates + t; version++
        return t
    }

    fun rename(t: CoverTemplate, name: String) {
        if (name.isBlank()) return
        templates = templates.map { if (it === t) CoverTemplate(name.trim(), it.page) else it }; version++
    }

    fun remove(t: CoverTemplate) { templates = templates.filter { it !== t }; version++ }
}

/** The cover editor is open on [note]'s cover. */
class CoverEdit(val note: NoteFile, val controls: CoverControls)

/** What the Tabularium needs to change covers: the saved designs, and a way to open the cover editor on a note. */
class CoverControls(val shelf: CoverShelf, val vault: Vault, val edit: (NoteFile) -> Unit)
