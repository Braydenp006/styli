import SwiftUI

/// The app's sections, as the tablet's bar (LibraryScreen.kt): Tabularium, Nexus, Itinerarium, Trash and Settings.
enum AppSection: String, CaseIterable, Identifiable {
    case tabularium, nexus, itinerarium, trash, settings

    var id: String { rawValue }

    var title: String {
        switch self {
        case .tabularium: return "Tabularium"
        case .nexus: return "Nexus"
        case .itinerarium: return "Itinerarium"
        case .trash: return "Trash"
        case .settings: return "Settings"
        }
    }

    /// shortcut: SF Symbols stand in for the Lucide line icons of the design system until those are bundled.
    var icon: String {
        switch self {
        case .tabularium: return "books.vertical"
        case .nexus: return "point.3.connected.trianglepath.dotted"
        case .itinerarium: return "signpost.right"
        case .trash: return "trash"
        case .settings: return "gearshape"
        }
    }

    /// What the placeholder says until the section is built.
    var coming: String {
        switch self {
        case .tabularium: return "Soon your folders, notebooks and Markdown files will show here."
        case .nexus: return "Soon your notes will show here as a map of how they link."
        case .itinerarium: return "Soon the paths you make through your notes will show here."
        case .trash: return "Soon the notes you delete will wait here until you restore them or delete them for good."
        case .settings: return ""
        }
    }
}

/// The frame of the app: a rail on the left on a wide screen (iPad), a tab bar at the bottom on a narrow one (iPhone, and
/// iPad in a narrow split view).
struct AppShell: View {
    @Environment(\.horizontalSizeClass) private var width
    @State private var section: AppSection = .tabularium

    var body: some View {
        if width == .regular {
            HStack(spacing: 0) {
                SectionRail(selection: $section)
                page(section).frame(maxWidth: .infinity, maxHeight: .infinity)
            }
            .background(Sty.bg.ignoresSafeArea())
        } else {
            TabView(selection: $section) {
                ForEach(AppSection.allCases) { s in
                    page(s)
                        .tabItem { Label(s.title, systemImage: s.icon) }
                        .tag(s)
                }
            }
            .tint(Sty.honeyText)
        }
    }

    @ViewBuilder private func page(_ s: AppSection) -> some View {
        if s == .settings { SettingsView() } else { ComingSoon(section: s) }
    }
}

/// The left rail: one squircle per section, `honey-tint` behind the chosen one (honey marks the state, the icon stays `ink`).
private struct SectionRail: View {
    @Binding var selection: AppSection

    var body: some View {
        VStack(spacing: StySize.space1) {
            ForEach(AppSection.allCases) { s in
                let on = s == selection
                Button { selection = s } label: {
                    VStack(spacing: StySize.space1) {
                        Image(systemName: s.icon).font(.system(size: 20, weight: .light)).foregroundStyle(Sty.ink)
                        Text(s.title).font(StyType.caption).foregroundStyle(on ? Sty.honeyText : Sty.inkMuted).lineLimit(1).minimumScaleFactor(0.8)
                    }
                    .frame(maxWidth: .infinity, minHeight: 64)
                    .background(on ? Sty.honeyTint : Color.clear, in: StyShape.lg)
                    .contentShape(StyShape.lg)
                }
                .buttonStyle(.plain)
                .accessibilityLabel(s.title)
                .accessibilityAddTraits(on ? .isSelected : [])
            }
            Spacer(minLength: 0)
        }
        .padding(.horizontal, StySize.space2)
        .padding(.vertical, StySize.space4)
        .frame(width: 96)
        .background(Sty.sidebar.ignoresSafeArea())
        .overlay(alignment: .trailing) { Rectangle().fill(Sty.border).frame(width: 1).ignoresSafeArea() }
    }
}

/// A section that is not built yet: its title and one sentence.
private struct ComingSoon: View {
    let section: AppSection

    var body: some View {
        VStack(spacing: StySize.space3) {
            Text(section.title).font(StyType.title).foregroundStyle(Sty.ink)
            Text(section.coming).font(StyType.body).foregroundStyle(Sty.inkMuted).multilineTextAlignment(.center)
        }
        .padding(StySize.space6)
        .frame(maxWidth: 520)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Sty.bg.ignoresSafeArea())
    }
}
