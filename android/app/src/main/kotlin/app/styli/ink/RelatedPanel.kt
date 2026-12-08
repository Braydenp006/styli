package app.styli.ink

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.ui.Alignment
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/**
 * The "Related notes" part of the converted-text sheet: one row per note the atrium's AI found, best first, with its folder and the
 * reason in muted text. A row whose note is on this tablet opens it; one that is not is muted and says so. Nothing shows at all when
 * the atrium has nothing; what is still being looked at is said at the end.
 */
@Composable
fun RelatedSection(ui: RelatedUi, onOpen: (RelatedRow) -> Unit, onDismiss: (RelatedRow) -> Unit, modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    when (ui) {
        is RelatedUi.Rows -> Column(modifier.fillMaxWidth()) { // a plain column: it sits in the sheet's scrolling list, and the atrium sends a few rows
            ui.rows.forEach { RelatedRowView(it, onOpen, onDismiss) }
            ui.waiting?.let { w -> Text(w, Modifier.padding(vertical = 8.dp), color = sty.inkMuted, fontSize = 12.sp) }
        }
        is RelatedUi.Waiting -> Text(ui.text, Modifier.padding(vertical = 8.dp), color = sty.inkMuted, fontSize = 13.sp)
        is RelatedUi.Failed -> Text(ui.message, Modifier.padding(vertical = 8.dp), color = sty.danger, fontSize = 13.sp)
        RelatedUi.None -> {}
    }
}

@Composable
private fun RelatedRowView(row: RelatedRow, onOpen: (RelatedRow) -> Unit, onDismiss: (RelatedRow) -> Unit) {
    val sty = LocalSty.current
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Column(
            Modifier.weight(1f).heightIn(min = 48.dp).let { if (row.local) it.clickable(role = Role.Button, onClick = { onOpen(row) }) else it }
                .semantics { contentDescription = if (row.local) "Related note: ${row.title}" else "Related note: ${row.title}, ${RelatedState.NOT_LOCAL}" }
                .padding(vertical = 6.dp),
        ) {
            Text(row.title.ifBlank { "Untitled" }, color = if (row.local) sty.ink else sty.inkMuted, fontSize = 14.sp, fontWeight = FontWeight.Medium, maxLines = 1)
            if (row.local) {
                if (row.folder.isNotEmpty()) Text(row.folder, color = sty.inkMuted, fontSize = 12.sp, maxLines = 1)
                if (row.reason.isNotEmpty()) Text(row.reason, color = sty.inkMuted, fontSize = 12.sp, maxLines = 2)
            } else Text(RelatedState.NOT_LOCAL, color = sty.inkMuted, fontSize = 12.sp)
        }
        TextButton({ onDismiss(row) }, Modifier.semantics { contentDescription = "${AiFlagsState.NOT_RELATED}: ${row.title}" }) {
            Text(AiFlagsState.NOT_RELATED, color = sty.inkMuted, fontSize = 13.sp)
        }
    }
}
