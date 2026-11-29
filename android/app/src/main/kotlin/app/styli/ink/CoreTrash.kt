package app.styli.ink

/** One note in the sync core's trash (see core/mobile/trash.go). [stillOnAtrium] is "this device only": the atrium has it. */
class CoreTrashed(val id: String, val name: String, val folder: String, val deletedAt: Long, val stillOnAtrium: Boolean)

/**
 * What [Vault] needs from the sync core to delete Markdown files the way DESIGN.md says (Deletes and trash). Every call that
 * can fail throws [java.io.IOException] with a sentence for the person. Nothing here is called until the device is paired:
 * [idFor] gives null for a file the core does not track, and then the app's own trash is used.
 */
interface CoreTrash {
    /** The core's ID for the file at [rel] (a path inside the notes folder, with slashes), or null if it has none or there is no atrium. */
    fun idFor(rel: String): String?
    /** Moves the note to the core's trash; the delete reaches the atrium on the next sync. */
    fun deleteEverywhere(id: String)
    /** Removes the note from this device only, once the atrium confirms it holds exactly this version. */
    fun clearHere(id: String)
    fun list(): List<CoreTrashed>
    /** Puts the note back where it was, and returns its path inside the notes folder. */
    fun restore(id: String): String
    fun forever(id: String)
}
