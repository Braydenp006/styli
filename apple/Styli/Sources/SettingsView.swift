import SwiftUI
import UniformTypeIdentifiers
import StyliKit

/// The app's settings (StyliKit's AppSettings), shared by every screen that follows them and kept on this device.
/// shortcut: the Kotlin keeps them in the vault (vault.writeSettings); here they go in UserDefaults until the vault is ported.
final class AppSettingsStore: ObservableObject {
    static let shared = AppSettingsStore()
    private static let key = "settings"
    let settings = AppSettings()

    private init() {
        if let json = UserDefaults.standard.string(forKey: Self.key), let m = try? MiniJson.parse(json) { settings.restore(m) }
        if UserDefaults.standard.string(forKey: "styliSettingsSection") == "localAI" {
            settings.section = .localAI
            opening = .localAI
        }
    }

    /// A section another screen asks Settings to show (Trash's "Trash settings"); a phone opens its page, then clears it.
    @Published var opening: SettingsSection?

    /// The phone's open settings page. Kept here, not in the view: picking a theme draws every screen again (AppShell's
    /// id), and a view's own state would close the page.
    @Published var phonePath: [SettingsSection] = []

    /// Shows `g` in Settings: chosen on a wide screen, its page opened on a phone.
    func open(_ g: SettingsSection) {
        change { $0.section = g }
        opening = g
    }

    /// Changes the settings, tells the screens, and keeps them.
    func change(_ edit: (AppSettings) -> Void) {
        objectWillChange.send()
        edit(settings)
        UserDefaults.standard.set(MiniJson.write(settings.snapshot()), forKey: Self.key)
    }
}

/// Settings (SettingsScreen.kt): the groups down the side on a wide screen (along the top on a narrow one), the chosen
/// group's settings beside them. Left out, as they need what iOS does not have yet: what this device keeps (Storage, Sync:
/// its core calls), and the rail's icons (SVG paths with no renderer here). Android's storage
/// permission and folder picker have no place on iOS:
/// the Files picker in Storage stands in for the picker.
struct SettingsView: View {
    @Environment(\.horizontalSizeClass) private var width
    @Environment(\.statusColumn) private var statusColumn
    @ObservedObject private var store = AppSettingsStore.shared
    @State private var query = ""

    var body: some View {
        if width == .regular { wide } else { phone }
    }

    /// For developers shows in a debug build, and in a TestFlight one (whose receipt is the sandbox one).
    private var showDevelopers: Bool {
        #if DEBUG
        return true
        #else
        return Bundle.main.appStoreReceiptURL?.lastPathComponent == "sandboxReceipt"
        #endif
    }

    /// The sections a search finds: by name, or by the settings on their page.
    private var found: [SettingsSection] {
        let q = query.trimmingCharacters(in: .whitespaces).lowercased()
        guard !q.isEmpty else { return SettingsSection.shown(developer: showDevelopers) }
        let words = q.split(separator: " ").map(String.init)
        return SettingsSection.shown(developer: showDevelopers).filter { g in
            let hay = (g.label + " " + g.keywords).lowercased()
            return words.allSatisfy { hay.contains($0) }
        }
    }

    private var searchField: some View {
        HStack(spacing: StySize.space2) {
            Image(systemName: "magnifyingglass").foregroundStyle(Sty.inkMuted)
            TextField("Search settings", text: $query)
                .font(StyType.body).foregroundStyle(Sty.ink)
                .textInputAutocapitalization(.never).autocorrectionDisabled()
                .submitLabel(.search)
                .onSubmit { if width == .regular, let g = found.first { store.change { $0.section = g } } else if let g = found.first { store.phonePath = [g] } }
            if !query.isEmpty {
                Button { query = "" } label: { Image(systemName: "xmark.circle.fill").foregroundStyle(Sty.inkMuted) }
                    .buttonStyle(.plain).accessibilityLabel("Clear search")
            }
        }
        .padding(.horizontal, StySize.space3).frame(minHeight: StySize.touch)
        .stySoft(in: StyShape.md, sunk: true)
    }

    private var nothingFound: some View {
        Text("No settings match \"\(query)\".").font(StyType.body).foregroundStyle(Sty.inkMuted).padding(StySize.space3)
    }

    private var wide: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text("Settings").font(StyType.title).foregroundStyle(Sty.ink).lineLimit(1)
                Spacer(minLength: 0)
                HelpButton(section: .settings)
            }
            .frame(minHeight: StySize.touch)
            .padding(.trailing, statusColumn) // clear of the Duo's status icons
            Text("Changes apply automatically.").font(StyType.body).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space2)
            HStack(alignment: .top, spacing: StySize.space5) {
                // The groups scroll on a short window (iPad in landscape): without this the groups below the fold
                // cannot be reached.
                VStack(spacing: StySize.space2) {
                    searchField
                    ScrollView {
                        groupedList(compact: true)
                            .padding(.vertical, StySize.space1)
                        if query.isEmpty { ReviewButton().padding(.top, StySize.space5) }
                    }
                }
                .frame(width: 280)
                content
            }
            .padding(.top, StySize.space4)
        }
        .padding(.horizontal, StySize.space6).padding(.top, StySize.space2).padding(.bottom, StySize.space5)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(Sty.bg.ignoresSafeArea())
    }

    /// A phone (DESIGN.md, iPhone layout): the sections as a list, each opened on its own page with a back arrow.
    private var phone: some View {
        NavigationStack(path: $store.phonePath) {
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    HStack {
                        Text("Settings").font(StyType.title).foregroundStyle(Sty.ink).lineLimit(1)
                        Spacer(minLength: 0)
                        HelpButton(section: .settings)
                    }
                    .frame(minHeight: StySize.touch)
                    .padding(.trailing, statusColumn) // clear of the Duo's status icons
                    Text("Changes apply automatically.").font(StyType.body).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space2)
                        .padding(.trailing, statusColumn)
                    searchField.padding(.top, StySize.space4).padding(.trailing, statusColumn)
                    groupedList(compact: false)
                        .padding(.top, StySize.space4)
                        .padding(.trailing, statusColumn)
                    if query.isEmpty { ReviewButton().padding(.top, StySize.space6) }
                }
                .padding(.horizontal, StySize.space3).padding(.top, StySize.space2).padding(.bottom, StySize.space4)
            }
            .contentMargins(.bottom, 110, for: .scrollContent) // the end of the page clears the menu pill
            .styTrackScrollMinimize()
            .background(Sty.bg.ignoresSafeArea())
            .toolbar(.hidden, for: .navigationBar)
            .navigationDestination(for: SettingsSection.self) { g in
                // Its own head, not the navigation bar's: the back button and the name sit in the page's margins, clear of
                // the Duo's status column when it is folded.
                VStack(alignment: .leading, spacing: StySize.space3) {
                    HStack(spacing: StySize.space3) {
                        Button { if !store.phonePath.isEmpty { store.phonePath.removeLast() } } label: {
                            SvgIcon(d: MoreIcons.back, color: Sty.ink, size: 22).frame(width: StySize.touch, height: StySize.touch).styGlassButton()
                        }
                        .buttonStyle(.plain).accessibilityLabel("Back to Settings")
                        Text(g.label).font(StyType.heading).foregroundStyle(Sty.ink).lineLimit(1)
                        Spacer(minLength: 0)
                    }
                    .padding(.trailing, statusColumn)
                    page(g).padding(.trailing, statusColumn)
                }
                .padding(.horizontal, StySize.space3).padding(.top, StySize.space2)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                .background(Sty.bg.ignoresSafeArea())
                .toolbar(.hidden, for: .navigationBar)
                .onAppear { store.change { $0.section = g } }
            }
        }
        .tint(Sty.honeyText)
        .onChange(of: store.opening, initial: true) { _, g in
            guard let g else { return }
            store.phonePath = [g]
            store.opening = nil
        }
    }

    /// Settings' groups as Brayden drew them: a card for each, its name in gold capitals over it, each row a gold line icon,
    /// its name, what it is set to and a chevron. On a phone a row opens its page; beside the page on a wide screen it
    /// picks it, and the row picked is tinted.
    private func groupedList(compact: Bool) -> some View {
        let groups = SettingsSection.groups(developer: showDevelopers)
        return VStack(alignment: .leading, spacing: compact ? StySize.space3 : StySize.space4) {
            if found.isEmpty { nothingFound.frame(maxWidth: .infinity, alignment: .leading) }
            ForEach(groups.indices, id: \.self) { i in
                let group = groups[i]
                let rows = group.sections.filter { found.contains($0) }
                if !rows.isEmpty {
                    VStack(alignment: .leading, spacing: 0) {
                        if !group.title.isEmpty {
                            Text(group.title.uppercased()).font(StyType.small.weight(.semibold)).tracking(0.8).foregroundStyle(Sty.honeyText)
                                .padding(.horizontal, StySize.space4).padding(.top, StySize.space3).padding(.bottom, StySize.space1)
                                .accessibilityAddTraits(.isHeader)
                        }
                        ForEach(Array(rows.enumerated()), id: \.element) { k, g in
                            if k > 0 { Rectangle().fill(Sty.border).frame(height: 1).padding(.leading, StySize.space4 + 36).padding(.trailing, StySize.space4) }
                            row(g, compact: compact)
                        }
                    }
                    .padding(.bottom, StySize.space1)
                    .stySurface(in: StyShape.lg)
                }
            }
        }
    }

    @ViewBuilder private func row(_ g: SettingsSection, compact: Bool) -> some View {
        let on = compact && g == store.settings.section
        let label = HStack(spacing: StySize.space3) {
            SvgIcon(d: g.icon, color: Sty.honeyText, size: 22).frame(width: 24)
            Text(g.label).font(StyType.body).foregroundStyle(on ? Sty.honeyText : Sty.ink).lineLimit(1)
            Spacer(minLength: StySize.space2)
            if !compact, let v = SettingsValue.of(g) {
                Text(v).font(StyType.body).foregroundStyle(Sty.inkMuted).lineLimit(1)
            }
            StyIcon(ic: .chevron, color: Sty.inkMuted, size: 18)
        }
        .padding(.horizontal, StySize.space4).frame(minHeight: StySize.touch + 4)
        .background(on ? Sty.honeyTint.opacity(0.6) : Color.clear)
        .contentShape(Rectangle())
        if compact {
            Button { store.change { $0.section = g } } label: { label }.buttonStyle(.plain)
                .accessibilityAddTraits(on ? .isSelected : [])
        } else {
            NavigationLink(value: g) { label }.buttonStyle(.plain)
        }
    }

    /// Each group is its own view: a change in one group does not rebuild the others.
    private var content: some View { page(store.settings.section, heading: true) }

    private func page(_ section: SettingsSection, heading: Bool = false) -> some View {
        ScrollView {
            VStack(alignment: .leading, spacing: StySize.space3) {
                if heading { Text(section.label).font(StyType.heading).foregroundStyle(Sty.ink) }
                switch section {
                case .lookAndFeel: LookAndFeelSettings().styCard(); ComingFromCard()
                case .penmanship: PenmanshipSettings().styCard()
                case .pages: PageSettings().styCard()
                case .tabularium: TabulariumSettings().styCard()
                case .sidebar: SidebarEditor()
                case .trash: TrashCard(); AtriumSettingsView(only: "Trash")
                case .import: ImportCard()
                case .storage: StorageCard()
                case .sync: SyncCard()
                case .atrium: AtriumSettingsView()
                case .localAI: LocalAISettingsView()
                case .notifications: NotificationSettings().styCard()
                case .nexus: NexusSettings().styCard(); AtriumSettingsView(only: "Paths")
                case .accessibility: AccessibilitySettings().styCard()
                case .help: HelpSettings()
                case .about: AboutCard()
                case .developers: DevelopersCard()
                case .later: // what is built in part but hidden, and what is planned (the tablet's list is COMING_LATER in SettingsScreen.kt)
                    VStack(alignment: .leading, spacing: StySize.space2) {
                        ForEach(["Storage per notebook."], id: \.self) { Note(text: $0) }
                    }.styCard()
                }
            }
            .frame(maxWidth: 720, alignment: .leading)
            .padding(.bottom, StySize.space6)
        }
        .contentMargins(.bottom, 110, for: .scrollContent) // the end of the page clears the menu pill
        .styTrackScrollMinimize()
    }
}

private struct LookAndFeelSettings: View {
    @AppStorage(StyThemes.lightKey) private var lightTheme = "honey"
    @AppStorage(StyThemes.darkKey) private var darkTheme = "honey"

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space4) {
            Note(text: "Choose a colour scheme for light mode and dark mode separately. Styli follows your device's light or dark setting.")
            ThemePickerSection(title: "Light mode", dark: false, selectedId: $lightTheme)
            ThemePickerSection(title: "Dark mode", dark: true, selectedId: $darkTheme)
        }
    }
}

private struct ThemePickerSection: View {
    let title: String
    let dark: Bool
    @Binding var selectedId: String
    @AppStorage(StyThemes.customRevKey) private var customRev = 0

    private let columns = [GridItem(.adaptive(minimum: 150), spacing: StySize.space2)]

    var body: some View {
        let customP = StyThemes.customPalette(dark: dark)
        let customOn = selectedId == StyThemes.customId
        VStack(alignment: .leading, spacing: StySize.space2) {
            SubHeading(text: title)
            LazyVGrid(columns: columns, alignment: .leading, spacing: StySize.space2) {
                ForEach(StyThemes.all) { scheme in
                    let p = dark ? scheme.dark : scheme.light
                    let on = selectedId == scheme.id
                    themeChip(name: scheme.name, p: p, on: on) { selectedId = scheme.id }
                }
                themeChip(name: "Make your own", p: customP, on: customOn) { selectedId = StyThemes.customId }
            }
            if customOn {
                VStack(alignment: .leading, spacing: StySize.space2) {
                    customColorRow("Background", slot: "bg", fallback: dark ? 0x1A1713 : 0xF6F1E7)
                    customColorRow("Card & surface", slot: "surface", fallback: dark ? 0x24201B : 0xFFFDF8)
                    customColorRow("Accent", slot: "accent", fallback: 0xF2A20F)
                    customColorRow("Text", slot: "ink", fallback: dark ? 0xF3ECDF : 0x1E1B17)
                    customColorRow("Muted text", slot: "muted", fallback: dark ? 0xB8AD99 : 0x5C5346)
                    Button("Reset custom colours") { StyThemes.resetCustom(dark: dark) }
                        .font(StyType.small)
                        .foregroundStyle(Sty.honeyText)
                        .padding(.top, StySize.space1)
                }
                .padding(StySize.space3)
                .background(Sty.bg.opacity(0.6), in: StyShape.md)
                .overlay { StyShape.md.strokeBorder(Sty.border, lineWidth: 1) }
                .padding(.top, StySize.space1)
                .id(customRev)
            }
        }
    }

    private func themeChip(name: String, p: StyPalette, on: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: StySize.space2) {
                HStack(spacing: 3) {
                    Circle()
                        .fill(Color(uiColor: p.bg))
                        .frame(width: 14, height: 14)
                        .overlay { Circle().strokeBorder(Color(uiColor: p.borderStrong), lineWidth: 1) }
                    Circle()
                        .fill(Color(uiColor: p.surface))
                        .frame(width: 14, height: 14)
                        .overlay { Circle().strokeBorder(Color(uiColor: p.borderStrong), lineWidth: 1) }
                    Circle()
                        .fill(Color(uiColor: p.honey))
                        .frame(width: 14, height: 14)
                }
                Text(name)
                    .font(StyType.ui)
                    .foregroundStyle(on ? Sty.honeyText : Sty.ink)
                    .lineLimit(1)
                Spacer(minLength: 0)
            }
            .padding(.horizontal, StySize.space3)
            .frame(minHeight: StySize.touch)
            .stySoft(in: StyShape.md, fill: on ? Sty.honeyTint : Sty.raise, edge: on ? Sty.honeyText : Sty.borderStrong, sunk: on)
            .contentShape(StyShape.md)
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(on ? .isSelected : [])
    }

    private func customColorRow(_ label: String, slot: String, fallback: UInt32) -> some View {
        let binding = Binding<Color>(
            get: {
                let v = StyThemes.customRGB(slot, dark: dark, fallback: fallback)
                return Color(red: Double((v >> 16) & 0xFF) / 255, green: Double((v >> 8) & 0xFF) / 255, blue: Double(v & 0xFF) / 255)
            },
            set: { StyThemes.setCustomColor(slot, dark: dark, color: $0) }
        )
        return ColorPicker(label, selection: binding, supportsOpacity: false)
            .font(StyType.body)
            .foregroundStyle(Sty.ink)
    }
}

private struct PenmanshipSettings: View {
    @ObservedObject private var store = AppSettingsStore.shared

    var body: some View {
        let s = store.settings
        VStack(alignment: .leading, spacing: StySize.space3) {
            Note(text: "A line or shape is drawn clean when you hold the pen still at the end of a stroke.")
            Chips(label: "Lines", options: AppSettings.LEVELS, chosen: s.pLines) { i in store.change { $0.pLines = i } }
            Chips(label: "Shapes", options: AppSettings.LEVELS, chosen: s.pShapes) { i in store.change { $0.pShapes = i } }
            Chips(label: "Snap to level and upright", options: AppSettings.LEVELS, chosen: s.pLevel) { i in store.change { $0.pLevel = i } }
            Chips(label: "Hold time", options: ["0.3 s", "0.5 s", "0.8 s", "1.2 s"], chosen: s.pHold) { i in store.change { $0.pHold = i } }

            SubHeading(text: "Selection")
            Chips(label: "Outline round what the lasso picks", options: ["Dashed", "Solid"], chosen: s.solid ? 1 : 0) { i in store.change { $0.solid = i == 1 } }

            SubHeading(text: "Gestures")
            Chips(label: "Draw with your finger", options: ["On", "Off"],
                  chosen: s.fingerDraws(phone: UIDevice.current.userInterfaceIdiom == .phone) ? 0 : 1) { i in store.change { $0.fingerDraw = i == 0 ? 1 : 2 } }
            Note(text: "One finger draws and two fingers move and zoom the page. A resting palm is still ignored.")
            Chips(label: "Scribble to erase", options: ["On", "Off"], chosen: s.scribbleErase ? 0 : 1) { i in store.change { $0.scribbleErase = i == 0 } }
            Chips(label: "Double-tap the page", options: PenAction.allCases.map(\.label), chosen: s.doubleTap) { i in store.change { $0.doubleTap = i } }
            Note(text: "Double-tapping a tool switches to it, and double-tapping again switches back to the tool you were using.")

            SubHeading(text: "Pen button")
            Note(text: "The button on the side of the pen. A click is a quick press while the pen hovers or touches; hold it to turn the pen into another tool for as long as you hold it.")
            Chips(label: "When I click it", options: PenAction.allCases.map(\.label), chosen: s.penClick) { i in store.change { $0.penClick = i } }
            let hold = PenAction.allCases.indices.contains(s.penHold) ? PenAction.HOLD.firstIndex(of: PenAction.allCases[s.penHold]) ?? 0 : 0
            Chips(label: "While I hold it, the pen is", options: PenAction.HOLD.map(\.label), chosen: hold) { i in store.change { $0.penHold = PenAction.HOLD[i].ordinal } }

            SubHeading(text: "Pens")
            Chips(label: "When a note opens, its pens are", options: ["The ones I used last", "Its own (starting from the defaults)", "Always the defaults"], chosen: s.pens) { i in store.change { $0.pens = i } }
            Note(text: "Defaults. Choosing one here also makes it the pen you used last.")
            ColourDots(label: "Pen colour", colours: PEN_COLOURS, chosen: s.defPenColor) { c in store.change { $0.defPenColor = c; $0.penColor = c } }
            Chips(label: "Pen width", options: PEN_WIDTHS.map(\.0), chosen: PEN_WIDTHS.firstIndex { $0.1 == s.defPenWidth } ?? -1) { i in
                store.change { $0.defPenWidth = PEN_WIDTHS[i].1; $0.penWidth = PEN_WIDTHS[i].1 }
            }
            ColourDots(label: "Highlighter colour", colours: HIGHLIGHT_COLOURS, chosen: s.defHighlighterColor) { c in store.change { $0.defHighlighterColor = c; $0.highlighterColor = c } }
            Chips(label: "Highlighter width", options: HIGHLIGHT_WIDTHS.map(\.0), chosen: HIGHLIGHT_WIDTHS.firstIndex { $0.1 == s.defHighlighterWidth } ?? -1) { i in
                store.change { $0.defHighlighterWidth = HIGHLIGHT_WIDTHS[i].1; $0.highlighterWidth = HIGHLIGHT_WIDTHS[i].1 }
            }
        }
    }
}

private struct PageSettings: View {
    @ObservedObject private var store = AppSettingsStore.shared

    var body: some View {
        let s = store.settings
        VStack(alignment: .leading, spacing: StySize.space3) {
            Note(text: "Important: seamless scrolling cannot add pages.", special: true)
            Chips(label: "Scrolling over pages", options: ["Grid (pull past the end to add a page)", "Seamless"], chosen: s.gridScroll ? 0 : 1, special: true) { i in store.change { $0.gridScroll = i == 0 } }
            Chips(label: "Scroll glide", options: AppSettings.LEVELS, chosen: s.scroll) { i in store.change { $0.scroll = i } }
            Chips(label: "When a note opens", options: ["Where I left off", "At the top, fitted to the page"], chosen: s.startFit ? 1 : 0) { i in store.change { $0.startFit = i == 1 } }
        }
    }
}

/// Settings, Tabularium: today's note, and what the files in the Templates folder are for (SettingsScreen.kt).
private struct TabulariumSettings: View {
    @ObservedObject private var store = AppSettingsStore.shared

    var body: some View {
        let s = store.settings
        VStack(alignment: .leading, spacing: StySize.space3) {
            Chips(label: "Daily notes", options: ["On", "Off"], chosen: s.dailyNotes ? 0 : 1) { i in store.change { $0.dailyNotes = i == 0 } }
            if s.dailyNotes { Chips(label: "Today's note is", options: ["Like a quick note", "Handwritten", "Markdown"], chosen: s.dailyKind) { i in store.change { $0.dailyKind = i } } }
            Note(text: "Today's note is in the Daily folder, named by the date. Open it from the plus button, or hold the quick note button. A note called Daily in the Templates folder is used for a new one.")
            Note(text: "Templates: any note in the Templates folder. New from template on the plus button copies one; in Markdown, {{title}}, {{date}} and {{time}} are filled in.")
        }
    }
}

/// This device's own accessibility settings (StyA11y): each follows the system until set here.
private struct AccessibilitySettings: View {
    @AppStorage(StyA11y.outlinesKey) private var outlines = ""
    @AppStorage(StyA11y.motionKey) private var motion = ""

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            Note(text: "These follow your iPhone's accessibility settings until you change them here. They are kept on this device only.")
            Chips(label: "Outlines on buttons and fields", options: ["Match Increase Contrast", "Always", "Never"],
                  chosen: ["", "on", "off"].firstIndex(of: outlines) ?? 0) { i in outlines = ["", "on", "off"][i] }
            Chips(label: "Motion", options: ["Match Reduce Motion", "Reduce motion", "Full motion"],
                  chosen: ["", "reduce", "full"].firstIndex(of: motion) ?? 0) { i in motion = ["", "reduce", "full"][i] }
        }
    }
}

/// Where the tool rail sits and what is on it: reorder, remove, add, with dividers and spaces. Beside the list, an example
/// of the toolbar as it will look on a page, so a change shows at once.
private struct SidebarEditor: View {
    @ObservedObject private var store = AppSettingsStore.shared
    @AppStorage("phoneRail") private var phoneRail = RailSide.bottom.rawValue
    @Environment(\.horizontalSizeClass) private var width

    var body: some View {
        let s = store.settings
        // A phone keeps its own position (bottom at first), so a tablet's left toolbar does not squeeze a phone's page.
        let chosen = width == .compact ? phoneRail : s.rail
        let side = RailSide(rawValue: chosen) ?? .left
        VStack(alignment: .leading, spacing: StySize.space3) {
            Note(text: "The toolbar beside the page: which side it sits on, and what is on it. Use the arrows to reorder; add dividers and spaces to group things.")
            Chips(label: "Position", options: RailSide.allCases.map(\.label), chosen: chosen) { i in
                if width == .compact { phoneRail = i } else { store.change { $0.rail = i } }
            }
            if side.vertical {
                HStack(alignment: .top, spacing: StySize.space4) {
                    list(s).frame(maxWidth: .infinity)
                    ToolbarPreview(keys: s.sidebar, inks: s.inkSlots, side: side)
                }
            } else {
                ToolbarPreview(keys: s.sidebar, inks: s.inkSlots, side: side)
                list(s)
            }
            Button("Reset to the standard layout") { store.change { $0.sidebar = SidebarItems.DEFAULT } }.buttonStyle(StyTextButtonStyle())
            Note(text: "Planned: keep this layout the same on all your devices. For now it is kept on this device only.")
        }
    }

    private func list(_ s: AppSettings) -> some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text("On the rail").font(StyType.caption).foregroundStyle(Sty.inkMuted)
            // Dividers and spaces can appear more than once, so each row is told apart by its place.
            ForEach(Array(s.sidebar.enumerated()), id: \.offset) { i, key in
                if let d = SidebarItems.def(key) {
                    HStack(spacing: 0) {
                        SvgIcon(d: d.icon, color: Sty.inkMuted, size: 18).padding(.leading, StySize.space3)
                        Text(d.label).font(StyType.body).foregroundStyle(Sty.ink).padding(.leading, StySize.space2).frame(maxWidth: .infinity, alignment: .leading)
                        RowIcon(label: "Move up", symbol: "chevron.up") { store.change { let k = $0.sidebar.remove(at: i); $0.sidebar.insert(k, at: i - 1) } }.disabled(i == 0)
                        RowIcon(label: "Move down", symbol: "chevron.down") { store.change { let k = $0.sidebar.remove(at: i); $0.sidebar.insert(k, at: i + 1) } }.disabled(i == s.sidebar.count - 1)
                        RowIcon(label: "Remove from the rail", symbol: "xmark") { store.change { $0.sidebar.remove(at: i) } }
                    }
                    .stySoft(in: StyShape.md)
                }
            }
            Text("Add").font(StyType.caption).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space2)
            FlowRow(spacing: StySize.space1) {
                ForEach(SidebarItems.all.filter { !s.sidebar.contains($0.key) } + [SidebarItems.sep, SidebarItems.gap], id: \.key) { d in
                    Button(d.label) { store.change { $0.sidebar.append(d.key) } }.buttonStyle(StyButtonStyle())
                }
            }
        }
    }
}

/// An example of the toolbar on a page: the rail on its side of a small sheet of paper, with the icons, ink dots,
/// dividers and spaces in the order chosen. It only shows; the real rail is ToolRail.swift's.
private struct ToolbarPreview: View {
    let keys: [String]
    let inks: [UInt32]
    let side: RailSide
    private let cell: CGFloat = 26

    var body: some View {
        let rail = Group {
            if side.vertical {
                VStack(spacing: 2) { ForEach(Array(keys.enumerated()), id: \.offset) { _, k in entry(k) } }.padding(.vertical, 6).frame(width: cell + 10)
            } else {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 2) { ForEach(Array(keys.enumerated()), id: \.offset) { _, k in entry(k) } }.padding(.horizontal, 6)
                }
                .frame(height: cell + 10)
            }
        }
        .background(Sty.surface)
        .overlay { Rectangle().stroke(Sty.border, lineWidth: 1) }
        let paper = ZStack(alignment: .topLeading) {
            Sty.bg
            VStack(alignment: .leading, spacing: 10) {
                ForEach(0..<6, id: \.self) { i in Capsule().fill(Sty.border).frame(width: i % 3 == 2 ? 40 : 70, height: 3) }
            }
            .padding(14)
        }
        VStack(alignment: .leading, spacing: StySize.space1) {
            Text("Example").font(StyType.caption).foregroundStyle(Sty.inkMuted)
            Group {
                switch side {
                // Its lines are wider than the strip: cut to it, or they spill over the rail.
                case .left: HStack(spacing: 0) { rail; paper.frame(width: 72, alignment: .leading).clipped() }
                case .right: HStack(spacing: 0) { paper.frame(width: 72, alignment: .leading).clipped(); rail }
                case .top: VStack(spacing: 0) { rail; paper.frame(height: 96) }
                case .bottom: VStack(spacing: 0) { paper.frame(height: 96); rail }
                }
            }
            .clipShape(StyShape.md)
            .stySurface(in: StyShape.md, depth: .card, border: Sty.borderStrong)
            .fixedSize(horizontal: side.vertical, vertical: true)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("An example of the toolbar on the \(side.label.lowercased()) of the page")
        }
    }

    @ViewBuilder private func entry(_ key: String) -> some View {
        if key == "sep" {
            Rectangle().fill(Sty.borderStrong).frame(width: side.vertical ? cell - 6 : 1, height: side.vertical ? 1 : cell - 6).padding(3)
        } else if key == "gap" {
            Color.clear.frame(width: side.vertical ? 1 : cell * 0.6, height: side.vertical ? cell * 0.6 : 1)
        } else if key.hasPrefix("ink"), let i = Int(key.dropFirst(3)), inks.indices.contains(i) {
            Circle().fill(Color(argb: inks[i])).frame(width: 14, height: 14).overlay { Circle().strokeBorder(Sty.inkMuted, lineWidth: 1) }
                .frame(width: cell, height: cell)
        } else if let d = SidebarItems.def(key) {
            SvgIcon(d: d.icon, color: key == "pen" ? Sty.honeyText : Sty.ink, size: 16)
                .frame(width: cell, height: cell)
                .background(key == "pen" ? Sty.honeyTint : Color.clear, in: RoundedRectangle(cornerRadius: 6))
        }
    }
}

/// Settings, Nexus: every set of topic colours shown with its colours, how faint the notes off a picked path are, and
/// whether the Paths section suggests paths (Paths came over from the itinerarium when the Nexus took over paths).
private struct NexusSettings: View {
    @ObservedObject private var store = AppSettingsStore.shared
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        let s = store.settings
        VStack(alignment: .leading, spacing: StySize.space3) {
            Text("Topic colours").font(StyType.caption).foregroundStyle(Sty.inkMuted)
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 150), spacing: StySize.space2)], spacing: StySize.space2) {
                ForEach(NexusPalette.ALL.indices, id: \.self) { i in palette(i, chosen: s.nexusPalette == i) }
            }

            SubHeading(text: "Paths")
            Toggle(isOn: Binding(get: { s.pathSuggestions }, set: { on in store.change { $0.pathSuggestions = on } })) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("Suggested paths").font(StyType.ui).foregroundStyle(Sty.ink)
                    Text("The Paths section offers paths put together from notes that belong together. Nothing is saved until you accept one.")
                        .font(StyType.small).foregroundStyle(Sty.inkMuted)
                }
            }
            .tint(Sty.honey)
            .padding(StySize.space3)
            .stySoft(in: StyShape.md)
            Chips(label: "Notes off a picked path", options: AppSettings.FADE_NAMES, chosen: s.nexusFade) { i in store.change { $0.nexusFade = i } }
        }
    }

    private func palette(_ i: Int, chosen: Bool) -> some View {
        let p = NexusPalette.ALL[i]
        let stops = scheme == .dark ? p.dark : p.light
        return Button { store.change { $0.nexusPalette = i } } label: {
            VStack(alignment: .leading, spacing: StySize.space2) {
                HStack(spacing: 0) { ForEach(stops.indices, id: \.self) { k in Rectangle().fill(Color(argb: stops[k])) } }
                    .frame(height: 22).clipShape(RoundedRectangle(cornerRadius: 6))
                HStack(spacing: StySize.space1) {
                    ForEach(stops.indices, id: \.self) { k in Circle().fill(Color(argb: stops[k])).frame(width: 12, height: 12) }
                    Spacer(minLength: 0)
                    if chosen { Image(systemName: "checkmark").font(.caption.weight(.bold)).foregroundStyle(Sty.honeyText) }
                }
                Text(p.name).font(StyType.bodyStrong).foregroundStyle(Sty.ink)
            }
            .padding(StySize.space3)
            .frame(maxWidth: .infinity, alignment: .leading)
            .stySoft(in: StyShape.md, sunk: chosen)
            .overlay { if chosen { StyShape.md.strokeBorder(Sty.honeyText, lineWidth: 2) } }
            .contentShape(StyShape.md)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(p.name).accessibilityAddTraits(chosen ? .isSelected : [])
    }
}

private struct RowIcon: View {
    let label: String
    let symbol: String
    let action: () -> Void
    @Environment(\.isEnabled) private var enabled

    var body: some View {
        Button(action: action) {
            Image(systemName: symbol).foregroundStyle(Sty.ink).frame(width: StySize.touch, height: StySize.touch).contentShape(Rectangle())
        }
        .buttonStyle(.plain).opacity(enabled ? 1 : 0.4).accessibilityLabel(label)
    }
}

private let PEN_COLOURS: [(String, UInt32)] = [("Black", 0xFF000000), ("Blue", 0xFF1B3A8A), ("Red", 0xFFC0392B), ("Green", 0xFF2E7D32), ("Orange", 0xFFD9772B), ("Purple", 0xFF6A3FA0)]
private let PEN_WIDTHS: [(String, Int)] = [("Fine 0.25 mm", 25), ("Medium 0.4 mm", 40), ("Bold 0.6 mm", 60), ("Heavy 1 mm", 100)]
private let HIGHLIGHT_COLOURS: [(String, UInt32)] = [("Yellow", 0x99FFEB3B), ("Green", 0x9969F0AE), ("Pink", 0x99FF80AB), ("Blue", 0x9980D8FF), ("Orange", 0x99FFB74D)]
private let HIGHLIGHT_WIDTHS: [(String, Int)] = [("3 mm", 300), ("4 mm", 400), ("6 mm", 600)]

/// A row of colour dots to pick from; the chosen one has a thick ring.
private struct ColourDots: View {
    let label: String
    let colours: [(String, UInt32)]
    let chosen: UInt32
    let onPick: (UInt32) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            Text(label).font(StyType.caption).foregroundStyle(Sty.inkMuted)
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: StySize.space2) {
                    ForEach(colours, id: \.1) { swatch($0.0, $0.1) }
                }
            }
        }
    }

    private func swatch(_ name: String, _ c: UInt32) -> some View {
        let on = c == chosen
        return Button { onPick(c) } label: {
            VStack(spacing: 2) {
                Circle().fill(Color(.sRGB, red: Double((c >> 16) & 0xFF) / 255, green: Double((c >> 8) & 0xFF) / 255, blue: Double(c & 0xFF) / 255, opacity: Double(c >> 24) / 255))
                    .frame(width: 40, height: 40)
                    .overlay { Circle().strokeBorder(on ? Sty.ink : Sty.borderStrong, lineWidth: on ? 3 : 1) }
                Text(name).font(StyType.caption).foregroundStyle(on ? Sty.ink : Sty.inkMuted)
            }
            .padding(StySize.space1).contentShape(StyShape.md)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(name).accessibilityAddTraits(on ? .isSelected : [])
    }
}

private struct SubHeading: View {
    let text: String
    var body: some View { Text(text).font(StyType.heading).foregroundStyle(Sty.ink).padding(.top, StySize.space3) }
}

/// A line of explanation. `special` makes it honey, like the important settings it sits above.
struct Note: View {
    let text: String
    var special = false
    var body: some View { Text(text).font(StyType.body).foregroundStyle(special ? Sty.honeyText : Sty.inkMuted).fixedSize(horizontal: false, vertical: true) }
}

/// Help: the help buttons back on (or off), the tour again, the first things to try, and, for the developer, the update
/// page as it would look.
private struct HelpSettings: View {
    @ObservedObject private var tour = TourState.shared
    @ObservedObject private var start = GettingStarted.shared

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            VStack(alignment: .leading, spacing: StySize.space3) {
                Toggle(isOn: Binding(get: { !tour.hideHelp }, set: { tour.setHideHelp(!$0) })) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Show help buttons").font(StyType.ui).foregroundStyle(Sty.ink)
                        Text("The question mark on each screen, with its part of the tour and what to try first.").font(StyType.small).foregroundStyle(Sty.inkMuted)
                    }
                }
                .tint(Sty.honey)
                Button("Replay tour") { TourState.shared.start(fromIntro: true) }.buttonStyle(StyButtonStyle())
            }
            .styCard()
            VStack(alignment: .leading, spacing: StySize.space2) {
                Text("Getting started").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
                GettingStartedList()
                if start.open.count < StartBranch.allCases.count {
                    Button("Show these under the help buttons again") { start.reset() }.font(StyType.ui).foregroundStyle(Sty.honeyText)
                        .frame(minHeight: StySize.touch)
                }
            }
            .styCard()
        }
    }
}

/// The app you came from, on Look and feel: one pick sets the toolbar, scrolling and daily note to feel like it.
private struct ComingFromCard: View {
    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text("The app you came from").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
            Note(text: "Picking one sets the toolbar, scrolling and daily note to feel like it. Each can still be changed on its own.")
            ComingFromPicker()
        }
        .styCard()
    }
}

/// For developers: each card as it looks when it comes up. Nothing is checked, sent or kept.
private struct DevelopersCard: View {
    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            Note(text: "Shows each card as it looks when it comes up: a new version, the review page, the 113 and 1,000 notes milestones, the crash page, Getting started and the empty Trash, Audire and Nexus pages. Try the welcome runs the first start as a new person sees it, on a made-up library: your notes and settings are left alone. Nothing is checked, sent or kept.")
            FlowLayout(spacing: StySize.space2, lineSpacing: StySize.space2) {
                Button("Try the welcome") { TourState.shared.start(fromIntro: true, firstStart: true, trial: true) }.buttonStyle(StyButtonStyle())
                Button("View update screen") { UpdateChecker.shared.preview() }.buttonStyle(StyButtonStyle())
                Button("View review screen") { ReviewCard.shared.preview() }.buttonStyle(StyButtonStyle())
                Button("View 113 notes screen") { ArtCards.shared.preview(.milestone113) }.buttonStyle(StyButtonStyle())
                Button("View 1,000 notes screen") { ArtCards.shared.preview(.milestone1000) }.buttonStyle(StyButtonStyle())
                Button("View crash screen") { ArtCards.shared.preview(.crash) }.buttonStyle(StyButtonStyle())
                Button("View getting started card") { GettingStarted.shared.showing = true }.buttonStyle(StyButtonStyle())
                Button("View empty Trash") { EmptyCards.shared.preview(.trash) }.buttonStyle(StyButtonStyle())
                Button("View empty Audire") { EmptyCards.shared.preview(.audire) }.buttonStyle(StyButtonStyle())
                Button("View empty Nexus") { EmptyCards.shared.preview(.nexus) }.buttonStyle(StyButtonStyle())
            }
        }
        .styCard()
        VStack(alignment: .leading, spacing: StySize.space2) {
            Text("Mini tours").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
            Note(text: "The short tour behind each row of Where to next?, over sample notes. Nothing is recorded, imported or paired.")
            GettingStartedList(trial: true)
        }
        .styCard()
    }
}

/// What a Settings row shows on its right: what the page is set to, where that is quick to say.
private enum SettingsValue {
    static func of(_ g: SettingsSection) -> String? {
        switch g {
        case .lookAndFeel:
            let dark = UITraitCollection.current.userInterfaceStyle == .dark
            let id = UserDefaults.standard.string(forKey: dark ? StyThemes.darkKey : StyThemes.lightKey) ?? "honey"
            if id == StyThemes.customId { return "Your own" }
            return StyThemes.all.first { $0.id == id }?.name
        case .tabularium: return AppSettingsStore.shared.settings.dailyNotes ? "Daily notes on" : nil
        case .about: return Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String
        default: return nil
        }
    }
}

/// The review button at the bottom of Settings, standing apart from the cards: the raised honey block of the cards'
/// pages. It opens the review page, whose Leave a Review goes on to the App Store's own review page.
private struct ReviewButton: View {
    var body: some View {
        VStack(spacing: StySize.space2) {
            HoneyBlockButton(title: "Leave a review") { ReviewCard.shared.preview() }
            Text("Enjoying Styli? A few words on the App Store help.")
                .font(StyType.small).foregroundStyle(Sty.inkMuted).multilineTextAlignment(.center)
        }
        .frame(maxWidth: .infinity)
    }
}

/// One of the documents under About, kept in the core (Mobile.legal) so every app shows the same words.
private struct LegalDoc: Identifiable {
    let id: String // "privacy", "accessibility" or "licences"
    let title: String
    static let all = [LegalDoc(id: "privacy", title: "Privacy policy"), LegalDoc(id: "accessibility", title: "Accessibility statement"), LegalDoc(id: "licences", title: "Open-source licences")]
}

private struct AboutCard: View {
    private var appVersion: String { Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "" }
    @State private var doc: LegalDoc?

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            Text("Styli \(appVersion)").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
            Text("Core \(CoreBridge.version)").font(StyType.small).foregroundStyle(Sty.inkMuted).textSelection(.enabled)
            VStack(spacing: 0) {
                ForEach(LegalDoc.all) { d in
                    Rectangle().fill(Sty.border).frame(height: 1)
                    Button { doc = d } label: {
                        HStack {
                            Text(d.title).font(StyType.body).foregroundStyle(Sty.ink)
                            Spacer(minLength: 0)
                            StyIcon(ic: .chevron, color: Sty.inkMuted, size: 18)
                        }
                        .frame(minHeight: StySize.touch).contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }
                Rectangle().fill(Sty.border).frame(height: 1)
                Link(destination: URL(string: "https://styli.ink/support.html")!) {
                    HStack {
                        Text("Support").font(StyType.body).foregroundStyle(Sty.ink)
                        Spacer(minLength: 0)
                        StyIcon(ic: .chevron, color: Sty.inkMuted, size: 18)
                    }
                    .frame(minHeight: StySize.touch).contentShape(Rectangle())
                }
                Rectangle().fill(Sty.border).frame(height: 1)
                Link(destination: URL(string: "mailto:support@styli.ink")!) {
                    HStack {
                        Text("support@styli.ink").font(StyType.body).foregroundStyle(Sty.ink)
                        Spacer(minLength: 0)
                        StyIcon(ic: .chevron, color: Sty.inkMuted, size: 18)
                    }
                    .frame(minHeight: StySize.touch).contentShape(Rectangle())
                }
            }
        }
        .styCard()
        .sheet(item: $doc) { d in LegalView(doc: d) { doc = nil } }
    }
}

/// A legal document from the core (privacy, accessibility, licences) styled in Styli's warm card & typography theme:
/// handles `#` / `##` headings, `== Section ==` headers, `Last updated` metadata, `- ` / `* ` bullet lists, and muted licence blocks.
private struct LegalView: View {
    let doc: LegalDoc
    let onDone: () -> Void

    var body: some View {
        let paras = Array(CoreBridge.legal(doc.id).components(separatedBy: "\n\n").map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }.filter { !$0.isEmpty }.dropFirst())
        NavigationStack {
            ScrollView {
                LazyVStack(alignment: .leading, spacing: StySize.space3) {
                    ForEach(Array(paras.enumerated()), id: \.offset) { idx, p in
                        let lines = p.components(separatedBy: .newlines).map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
                        let isEqHead = p.hasPrefix("== ") && p.hasSuffix(" ==")
                        let isBullets = !lines.isEmpty && lines.allSatisfy { $0.hasPrefix("- ") || $0.hasPrefix("* ") }
                        let isLicenceBlock = doc.id == "licences" && idx > 0 && (p.hasPrefix("Copyright") || p.hasPrefix("Permission ") || p.hasPrefix("Redistribution ") || lines.count >= 3)

                        if p.hasPrefix("# ") || p.hasPrefix("## ") || isEqHead {
                            let label = isEqHead
                                ? String(p.dropFirst(3).dropLast(3)).trimmingCharacters(in: .whitespaces)
                                : String(p.drop { $0 == "#" }.trimmingCharacters(in: .whitespaces))
                            if idx > 0 { Rectangle().fill(Sty.border).frame(height: 1).padding(.top, StySize.space2) }
                            Text(label).font(StyType.heading).foregroundStyle(Sty.ink)
                                .padding(.top, StySize.space1).accessibilityAddTraits(.isHeader)
                        } else if p.hasPrefix("Last updated") {
                            Text(p).font(StyType.small).foregroundStyle(Sty.inkMuted)
                        } else if isBullets {
                            VStack(alignment: .leading, spacing: StySize.space1) {
                                ForEach(Array(lines.enumerated()), id: \.offset) { _, line in
                                    let item = line.hasPrefix("- ") ? String(line.dropFirst(2)) : String(line.dropFirst(2))
                                    HStack(alignment: .top, spacing: StySize.space2) {
                                        Text("•").font(StyType.body).foregroundStyle(Sty.inkMuted)
                                        Text(item).font(StyType.body).foregroundStyle(Sty.ink).frame(maxWidth: .infinity, alignment: .leading)
                                    }
                                }
                            }
                        } else if isLicenceBlock {
                            Text(p).font(StyType.small).foregroundStyle(Sty.inkMuted)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .padding(StySize.space3)
                                .background(Sty.surface, in: StyShape.md)
                        } else {
                            Text(p).font(StyType.body).foregroundStyle(Sty.ink).frame(maxWidth: .infinity, alignment: .leading)
                        }
                    }
                }
                .padding(StySize.space4)
                .background(Sty.surface, in: StyShape.lg)
                .padding(StySize.space4)
            }
            .background(Sty.bg.ignoresSafeArea())
            .navigationTitle(doc.title).navigationBarTitleDisplayMode(.inline)
            .toolbar {
                // The title is the one honey thing on the page; navigationTitle stays for VoiceOver and the back menu.
                ToolbarItem(placement: .principal) { Text(doc.title).font(StyType.bodyStrong).foregroundStyle(Sty.honeyText).accessibilityAddTraits(.isHeader) }
                ToolbarItem(placement: .confirmationAction) { Button("Done", action: onDone) }
            }
        }
        .tint(Sty.honeyText)
    }
}

/// The trash (SettingsScreen.kt's TrashSettings): how many files are in it, and emptying it for good.
private struct TrashCard: View {
    @EnvironmentObject private var model: LibraryModel

    var body: some View {
        _ = model.version
        let count = model.lib?.trash.count ?? 0
        return VStack(alignment: .leading, spacing: StySize.space3) {
            Note(text: "Deleted notes stay in the trash until you bring them back or delete them for good. Once you pair with an atrium, it clears old notes after the days set below.")
            Text("\(count) file(s) in the trash").font(StyType.body).foregroundStyle(Sty.ink)
            Button("Empty the trash for good", action: empty).buttonStyle(DangerButtonStyle()).disabled(count == 0)
        }
        .styCard()
    }

    private func empty() {
        guard let lib = model.lib else { return }
        let list = lib.trash
        Task { @MainActor in
            let got = await model.trashWork { lock, onUI in try purgeItems(lib, list, lock, onUI: onUI) }
            let why: String?
            do { why = try got.get() } catch { why = LibraryModel.message(error) }
            if let why { model.notice = "Could not empty the trash: \(why)" }
            model.changed()
        }
    }
}

/// Bringing notes over from another app (SettingsScreen.kt's ImportSettings; see NoteImport). The picker is the shell's.
private struct ImportCard: View {
    @EnvironmentObject private var model: LibraryModel
    @State private var picking = false

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            Note(text: "Bring notes over from Notability (.note files), Samsung Notes (.sdocx files) or GoodNotes (.goodnotes files), or a .zip of them: each becomes a notebook in the \(NoteImport.FOLDER) folder, with its ink, text and pictures. An Evernote export (.enex file) or a Notion export (.zip) becomes a folder of Markdown notes, and a PDF a notebook with its handwriting editable. Apple Notes can't be read directly: export its notes as Markdown and zip them, or as PDFs for handwriting.")
            Button("Choose files") { model.pickingNotes = true }.buttonStyle(StyButtonStyle()).tourTarget("import.files")
            Note(text: "Audio recordings and anything else Styli can't show yet are left out, and the summary says what. GoodNotes text boxes, shapes and pictures are not brought in yet, only the handwriting.")

            Text("Folders from other apps").font(StyType.bodyStrong).foregroundStyle(Sty.ink).padding(.top, StySize.space2)
            Note(text: "Pick a folder in Files and Styli brings in the notes it finds in it: Obsidian and Logseq vaults, Markdown exports, and folders of Notability, Samsung Notes, GoodNotes or Evernote files, with the folders inside them kept as they are. Your folders are only read.")
            Button("Choose a folder") { picking = true }.buttonStyle(StyButtonStyle()).tourTarget("import.folder")
            ForEach(model.foundFolders) { f in
                HStack(alignment: .top, spacing: StySize.space3) {
                    Text(FolderImport.foundLine(f)).font(StyType.body).foregroundStyle(Sty.ink).fixedSize(horizontal: false, vertical: true)
                    Spacer(minLength: 0)
                    if f.canImport {
                        Button("Bring in") { model.importFolder(f) }.buttonStyle(StyButtonStyle())
                    } else {
                        Note(text: f.why ?? "")
                    }
                }
            }
        }
        .styCard()
        .fileImporter(isPresented: $picking, allowedContentTypes: [.folder]) { result in
            switch result {
            case .success(let url): model.findFolders(in: url)
            case .failure(let e): model.notice = e.localizedDescription
            }
        }
    }
}

/// Where the notes are, and choosing another folder. Changing folder asks first, as on the tablet.
private struct StorageCard: View {
    @EnvironmentObject private var folder: NotesFolder
    @EnvironmentObject private var core: CoreBridge
    @State private var picking = false
    @State private var pending: Pending?
    @State private var working = false
    @State private var failure: String?

    /// A folder chosen and waiting for a yes, with what choosing it would do.
    struct Pending { let url: URL; let isDefault: Bool; let decision: NotesFolder.Decision }

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            Note(text: "Your notes are ordinary files in this folder, so any app or computer can open and copy them. The default folder shows in the Files app and is removed with the app; the copy on your atrium is the safe one.")
            Text(folder.shortName).font(StyType.bodyStrong).foregroundStyle(Sty.ink)
            if let problem = folder.problem {
                Text(problem).font(StyType.small).foregroundStyle(Sty.danger)
            } else {
                Text(folder.isDefault ? "This is the default folder." : "This is not the default folder.").font(StyType.small).foregroundStyle(Sty.inkMuted)
            }
            HStack(spacing: StySize.space3) {
                Button("Choose another folder") { picking = true }.buttonStyle(StyButtonStyle())
                Button("Use the default folder") { ask(NotesFolder.defaultFolder(), isDefault: true) }
                    .buttonStyle(StyButtonStyle()).disabled(folder.isDefault)
            }
            .disabled(working)
            Note(text: working ? "Copying your notes…" : "Changing folder asks first, and can move your notes across. The old folder is never deleted.")
        }
        .styCard()
        .fileImporter(isPresented: $picking, allowedContentTypes: [.folder]) { result in
            switch result {
            case .success(let url): ask(url, isDefault: false)
            case .failure(let e): failure = e.localizedDescription
            }
        }
        .alert(title(pending), isPresented: Binding(get: { pending != nil }, set: { if !$0 { pending = nil } }), presenting: pending) { p in
            switch p.decision {
            case .empty:
                Button("Move my notes there") { switchTo(p, copy: true) }
                Button("Start with an empty folder") { switchTo(p, copy: false) }
                Button("Cancel", role: .cancel) {}
            case .hasFiles:
                Button("Open that folder") { switchTo(p, copy: false) }
                Button("Cancel", role: .cancel) {}
            case .cloud, .same, .overlaps:
                Button("OK", role: .cancel) {}
            }
        } message: { p in
            Text(NotesFolder.message(p.decision))
        }
        .alert("Your notes were not moved", isPresented: Binding(get: { failure != nil }, set: { if !$0 { failure = nil } })) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(failure ?? "")
        }
    }

    private func title(_ p: Pending?) -> String {
        guard let p else { return "" }
        switch p.decision {
        case .cloud, .overlaps: return "That folder will not work"
        default: return p.isDefault ? "Use the default folder?" : "Use \(p.url.lastPathComponent)?"
        }
    }

    private func ask(_ url: URL, isDefault: Bool) {
        // A picked folder is readable only inside its security scope.
        let scoped = !isDefault && url.startAccessingSecurityScopedResource()
        defer { if scoped { url.stopAccessingSecurityScopedResource() } }
        pending = Pending(url: url, isDefault: isDefault, decision: NotesFolder.decide(url, current: folder.url))
    }

    /// Moves to the chosen folder: the notes are copied first if asked (the old folder stays as it was), then the app opens it.
    private func switchTo(_ p: Pending, copy: Bool) {
        let old = folder.url
        let finish = {
            if p.isDefault { folder.useDefault() } else {
                do { try folder.use(p.url) } catch { failure = error.localizedDescription; if let old { core.open(notes: old) } }
            }
        }
        guard copy, let from = old else { finish(); return }
        core.close() // nothing writes to the old folder while it is copied
        working = true
        let dest = p.url, isDefault = p.isDefault
        Task { @MainActor in
            let problem = await Task.detached { () -> String? in
                let scoped = !isDefault && dest.startAccessingSecurityScopedResource()
                defer { if scoped { dest.stopAccessingSecurityScopedResource() } }
                return NotesFolder.copy(from: from, to: dest)
            }.value
            working = false
            if let problem { failure = problem; core.open(notes: from) } else { finish() }
        }
    }
}

/// What sync is doing once paired, or the pairing form.
private struct SyncCard: View {
    @EnvironmentObject private var core: CoreBridge
    @State private var syncError: String?
    // The setup step's choices, saved once pairing has finished (the form is gone by then), as SettingsScreen.kt does.
    @State private var keep: StorageChoice?
    @State private var keepMb = 0
    @State private var setupError: String?

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            let st = core.status
            if let e = core.openError {
                Note(text: "The sync core could not start: \(e)")
            } else if st.paired {
                Note(text: st.notebooks ? "This device syncs its notes, Markdown and notebooks, with your atrium." : "This device syncs its Markdown notes with your atrium. This atrium does not take notebooks yet.")
                Text(st.atrium).font(StyType.bodyStrong).foregroundStyle(Sty.ink)
                Note(text: "This device is called \u{201C}\(st.device)\u{201D} on the atrium.")
                Text(st.lastSync.isEmpty ? "Not synced yet." : "Last synced \(relativeTimeText(st.lastSync)).").font(StyType.body).foregroundStyle(Sty.ink)
                if !st.error.isEmpty { Text("Last attempt failed: \(st.error)").font(StyType.small).foregroundStyle(Sty.honeyText) }
                if st.waiting > 0 {
                    Note(text: "\(st.waiting) \(st.waiting == 1 ? "note is" : "notes are") waiting; nothing is lost, they sync when the problem clears.")
                    ForEach(Array(st.waitingWhy.prefix(10).enumerated()), id: \.offset) { Text($0.element).font(StyType.caption).foregroundStyle(Sty.inkMuted) }
                }
                if let setupError { Text("Could not save what this device keeps: \(setupError)").font(StyType.small).foregroundStyle(Sty.danger) }
                if let syncError { Text("Could not sync: \(syncError)").font(StyType.small).foregroundStyle(Sty.danger) }
                Button { Task { syncError = await core.syncNow() } } label: { SteadyText(core.syncing ? "Syncing…" : "Sync now", all: ["Syncing…", "Sync now"]) }
                .buttonStyle(StyButtonStyle(primary: true))
                .disabled(core.syncing)
                Note(text: "This device syncs while the app is open.")
                MissingNotesSection()
                PairOtherSection()
                AtriumMoveSection()
            } else {
                PairForm(keep: $keep, keepMb: $keepMb)
            }
        }
        .styCard()
        .onChange(of: core.status.paired) { _, paired in
            guard paired, let k = keep else { return }
            keep = nil
            Task { setupError = await core.applySetup(k, keepMb) }
        }
        .task {
            // Asks only while on screen.
            while !Task.isCancelled {
                core.refresh()
                try? await Task.sleep(for: .seconds(3))
            }
        }
    }
}

/// Notes whose files were all removed from the notes folder outside the app (MissingNotes.kt). Nothing is deleted on its
/// own (DESIGN.md, "Deleted outside the app"): the person gets each one back from the atrium or deletes it everywhere.
private struct MissingNotesSection: View {
    @EnvironmentObject private var core: CoreBridge
    @EnvironmentObject private var model: LibraryModel
    @State private var missing: [MissingNote] = []
    @State private var reload = 0
    @State private var busy = false // one tap, one action
    @State private var deleting: MissingNote?

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            if !missing.isEmpty {
                Text("Missing from this device").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
                Note(text: "These notes were removed from the notes folder outside the app. Nothing was deleted anywhere: get each one back from the atrium, or delete it everywhere.")
                ForEach(missing, id: \.id) { m in
                    Text(name(m)).font(StyType.body).foregroundStyle(Sty.ink)
                    HStack(spacing: StySize.space3) {
                        Button("Get it back from the atrium") { act(m, "\"\(name(m))\" is coming back from the atrium.") { try await core.getBack($0) } }
                            .buttonStyle(StyButtonStyle())
                        Button("Delete everywhere") { deleting = m }.buttonStyle(DangerButtonStyle())
                    }
                    .disabled(busy)
                }
            }
        }
        .task(id: "\(core.status.lastSync)|\(reload)") { missing = (try? await core.missing()) ?? [] }
        .styDialog(isPresented: Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } })) {
            if let m = deleting {
                let close = { deleting = nil }
                DialogCard(title: "Delete everywhere?", onDismiss: close) {
                    Text("\"\(name(m))\" goes to the trash on every device. If it was changed on another device since, that version is kept on the atrium.").font(StyType.body).foregroundStyle(Sty.ink)
                } buttons: {
                    Button("Cancel", action: close).buttonStyle(StyButtonStyle())
                    Button("Delete everywhere") { close(); act(m, "\"\(name(m))\" was deleted everywhere.") { try await core.deleteMissing($0) } }
                        .buttonStyle(DangerButtonStyle())
                }
            }
        }
    }

    private func name(_ m: MissingNote) -> String { m.paths.first ?? m.id }

    private func act(_ m: MissingNote, _ done: String, _ what: @escaping (String) async throws -> Void) {
        busy = true
        Task { @MainActor in
            do { try await what(m.id); model.notice = done } catch { model.notice = "Not done: \(LibraryModel.message(error))" }
            busy = false
            reload += 1
        }
    }
}

/// Pair new device, on a paired device the atrium lets pair others (PairOther.kt's PairOtherSettings): the words, then
/// the emoji to compare, and the approval for the atrium. Hidden when the atrium says this device may not.
private struct PairOtherSection: View {
    @EnvironmentObject private var core: CoreBridge
    @State private var allowed: Bool? // nil: not asked yet, or the atrium couldn't be reached
    @State private var st = OtherPairing.IDLE
    @State private var error: String?

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            if allowed == true { section }
        }
        // Asks once when shown; then every second while the words or emoji are up (a tap that opens one restarts this).
        .task(id: st.underway) {
            if allowed == nil || !st.underway { await ask("") }
            while st.underway && !Task.isCancelled {
                try? await Task.sleep(for: .seconds(1))
                await ask("")
            }
        }
    }

    private func ask(_ step: String) async {
        do {
            st = try await core.pairOther(step)
            allowed = true
            error = nil
        } catch {
            let message = error.localizedDescription
            if message.hasPrefix(OtherPairing.NOT_ALLOWED) { allowed = false } else { self.error = message }
        }
    }

    private func act(_ step: String) { Task { await ask(step) } }

    @ViewBuilder private var section: some View {
        Text("Pair new device").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
        ForEach(st.turnedAway, id: \.self) { addr in
            Text("Something at \(addr) also tried to pair and was turned away. If that wasn't you, cancel and start again.").font(StyType.body).foregroundStyle(Sty.honeyText)
        }
        switch st.phase {
        case "waiting":
            Note(text: "On the new device, choose Join my atrium and type these magic words:")
            Text(st.words).font(StyType.heading).foregroundStyle(Sty.ink).textSelection(.enabled)
            Note(text: "They work once, for five minutes. You need the new device next to you.")
            Button("Cancel") { act("cancel") }.buttonStyle(StyButtonStyle())
        case "checking":
            Note(text: "A device typed the words. Checking…")
            Button("Cancel") { act("cancel") }.buttonStyle(StyButtonStyle())
        case "comparing":
            Note(text: "The words matched. Check that \u{201C}\(st.deviceName)\u{201D} shows these six symbols, in this order:")
            Text(st.emoji.map(\.char).joined(separator: "  ")).font(StyType.display)
            Text(st.emoji.map(\.name).joined(separator: ", ")).font(StyType.body).foregroundStyle(Sty.inkMuted)
            if st.atriumApproved {
                Note(text: "Approved here. Waiting for \u{201C}\(st.deviceName)\u{201D} to approve too…")
            } else {
                HStack(spacing: StySize.space3) {
                    Button("They match") { act("approve") }.buttonStyle(StyButtonStyle(primary: true))
                    Button("They don't match") { act("cancel") }.buttonStyle(StyButtonStyle())
                }
            }
        default:
            switch st.phase {
            case "paired": Note(text: "\u{201C}\(st.deviceName)\u{201D} is paired and can sync with your atrium.")
            case "idle": Note(text: "Let another device sync with your atrium. You need it next to you.")
            default: Text(st.reason.isEmpty ? "Pairing stopped. Nothing was saved." : st.reason).font(StyType.body).foregroundStyle(Sty.honeyText)
            }
            Button(st.phase == "paired" ? "Pair another device" : "Pair new device") { act("open") }.buttonStyle(StyButtonStyle())
        }
        if let error { Text("Couldn't reach the atrium: \(error)").font(StyType.small).foregroundStyle(Sty.honeyText) }
    }
}

/// Pairing with an atrium in three steps (SettingsScreen.kt's SyncSettings, unpaired): find the atrium, set up this device,
/// then the magic words and the emoji. The setup comes before the first sync because changing it later only affects new
/// notes, and the words come last so they are asked for only once the rest is set.
private struct PairForm: View {
    @EnvironmentObject private var core: CoreBridge
    @Binding var keep: StorageChoice?
    @Binding var keepMb: Int
    @State private var step = 1
    @State private var addr = ""
    @State private var words = ""
    @State private var typed = true
    @State private var choice = StorageChoice.default
    @State private var roomText = ""
    @State private var roomError = false
    @State private var keyError: String?

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            Text("Step \(step) of 3").font(StyType.caption).foregroundStyle(Sty.inkMuted)
            switch step {
            case 1: findStep
            case 2: setupStep
            default: wordsStep
            }
            switch core.pairing {
            case .working: Text("Talking to the atrium…").font(StyType.body).foregroundStyle(Sty.inkMuted)
            case .failed(let code, let message):
                Text(message).font(StyType.body).foregroundStyle(Sty.honeyText)
                HStack(spacing: StySize.space3) {
                    if code == "revoked_key" {
                        Button("Make a new key and try again") { Task { keyError = await core.newKey(); core.dismissFailure() } }.buttonStyle(StyButtonStyle(primary: true))
                    }
                    Button("OK") { core.dismissFailure() }.buttonStyle(StyButtonStyle())
                }
            default: EmptyView()
            }
            if let keyError { Text(keyError).font(StyType.small).foregroundStyle(Sty.danger) }
        }
        // Look on the network as soon as the form shows, and fill in the atrium if it is the only one found.
        .task { await look() }
        .alert("Do these match the atrium?", isPresented: Binding(get: { if case .emoji = core.pairing { return true } else { return false } }, set: { _ in })) {
            Button("They match") { core.confirmEmoji(true) }
            Button("They don't match", role: .cancel) { core.confirmEmoji(false) }
        } message: {
            if case let .emoji(chars, names) = core.pairing {
                Text("\(chars)\n\(names)\n\nCheck that the atrium shows the same six symbols in the same order, then approve there too.")
            }
        }
    }

    private var findStep: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            Text("Find your atrium").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
            Note(text: "Pair this device with your atrium to sync your notes.")
            field("Atrium address (for example 192.168.2.178:7879)", Binding(get: { addr }, set: { addr = $0.trimmingCharacters(in: .whitespacesAndNewlines); typed = true }))
                .keyboardType(.URL)
            FlowRow(spacing: StySize.space3) {
                Button { Task { await look() } } label: { SteadyText(core.searching ? "Looking on this network…" : "Look again", all: ["Looking on this network…", "Look again"]) }
                    .buttonStyle(StyButtonStyle()).disabled(core.searching)
                ForEach(Array(core.found.enumerated()), id: \.offset) { _, f in
                    Button("\(f.0) at \(f.1)") { addr = f.1; typed = false }.buttonStyle(StyButtonStyle())
                }
            }
            if !core.searching && core.found.isEmpty {
                Text("No atrium found on this network. Type its address above.").font(StyType.small).foregroundStyle(Sty.inkMuted)
            }
            Button("Next") { step = 2 }.buttonStyle(StyButtonStyle(primary: true)).disabled(addr.isEmpty)
        }
        .tourTarget("settings.pair")
    }

    private var setupStep: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            Text("Set up this device").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
            Note(text: "Choose these now: a change later only applies to notes that arrive after it.")
            Chips(label: "What this device keeps of notes from other devices", options: StorageChoice.allCases.map(\.label),
                  chosen: StorageChoice.allCases.firstIndex(of: choice) ?? 0) { choice = StorageChoice.allCases[$0] }
            Note(text: choice.help)
            if choice != .full { // Full sync keeps every note: nothing to make room for
                Text("Room for opened notes").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
                Note(text: "Notes you open that are not kept here stay for later. When they take more than this, the ones opened longest ago are removed from this device; the atrium keeps them.")
                field("Limit in GB, empty for no limit", Binding(get: { roomText }, set: { roomText = $0; roomError = false }))
                    .keyboardType(.decimalPad)
                if roomError { Text("Enter a number of GB, or leave it empty.").font(StyType.small).foregroundStyle(Sty.honeyText) }
            }
            HStack(spacing: StySize.space3) {
                Button("Back") { step = 1 }.buttonStyle(StyButtonStyle())
                Button("Next") { if choice == .full || parseCacheGb(roomText) != nil { step = 3 } else { roomError = true } }
                    .buttonStyle(StyButtonStyle(primary: true))
            }
        }
    }

    private var wordsStep: some View {
        // The core reads the words as they are typed; nothing is sent until Pair.
        let reading = words.allSatisfy(\.isWhitespace) ? WordReading.EMPTY : core.readWords(words)
        return VStack(alignment: .leading, spacing: StySize.space3) {
            Text("Magic words").font(StyType.bodyStrong).foregroundStyle(Sty.ink)
            Note(text: "On the atrium, choose File, Pair new device (or Settings, Devices). On an atrium with no screen, run styli pair there. It shows four magic words.")
            // The words are a one-time secret: no autocorrect, so the keyboard does not learn them.
            field("The four magic words", $words)
                .keyboardType(.asciiCapable)
            // The words the one being typed could become: a tap finishes it.
            if !reading.suggest.isEmpty {
                FlowRow(spacing: StySize.space2) {
                    ForEach(reading.suggest, id: \.self) { w in Button(w) { words = completeLastWord(words, w) }.buttonStyle(StyButtonStyle()) }
                }
            }
            if !reading.problem.isEmpty {
                Text(reading.problem).font(StyType.body).foregroundStyle(Sty.honeyText)
            } else if !reading.readsAs(words).isEmpty {
                Text(reading.readsAs(words)).font(StyType.body).foregroundStyle(Sty.inkMuted)
            }
            Note(text: "The first three letters of a word are enough when they fit only one word. A typo doesn't use the words up.")
            HStack(spacing: StySize.space3) {
                Button("Back") { step = 2 }.buttonStyle(StyButtonStyle()).disabled(core.pairing != .idle)
                Button("Pair") {
                    keep = choice
                    keepMb = parseCacheGb(roomText) ?? 0
                    core.pair(addr.contains(":") ? addr : "\(addr):7879", words, typed)
                }
                .buttonStyle(StyButtonStyle(primary: true))
                .disabled(addr.isEmpty || !reading.ready || core.pairing != .idle)
            }
        }
    }

    private func look() async {
        await core.search()
        if let a = loneAtrium(core.found, addr) { addr = a; typed = false }
    }

    private func field(_ label: String, _ text: Binding<String>) -> some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            Text(label).font(StyType.caption).foregroundStyle(Sty.inkMuted)
            TextField(label, text: text)
                .textFieldStyle(.plain).font(StyType.body).foregroundStyle(Sty.ink)
                .autocorrectionDisabled().textInputAutocapitalization(.never)
                .padding(.horizontal, StySize.space3).frame(minHeight: StySize.touch)
                .stySoft(in: StyShape.md, sunk: true)
        }
    }
}

// relativeTimeText (SettingsScreen.kt) is StyliKit's.

/// Settings, Sync on a paired device (AtriumMove.kt's AtriumMoveSettings): the atrium's move, a new atrium to follow, and
/// confirming here a new atrium that replaces a lost one.
private struct AtriumMoveSection: View {
    @EnvironmentObject private var core: CoreBridge
    @State private var move = AtriumMove.NONE
    @State private var busy = false
    @State private var said: String?
    @State private var open = false

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            if !move.line().isEmpty { Note(text: move.line(), special: true) }
            if move.asks {
                Button("Follow") {
                    busy = true
                    Task {
                        let err = await core.followMovedAtrium()
                        said = err.map { "Not followed: \($0)" } ?? "This device now syncs with the new atrium."
                        move = await core.atriumMove()
                        busy = false
                    }
                }
                .buttonStyle(StyButtonStyle(primary: true)).disabled(busy)
            }
            if let said { Note(text: said) }
            SubHeading(text: "My atrium is gone")
            Note(text: "If your atrium can't be started again, start a new one on a computer (in Styli's setup: My atrium is gone). Then type the words it shows here to confirm it. Your other devices then offer to follow it.")
            if open { ConfirmAtriumForm { open = false } }
            else { Button("Confirm a new atrium") { open = true }.buttonStyle(StyButtonStyle()) }
        }
        .task {
            while !Task.isCancelled { // asks only while on screen
                move = await core.atriumMove()
                try? await Task.sleep(for: .seconds(3))
            }
        }
    }
}

/// The address and words of a new atrium that replaces a lost one, like the pairing form; the emoji are compared after.
private struct ConfirmAtriumForm: View {
    @EnvironmentObject private var core: CoreBridge
    let onClose: () -> Void
    @State private var addr = ""
    @State private var words = ""
    @State private var typed = true

    var body: some View {
        let reading = words.allSatisfy(\.isWhitespace) ? WordReading.EMPTY : core.readWords(words)
        VStack(alignment: .leading, spacing: StySize.space3) {
            field("New atrium's address (for example 192.168.2.178:7879)", Binding(get: { addr }, set: { addr = $0.trimmingCharacters(in: .whitespacesAndNewlines); typed = true }))
                .keyboardType(.URL)
            FlowRow(spacing: StySize.space3) {
                Button { Task { await look() } } label: { SteadyText(core.searching ? "Looking on this network…" : "Look again", all: ["Looking on this network…", "Look again"]) }
                    .buttonStyle(StyButtonStyle()).disabled(core.searching)
                ForEach(Array(core.found.enumerated()), id: \.offset) { _, f in
                    Button("\(f.0) at \(f.1)") { addr = f.1; typed = false }.buttonStyle(StyButtonStyle())
                }
            }
            // A one-time secret, as when pairing: no autocorrect, so the keyboard does not learn it.
            field("The four magic words", $words).keyboardType(.asciiCapable)
            if !reading.suggest.isEmpty {
                FlowRow(spacing: StySize.space2) {
                    ForEach(reading.suggest, id: \.self) { w in Button(w) { words = completeLastWord(words, w) }.buttonStyle(StyButtonStyle()) }
                }
            }
            if !reading.problem.isEmpty {
                Text(reading.problem).font(StyType.body).foregroundStyle(Sty.honeyText)
            } else if !reading.readsAs(words).isEmpty {
                Text(reading.readsAs(words)).font(StyType.body).foregroundStyle(Sty.inkMuted)
            }
            HStack(spacing: StySize.space3) {
                Button("Confirm") { core.confirmAtrium(addr.contains(":") ? addr : "\(addr):7879", words, typed) }
                    .buttonStyle(StyButtonStyle(primary: true))
                    .disabled(addr.isEmpty || !reading.ready || core.pairing != .idle)
                Button("Cancel") { core.cancelPairing(); onClose() }.buttonStyle(StyButtonStyle())
            }
            switch core.pairing {
            case .working: Text("Talking to the new atrium…").font(StyType.body).foregroundStyle(Sty.inkMuted)
            case .failed(_, let message):
                HStack(spacing: StySize.space3) {
                    Text(message).font(StyType.body).foregroundStyle(Sty.honeyText)
                    Button("OK") { core.dismissFailure() }.buttonStyle(StyButtonStyle())
                }
            default: EmptyView()
            }
        }
        // The device's own atrium is gone, so the only atrium on the network is likely the new one.
        .task { await look() }
        .alert("Do these match the new atrium?", isPresented: Binding(get: { if case .emoji = core.pairing { return true } else { return false } }, set: { _ in })) {
            Button("They match") { core.confirmEmoji(true) }
            Button("They don't match", role: .cancel) { core.confirmEmoji(false) }
        } message: {
            if case let .emoji(chars, names) = core.pairing {
                Text("\(chars)\n\(names)\n\nCheck that the new atrium shows the same six symbols in the same order. This device then confirms it and syncs with it, and your other devices offer to follow it.")
            }
        }
    }

    private func look() async {
        await core.search()
        if let a = loneAtrium(core.found, addr) { addr = a; typed = false }
    }

    private func field(_ label: String, _ text: Binding<String>) -> some View {
        VStack(alignment: .leading, spacing: StySize.space1) {
            Text(label).font(StyType.caption).foregroundStyle(Sty.inkMuted)
            TextField(label, text: text)
                .textFieldStyle(.plain).font(StyType.body).foregroundStyle(Sty.ink)
                .autocorrectionDisabled().textInputAutocapitalization(.never)
                .padding(.horizontal, StySize.space3).frame(minHeight: StySize.touch)
                .stySoft(in: StyShape.md, sunk: true)
        }
    }
}

/// Settings, Notifications: how they are sent, and a switch per kind (as NotificationSettings in Notifications.kt).
private struct NotificationSettings: View {
    @State private var tick = 0 // redraws after a switch changes the saved value
    @State private var askCloud = false

    private var mode: Notify.Mode { _ = tick; return Notify.mode }
    private var fallback: Bool { _ = tick; return Notify.cloudFallback }

    var body: some View {
        VStack(alignment: .leading, spacing: StySize.space3) {
            if Notify.cloudReady {
            Text("How it's sent").font(StyType.heading).foregroundStyle(Sty.ink)
            way("Local", chosen: mode == .local, "This iPhone asks your atrium itself, when Styli opens and when iOS lets it refresh in the background.",
                ["Nothing goes through Apple or anyone else; works on your own network with no internet", "No account or setup",
                 "Can be late: iOS decides when the background refresh runs, and never after you swipe Styli away"]) {
                if mode != .local { Notify.setMode(.local) { tick += 1 }; tick += 1 }
            }
            way("Cloud", chosen: mode == .cloud, "Your atrium sends a wake-up through Apple's push service, and this iPhone fetches what happened from your atrium.",
                ["Arrives within seconds, even with Styli closed", "The wake-up carries no text; the words come from your atrium",
                 "Needs internet on the atrium"]) {
                if mode != .cloud { askCloud = true }
            }
            }
            SubHeading(text: "What to tell you about")
            Note(text: mode == .local
                ? "Checked when Styli is open or refreshing."
                : (fallback ? "Cloud isn't reachable right now — falling back to local checks." : "Sent as it happens."))
            ForEach(Notify.KINDS, id: \.id) { k in
                Toggle(isOn: Binding(get: { _ = tick; return Notify.isOn(k) }, set: { Notify.setOn(k, $0); tick += 1 })) {
                    Text(k.title).font(StyType.ui).foregroundStyle(Sty.ink)
                }
                .tint(Sty.honey)
                .padding(StySize.space3)
                .stySoft(in: StyShape.md)
            }
        }
        .onAppear {
            if Notify.mode == .cloud { Notify.refreshCloudStatus { tick += 1 } }
        }
        .alert("Switch to Cloud notifications?", isPresented: $askCloud) {
            Button("Use Cloud") { Notify.setMode(.cloud) { tick += 1 }; tick += 1 }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text("Your atrium sends an empty wake-up through Apple's push service, and this iPhone fetches what happened from your atrium. No note content or notification text is sent through Apple. Falls back to local checks if the relay can't be reached.")
        }
    }

    private func way(_ name: String, chosen: Bool, _ what: String, _ points: [String], onTap: @escaping () -> Void) -> some View {
        Button(action: onTap) {
            VStack(alignment: .leading, spacing: StySize.space1) {
                HStack {
                    Text(name).font(StyType.ui).foregroundStyle(chosen ? Sty.ink : Sty.inkMuted)
                    Spacer()
                    if chosen { Text("In use").font(StyType.small).foregroundStyle(Sty.honeyText) }
                }
                Note(text: what)
                ForEach(points, id: \.self) { Note(text: "• " + $0) }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(StySize.space3)
            .stySoft(in: StyShape.md, sunk: chosen)
        }
        .buttonStyle(.plain)
    }
}

/// Settings' pages hide the navigation bar for their own head, and a hidden bar turns off iOS's swipe back from the left
/// edge. This keeps the swipe (Brayden, Dec 19): back out of a Settings page as out of any iPhone page. It begins only when
/// there is a page to go back to, so it never takes a swipe from a page at the bottom of its stack.
extension UINavigationController: @retroactive UIGestureRecognizerDelegate {
    override open func viewDidLoad() {
        super.viewDidLoad()
        interactivePopGestureRecognizer?.delegate = self
    }

    public func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
        viewControllers.count > 1
    }
}
