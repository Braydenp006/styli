import Foundation

extension Library {
    /// Throwaway: fills a new library with made-up folders and notes so the Tabularium can be tried by hand.
    /// Nothing is saved to disk yet, so this runs at every start. Remove it when saving exists.
    public func addSamples() throws {
        let lined = NewFileLook(template: .lined)
        let grid = NewFileLook(template: .grid)
        let blank = NewFileLook(template: .blank)
        let physics = try newFolder("Physics", 0xFF4A78C2)
        let labs = try newFolder("Labs", 0xFF3A9AA0, parent: physics)
        let maths = try newFolder("Maths", 0xFFC8902E)
        let ideas = try newFolder("Ideas", 0xFF8A64B8)
        _ = try newFolder("Recipes", 0xFFD9772B)
        _ = try newFolder("Archive")
        _ = try newFile(physics, "Lecture 1", lined); _ = try newFile(physics, "Lecture 2", lined)
        let formulas = try newFile(physics, "Formulas", grid)
        _ = try newFile(labs, "Pendulum lab", grid); _ = try newFile(labs, "Circuits lab", grid)
        _ = try newFile(maths, "Calculus notes", lined); _ = try newFile(maths, "Proofs", blank)
        _ = try newFile(ideas, "App ideas", blank)
        _ = try newFile(root, "Shopping list", lined)
        _ = try newFile(root, "Sketchbook", NewFileLook(infinite: true, template: .blank))
        _ = try newFile(root, "Reading list", lined)
        // Two files already in the trash, to try the Trash tab with.
        let archive = root.folders.first { $0.name == "Archive" }!
        try delete(physics, try newFile(physics, "Scrap notes", lined)); try delete(archive, try newFile(archive, "Old draft", blank))
        try delete(ideas, try newFile(ideas, "Rejected idea", blank)); try delete(maths, try newFile(maths, "Practice sheet", grid))
        setPinned(formulas, true); setPinned(maths, true)
        // A few notes get some handwriting, so their covers show a real page.
        for (i, f) in [formulas, labs.files[0], maths.files[0], physics.files[0], root.files[0]].enumerated() { scribble(f, i) }
        open(formulas)
    }
}

/// Throwaway: a few wavy pen lines on a file's first page, standing in for handwriting.
private func scribble(_ file: NoteFile, _ seed: Int) {
    let page = file.notebook!.pages.first!
    let w = Float(page.page.width)
    for line in 0..<(5 + seed % 3) {
        let y0 = 3500 + Float(line) * 2800
        let n = 400 // as dense as a real pen's points (a point every half millimetre or so)
        let pts = (0...n).map { k -> Pt in
            let x = 2200 + Float(k) * (w - 6000) / Float(n) * (line % 3 == 2 ? 0.6 : 1)
            return Pt(x, y0 + 260 * sin(Float(k) * 0.07 + Float(seed + line)), k * 4, 0.8)
        }
        _ = page.add(.pen, line == 0 ? 0xFF1B3A8A : 0xFF222222, 40, pts)
    }
}
