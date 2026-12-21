@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package app.styli.ink

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ButtonDefaults
import kotlinx.coroutines.launch
import android.widget.Toast
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.runtime.setValue
import androidx.compose.runtime.getValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.material3.HorizontalDivider
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.unit.dp

/** What the Storage settings show and do (the folder picker lives with the app's start-up code). */
class StorageControls(val path: String, val isDefault: Boolean, val onChoose: () -> Unit, val onDefault: () -> Unit, val onImport: () -> Unit = {}, val notesDir: String = "", val onImportFolder: (String) -> Unit = {}, val onCopyNow: () -> Unit = {})

/** The groups on the Settings sidebar. New settings go in a group (or a new one); the list can keep growing. */
enum class SettingsSection(val label: String, val keywords: String, val icon: String) {
    LOOK_AND_FEEL("Look and feel", "theme dark light colour color appearance app you came from goodnotes notability onenote",
        "M12 3a9 9 0 100 18c1.1 0 1.5-.8 1.5-1.6 0-.9-.7-1.3-.7-2.1 0-.9.7-1.5 1.6-1.5H17a4 4 0 004-4c0-4.4-4-8.8-9-8.8zM7.5 11.5h.01M9.5 7.5h.01M14.5 7h.01M17 10.5h.01"),
    PENMANSHIP("Penmanship", "pen lines shapes level hold selection lasso button double tap scribble erase stylus handwriting", // selection is in penmanship (2026-12-13)
        "M14 4l6 6-8.5 8.5a3 3 0 01-4.2 0l-1.8-1.8a3 3 0 010-4.2zM5.5 18.5L3 21"),
    PAGES("Pages and scrolling", "paper template size orientation scroll grid fit page new note",
        "M5 4h11a3 3 0 013 3v13H8a3 3 0 01-3-3zM5 17a3 3 0 013-3h11"),
    TABULARIUM("Tabularium", "daily note today templates template",
        "M3 20h18M5 20V5h3v15M9.5 20V7h3v13M14 8.2l3-.7 3 12-3 .7z"),
    SIDEBAR("Toolbar", "toolbar rail tools position top bottom left right ink colours",
        "M4 5h16v14H4zM8.5 5v14M5.8 9h1M5.8 12h1M5.8 15h1"),
    TRASH("Trash", "deleted empty keep days",
        "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v6M14 11v6"),
    IMPORT("Import notes", "notability goodnotes samsung notes evernote notion obsidian apple notes zip pdf",
        "M12 4v11M7 10l5 5 5-5M5 20h14"),
    STORAGE("Storage", "folder files location space",
        "M3 13l3-7h12l3 7v5H3zM3 13h18M7 15.5h.01"),
    SYNC("Sync", "pair devices wifi vpn magic words",
        "M4.5 11a7.5 7.5 0 0113.4-4.2L20 9M20 4v5h-5M19.5 13a7.5 7.5 0 01-13.4 4.2L4 15M4 20v-5h5"),
    ATRIUM("Atrium", "server home computer backup ai readers filing linking version history time handover move",
        "M3 9l9-5 9 5zM5.5 9v9M9.8 9v9M14.2 9v9M18.5 9v9M3 20.5h18"),
    LOCAL_AI("On-device AI", "model llama handwriting conversion offline",
        "M10 3l1.6 4.4L16 9l-4.4 1.6L10 15l-1.6-4.4L4 9l4.4-1.6zM18 13l.8 2.2L21 16l-2.2.8L18 19l-.8-2.2L15 16l2.2-.8z"),
    NOTIFICATIONS("Notifications", "alerts reminders",
        "M6 16v-5a6 6 0 0112 0v5l2 2H4zM10 20.5a2 2 0 004 0"),
    NEXUS("Nexus", "map palette paths fade suggested suggestions order graph",
        "M10.8 8.2L7.2 15M13.2 8.2l3.6 6.8M8.5 17.5h7M14.5 6a2.5 2.5 0 11-5 0 2.5 2.5 0 015 0zM8.5 17.5a2.5 2.5 0 11-5 0 2.5 2.5 0 015 0zM20.5 17.5a2.5 2.5 0 11-5 0 2.5 2.5 0 015 0z"),
    ACCESSIBILITY("Accessibility", "motion contrast outlines buttons fields talkback reduce animation",
        "M12 4.5h.01M5 8.5l7 1.5 7-1.5M12 10v4.5M12 14.5L9 20M12 14.5l3 5.5"),
    HELP("Help", "tour help buttons getting started replay",
        "M21 12a9 9 0 11-18 0 9 9 0 0118 0zM9.5 9.5a2.5 2.5 0 114 2c-.9.6-1.5 1.1-1.5 2.2M12 17h.01"),
    ABOUT("About", "version licences privacy legal",
        "M21 12a9 9 0 11-18 0 9 9 0 0118 0zM12 11v6M12 7.5h.01"),
    LATER("Coming later", "coming soon planned",
        "M21 12a9 9 0 11-18 0 9 9 0 0118 0zM12 7v5l3.5 2"),
    DEVELOPERS("For developers", "developer preview cards update review milestone crash getting started",
        "M8 7l-5 5 5 5M16 7l5 5-5 5M14 4l-4 16"),
}

/** Settings' groups, in order, as Brayden drew them (2026-12-19): a card for each under its gold heading. Help and About sit
 *  together at the end, and For developers is a row of its own after them. The same groups as the iPhone's. */
private val SETTINGS_GROUPS: List<Pair<String, List<SettingsSection>>> = listOf(
    "Appearance & Writing" to listOf(SettingsSection.LOOK_AND_FEEL, SettingsSection.PENMANSHIP, SettingsSection.PAGES, SettingsSection.SIDEBAR),
    "Workspace" to listOf(SettingsSection.TABULARIUM, SettingsSection.NEXUS, SettingsSection.ATRIUM, SettingsSection.TRASH),
    "Data & Storage" to listOf(SettingsSection.IMPORT, SettingsSection.STORAGE, SettingsSection.SYNC),
    "System & AI" to listOf(SettingsSection.LOCAL_AI, SettingsSection.NOTIFICATIONS, SettingsSection.ACCESSIBILITY),
    "Help & About" to listOf(SettingsSection.HELP, SettingsSection.ABOUT, SettingsSection.LATER),
    "" to listOf(SettingsSection.DEVELOPERS),
)

/** The groups a search in Settings finds: by name, or by the settings on their page. */
private fun settingsFound(query: String): List<SettingsSection> {
    val words = query.trim().lowercase().split(" ").filter { it.isNotEmpty() }
    return SETTINGS_GROUPS.flatMap { it.second }.filter { g ->
        if (g == SettingsSection.LOCAL_AI && !LOCAL_AI_READY) return@filter false
        val hay = (g.label + " " + g.keywords).lowercase()
        words.all { hay.contains(it) }
    }
}

/** The search over Settings' groups. Enter opens the first group it finds. */
@Composable
private fun SettingsSearch(query: String, onQuery: (String) -> Unit, onFirst: () -> Unit, modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    androidx.compose.material3.OutlinedTextField(
        query, onQuery, modifier.fillMaxWidth(),
        placeholder = { Text("Search settings", color = sty.inkMuted) },
        singleLine = true,
        trailingIcon = if (query.isEmpty()) null else ({
            androidx.compose.material3.TextButton({ onQuery("") }) { Text("Clear", color = sty.inkMuted) }
        }),
        keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(imeAction = androidx.compose.ui.text.input.ImeAction.Search),
        keyboardActions = androidx.compose.foundation.text.KeyboardActions(onSearch = { onFirst() }),
        shape = StyShapes.Md,
    )
}

/**
 * The Settings tab, as Brayden drew it: the groups as cards under gold headings, each row a gold line icon, its name, what
 * it is set to and a chevron. On a phone a row opens its page, with a back button; on a tablet the groups stand on the left
 * and the picked one's page beside them.
 */
@Composable
fun SettingsScreen(s: AppSettings, lib: Library, ui: LibUi, storage: StorageControls, sync: SyncCore, shown: Boolean = true) {
    val sty = LocalSty.current
    var query by rememberSaveable { mutableStateOf("") }
    val found = settingsFound(query)
    if (isPhone()) {
        var open by rememberSaveable { mutableStateOf<String?>(null) }
        val page = open?.let { name -> SettingsSection.entries.firstOrNull { it.name == name } }
        if (page != null) {
            androidx.activity.compose.BackHandler { open = null }
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
                androidx.compose.foundation.layout.Box(
                    Modifier.size(StySize.touch).stySoft(StyShapes.Md).clickable { open = null }.semantics { contentDescription = "Back to Settings" },
                    contentAlignment = Alignment.Center,
                ) { SvgIcon("M15 18l-6-6 6-6", sty.ink, 22.dp) }
                Text(page.label, color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineSmall, maxLines = 1)
            }
            Column(Modifier.fillMaxWidth().fillMaxHeight().padding(top = StySize.space3).verticalScroll(rememberScrollState()).padding(bottom = 110.dp), verticalArrangement = Arrangement.spacedBy(StySize.space3)) {
                SettingsContent(s, lib, ui, storage, sync, shown, heading = false)
            }
            return
        }
        // Room at the end for the section pill, so the last group is never under it.
        Column(Modifier.fillMaxWidth().fillMaxHeight().verticalScroll(rememberScrollState()).padding(bottom = 110.dp)) {
            SettingsHeading()
            SettingsSearch(query, { query = it }, { found.firstOrNull()?.let { s.section = it; open = it.name } }, Modifier.padding(top = StySize.space4))
            SettingsGroups(s, found, compact = false, modifier = Modifier.padding(top = StySize.space4)) { s.section = it; open = it.name }
            if (query.isBlank()) SettingsReviewButton(Modifier.padding(top = StySize.space6))
        }
        return
    }
    LaunchedEffect(query) { if (query.isNotBlank() && found.isNotEmpty() && s.section !in found) s.section = found.first() }
    SettingsHeading()
    Row(Modifier.fillMaxWidth().padding(top = StySize.space4), horizontalArrangement = Arrangement.spacedBy(StySize.space5)) {
        Column(Modifier.width(280.dp), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
            SettingsSearch(query, { query = it }, { found.firstOrNull()?.let { s.section = it } })
            // The groups scroll on a short window (the tablet in landscape): without this the groups below the fold could not be reached.
            Column(Modifier.verticalScroll(rememberScrollState()).padding(vertical = StySize.space2)) {
                SettingsGroups(s, found, compact = true) { s.section = it }
                if (query.isBlank()) SettingsReviewButton(Modifier.padding(top = StySize.space5))
            }
        }
        Column(Modifier.weight(1f).fillMaxHeight().verticalScroll(rememberScrollState()).padding(bottom = StySize.space6), verticalArrangement = Arrangement.spacedBy(StySize.space3)) {
            SettingsContent(s, lib, ui, storage, sync, shown)
        }
    }
}

/** The groups as cards: [compact] beside the page on a tablet (the picked row tinted, no values), otherwise the phone's list. */
@Composable
private fun SettingsGroups(s: AppSettings, found: List<SettingsSection>, compact: Boolean, modifier: Modifier = Modifier, onPick: (SettingsSection) -> Unit) {
    val sty = LocalSty.current
    val context = androidx.compose.ui.platform.LocalContext.current
    Column(modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(if (compact) StySize.space3 else StySize.space4)) {
        if (found.isEmpty()) Text("No settings match.", Modifier.padding(StySize.space3), color = sty.inkMuted)
        for ((title, all) in SETTINGS_GROUPS) {
            val rows = all.filter { it in found }
            if (rows.isEmpty()) continue
            Column(Modifier.fillMaxWidth().styDepth(Depth.Raised, StyShapes.Lg).clip(StyShapes.Lg).background(sty.surface).border(1.dp, sty.edge, StyShapes.Lg).padding(bottom = StySize.space1)) {
                if (title.isNotEmpty()) Text(
                    title.uppercase(), Modifier.padding(start = StySize.space4, end = StySize.space4, top = StySize.space3, bottom = StySize.space1).semantics { heading() },
                    color = sty.honeyText, style = MaterialTheme.typography.labelMedium, letterSpacing = androidx.compose.ui.unit.TextUnit(0.08f, androidx.compose.ui.unit.TextUnitType.Em),
                )
                rows.forEachIndexed { k, g ->
                    if (k > 0) HorizontalDivider(Modifier.padding(start = StySize.space4 + 36.dp, end = StySize.space4), color = sty.border)
                    val on = compact && g == s.section
                    key(g) {
                        Row(
                            Modifier.fillMaxWidth().heightIn(min = StySize.touch + 4.dp).background(if (on) sty.honeyTint.copy(alpha = sty.honeyTint.alpha * 0.6f) else androidx.compose.ui.graphics.Color.Transparent)
                                .clickable { onPick(g) }.padding(horizontal = StySize.space4),
                            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3),
                        ) {
                            SvgIcon(g.icon, sty.honeyText, 22.dp)
                            Text(g.label, Modifier.weight(1f), color = if (on) sty.honeyText else sty.ink, style = MaterialTheme.typography.bodyLarge, maxLines = 1)
                            if (!compact) settingsValue(g, s, context)?.let { Text(it, color = sty.inkMuted, style = MaterialTheme.typography.bodyLarge, maxLines = 1) }
                            StyIcon(Ic.CHEVRON, sty.inkMuted, 18.dp)
                        }
                    }
                }
            }
        }
    }
}

/** What a Settings row shows on its right: what the page is set to, where that is quick to say. */
private fun settingsValue(g: SettingsSection, s: AppSettings, context: android.content.Context): String? = when (g) {
    SettingsSection.LOOK_AND_FEEL -> {
        val dark = (context.resources.configuration.uiMode and android.content.res.Configuration.UI_MODE_NIGHT_MASK) == android.content.res.Configuration.UI_MODE_NIGHT_YES
        StyThemes.load(context)
        val id = if (dark) StyThemes.darkId else StyThemes.lightId
        if (id == StyThemes.CUSTOM_ID) "Your own" else StyThemes.ALL.firstOrNull { it.id == id }?.name
    }
    SettingsSection.TABULARIUM -> if (s.dailyNotes) "Daily notes on" else null
    SettingsSection.ABOUT -> runCatching { context.packageManager.getPackageInfo(context.packageName, 0).versionName }.getOrNull()
    else -> null
}

/**
 * The review button at the bottom of Settings, standing apart from the cards: the raised honey block of the cards' pages.
 * It opens the review page, whose Leave a Review goes on to the store's own page for a review.
 */
@Composable
private fun SettingsReviewButton(modifier: Modifier = Modifier) {
    val sty = LocalSty.current
    Column(modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
        HoneyBlockButton("Leave a review") { ReviewCard.preview() }
        Text("Enjoying Styli? A few words on the store help.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall,
            textAlign = androidx.compose.ui.text.style.TextAlign.Center)
    }
}

@Composable
private fun SettingsHeading() {
    val sty = LocalSty.current
    androidx.compose.foundation.layout.Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
        Text("Settings", Modifier.weight(1f), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineLarge)
        HelpButton(4, "Settings", soft = true)
    }
    Text("Changes apply automatically.", Modifier.padding(top = StySize.space2), color = sty.inkMuted)
}

/**
 * Only the sidebar reads the chosen section, so changing a setting does not rebuild the heading or the sidebar. [across] lays the
 * groups out in a row that scrolls sideways, for a phone.
 */
@Composable
private fun SettingsSidebar(s: AppSettings, found: List<SettingsSection>, across: Boolean = false) {
    val sty = LocalSty.current
    val items: @Composable (Modifier) -> Unit = { width ->
        if (found.isEmpty()) Text("No settings match.", Modifier.padding(StySize.space3), color = sty.inkMuted)
        for (g in found) {
            val on = g == s.section
            key(g) {
                Text(
                    g.label, width.heightIn(min = StySize.touch).stySoft(StyShapes.Md, sunk = on)
                        .clickable { s.section = g }.padding(horizontal = StySize.space3, vertical = StySize.space3),
                    color = if (on) sty.honeyText else sty.ink, style = MaterialTheme.typography.titleMedium, maxLines = if (across) 1 else Int.MAX_VALUE,
                )
            }
        }
    }
    // Spaced and padded for the soft shadows, which a scrolling row would otherwise clip. The standing column scrolls
    // too: on a short window (the tablet in landscape) the groups below the fold could not be reached.
    if (across) Row(Modifier.padding(top = StySize.space3).horizontalScroll(rememberScrollState()).padding(StySize.space2), horizontalArrangement = Arrangement.spacedBy(StySize.space2)) { items(Modifier) }
    else Column(Modifier.width(220.dp).verticalScroll(rememberScrollState()).padding(vertical = StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) { items(Modifier.fillMaxWidth()) }
}

/** Each group is its own composable: a change in one group cannot invalidate the others. */
@Composable
private fun SettingsContent(s: AppSettings, lib: Library, ui: LibUi, storage: StorageControls, sync: SyncCore, shown: Boolean, heading: Boolean = true) {
    val sty = LocalSty.current
    if (heading) Text(s.section.label, color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineSmall)
    when (s.section) {
        SettingsSection.LOOK_AND_FEEL -> { SettingsCard { LookAndFeelSettings() }; ComingFromCard() }
        SettingsSection.PENMANSHIP -> SettingsCard { PenmanshipSettings(s) }
        SettingsSection.PAGES -> SettingsCard { PageSettings(s) }
        SettingsSection.TABULARIUM -> SettingsCard { TabulariumSettings(s) }
        SettingsSection.SIDEBAR -> SidebarEditor(s)
        SettingsSection.TRASH -> { SettingsCard { TrashSettings(lib, ui) }; AtriumSettings(sync, only = "Trash") }
        SettingsSection.IMPORT -> ImportSettings(storage)
        SettingsSection.STORAGE -> StorageSettings(storage, sync)
        SettingsSection.SYNC -> SyncSettings(sync, shown)
        SettingsSection.ATRIUM -> AtriumSettings(sync)
        SettingsSection.LOCAL_AI -> LocalAISettings(sync)
        SettingsSection.NOTIFICATIONS -> SettingsCard { NotificationSettings() }
        SettingsSection.NEXUS -> { SettingsCard { NexusSettings(s) }; AtriumSettings(sync, only = "Paths") }
        SettingsSection.ACCESSIBILITY -> SettingsCard { AccessibilitySettings() }
        SettingsSection.HELP -> HelpSettings()
        SettingsSection.ABOUT -> AboutSettings()
        SettingsSection.LATER -> SettingsCard { for (line in COMING_LATER) Note(line) }
        SettingsSection.DEVELOPERS -> DevelopersCard()
    }
}

@Composable
private fun LookAndFeelSettings() {
    val context = androidx.compose.ui.platform.LocalContext.current
    StyThemes.load(context)
    val sty = LocalSty.current
    Note("Pick a colour scheme for light mode and another for dark mode, or make your own. Styli follows your device's light or dark setting.")
    Text("Light mode", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(top = StySize.space2))
    ThemePickerRow(darkPreview = false, selectedId = StyThemes.lightId) { StyThemes.setLight(context, it) }
    if (StyThemes.lightId == StyThemes.CUSTOM_ID) CustomThemeEditor(dark = false)
    Text("Dark mode", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(top = StySize.space3))
    ThemePickerRow(darkPreview = true, selectedId = StyThemes.darkId) { StyThemes.setDark(context, it) }
    if (StyThemes.darkId == StyThemes.CUSTOM_ID) CustomThemeEditor(dark = true)
}

@Composable
private fun ThemePickerRow(darkPreview: Boolean, selectedId: String, onPick: (String) -> Unit) {
    val customPreview = StyThemes.buildCustomColors(if (darkPreview) StyThemes.customDark else StyThemes.customLight, darkPreview)
    @Composable
    fun chip(id: String, name: String, preview: StyColors) {
        val chosen = id == selectedId
        Row(
            Modifier
                .clip(StyShapes.Md)
                .background(preview.bg)
                .border(if (chosen) 2.dp else 1.dp, if (chosen) preview.honey else preview.borderStrong.copy(alpha = 0.45f), StyShapes.Md)
                .clickable { onPick(id) }
                .padding(horizontal = StySize.space3, vertical = StySize.space2)
                .semantics { contentDescription = "$name${if (chosen) ", selected" else ""}" },
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(StySize.space2),
        ) {
            androidx.compose.foundation.layout.Box(
                Modifier.size(18.dp).clip(androidx.compose.foundation.shape.CircleShape).background(preview.honey)
                    .border(1.dp, preview.ink.copy(alpha = 0.25f), androidx.compose.foundation.shape.CircleShape),
            )
            Text(name, color = preview.ink, style = MaterialTheme.typography.labelLarge)
        }
    }
    FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
        for (scheme in StyThemes.ALL) chip(scheme.id, scheme.name, if (darkPreview) scheme.dark else scheme.light)
        chip(StyThemes.CUSTOM_ID, "Make your own", customPreview)
    }
}

@Composable
private fun CustomThemeEditor(dark: Boolean) {
    val context = androidx.compose.ui.platform.LocalContext.current
    val sty = LocalSty.current
    val spec = if (dark) StyThemes.customDark else StyThemes.customLight
    var editingSlot by remember { mutableStateOf<Pair<String, Int>?>(null) }

    val slots = listOf(
        "Background" to spec.bg,
        "Card & surface" to spec.surface,
        "Accent" to spec.accent,
        "Text" to spec.ink,
        "Muted text" to spec.inkMuted,
    )
    Column(
        Modifier.fillMaxWidth().padding(top = StySize.space2).clip(StyShapes.Md).background(sty.bg.copy(alpha = 0.65f))
            .border(1.dp, sty.border, StyShapes.Md).padding(StySize.space3),
        verticalArrangement = Arrangement.spacedBy(StySize.space2),
    ) {
        for ((label, argb) in slots) {
            Row(
                Modifier.fillMaxWidth().clip(StyShapes.Md).clickable { editingSlot = label to argb }.padding(vertical = StySize.space1),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(label, color = sty.ink, style = MaterialTheme.typography.bodyMedium)
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                    Text("#%06X".format(argb and 0xFFFFFF), color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
                    androidx.compose.foundation.layout.Box(
                        Modifier.size(26.dp).clip(androidx.compose.foundation.shape.CircleShape)
                            .background(androidx.compose.ui.graphics.Color(argb or (0xFF shl 24)))
                            .border(1.5.dp, sty.borderStrong, androidx.compose.foundation.shape.CircleShape),
                    )
                }
            }
        }
        androidx.compose.material3.TextButton({
            StyThemes.setCustom(context, dark, if (dark) StyThemes.DEFAULT_CUSTOM_DARK else StyThemes.DEFAULT_CUSTOM_LIGHT)
        }) { Text("Reset custom colours", color = sty.honeyText) }
    }

    editingSlot?.let { (label, initial) ->
        HsvColorPickerDialog(
            title = label,
            initialArgb = initial,
            onDismiss = { editingSlot = null },
            onPick = { picked ->
                val next = when (label) {
                    "Background" -> spec.copy(bg = picked)
                    "Card & surface" -> spec.copy(surface = picked)
                    "Accent" -> spec.copy(accent = picked)
                    "Text" -> spec.copy(ink = picked)
                    else -> spec.copy(inkMuted = picked)
                }
                StyThemes.setCustom(context, dark, next)
                editingSlot = null
            },
        )
    }
}

@Composable
private fun HsvColorPickerDialog(title: String, initialArgb: Int, onDismiss: () -> Unit, onPick: (Int) -> Unit) {
    val hsv = remember(initialArgb) { FloatArray(3).also { android.graphics.Color.colorToHSV(initialArgb or (0xFF shl 24), it) } }
    var hue by remember(initialArgb) { mutableStateOf(hsv[0]) }
    var sat by remember(initialArgb) { mutableStateOf(hsv[1]) }
    var value by remember(initialArgb) { mutableStateOf(hsv[2]) }
    val curArgb = android.graphics.Color.HSVToColor(floatArrayOf(hue, sat, value))
    val sty = LocalSty.current

    androidx.compose.material3.AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title, fontFamily = DisplayFont) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
                    androidx.compose.foundation.layout.Box(
                        Modifier.size(44.dp).clip(StyShapes.Md).background(androidx.compose.ui.graphics.Color(curArgb))
                            .border(1.dp, sty.borderStrong, StyShapes.Md),
                    )
                    Text("#%06X".format(curArgb and 0xFFFFFF), color = sty.ink, style = MaterialTheme.typography.titleMedium)
                }
                Text("Hue", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
                androidx.compose.material3.Slider(value = hue, onValueChange = { hue = it }, valueRange = 0f..360f)
                Text("Saturation", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
                androidx.compose.material3.Slider(value = sat, onValueChange = { sat = it }, valueRange = 0f..1f)
                Text("Brightness", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
                androidx.compose.material3.Slider(value = value, onValueChange = { value = it }, valueRange = 0f..1f)
            }
        },
        confirmButton = {
            androidx.compose.material3.Button({ onPick(curArgb) }) { Text("Use colour") }
        },
        dismissButton = {
            androidx.compose.material3.TextButton(onDismiss) { Text("Cancel") }
        },
    )
}

@Composable
private fun PenmanshipSettings(s: AppSettings) {
    Note("A line or shape is drawn clean when you hold the pen still at the end of a stroke.")
    Chips("Lines", AppSettings.LEVELS, s.pLines) { s.pLines = it }
    Chips("Shapes", AppSettings.LEVELS, s.pShapes) { s.pShapes = it }
    Chips("Snap to level and upright", AppSettings.LEVELS, s.pLevel) { s.pLevel = it }
    Chips("Hold time", listOf("0.3 s", "0.5 s", "0.8 s", "1.2 s"), s.pHold) { s.pHold = it }
    GesturesSettings(s)
    SelectionSettings(s)
    PenButtonSettings(s)
    PensSettings(s)
}

@Composable
private fun GesturesSettings(s: AppSettings) {
    val sty = LocalSty.current
    Text("Gestures", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(top = StySize.space3))
    val context = androidx.compose.ui.platform.LocalContext.current
    Chips("Draw with your finger", listOf("On", "Off"), if (s.fingerDraws(context)) 0 else 1) { s.fingerDraw = if (it == 0) 1 else 2 }
    Note("One finger draws and two fingers move and zoom the page. A resting palm is still ignored.")
    Chips("Scribble to erase", listOf("On", "Off"), if (s.scribbleErase) 0 else 1) { s.scribbleErase = it == 0 }
    Chips("Double-tap the page", PenAction.entries.map { it.label }, s.doubleTap) { s.doubleTap = it }
    Note("Double-tapping a tool switches to it, and double-tapping again switches back to the tool you were using.")
}

@Composable
private fun PenButtonSettings(s: AppSettings) {
    val sty = LocalSty.current
    Text("Pen button", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(top = StySize.space3))
    Note("The button on the side of the pen. A click is a quick press while the pen hovers or touches; hold it to turn the pen into another tool for as long as you hold it.")
    Chips("When I click it", PenAction.entries.map { it.label }, s.penClick) { s.penClick = it }
    Chips("While I hold it, the pen is", PenAction.HOLD.map { it.label }, PenAction.HOLD.indexOf(PenAction.entries[s.penHold]).coerceAtLeast(0)) { s.penHold = PenAction.HOLD[it].ordinal }
}

@Composable
private fun PensSettings(s: AppSettings) {
    val sty = LocalSty.current
    Text("Pens", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(top = StySize.space3))
    Chips("When a note opens, its pens are", listOf("The ones I used last", "Its own (starting from the defaults)", "Always the defaults"), s.pens) { s.pens = it }
    Note("Defaults. Choosing one here also makes it the pen you used last.")
    Swatches("Pen colour", PEN_COLOURS, s.defPenColor) { s.defPenColor = it; s.penColor = it }
    Chips("Pen width", PEN_WIDTHS.map { it.first }, PEN_WIDTHS.indexOfFirst { it.second == s.defPenWidth }) { s.defPenWidth = PEN_WIDTHS[it].second; s.penWidth = PEN_WIDTHS[it].second }
    Swatches("Highlighter colour", HIGHLIGHT_COLOURS, s.defHighlighterColor) { s.defHighlighterColor = it; s.highlighterColor = it }
    Chips("Highlighter width", HIGHLIGHT_WIDTHS.map { it.first }, HIGHLIGHT_WIDTHS.indexOfFirst { it.second == s.defHighlighterWidth }) { s.defHighlighterWidth = HIGHLIGHT_WIDTHS[it].second; s.highlighterWidth = HIGHLIGHT_WIDTHS[it].second }
}

@Composable
private fun PageSettings(s: AppSettings) {
    Note("Important: seamless scrolling cannot add pages.", special = true)
    Chips("Scrolling over pages", listOf("Grid (pull past the end to add a page)", "Seamless"), if (s.gridScroll) 0 else 1, special = true) { s.gridScroll = it == 0 }
    Chips("Scroll glide", AppSettings.LEVELS, s.scroll) { s.scroll = it }
    Chips("When a note opens", listOf("Where I left off", "At the top, fitted to the page"), if (s.startFit) 1 else 0) { s.startFit = it == 1 }
}

/** Settings, Tabularium: today's note, and what the files in the Templates folder are for. */
@Composable
private fun TabulariumSettings(s: AppSettings) {
    Chips("Daily notes", listOf("On", "Off"), if (s.dailyNotes) 0 else 1) { s.dailyNotes = it == 0 }
    if (s.dailyNotes) Chips("Today's note is", listOf("Like a quick note", "Handwritten", "Markdown"), s.dailyKind) { s.dailyKind = it }
    Note("Today's note is in the Daily folder, named by the date. Open it from the plus button, or hold the quick note button. A note called Daily in the Templates folder is used for a new one.")
    Note("Templates: any note in the Templates folder. New from template on the plus button copies one; in Markdown, {{title}}, {{date}} and {{time}} are filled in.")
}

/** This device's own accessibility settings ([StyA11y]): each follows the system until set here. */
@Composable
private fun AccessibilitySettings() {
    val context = androidx.compose.ui.platform.LocalContext.current
    Note("These follow your device's accessibility settings until you change them here. They are kept on this device only.")
    val outlines = listOf("", "on", "off")
    Chips("Outlines on buttons and fields", listOf("Match high contrast", "Always", "Never"), outlines.indexOf(StyA11y.outlines).coerceAtLeast(0)) { StyA11y.setOutlines(context, outlines[it]) }
    val motion = listOf("", "reduce", "full")
    Chips("Motion", listOf("Match Remove animations", "Reduce motion", "Full motion"), motion.indexOf(StyA11y.motion).coerceAtLeast(0)) { StyA11y.setMotion(context, motion[it]) }
}

@Composable
private fun SelectionSettings(s: AppSettings) {
    val sty = LocalSty.current
    Text("Selection", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(top = StySize.space3))
    Chips("Outline round what the lasso picks", listOf("Dashed", "Solid"), if (s.solid) 1 else 0) { s.solid = it == 1 }
}

/** A settings group's own card: raised off the page, so the options do not lie flat on it. */
@Composable
internal fun SettingsCard(content: @Composable () -> Unit) {
    val sty = LocalSty.current
    Column(
        Modifier.fillMaxWidth().styDepth(Depth.Raised, StyShapes.Lg).clip(StyShapes.Lg).background(sty.surface).border(1.dp, sty.edge, StyShapes.Lg).padding(StySize.space5),
        verticalArrangement = Arrangement.spacedBy(StySize.space3),
    ) { content() }
}

/**
 * Settings, Nexus: every set of topic colours shown with its colours, how faint the notes off a picked path are, and whether
 * the Paths section suggests paths (Paths came over from the itinerarium when the Nexus took over paths).
 */
@Composable
private fun NexusSettings(s: AppSettings) {
    val sty = LocalSty.current
    Text("Topic colours", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
        NexusPalette.ALL.forEachIndexed { i, p ->
            val on = i == s.nexusPalette
            val stops = if (sty.dark) p.dark else p.light
            Column(
                Modifier.width(168.dp).stySoft(StyShapes.Md, sunk = on)
                    .then(if (on) Modifier.border(2.dp, sty.honeyText, StyShapes.Md) else Modifier)
                    .clickable(onClickLabel = p.name) { s.nexusPalette = i }.padding(StySize.space3),
                verticalArrangement = Arrangement.spacedBy(StySize.space2),
            ) {
                Row(Modifier.fillMaxWidth().height(22.dp).clip(StyShapes.Sm)) {
                    stops.forEach { c -> androidx.compose.foundation.layout.Box(Modifier.weight(1f).fillMaxHeight().background(androidx.compose.ui.graphics.Color(c))) }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(StySize.space1), verticalAlignment = Alignment.CenterVertically) {
                    stops.forEach { c -> androidx.compose.foundation.layout.Box(Modifier.size(12.dp).clip(androidx.compose.foundation.shape.CircleShape).background(androidx.compose.ui.graphics.Color(c))) }
                    androidx.compose.foundation.layout.Spacer(Modifier.weight(1f))
                    if (on) Text("In use", color = sty.honeyText, style = MaterialTheme.typography.labelSmall)
                }
                Text(p.name, color = sty.ink, style = MaterialTheme.typography.titleSmall)
            }
        }
    }
    Text("Paths", color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge, modifier = Modifier.padding(top = StySize.space3))
    Row(
        Modifier.fillMaxWidth().stySoft(StyShapes.Md)
            .clickable { s.pathSuggestions = !s.pathSuggestions }.padding(StySize.space3),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3),
    ) {
        Column(Modifier.weight(1f)) {
            Text("Suggested paths", color = sty.ink, style = MaterialTheme.typography.titleSmall)
            Note("The Paths section offers paths put together from notes that belong together. Nothing is saved until you accept one.")
        }
        androidx.compose.material3.Switch(s.pathSuggestions, { s.pathSuggestions = it }, colors = styleSwitchColors())
    }
    Chips("Notes off a picked path", AppSettings.FADE_NAMES, s.nexusFade) { s.nexusFade = it }
}

@Composable
private fun TrashSettings(lib: Library, ui: LibUi) {
    val trashScope = androidx.compose.runtime.rememberCoroutineScope()
    val context = androidx.compose.ui.platform.LocalContext.current
    val sty = LocalSty.current
    Note("Deleted notes stay in the trash until you bring them back or delete them for good. Once you pair with an atrium, it clears old notes after the days set below.")
    Text("${lib.trash.size} file(s) in the trash", color = sty.ink)
    // A destructive action: red, so it reads as special.
    Button(
        { trashScope.launch {
            ui.working = true
            val why = try { purgeItems(lib, lib.trash.toList(), ui.disk) } finally { ui.working = false }
            if (why != null) android.widget.Toast.makeText(context, "Could not empty the trash: $why", android.widget.Toast.LENGTH_LONG).show()
            ui.changed()
        } }, enabled = lib.trash.isNotEmpty(),
        colors = ButtonDefaults.buttonColors(containerColor = sty.danger),
    ) { Text("Empty the trash for good") }
}

@Composable
private fun StorageSettings(storage: StorageControls, sync: SyncCore) {
    val sty = LocalSty.current
    val context = androidx.compose.ui.platform.LocalContext.current
    val copy = Storage.copyTree(context)
    SettingsCard {
        Note("Styli keeps your notes in its own folder on this device, and a copy of them as ordinary files in a folder you choose, so other apps can open them and they stay if Styli is removed.")
        Text(if (copy != null) "Copy in ${Storage.treeName(copy)}" else "No copy yet", color = sty.ink, style = MaterialTheme.typography.titleMedium)
        Text(if (copy != null) "Brought up to date each time you leave Styli." else "Choose a folder, like Documents, to keep one.", color = sty.inkMuted)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space3), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
            Button(storage.onChoose) { Text(if (copy != null) "Choose another folder" else "Choose a folder") }
            if (copy != null) OutlinedButton(storage.onCopyNow) { Text("Copy now") }
            OutlinedButton(storage.onDefault) { Text("Bring notes in from a folder") }
        }
        Note("Nothing is deleted from that folder: a note you delete in Styli stays in the copy. Bringing notes in only adds the ones Styli doesn't have.")
    }
    SyncStorageSettings(sync)
    AppBackupSettings()
}

// Hidden until it worked (2026-12-15): the in-app llama.cpp and voice models were not bundled.
const val LOCAL_AI_READY = true // llama.cpp is in the app (android/llama); mirrors localAIShown in core/mobile/localai.go

/** Settings, Coming later: what is built in part but hidden, and what is planned (the iPhone's list is in SettingsView.swift). */
private val COMING_LATER = listOf(
    "Instant notifications through Google's push service, in place of a check about every 15 minutes.",
    "Storage per notebook.",
)

/** Bringing notes over from another app (see NoteImport). */
@Composable
private fun ImportSettings(storage: StorageControls) {
    Note("Import notes from Notability (.note), Samsung Notes (.sdocx), GoodNotes (.goodnotes), Evernote (.enex), a Notion export (.zip), a PDF (its handwriting made editable), or a .zip into ${NoteImport.FOLDER}. Apple Notes can't be read directly: export its notes as Markdown and zip them, or as PDFs for handwriting.")
    Button(storage.onImport) { Text("Choose files") }
    Note("Audio and unsupported items are skipped; GoodNotes imports handwriting only.")
    ImportFolderSection(storage)
}

/** Pairing this device with an atrium, and what sync is doing once it is. */
@Composable
private fun SyncSettings(sync: SyncCore, shown: Boolean) {
    val sty = LocalSty.current
    val context = androidx.compose.ui.platform.LocalContext.current
    val scope = androidx.compose.runtime.rememberCoroutineScope()
    val io = kotlinx.coroutines.Dispatchers.IO
    val st = sync.status
    androidx.compose.runtime.LaunchedEffect(sync, shown) { while (shown) { // asks only while on screen: the screen is kept when another tab shows
        kotlinx.coroutines.withContext(io) { sync.refresh() }; kotlinx.coroutines.delay(3000) } }
    sync.openError?.let { Note("Sync couldn't start: $it"); return }
    // The setup step's choices (what this device keeps, the room for opened notes), applied once pairing has finished.
    // A newly paired device starts on the default with no limit, so nothing is saved when those were chosen.
    var keep by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableStateOf<StorageChoice?>(null) }
    var keepMb by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableIntStateOf(0) }
    androidx.compose.runtime.LaunchedEffect(st.paired, keep) {
        val k = keep ?: return@LaunchedEffect
        if (!st.paired) return@LaunchedEffect
        keep = null
        kotlinx.coroutines.withContext(io) { runCatching { setupStorage(sync.storage(), k, keepMb)?.let { sync.setStorage(it) } } }
            .onFailure { Toast.makeText(context, "Could not save what this device keeps: ${it.message}. Set it in Settings, Storage.", Toast.LENGTH_LONG).show() }
    }
    if (st.paired) {
        Note(if (st.notebooks) "This device syncs its notes, Markdown and notebooks, with your atrium." else "This device syncs its Markdown notes with your atrium. This atrium does not take notebooks yet.")
        Text(st.atrium, color = sty.ink, style = MaterialTheme.typography.titleMedium)
        Text("This device is called \"${st.device}\" on the atrium.", color = sty.inkMuted)
        Text(if (st.lastSync.isEmpty()) "Not synced yet." else "Last synced ${relativeTimeText(st.lastSync)}.", color = sty.ink)
        if (st.error.isNotEmpty()) Text("Last attempt failed: ${st.error}", color = sty.honeyText)
        if (st.waiting > 0) Note("${st.waiting} ${if (st.waiting == 1) "note is" else "notes are"} waiting; nothing is lost, they sync when the problem clears.")
        st.waitingWhy.take(10).forEach { Text(it, color = sty.inkMuted, style = MaterialTheme.typography.bodySmall) }
        MissingNotes(sync)
        PairOtherSettings(sync, shown)
        AtriumMoveSettings(sync, shown)
        Button({ scope.launch { kotlinx.coroutines.withContext(io) { sync.syncNow() }?.let { Toast.makeText(context, "Could not sync: $it", Toast.LENGTH_LONG).show() } } }, enabled = !sync.syncing) { SteadyText(if (sync.syncing) "Syncing…" else "Sync now", listOf("Syncing…", "Sync now")) }
        Note("The tablet syncs while the app is open.")
        return
    }
    var addr by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf("") }
    var words by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf("") }
    var typed by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf(true) }
    // Pairing takes three steps: find the atrium, set up this device, then the magic words and the emoji. The setup
    // comes before the first sync because changing it later only affects new notes, and the words come last so they
    // are asked for only once the rest is set.
    var step by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableIntStateOf(1) }
    var choice by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableStateOf(StorageChoice.DEFAULT) }
    var roomText by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableStateOf("") }
    var roomError by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf(false) }
    // Look on the network as soon as the form shows, and fill in the atrium if it is the only one found.
    androidx.compose.runtime.LaunchedEffect(shown) { if (shown) {
        kotlinx.coroutines.withContext(io) { sync.search() }
        loneAtrium(sync.found, addr)?.let { addr = it; typed = false }
    } }
    Text("Step $step of 3", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
    when (step) {
        1 -> {
            Text("Find your atrium", color = sty.ink, style = MaterialTheme.typography.titleMedium)
            Note("Pair this tablet with your atrium to sync your notes.")
            androidx.compose.material3.OutlinedTextField(addr, { addr = it.trim(); typed = true }, label = { Text("Atrium address (for example 192.168.2.178:7879)") }, singleLine = true, modifier = Modifier.fillMaxWidth().tourTarget("settings.pair"))
            FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space3), verticalArrangement = Arrangement.spacedBy(StySize.space2), itemVerticalAlignment = Alignment.CenterVertically) {
                OutlinedButton({ scope.launch { kotlinx.coroutines.withContext(io) { sync.search() }; loneAtrium(sync.found, addr)?.let { addr = it; typed = false } } },
                    enabled = !sync.searching) { Text(if (sync.searching) "Looking on this network…" else "Look again") }
                sync.found.forEach { (name, a) -> OutlinedButton({ addr = a; typed = false }) { Text("$name at $a") } }
            }
            if (!sync.searching && sync.found.isEmpty()) Text("No atrium found on this network. Type its address above.", color = sty.inkMuted, style = MaterialTheme.typography.bodySmall)
            Button({ step = 2 }, enabled = addr.isNotEmpty()) { Text("Next") }
        }
        2 -> {
            Text("Set up this tablet", color = sty.ink, style = MaterialTheme.typography.titleMedium)
            Note("Choose these now: a change later only applies to notes that arrive after it. Both are in Settings, Storage too.")
            Chips("What this device keeps of notes from other devices", StorageChoice.entries.map { it.label }, choice.ordinal) { choice = StorageChoice.entries[it] }
            Note(choice.help)
            if (choice != StorageChoice.FULL) { // Full sync keeps every note: nothing to make room for
                Text("Room for opened notes", color = sty.ink, style = MaterialTheme.typography.titleMedium)
                Note("Notes you open that are not kept here stay for later. When they take more than this, the ones opened longest ago are removed from this device; the atrium keeps them.")
                androidx.compose.material3.OutlinedTextField(roomText, { roomText = it; roomError = false }, label = { Text("Limit in GB, empty for no limit") }, singleLine = true, isError = roomError,
                    supportingText = if (roomError) ({ Text("Enter a number of GB, or leave it empty.") }) else null)
            }
            Row(horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
                OutlinedButton({ step = 1 }) { Text("Back") }
                Button({ if (choice == StorageChoice.FULL || parseCacheGb(roomText) != null) step = 3 else roomError = true }) { Text("Next") }
            }
        }
        else -> {
            Text("Magic words", color = sty.ink, style = MaterialTheme.typography.titleMedium)
            Note("On the atrium, choose File, Pair new device (or Settings, Devices): it shows four magic words.")
            // The words are a one-time secret: no autocorrect, and a password-type field so the keyboard does not learn them.
            androidx.compose.material3.OutlinedTextField(words, { words = it }, label = { Text("The four magic words") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
                keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(autoCorrectEnabled = false, keyboardType = androidx.compose.ui.text.input.KeyboardType.Password))
            val reading = if (words.isBlank()) WordReading.EMPTY else sync.readWords(words)
            // The words the one being typed could become: a tap finishes it.
            if (reading.suggest.isNotEmpty()) FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                reading.suggest.forEach { w -> OutlinedButton({ words = completeLastWord(words, w) }) { Text(w) } }
            }
            if (reading.problem.isNotEmpty()) Text(reading.problem, color = sty.honeyText)
            else reading.readsAs(words).takeIf { it.isNotEmpty() }?.let { Text(it, color = sty.inkMuted) }
            Note("The first three letters of a word are enough when they fit only one word. A typo doesn't use the words up.")
            val ready = addr.isNotEmpty() && reading.ready && sync.pairing is PairState.Idle
            Row(horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
                OutlinedButton({ step = 2 }, enabled = sync.pairing is PairState.Idle) { Text("Back") }
                Button({
                    keep = choice; keepMb = parseCacheGb(roomText) ?: 0
                    val a = if (':' in addr) addr else "$addr:7879"
                    scope.launch { kotlinx.coroutines.withContext(io) { sync.pair(a, words, typed) } }
                }, enabled = ready) { Text("Pair") }
            }
        }
    }
    when (val p = sync.pairing) {
        is PairState.Working -> Text("Talking to the atrium…", color = sty.inkMuted)
        is PairState.Failed -> {
            Text(p.message, color = sty.honeyText)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space3), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                if (p.code == "revoked_key") Button({ scope.launch { kotlinx.coroutines.withContext(io) { sync.newKey() }?.let { Toast.makeText(context, it, Toast.LENGTH_LONG).show() }; sync.dismissFailure() } }) { Text("Make a new key and try again") }
                OutlinedButton({ sync.dismissFailure() }) { Text("OK") }
            }
        }
        else -> {}
    }
    (sync.pairing as? PairState.Emoji)?.let { e ->
        androidx.compose.material3.AlertDialog(
            onDismissRequest = {}, title = { Text("Do these match the atrium?") },
            text = { Column(verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
                Text(e.chars, style = MaterialTheme.typography.displaySmall)
                Text(e.names, color = sty.inkMuted)
                Text("Check that the atrium shows the same six symbols in the same order, then approve there too.")
            } },
            confirmButton = { Button({ scope.launch { kotlinx.coroutines.withContext(io) { sync.confirmEmoji(true) } } }) { Text("They match") } },
            dismissButton = { androidx.compose.material3.TextButton({ scope.launch { kotlinx.coroutines.withContext(io) { sync.confirmEmoji(false) } } }) { Text("They don't match") } },
        )
    }
}

/** "5 min ago" for an RFC 3339 time. */
fun relativeTimeText(rfc3339: String): String = runCatching {
    val t = java.time.OffsetDateTime.parse(rfc3339).toInstant().toEpochMilli()
    val m = (System.currentTimeMillis() - t) / 60000
    when { m < 1 -> "just now"; m < 60 -> "$m min ago"; m < 1440 -> "${m / 60} h ago"; else -> "${m / 1440} days ago" }
}.getOrDefault(rfc3339)

private val LEGAL = listOf("privacy" to "Privacy policy", "accessibility" to "Accessibility statement", "licences" to "Open-source licences")

@Composable
private fun AboutSettings() {
    val sty = LocalSty.current
    var doc by rememberSaveable { mutableStateOf<String?>(null) } // a document opened in place of About
    val open = doc
    if (open != null) {
        androidx.activity.compose.BackHandler { doc = null }
        Row(
            Modifier.heightIn(min = StySize.touch).clickable(role = androidx.compose.ui.semantics.Role.Button) { doc = null }.padding(end = StySize.space3),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            SvgIcon(Icons24.BACK, sty.honeyText)
            Text("About", color = sty.honeyText, style = MaterialTheme.typography.titleMedium)
        }
        LegalText(open)
        return
    }
    Text("Version", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
    Text(runCatching { app.styli.core.mobile.Mobile.version() }.getOrElse { "not available: ${it.message}" }, color = sty.ink, style = MaterialTheme.typography.titleMedium)
    SettingsCard {
        LEGAL.forEachIndexed { i, (name, title) ->
            if (i > 0) HorizontalDivider(color = sty.border)
            Row(
                Modifier.fillMaxWidth().heightIn(min = StySize.touch).clickable(role = androidx.compose.ui.semantics.Role.Button) { doc = name },
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(title, Modifier.weight(1f), color = sty.ink, style = MaterialTheme.typography.bodyLarge)
                StyIcon(Ic.CHEVRON, sty.inkMuted, 18.dp)
            }
        }
    }
}

/** Help: the help buttons back on (or off), the tour again, the first things to try, and, for the developer, the update and
 *  review pages as they would look (HelpSettings in SettingsView.swift). */
@Composable
private fun HelpSettings() {
    val sty = LocalSty.current
    val context = androidx.compose.ui.platform.LocalContext.current
    TourState.loadHelpPref(context)
    GettingStarted.load(context)
    SettingsCard {
        Row(
            Modifier.fillMaxWidth().clickable { TourState.setHideHelp(context, !TourState.hideHelp) },
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3),
        ) {
            Column(Modifier.weight(1f)) {
                Text("Show help buttons", color = sty.ink, style = MaterialTheme.typography.titleSmall)
                Note("The question mark on each screen, with its part of the tour and what to try first.")
            }
            androidx.compose.material3.Switch(!TourState.hideHelp, { TourState.setHideHelp(context, !it) }, colors = styleSwitchColors())
        }
        OutlinedButton({ TourState.start(fromIntro = true) }) { Text("Replay tour") }
    }
    SettingsCard {
        Text("Getting started", color = sty.ink, style = MaterialTheme.typography.titleSmall)
        GettingStartedList()
        if (GettingStarted.open.size < StartBranch.entries.size) {
            androidx.compose.material3.TextButton({ GettingStarted.reset(context) }) { Text("Show these under the help buttons again", color = sty.honeyText) }
        }
    }
}

/** The app you came from, on Look and feel: one pick sets the toolbar, scrolling and daily note to feel like it. */
@Composable
private fun ComingFromCard() {
    val sty = LocalSty.current
    SettingsCard {
        Text("The app you came from", color = sty.ink, style = MaterialTheme.typography.titleSmall)
        Note("Picking one sets the toolbar, scrolling and daily note to feel like it. Each can still be changed on its own.")
        ComingFromPicker()
    }
}

/** For developers: each card as it looks when it comes up. Nothing is checked, sent or kept. */
@Composable
private fun DevelopersCard() {
    val context = androidx.compose.ui.platform.LocalContext.current
    SettingsCard {
        Note("Shows each card as it looks when it comes up: a new version, the review page, the 113 and 1,000 notes milestones, the crash page, Getting started and the empty Trash, Audire and Nexus pages. Nothing is checked, sent or kept.")
        androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space2), verticalArrangement = Arrangement.spacedBy(StySize.space2)) {
            OutlinedButton({ UpdateChecker.preview(context) }) { Text("View update screen") }
            OutlinedButton({ ReviewCard.preview() }) { Text("View review screen") }
            OutlinedButton({ ArtCards.preview(ArtCards.Kind.MILESTONE_113) }) { Text("View 113 notes screen") }
            OutlinedButton({ ArtCards.preview(ArtCards.Kind.MILESTONE_1000) }) { Text("View 1,000 notes screen") }
            OutlinedButton({ ArtCards.preview(ArtCards.Kind.CRASH) }) { Text("View crash screen") }
            OutlinedButton({ GettingStarted.showing = true }) { Text("View getting started card") }
            OutlinedButton({ EmptyCards.preview(EmptyCards.Kind.TRASH) }) { Text("View empty Trash") }
            OutlinedButton({ EmptyCards.preview(EmptyCards.Kind.AUDIRE) }) { Text("View empty Audire") }
            OutlinedButton({ EmptyCards.preview(EmptyCards.Kind.NEXUS) }) { Text("View empty Nexus") }
        }
    }
}

/**
 * Renders a legal document (privacy, accessibility, licences) in Styli's card & typography theme:
 * handles `#` / `##` headings, `== Section ==` headers, `Last updated` metadata, `- ` / `* ` bullet lists,
 * and muted copyright / licence blocks.
 */
@Composable
private fun LegalText(name: String) {
    val sty = LocalSty.current
    val paras = remember(name) {
        runCatching { app.styli.core.mobile.Mobile.legal(name) }.getOrDefault("")
            .trim().split(Regex("\n{2,}")).map { it.trim() }.filter { it.isNotEmpty() }
    }
    SettingsCard {
        paras.forEachIndexed { i, p ->
            val mdHead = Regex("^#{1,2}\\s+(.*)$").find(p)?.groupValues?.get(1)
            val eqHead = Regex("^==\\s*(.*?)\\s*==$").find(p)?.groupValues?.get(1)
            val lines = p.lines().map { it.trim() }.filter { it.isNotEmpty() }
            val isBullets = lines.isNotEmpty() && lines.all { it.startsWith("- ") || it.startsWith("* ") }
            val isLicenceBlock = name == "licences" && i > 1 && (p.startsWith("Copyright") || p.startsWith("Permission ") || p.startsWith("Redistribution ") || lines.size >= 3)
            when {
                i == 0 -> Text(mdHead ?: p, color = sty.honeyText, fontFamily = DisplayFont, style = MaterialTheme.typography.headlineSmall) // the one honey thing on the page
                p.startsWith("Last updated") -> Text(p, color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
                mdHead != null || eqHead != null -> {
                    if (i > 1) HorizontalDivider(Modifier.padding(top = StySize.space2), color = sty.border)
                    Text(mdHead ?: eqHead!!, Modifier.padding(top = StySize.space2), color = sty.ink, fontFamily = DisplayFont, style = MaterialTheme.typography.titleLarge)
                }
                isBullets -> {
                    Column(verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
                        for (line in lines) {
                            val item = line.removePrefix("- ").removePrefix("* ").trim()
                            Row(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
                                Text("•", color = sty.inkMuted, style = MaterialTheme.typography.bodyMedium)
                                Text(item, Modifier.weight(1f), color = sty.ink, style = MaterialTheme.typography.bodyMedium)
                            }
                        }
                    }
                }
                isLicenceBlock -> {
                    Text(
                        p,
                        Modifier.fillMaxWidth().clip(StyShapes.Md).background(sty.bg).padding(StySize.space3),
                        color = sty.inkMuted,
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
                else -> Text(p, color = sty.ink, style = MaterialTheme.typography.bodyMedium)
            }
        }
    }
}

/** A line of explanation. [special] makes it honey, like the important settings it sits above. */
@Composable
internal fun Note(text: String, special: Boolean = false) {
    val sty = LocalSty.current
    Text(text, color = if (special) sty.honeyText else sty.inkMuted, style = MaterialTheme.typography.bodyMedium)
}

private val PEN_COLOURS = listOf("Black" to 0xFF000000.toInt(), "Blue" to 0xFF1B3A8A.toInt(), "Red" to 0xFFC0392B.toInt(), "Green" to 0xFF2E7D32.toInt(), "Orange" to 0xFFD9772B.toInt(), "Purple" to 0xFF6A3FA0.toInt())
private val PEN_WIDTHS = listOf("Fine 0.25 mm" to 25, "Medium 0.4 mm" to 40, "Bold 0.6 mm" to 60, "Heavy 1 mm" to 100)
private val HIGHLIGHT_COLOURS = listOf("Yellow" to 0x99FFEB3B.toInt(), "Green" to 0x9969F0AE.toInt(), "Pink" to 0x99FF80AB.toInt(), "Blue" to 0x9980D8FF.toInt(), "Orange" to 0x99FFB74D.toInt())
private val HIGHLIGHT_WIDTHS = listOf("3 mm" to 300, "4 mm" to 400, "6 mm" to 600)

/** A row of colour dots to pick from; the chosen one has a thick ring. */
@Composable
private fun Swatches(label: String, colours: List<Pair<String, Int>>, chosen: Int, onPick: (Int) -> Unit) {
    val sty = LocalSty.current
    Text(label, color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
    Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
        for ((name, c) in colours) {
            val on = c == chosen
            Column(Modifier.clip(StyShapes.Md).clickable { onPick(c) }.padding(StySize.space1), horizontalAlignment = Alignment.CenterHorizontally) {
                androidx.compose.foundation.layout.Box(
                    Modifier.size(40.dp).clip(androidx.compose.foundation.shape.CircleShape).background(androidx.compose.ui.graphics.Color(c))
                        .border(if (on) 3.dp else 1.dp, if (on) sty.ink else sty.borderStrong, androidx.compose.foundation.shape.CircleShape),
                )
                Text(name, color = if (on) sty.ink else sty.inkMuted, style = MaterialTheme.typography.labelSmall)
            }
        }
    }
}

/** Where the tool rail sits and what is on it: reorder, remove, add, with dividers and spaces. */
@Composable
private fun SidebarEditor(s: AppSettings) {
    val sty = LocalSty.current
    Note("Choose where the toolbar sits and which tools appear on it.")
    if (!isPhone()) Chips("Position", RailSide.entries.map { it.label }, s.rail) { s.rail = it } // a phone's toolbar is always at the bottom
    val side = if (isPhone()) RailSide.BOTTOM else RailSide.entries.getOrElse(s.rail) { RailSide.LEFT }
    if (side == RailSide.LEFT || side == RailSide.RIGHT) {
        Row(horizontalArrangement = Arrangement.spacedBy(StySize.space4)) {
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(StySize.space3)) { SidebarList(s) }
            ToolbarPreview(s.sidebar, s.inkSlots, side)
        }
    } else {
        ToolbarPreview(s.sidebar, s.inkSlots, side)
        SidebarList(s)
    }
    Row(horizontalArrangement = Arrangement.spacedBy(StySize.space2)) {
        TextButton(onClick = { s.sidebar.clear(); s.sidebar.addAll(SidebarItems.DEFAULT) }) { Text("Reset to the standard layout") }
    }
    Note("Kept on this device only.")
}

/** The rail's items in order (up, down, remove) and the ones that can be added. */
@Composable
private fun SidebarList(s: AppSettings) {
    val sty = LocalSty.current
    Text("On the rail", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
    // Dividers and spaces can appear more than once, so count each occurrence to give every row its own key.
    val seen = HashMap<String, Int>()
    for ((i, entryKey) in s.sidebar.withIndex()) {
        val d = SidebarItems.def(entryKey) ?: continue
        val n = seen[entryKey] ?: 0
        seen[entryKey] = n + 1
        key("$entryKey#$n") {
            Row(Modifier.fillMaxWidth().stySoft(StyShapes.Md), verticalAlignment = Alignment.CenterVertically) {
                Row(Modifier.padding(start = StySize.space3).weight(1f), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(StySize.space3)) {
                    SvgIcon(d.icon, sty.ink, 24.dp)
                    Text(d.label, color = sty.ink)
                }
                IconBtn("Move up", Icons24.UP, enabled = i > 0, onClick = { val k = s.sidebar.removeAt(i); s.sidebar.add(i - 1, k) })
                IconBtn("Move down", Icons24.DOWN, enabled = i < s.sidebar.size - 1, onClick = { val k = s.sidebar.removeAt(i); s.sidebar.add(i + 1, k) })
                IconBtn("Remove from the rail", Icons24.CLOSE, onClick = { s.sidebar.removeAt(i) })
            }
        }
    }
    Text("Add", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
    val free = SidebarItems.all.filter { it.key !in s.sidebar } + listOf(SidebarItems.sep, SidebarItems.gap)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(StySize.space1), verticalArrangement = Arrangement.spacedBy(StySize.space3), maxItemsInEachRow = 6) { // six to a row, fewer where they don't fit
        for (d in free) key("add-${d.key}") { OptionChip(d.label, d.icon, false) { s.sidebar.add(d.key) } }
    }
}

/**
 * An example of the toolbar on a page: the rail on its side of a small sheet of paper, with the icons, ink dots, dividers and
 * spaces in the order chosen. It only shows; the real rail is ToolRail.kt's.
 */
@Composable
private fun ToolbarPreview(keys: List<String>, inks: List<Int>, side: RailSide) {
    val sty = LocalSty.current
    val vertical = side == RailSide.LEFT || side == RailSide.RIGHT
    val cell = 26.dp
    val entry: @Composable (String) -> Unit = { k ->
        when {
            k == "sep" -> androidx.compose.foundation.layout.Box(Modifier.padding(3.dp).then(if (vertical) Modifier.width(cell - 6.dp).height(1.dp) else Modifier.width(1.dp).height(cell - 6.dp)).background(sty.borderStrong))
            k == "gap" -> androidx.compose.foundation.layout.Spacer(Modifier.size(cell * 0.6f))
            k.startsWith("ink") && k.drop(3).toIntOrNull()?.let { it in inks.indices } == true -> androidx.compose.foundation.layout.Box(Modifier.size(cell), contentAlignment = Alignment.Center) {
                androidx.compose.foundation.layout.Box(Modifier.size(14.dp).clip(androidx.compose.foundation.shape.CircleShape).background(androidx.compose.ui.graphics.Color(inks[k.drop(3).toInt()])).border(1.dp, sty.inkMuted, androidx.compose.foundation.shape.CircleShape))
            }
            else -> SidebarItems.def(k)?.let { d ->
                androidx.compose.foundation.layout.Box(Modifier.size(cell).clip(StyShapes.Sm).background(if (k == "pen") sty.honeyTint else androidx.compose.ui.graphics.Color.Transparent), contentAlignment = Alignment.Center) {
                    SvgIcon(d.icon, if (k == "pen") sty.honeyText else sty.ink, 16.dp)
                }
            }
        }
    }
    val rail: @Composable () -> Unit = {
        if (vertical) Column(Modifier.background(sty.surface).border(1.dp, sty.border).padding(horizontal = 5.dp, vertical = 6.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) { keys.forEach { entry(it) } }
        else Row(Modifier.fillMaxWidth().background(sty.surface).border(1.dp, sty.border).horizontalScroll(rememberScrollState()).padding(horizontal = 6.dp, vertical = 5.dp), horizontalArrangement = Arrangement.spacedBy(2.dp)) { keys.forEach { entry(it) } }
    }
    val paper: @Composable (Modifier) -> Unit = { m ->
        Column(m.background(sty.bg).padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            repeat(6) { i -> androidx.compose.foundation.layout.Box(Modifier.width(if (i % 3 == 2) 40.dp else 70.dp).height(3.dp).clip(androidx.compose.foundation.shape.CircleShape).background(sty.border)) }
        }
    }
    Column(verticalArrangement = Arrangement.spacedBy(StySize.space1)) {
        Text("Example", color = sty.inkMuted, style = MaterialTheme.typography.labelMedium)
        val frame = Modifier.styDepth(Depth.Card, StyShapes.Md).clip(StyShapes.Md).border(1.dp, sty.borderStrong, StyShapes.Md)
            .semantics { contentDescription = "An example of the toolbar on the ${side.label.lowercase()} of the page" }
        when (side) {
            RailSide.LEFT -> Row(frame.height(androidx.compose.foundation.layout.IntrinsicSize.Min)) { rail(); paper(Modifier.width(72.dp).fillMaxHeight()) }
            RailSide.RIGHT -> Row(frame.height(androidx.compose.foundation.layout.IntrinsicSize.Min)) { paper(Modifier.width(72.dp).fillMaxHeight()); rail() }
            RailSide.TOP -> Column(frame.fillMaxWidth()) { rail(); paper(Modifier.fillMaxWidth().height(96.dp)) }
            RailSide.BOTTOM -> Column(frame.fillMaxWidth()) { paper(Modifier.fillMaxWidth().height(96.dp)); rail() }
        }
    }
}
