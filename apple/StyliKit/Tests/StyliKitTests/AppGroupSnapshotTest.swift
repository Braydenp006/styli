import XCTest
@testable import StyliKit

final class AppGroupSnapshotTest: XCTestCase {

    private func map(ids: [String], x: [Double], y: [Double], ea: [Int], eb: [Int], topic: [Int]? = nil) -> NexusMap {
        NexusMap(ids, ids, Array(repeating: "", count: ids.count), Array(repeating: false, count: ids.count),
                 x, y, topic ?? Array(repeating: 0, count: ids.count),
                 ea, eb, Array(repeating: 1.0, count: ea.count), Array(repeating: "", count: ea.count),
                 ["Topic"], [0.0])
    }

    func testDailyFromMarkdown() {
        let text = """
        # 2026-03-04

        <!-- a comment: - [ ] not a task -->

        Notes for the day.
        - [ ] Buy milk
        * [ ] Call Ana
        - [x] Shipped the draft
        - [X] Paid the bill
        ## Work
        More text here.
        """
        let snap = DailySnapshot.fromMarkdown(dateTitle: "2026-03-04", text: text)
        XCTAssertEqual(snap.dateTitle, "2026-03-04")
        XCTAssertTrue(snap.exists)
        XCTAssertFalse(snap.isInk)
        XCTAssertEqual(snap.openTasks, ["Buy milk", "Call Ana"])
        XCTAssertEqual(snap.doneTasksCount, 2)
        XCTAssertEqual(snap.previewLines, ["2026-03-04", "Notes for the day.", "Work", "More text here."])
    }

    func testDailyCapsTasksAndPreview() {
        let tasks = (1...8).map { "- [ ] Task \($0)" }.joined(separator: "\n")
        let lines = (1...8).map { "Line \($0)" }.joined(separator: "\n")
        let snap = DailySnapshot.fromMarkdown(dateTitle: "d", text: tasks + "\n" + lines)
        XCTAssertEqual(snap.openTasks.count, 6)
        XCTAssertEqual(snap.previewLines.count, 5)
        XCTAssertEqual(snap.previewLines.first, "Line 1")
    }

    func testNexusNormalizesAndRemapsEdges() throws {
        let m = map(ids: ["A", "B", "C"], x: [0, 10, 20], y: [0, 100, 50], ea: [0, 1], eb: [1, 2])
        let snap = NexusSnapshot.fromMap(m)
        XCTAssertEqual(snap.noteCount, 3)
        XCTAssertEqual(snap.linkCount, 2)
        XCTAssertEqual(snap.nodes.count, 3)
        for n in snap.nodes {
            XCTAssertGreaterThanOrEqual(n.x, 0.08)
            XCTAssertLessThanOrEqual(n.x, 0.92)
            XCTAssertGreaterThanOrEqual(n.y, 0.08)
            XCTAssertLessThanOrEqual(n.y, 0.92)
        }
        XCTAssertEqual(snap.nodes.map { $0.x }.min() ?? 0, 0.08, accuracy: 1e-9)
        XCTAssertEqual(snap.nodes.map { $0.x }.max() ?? 1, 0.92, accuracy: 1e-9)
        XCTAssertEqual(snap.nodes.first?.title, "B")
        XCTAssertEqual(snap.nodes.first?.degree, 2)
        XCTAssertEqual(snap.nodes.map { $0.topicIndex }, [0, 0, 0])
        let titles = snap.nodes.map { $0.title }
        XCTAssertTrue(snap.edges.allSatisfy { $0.count == 2 && $0.allSatisfy { (0..<3).contains($0) } })
        let pairs = Set(snap.edges.map { pair in [titles[pair[0]], titles[pair[1]]].sorted().joined(separator: "-") })
        XCTAssertEqual(pairs, ["A-B", "B-C"])
    }

    func testNexusCapsNodes() {
        // A hub linked to five leaves: degree 5 for the hub, 1 for each leaf.
        let m = map(ids: ["hub", "a", "b", "c", "d", "e"], x: [0, 1, 2, 3, 4, 5], y: [0, 1, 2, 3, 4, 5],
                    ea: [0, 0, 0, 0, 0], eb: [1, 2, 3, 4, 5])
        let snap = NexusSnapshot.fromMap(m, maxNodes: 3)
        XCTAssertEqual(snap.nodes.count, 3)
        XCTAssertEqual(snap.nodes.first?.title, "hub")
        XCTAssertEqual(snap.noteCount, 6)
        XCTAssertEqual(snap.linkCount, 5)
        XCTAssertTrue(snap.edges.allSatisfy { $0.allSatisfy { (0..<3).contains($0) } })
        XCTAssertTrue(snap.edges.count <= 3)
    }

    func testNexusFlatAxisIsCentred() {
        let m = map(ids: ["A", "B"], x: [5, 5], y: [0, 10], ea: [], eb: [])
        let snap = NexusSnapshot.fromMap(m)
        XCTAssertEqual(snap.nodes.count, 2)
        XCTAssertEqual(snap.nodes[0].x, 0.5, accuracy: 1e-9)
        XCTAssertEqual(snap.nodes[1].x, 0.5, accuracy: 1e-9)
        XCTAssertTrue(snap.edges.isEmpty)
    }

    func testNexusCarriesStrengthsTonesAndNotebooks() {
        // B is linked to both others, so it comes first; A and the notebook keep their order behind it.
        let m = NexusMap(["A", "B", "nb"], ["A", "B", "Book"], Array(repeating: "", count: 3),
                         [false, false, true], [0, 10, 5], [0, 10, 0], [0, 0, 0],
                         [0, 1], [1, 2], [0.9, 0.3], ["", ""],
                         ["Topic"], [0.25])
        let snap = NexusSnapshot.fromMap(m)
        XCTAssertEqual(snap.nodes.map { $0.title }, ["B", "A", "Book"])
        XCTAssertEqual(snap.nodes.map { $0.notebook }, [false, false, true])
        XCTAssertEqual(snap.edgeStrengths.count, snap.edges.count)
        XCTAssertEqual(Set(snap.edgeStrengths), [0.9, 0.3])
        XCTAssertEqual(snap.topicTones, [0.25])
    }

    func testOldNexusSnapshotReadsWithoutTheNewFields() throws {
        // A file the app wrote before links carried their strength: it still reads, all links the same and notes as dots.
        let json = """
        {"noteCount":2,"linkCount":1,"nodes":[{"title":"A","x":0.1,"y":0.2,"degree":1,"topicIndex":0},
        {"title":"B","x":0.9,"y":0.8,"degree":1,"topicIndex":0}],"edges":[[0,1]]}
        """
        let snap = try JSONDecoder().decode(NexusSnapshot.self, from: Data(json.utf8))
        XCTAssertEqual(snap.edges, [[0, 1]])
        XCTAssertEqual(snap.edgeStrengths, [])
        XCTAssertEqual(snap.topicTones, [])
        XCTAssertFalse(snap.nodes[0].notebook)
    }

    func testStoreRoundTrip() throws {
        let dir = FileManager.default.temporaryDirectory.appendingPathComponent("styli-appgroup-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }

        let daily = DailySnapshot.fromMarkdown(dateTitle: "2026-03-04", text: "- [ ] Buy milk")
        let m = map(ids: ["A", "B"], x: [0, 10], y: [0, 10], ea: [0], eb: [1])
        let snap = WidgetSnapshot(updatedAt: Date(timeIntervalSince1970: 1_700_000_000), daily: daily,
                                  nexus: NexusSnapshot.fromMap(m))
        try AppGroupStore.save(snap, filename: AppGroupStore.widgetFile, in: dir)
        let back = AppGroupStore.load(WidgetSnapshot.self, filename: AppGroupStore.widgetFile, in: dir)
        XCTAssertEqual(back, snap)
        XCTAssertNil(AppGroupStore.load(WidgetSnapshot.self, filename: "missing.json", in: dir))

        let index = SharedNotesIndex(updatedAt: Date(timeIntervalSince1970: 1_700_000_100), notes: [
            SharedNoteEntry(id: "n1", title: "Sample", folder: "Notes", relPath: "Notes/Sample.md",
                            kind: "markdown", snippet: "Hello", updatedMs: 1_700_000_000_000),
        ])
        try AppGroupStore.save(index, filename: AppGroupStore.notesIndexFile, in: dir)
        XCTAssertEqual(AppGroupStore.load(SharedNotesIndex.self, filename: AppGroupStore.notesIndexFile, in: dir), index)
        XCTAssertNil(AppGroupStore.load(SharedNotesIndex.self, filename: AppGroupStore.notesIndexFile, in: nil))
    }
}
