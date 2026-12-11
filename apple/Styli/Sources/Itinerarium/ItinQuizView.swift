// Untested: written on Linux from ItinQuiz.kt; not compiled until it is built on a Mac.
import SwiftUI
import StyliKit

private let LETTERS = ["A", "B", "C", "D"]

/// Where a quiz dialog is at: asking the reader, failed, or the questions.
private enum QuizStep {
    case writing
    case failed(String)
    case asking([QuizQuestion], [String])
}

/// A quiz on `notes` (a stop's and the ones before it, or the whole path), one question at a time. A new set each time;
/// `onScore` keeps the last score. `titleOf` names a stop; `onOpenStop` opens it, when it is on this device.
struct ItinQuizDialog: View {
    let heading: String
    let notes: [String]
    let focus: String
    let titleOf: (String) -> String
    let onOpenStop: ((String) -> Void)?
    let onScore: (Int, Int) -> Void
    let onClose: () -> Void
    @EnvironmentObject private var core: CoreBridge
    @State private var round = 0 // a new round asks for new questions
    @State private var step = QuizStep.writing

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    switch step {
                    case .writing:
                        Text("Writing your questions…").font(StyType.body).foregroundStyle(Sty.inkMuted)
                    case .failed(let why):
                        Text(why).font(StyType.body).foregroundStyle(Sty.danger)
                        Button("Try again") { round += 1 }.buttonStyle(StyButtonStyle()).padding(.top, StySize.space2)
                    case .asking(let qs, let skip):
                        QuizRun(questions: qs, skip: skip, titleOf: titleOf, onOpenStop: onOpenStop, onScore: onScore) { round += 1 }
                            .id(round)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(StySize.space5)
            }
            .background(Sty.surface)
            .toolbar {
                ToolbarItem(placement: .principal) { Text(heading).font(StyType.heading).foregroundStyle(Sty.ink).lineLimit(1) }
                ToolbarItem(placement: .cancellationAction) { Button("Close", action: onClose) }
            }
            .navigationBarTitleDisplayMode(.inline)
        }
        .task(id: round) {
            step = .writing
            do {
                guard let api = core.api else { throw IOException("Pair with the atrium to take quizzes.") }
                let notes = self.notes, focus = self.focus
                let (qs, skip) = try await offMain { try api.quiz(notes, focus) }
                if Task.isCancelled { return }
                step = qs.isEmpty ? .failed("The reader wrote no questions. Try again.") : .asking(qs, skip)
            } catch {
                if Task.isCancelled { return }
                step = .failed(whyText(error, "Something went wrong."))
            }
        }
    }
}

private struct QuizRun: View {
    let questions: [QuizQuestion]
    let skip: [String]
    let titleOf: (String) -> String
    let onOpenStop: ((String) -> Void)?
    let onScore: (Int, Int) -> Void
    let again: () -> Void
    @State private var at = 0
    @State private var picked: [Int]

    init(questions: [QuizQuestion], skip: [String], titleOf: @escaping (String) -> String, onOpenStop: ((String) -> Void)?,
         onScore: @escaping (Int, Int) -> Void, again: @escaping () -> Void) {
        self.questions = questions; self.skip = skip; self.titleOf = titleOf; self.onOpenStop = onOpenStop; self.onScore = onScore; self.again = again
        _picked = State(initialValue: Array(repeating: -1, count: questions.count))
    }

    private var right: Int { questions.indices.filter { picked[$0] == questions[$0].answer }.count }

    var body: some View {
        if at >= questions.count { score } else { question(questions[at]) }
    }

    private var score: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text("You got \(right) of \(questions.count).").font(StyType.heading).foregroundStyle(Sty.ink)
            let left = skip.map(titleOf).filter { !$0.isEmpty }
            if !left.isEmpty {
                Text("Left out because they are locked or empty: \(left.joined(separator: ", ")).")
                    .font(StyType.small).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space2)
            }
            Button("New questions", action: again).buttonStyle(StyButtonStyle()).padding(.top, StySize.space3)
        }
        .task { onScore(right, questions.count) }
    }

    private func question(_ q: QuizQuestion) -> some View {
        let pick = picked[at]
        return VStack(alignment: .leading, spacing: 0) {
            Text("Question \(at + 1) of \(questions.count)").font(StyType.small).foregroundStyle(Sty.inkMuted)
            Text(q.question).font(StyType.bodyStrong).foregroundStyle(Sty.ink).padding(.top, StySize.space1)
            VStack(spacing: StySize.space2) {
                ForEach(Array(q.choices.enumerated()), id: \.offset) { c, text in
                    // After a pick, the right choice is shaded in honey and a wrong pick is in red.
                    let ink = pick < 0 ? Sty.ink : c == q.answer ? Sty.honeyText : c == pick ? Sty.danger : Sty.inkMuted
                    Button { if picked[at] < 0 { picked[at] = c } } label: {
                        Text("\(c < LETTERS.count ? LETTERS[c] : "")  \(text)").font(StyType.body).foregroundStyle(ink)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(.horizontal, StySize.space4).frame(minHeight: StySize.touch)
                            .background(pick >= 0 && c == q.answer ? Sty.honeyTint : Color.clear, in: StyShape.md)
                            .overlay { StyShape.md.strokeBorder(Sty.borderStrong, lineWidth: 1) }
                            .contentShape(StyShape.md)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.top, StySize.space2)
            if pick >= 0 {
                Text(pick == q.answer ? "Right." : "Not quite. The answer is \(q.answer < LETTERS.count ? LETTERS[q.answer] : "").")
                    .font(StyType.bodyStrong).foregroundStyle(pick == q.answer ? Sty.honeyText : Sty.danger).padding(.top, StySize.space3)
                if !q.why.isEmpty { Text(q.why).font(StyType.body).foregroundStyle(Sty.ink).padding(.top, StySize.space1) }
                let title = q.note.isEmpty ? "" : titleOf(q.note)
                if !title.isEmpty, let onOpenStop { Button("Read \(title)") { onOpenStop(q.note) }.buttonStyle(StyTextButtonStyle()) }
                Button(at == questions.count - 1 ? "See my score" : "Next question") { at += 1 }
                    .buttonStyle(StyButtonStyle(primary: true)).padding(.top, StySize.space2)
            }
        }
    }
}

/// The ending of a path in Read: its text (with a notice when the stops changed since), the stops it left out, and the
/// buttons to write it, edit it, remove it and take a quiz on the whole path. `onChange` saves a new ending; one with no
/// text removes it. Writing and editing are off while the path is in conflict; the quiz is not, as it saves nothing.
struct ItinEndingSection: View {
    let ending: PathEnding?
    let entries: [SyncCore.PathEntry]
    let conflict: Bool
    let last: QuizScore?
    let onChange: (PathEnding) -> Void
    let onQuiz: () -> Void
    @EnvironmentObject private var core: CoreBridge
    @State private var writing = false
    @State private var problem = ""
    @State private var editing = false
    @State private var text = ""

    private var shown: PathEnding? { ending.flatMap { $0.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? nil : $0 } }

    private static func lines(_ s: String) -> [String] {
        s.components(separatedBy: .newlines).filter { !$0.trimmingCharacters(in: .whitespaces).isEmpty }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text("Ending").font(StyType.heading).foregroundStyle(Sty.ink)
            if editing { editor } else { reading }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.vertical, StySize.space4)
    }

    private var editor: some View {
        VStack(alignment: .leading, spacing: StySize.space2) {
            TextField("", text: $text, axis: .vertical).lineLimit(4...)
                .font(StyType.body).foregroundStyle(Sty.ink)
                .padding(StySize.space3).overlay { StyShape.md.strokeBorder(Sty.border, lineWidth: 1) }
            FlowRow {
                Button("Save") {
                    editing = false
                    let t = text.trimmingCharacters(in: .whitespacesAndNewlines)
                    if t.isEmpty { onChange(PathEnding("")) } else { var e = shown ?? PathEnding(""); e.text = t; onChange(e) }
                }
                .buttonStyle(StyButtonStyle(primary: true))
                Button("Cancel") { editing = false }.buttonStyle(StyTextButtonStyle())
            }
        }
        .padding(.top, StySize.space2)
    }

    private var reading: some View {
        let ids = ItinQuiz.endingNotes(entries)
        let tooMany = ids.count > ItinQuiz.MAX_PATH_NOTES
        return VStack(alignment: .leading, spacing: 0) {
            if let shown {
                ForEach(Array(Self.lines(shown.text).enumerated()), id: \.offset) { _, line in
                    Text(line).font(StyType.body).foregroundStyle(Sty.ink).padding(.top, StySize.space2)
                }
                if shown.stale {
                    Text("Stops changed since this was written").font(StyType.caption).foregroundStyle(Sty.honeyText).padding(.top, StySize.space2)
                }
                let left = ItinQuiz.skippedTitles(entries, shown.skip)
                if !left.isEmpty {
                    Text("Left out because they are locked or empty: \(left.joined(separator: ", ")).")
                        .font(StyType.small).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space2)
                }
            } else {
                Text("A few lines that sum up the whole path, written by your reader when you ask.")
                    .font(StyType.small).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space2)
            }
            if tooMany { Text("An ending takes up to \(ItinQuiz.MAX_PATH_NOTES) stops.").font(StyType.small).foregroundStyle(Sty.inkMuted) }
            if !problem.isEmpty { Text(problem).font(StyType.small).foregroundStyle(Sty.danger).padding(.top, StySize.space2) }
            FlowRow {
                Button(writing ? "Writing…" : shown != nil ? "Write it again" : "Write the ending") { write(ids) }
                    .buttonStyle(StyButtonStyle())
                    .disabled(conflict || tooMany || ids.isEmpty || writing)
                if shown != nil && !conflict {
                    Button("Edit") { text = shown?.text ?? ""; editing = true }.buttonStyle(StyTextButtonStyle())
                    Button("Remove") { onChange(PathEnding("")) }.buttonStyle(StyTextButtonStyle())
                }
                if !ids.isEmpty { Button("Quiz me on the whole path", action: onQuiz).buttonStyle(StyButtonStyle(primary: true)) }
            }
            .padding(.top, StySize.space2)
            if let last { Text(ItinQuiz.scoreText(last)).font(StyType.small).foregroundStyle(Sty.inkMuted).padding(.top, StySize.space1) }
        }
    }

    private func write(_ ids: [String]) {
        writing = true; problem = ""
        let extra = ending?.extra ?? ""
        Task { @MainActor in
            defer { writing = false }
            do {
                guard let api = core.api else { throw IOException("Pair with the atrium to write endings.") }
                var e = try await offMain { try api.ending(ids) }
                e.extra = extra
                onChange(e)
            } catch {
                problem = whyText(error, "Something went wrong.")
            }
        }
    }
}
