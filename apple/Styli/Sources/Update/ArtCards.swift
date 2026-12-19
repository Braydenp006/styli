import MessageUI
import MetricKit
import StyliKit
import SwiftUI
import UIKit

/// The honey pages drawn from Brayden's mockups that are not the update or the review page: the 113 and 1,000 notes
/// milestones and the crash page. One shows at a time, over the app; For developers can show each one.
@MainActor
final class ArtCards: ObservableObject {
    static let shared = ArtCards()

    enum Kind: String { case milestone113, milestone1000, crash }

    @Published var showing: Kind?
    /// What a tap on View All Notes or Restart App asks of the app: back to the top of the Tabularium.
    @Published var goHome = 0
    /// The crash report MetricKit handed over on this start, waiting for Send Crash Report.
    private(set) var report: Data?

    private static let seenKey = "styliMilestonesSeen"
    private static let baseKey = "styliMilestoneBase"

    func preview(_ k: Kind) { withAnimation(styMotion(.easeInOut(duration: 0.25))) { showing = k } }
    func dismiss() { withAnimation(styMotion(.easeInOut(duration: 0.25))) { showing = nil } }

    /// Called with the number of notes whenever the library changes. A milestone shows once, when the count first reaches
    /// it here: a library that was already past it when Styli first counted (an import, a new device) is not congratulated
    /// for notes written elsewhere.
    func count(_ notes: Int) {
        guard !UserDefaults.standard.bool(forKey: "styliShots"), notes > 0 else { return }
        let d = UserDefaults.standard
        if d.object(forKey: Self.baseKey) == nil { d.set(notes, forKey: Self.baseKey); return }
        let base = d.integer(forKey: Self.baseKey)
        var seen = Set(d.stringArray(forKey: Self.seenKey) ?? [])
        for (k, at) in [(Kind.milestone1000, 1000), (.milestone113, 113)] where notes >= at && base < at && !seen.contains(k.rawValue) {
            seen.insert(k.rawValue)
            d.set(Array(seen), forKey: Self.seenKey)
            if showing == nil { preview(k) }
            return
        }
    }

    /// MetricKit's crash diagnostics from the last run, delivered as this one starts: the crash page offers to send them.
    func crashed(_ json: Data) {
        report = json
        if showing == nil { preview(.crash) }
    }

    /// The report as a file for the email, or nil when there is none (the For developers preview).
    func reportFile() -> URL? {
        let info = """
        Styli \(Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "") \
        (\(Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String ?? ""))
        \(Self.model()) on iOS \(UIDevice.current.systemVersion)

        """
        var data = Data(info.utf8)
        if let report { data.append(report) } else { data.append(Data("No crash was recorded: this is the preview from For developers.\n".utf8)) }
        let url = FileManager.default.temporaryDirectory.appendingPathComponent("styli-crash-report.txt")
        do { try data.write(to: url, options: .atomic) } catch { return nil }
        return url
    }

    static func model() -> String {
        var s = utsname()
        uname(&s)
        return withUnsafeBytes(of: &s.machine) { String(decoding: $0.prefix { $0 != 0 }, as: UTF8.self) }
    }
}

/// Listens for MetricKit's diagnostics. Only crashes are kept, and nothing leaves the device unless the person sends it.
final class CrashWatch: NSObject, MXMetricManagerSubscriber {
    static let shared = CrashWatch()
    func start() { MXMetricManager.shared.add(self) }

    func didReceive(_ payloads: [MXDiagnosticPayload]) {
        let crashes = payloads.filter { !($0.crashDiagnostics ?? []).isEmpty }
        guard let last = crashes.last else { return }
        let json = last.jsonRepresentation()
        Task { @MainActor in ArtCards.shared.crashed(json) }
    }
}

/// The page itself: a heading, a line under it, the raised honey button, a quiet link, and the traced drawing inked
/// along the foot as the page appears, as the update and review pages draw theirs.
struct ArtCardOverlay: View {
    @ObservedObject private var cards = ArtCards.shared
    @State private var started = Date()
    @State private var rested = false
    @State private var mailing = false
    @State private var sharing: URL?
    private static let drawTime: TimeInterval = 2.6

    var body: some View {
        if let kind = cards.showing {
            GeometryReader { geo in
                TimelineView(.animation(minimumInterval: 1 / 60, paused: StyA11y.calm || rested)) { timeline in
                    page(kind, size: geo.size, t: StyA11y.calm ? 1 : CGFloat(min(1, max(0, timeline.date.timeIntervalSince(started) / Self.drawTime))))
                }
            }
            .ignoresSafeArea()
            .transition(.opacity)
            .id(kind)
            .onAppear {
                started = Date()
                rested = false
                Task {
                    try? await Task.sleep(nanoseconds: UInt64(Self.drawTime * 1_000_000_000) + 60_000_000)
                    rested = true
                }
            }
            .sheet(isPresented: $mailing) { CrashMail(file: cards.reportFile()) { mailing = false; cards.dismiss() } }
            .sheet(item: Binding(get: { sharing.map(SharedFile.init) }, set: { if $0 == nil { sharing = nil } })) { f in
                ShareSheet(items: [f.url]).onDisappear { cards.dismiss() }
            }
        }
    }

    private struct Words { let title: String; let line: String; let button: String; let link: String }

    private func words(_ k: ArtCards.Kind) -> Words {
        switch k {
        case .milestone113:
            return Words(title: "You've written here 113 times, the same year Trajan's Column was built",
                         line: "I appreciate it, thank you", button: "Keep Writing", link: "View All Notes")
        case .milestone1000:
            return Words(title: "You've written here 1,000 times, at the Golden Milestone",
                         line: "I appreciate it, thank you", button: "Keep Writing", link: "View All Notes")
        case .crash:
            return Words(title: "Something went wrong", line: "I'm sorry that happened", button: "Send Crash Report", link: "Restart App")
        }
    }

    private func art(_ k: ArtCards.Kind) -> (aspect: CGFloat, build: (CGFloat) -> [Path]) {
        switch k {
        case .milestone113: return (MilestoneColumnArt.aspect, MilestoneColumnArt.paths)
        case .milestone1000: return (MilestoneGoldenArt.aspect, MilestoneGoldenArt.paths)
        case .crash: return (CrashCircusArt.aspect, CrashCircusArt.paths)
        }
    }

    private func page(_ k: ArtCards.Kind, size: CGSize, t: CGFloat) -> some View {
        let w = size.width, h = size.height
        let column = min(w - StySize.space6, 520)
        let width = min(w, 720)
        let (aspect, build) = art(k)
        let say = words(k)
        return ZStack {
            Sty.honey
            TracedInk(progress: eased(t, 0.16, 1), build: build)
                .frame(width: width, height: width * aspect)
                .overlay {
                    // The milestone's inscription, set in the app's own face rather than traced.
                    if k == .milestone1000 {
                        Text("M\n1,000").font(.custom("Marcellus-Regular", size: width * 0.052)).multilineTextAlignment(.center)
                            .foregroundStyle(Sty.onHoney).lineSpacing(0)
                            .position(x: width * 0.603, y: width * aspect * 0.565)
                            .opacity(Double(eased(t, 0.7, 0.9)))
                    }
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottom)
                .padding(.bottom, max(StySize.space3, h * 0.03))
                .accessibilityHidden(true)
            VStack(spacing: 0) {
                Spacer(minLength: 0).frame(height: h * 0.1)
                Text(say.title)
                    .font(StyType.title).foregroundStyle(Sty.onHoney).multilineTextAlignment(.center)
                    .minimumScaleFactor(0.7)
                    .opacity(Double(eased(t, 0, 0.16))).offset(y: (1 - eased(t, 0, 0.16)) * 6)
                    .accessibilityAddTraits(.isHeader)
                Text(say.line)
                    .font(StyType.heading).foregroundStyle(Sty.onHoney.opacity(0.7)).multilineTextAlignment(.center)
                    .padding(.top, StySize.space3)
                    .opacity(Double(eased(t, 0.08, 0.22)))
                Spacer(minLength: 0).frame(height: h * 0.045)
                HoneyBlockButton(title: say.button, width: min(column * 0.62, 280), onHoney: true) { primary(k) }
                    .opacity(Double(eased(t, 0.12, 0.3)))
                Button(say.link) { secondary(k) }
                    .font(StyType.ui).foregroundStyle(Sty.onHoney.opacity(0.62))
                    .frame(minHeight: StySize.touch)
                    .padding(.top, StySize.space2)
                    .opacity(Double(eased(t, 0.3, 0.46)))
                if k == .crash {
                    Text("The report opens in an email first. It holds what went wrong in Styli's code, your device model and system version, never your notes.")
                        .font(StyType.small).foregroundStyle(Sty.onHoney.opacity(0.55)).multilineTextAlignment(.center)
                        .padding(.top, StySize.space1)
                        .opacity(Double(eased(t, 0.3, 0.46)))
                }
                Spacer(minLength: 0)
            }
            .frame(width: column)
        }
    }

    private func primary(_ k: ArtCards.Kind) {
        switch k {
        case .milestone113, .milestone1000: cards.dismiss()
        case .crash:
            if MFMailComposeViewController.canSendMail() { mailing = true } else if let f = cards.reportFile() { sharing = f } else { cards.dismiss() }
        }
    }

    private func secondary(_ k: ArtCards.Kind) {
        cards.goHome += 1
        cards.dismiss()
    }
}

private struct SharedFile: Identifiable { let url: URL; var id: String { url.path } }

/// The email with the report attached, to Styli's privacy contact: nothing goes until the person taps Send in it.
private struct CrashMail: UIViewControllerRepresentable {
    let file: URL?
    let done: () -> Void

    func makeCoordinator() -> Coordinator { Coordinator(done: done) }

    func makeUIViewController(context: Context) -> MFMailComposeViewController {
        let m = MFMailComposeViewController()
        m.mailComposeDelegate = context.coordinator
        m.setToRecipients(["brayden@styli.ink"])
        m.setSubject("Styli crash report")
        m.setMessageBody("Styli closed unexpectedly. The report is attached; it holds no notes.\n\nWhat I was doing (optional):\n", isHTML: false)
        if let file, let data = try? Data(contentsOf: file) {
            m.addAttachmentData(data, mimeType: "text/plain", fileName: "styli-crash-report.txt")
        }
        return m
    }

    func updateUIViewController(_ vc: MFMailComposeViewController, context: Context) {}

    final class Coordinator: NSObject, MFMailComposeViewControllerDelegate {
        let done: () -> Void
        init(done: @escaping () -> Void) { self.done = done }
        func mailComposeController(_ c: MFMailComposeViewController, didFinishWith result: MFMailComposeResult, error: Error?) { done() }
    }
}
