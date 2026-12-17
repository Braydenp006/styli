package app.styli.ink

import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.widget.RemoteViews

/** The vault's note graph on the home screen, drawn by [WidgetSync.renderNexusBitmap]. */
class NexusChartWidgetProvider : AppWidgetProvider() {

    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        for (id in ids) update(context, manager, id)
    }

    companion object {

        /** Redraws every chart widget from the snapshot. */
        fun updateAll(context: Context) {
            val manager = AppWidgetManager.getInstance(context) ?: return
            val ids = manager.getAppWidgetIds(ComponentName(context, NexusChartWidgetProvider::class.java))
            if (ids == null || ids.isEmpty()) return
            for (id in ids) update(context, manager, id)
        }

        private fun update(context: Context, manager: AppWidgetManager, id: Int) {
            val json = WidgetSync.readJson(WidgetSync.nexusSnapshot(context))
            val notes = json?.optInt("notes", 0) ?: 0
            val links = json?.optInt("links", 0) ?: 0
            val views = RemoteViews(context.packageName, R.layout.widget_nexus)
            views.setTextViewText(R.id.widget_nexus_title, "Nexus")
            views.setTextViewText(R.id.widget_nexus_badge, badge(notes, links))
            views.setImageViewBitmap(R.id.widget_nexus_graph, WidgetSync.renderNexusBitmap(context, 600, 420))
            views.setInt(R.id.widget_nexus_root, "setBackgroundColor", WidgetSync.surfaceColor(context))
            views.setTextColor(R.id.widget_nexus_title, WidgetSync.primaryTextColor(context))
            views.setTextColor(R.id.widget_nexus_badge, WidgetSync.secondaryTextColor(context))
            views.setOnClickPendingIntent(R.id.widget_nexus_root, WidgetSync.appIntent(context, "styli://nexus"))
            manager.updateAppWidget(id, views)
        }

        private fun badge(notes: Int, links: Int): String {
            val noteWord = if (notes == 1) "note" else "notes"
            val linkWord = if (links == 1) "link" else "links"
            return "$notes $noteWord · $links $linkWord"
        }
    }
}
