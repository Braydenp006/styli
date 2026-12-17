package app.styli.ink

import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.view.View
import android.widget.RemoteViews
import org.json.JSONObject
import java.time.LocalDate
import java.time.format.DateTimeFormatter
import java.util.Locale

/** Today's note on the home screen: date, status, open tasks and a preview of the text. */
class DailyNoteWidgetProvider : AppWidgetProvider() {

    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        for (id in ids) update(context, manager, id)
    }

    companion object {

        /** Redraws every daily widget from the snapshot. */
        fun updateAll(context: Context) {
            val manager = AppWidgetManager.getInstance(context) ?: return
            val ids = manager.getAppWidgetIds(ComponentName(context, DailyNoteWidgetProvider::class.java))
            if (ids == null || ids.isEmpty()) return
            for (id in ids) update(context, manager, id)
        }

        private fun update(context: Context, manager: AppWidgetManager, id: Int) {
            val json = WidgetSync.readJson(WidgetSync.dailySnapshot(context))
            val open = json?.optInt("openCount", 0) ?: 0
            val done = json?.optInt("doneCount", 0) ?: 0
            val hasNote = json?.optBoolean("hasNote", false) ?: false
            val hasInk = json?.optBoolean("hasInk", false) ?: false
            val body = body(json)
            val views = RemoteViews(context.packageName, R.layout.widget_daily)
            views.setTextViewText(R.id.widget_date, dateTitle(json?.optString("date").orEmpty()))
            views.setTextViewText(R.id.widget_status, status(open, done, hasNote, hasInk))
            views.setTextViewText(R.id.widget_body, body)
            views.setViewVisibility(R.id.widget_body, if (body.isEmpty()) View.GONE else View.VISIBLE)
            views.setInt(R.id.widget_root, "setBackgroundColor", WidgetSync.surfaceColor(context))
            views.setTextColor(R.id.widget_date, WidgetSync.primaryTextColor(context))
            views.setTextColor(R.id.widget_status, WidgetSync.secondaryTextColor(context))
            views.setTextColor(R.id.widget_body, WidgetSync.primaryTextColor(context))
            views.setOnClickPendingIntent(R.id.widget_root, WidgetSync.appIntent(context, "styli://daily"))
            manager.updateAppWidget(id, views)
        }

        private fun dateTitle(iso: String): String {
            val text = iso.ifEmpty { isoDate(System.currentTimeMillis()) }
            val day = runCatching { LocalDate.parse(text) }.getOrNull() ?: return text
            return day.format(DateTimeFormatter.ofPattern("EEE d MMM", Locale.getDefault()))
        }

        private fun status(open: Int, done: Int, hasNote: Boolean, hasInk: Boolean): String {
            if (open > 0) {
                val tasks = if (open == 1) "1 open task" else "$open open tasks"
                return if (done > 0) "$tasks · $done done" else tasks
            }
            if (hasInk) return "Handwritten daily note"
            if (!hasNote) return "Tap to start today's note"
            return if (done > 0) "No open tasks · $done done" else "No open tasks"
        }

        private fun body(json: JSONObject?): String {
            if (json == null) return ""
            val lines = ArrayList<String>()
            val tasks = json.optJSONArray("tasks")
            if (tasks != null) for (i in 0 until tasks.length()) {
                val task = tasks.optString(i).trim()
                if (task.isNotEmpty()) lines.add("- $task")
            }
            val preview = json.optJSONArray("preview")
            if (preview != null) for (i in 0 until preview.length()) {
                val line = preview.optString(i).trim()
                if (line.isNotEmpty()) lines.add(line)
            }
            return lines.joinToString("\n")
        }
    }
}
