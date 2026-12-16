package app.styli.ink

/** The top level folder whose files are the templates (this never makes it: the reader does). */
const val TEMPLATES_FOLDER = "Templates"

/** The top level folder today's note goes in (made the first time one is opened). */
const val DAILY_FOLDER = "Daily"

/** [millis] as YYYY-MM-DD in [zone]. */
fun isoDate(millis: Long, zone: java.time.ZoneId = java.time.ZoneId.systemDefault()): String =
    java.time.Instant.ofEpochMilli(millis).atZone(zone).toLocalDate().toString()

/** [millis] as HH:MM, 24-hour, in [zone]. */
fun hourMinute(millis: Long, zone: java.time.ZoneId = java.time.ZoneId.systemDefault()): String {
    val at = java.time.Instant.ofEpochMilli(millis).atZone(zone)
    return at.hour.toString().padStart(2, '0') + ":" + at.minute.toString().padStart(2, '0')
}

/** [text] with every {{title}}, {{date}} and {{time}} filled in; nothing else changes. */
fun fillTemplate(text: String, title: String, date: String, time: String): String =
    text.replace("{{title}}", title).replace("{{date}}", date).replace("{{time}}", time)

/** Today's note: [template] filled in with the date, or a bare title line when there is no template. */
fun dailyText(template: String?, millis: Long, zone: java.time.ZoneId = java.time.ZoneId.systemDefault()): String {
    val date = isoDate(millis, zone)
    if (template == null || template.isBlank()) return "# $date\n\n"
    return fillTemplate(template, date, date, hourMinute(millis, zone))
}
