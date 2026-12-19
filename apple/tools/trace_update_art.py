#!/usr/bin/env python3
"""Traces the update card's mockup into the Swift data the card draws.

The mockup is a hand-drawn Colosseum on honey. This reads its ink, thins every line to one pixel (Zhang-Suen), walks the
skeleton into strokes, joins the fragments that thinning leaves behind back into one line, simplifies each with
Douglas-Peucker, and writes `apple/Styli/Sources/Update/UpdateColosseumArt.swift` with the strokes ordered the way a person
draws the page: the ruin's highest line first, the ground and the scribble at the foot last.

    python3 apple/tools/trace_update_art.py --mockup /path/to/update-card.jpg

The mockup is not committed (it is a design file), so the crop, the ink threshold and the erasure of the "Update Later"
label are recorded here rather than in the mockup: they are what make this file reproduce the drawing.
"""
import argparse
import math

import numpy as np
from PIL import Image

# The illustration in the mockup: full width, from under the drawn button down to the scribble's foot. The label
# "Update Later" sits inside this band, so it is erased before tracing (the app draws it as text).
CROP = (0, 1362, 1512, 2560)      # x0, y0, x1, y1
LABEL = (548, 40, 972, 136)       # x0, y0, x1, y1 in crop space: where "Update Later" is
THRESHOLD = 130                   # ink darker than this (the honey background reads about 160)
SHORTEST = 8.0                    # px: anything shorter is a spur, not a line
EPSILON = 0.8                     # px: Douglas-Peucker's tolerance
UNITS = 1000                      # coordinates are written as integers out of this
STITCH_GAP = 22.0                 # px: ends this close belong to one line
STITCH_BEND = 0.6                 # cos: and the line may not turn more than about 53 degrees joining them
STITCH_REACH = 0.5                # cos: nor may the jump across the gap double back on the stroke it leaves


def pad(a):
    return np.pad(a, 1, mode='constant', constant_values=False)


NEIGHBOURS = [(-1, -1), (-1, 0), (-1, 1), (0, -1), (0, 1), (1, -1), (1, 0), (1, 1)]


def dilate(mask):
    """One pixel out, so the hairline gaps a JPEG leaves do not split one line into three strokes."""
    p = pad(mask)
    out = mask.copy()
    for dy, dx in NEIGHBOURS:
        out |= p[1 + dy:1 + dy + mask.shape[0], 1 + dx:1 + dx + mask.shape[1]]
    return out


def thin(mask):
    """Zhang-Suen thinning: a stroke of any width becomes a one-pixel line."""
    img = mask.copy()
    while True:
        removed = 0
        for step in (0, 1):
            p = pad(img)
            P2, P3, P4 = p[0:-2, 1:-1], p[0:-2, 2:], p[1:-1, 2:]
            P5, P6, P7 = p[2:, 2:], p[2:, 1:-1], p[2:, 0:-2]
            P8, P9 = p[1:-1, 0:-2], p[0:-2, 0:-2]
            B = sum(x.astype(np.uint8) for x in (P2, P3, P4, P5, P6, P7, P8, P9))
            seq = (P2, P3, P4, P5, P6, P7, P8, P9, P2)
            A = sum(((seq[i] == 0) & (seq[i + 1] == 1)).astype(np.uint8) for i in range(8))
            if step == 0:
                c = img & (B >= 2) & (B <= 6) & (A == 1) & ~(P2 & P4 & P6) & ~(P4 & P6 & P8)
            else:
                c = img & (B >= 2) & (B <= 6) & (A == 1) & ~(P2 & P4 & P8) & ~(P2 & P6 & P8)
            n = int(c.sum())
            if n:
                img[c] = False
                removed += n
        if not removed:
            return img


def trace(skel):
    """Walks the skeleton into polylines: node-to-node chains first, then whatever closed loops are left."""
    pts = set(map(tuple, np.argwhere(skel)))
    adj = {p: [q for q in ((p[0] + dy, p[1] + dx) for dy, dx in NEIGHBOURS) if q in pts] for p in pts}
    seen = set()
    polylines = []

    def walk(start, nxt):
        line = [start, nxt]
        seen.add((start, nxt))
        seen.add((nxt, start))
        prev, cur = start, nxt
        while len(adj[cur]) == 2:
            a, b = adj[cur]
            step = b if a == prev else a
            if (cur, step) in seen:
                break
            seen.add((cur, step))
            seen.add((step, cur))
            line.append(step)
            prev, cur = cur, step
        return line

    for p in [q for q in pts if len(adj[q]) != 2]:
        for q in adj[p]:
            if (p, q) not in seen:
                line = walk(p, q)
                if len(line) > 2:
                    polylines.append(line)
    for p in list(pts):
        for q in adj[p]:
            if (p, q) not in seen:
                line = walk(p, q)
                if len(line) > 3:
                    polylines.append(line)
    return polylines


def simplify(points, eps):
    """Douglas-Peucker, in numpy: the points that carry the line's shape, and nothing else."""
    if len(points) < 3:
        return points
    a, b = np.array(points[0], float), np.array(points[-1], float)
    ab = b - a
    n = np.linalg.norm(ab)
    pts = np.array(points, float)
    if n == 0:
        d = np.linalg.norm(pts - a, axis=1)
    else:
        rel = pts - a
        d = np.abs(ab[0] * rel[:, 1] - ab[1] * rel[:, 0]) / n
    i = int(np.argmax(d))
    if d[i] > eps:
        return simplify(points[:i + 1], eps)[:-1] + simplify(points[i:], eps)
    return [points[0], points[-1]]


def unit(a, b):
    d = math.dist(a, b)
    return ((b[0] - a[0]) / d, (b[1] - a[1]) / d) if d else (0.0, 0.0)


def join(a, b):
    """`a` and `b` as one stroke, the gap it bridges, if one of a's ends runs on into one of b's; else None.

    Thinning breaks a continuous line wherever two lines touch, and the mockup's pen lifts often. Left alone, the drawing
    reads as dashes; joined, the walls come out as the long lines the mockup has.
    """
    best, best_gap = None, STITCH_GAP
    for end_of_a, start_of_b in ((a, b), (a, b[::-1]), (a[::-1], b), (a[::-1], b[::-1])):
        tail, head = unit(end_of_a[-2], end_of_a[-1]), unit(start_of_b[0], start_of_b[1])
        if tail == (0.0, 0.0) or head == (0.0, 0.0):
            continue
        if tail[0] * head[0] + tail[1] * head[1] < STITCH_BEND:
            continue
        end, start = end_of_a[-1], start_of_b[0]
        gap = math.dist(end, start)
        if gap >= best_gap:
            continue
        jump = unit(end, start)
        if gap and jump[0] * tail[0] + jump[1] * tail[1] < STITCH_REACH:
            continue
        best, best_gap = end_of_a + start_of_b, gap
    return (best, best_gap) if best else None


def stitch(strokes):
    """Joins the fragments, shortest gap first, until no two ends meet any more."""
    lines = [list(s) for s in strokes]
    while True:
        taken = [False] * len(lines)
        out = []
        for i, a in enumerate(lines):
            if taken[i]:
                continue
            taken[i] = True
            partner = None
            for j in range(i + 1, len(lines)):
                if not taken[j]:
                    met = join(a, lines[j])
                    if met and (partner is None or met[1] < partner[2]):
                        partner = (j, met[0], met[1])
            if partner is None:
                out.append(a)
            else:
                taken[partner[0]] = True
                out.append(partner[1])
        if len(out) == len(lines):
            return out
        lines = out


def strokes_of(mockup, crop_box=CROP, label=LABEL, threshold=THRESHOLD, light=False):
    x0, y0, x1, y1 = crop_box
    crop = np.asarray(Image.open(mockup).convert('L').crop(crop_box)).astype(np.float32)
    mask = crop > threshold if light else crop < threshold # light: light lines on a dark page (the empty pages)
    if label:
        lx0, ly0, lx1, ly1 = label
        mask[ly0:ly1, lx0:lx1] = False    # the label is the app's text, not part of the drawing
    mask = dilate(mask)
    lines = trace(thin(mask))

    strokes = []
    for line in lines:
        pts = [(float(x), float(y)) for y, x in line]             # the skeleton walks y,x; a stroke is x,y
        length = sum(math.dist(a, b) for a, b in zip(pts, pts[1:]))
        if length < SHORTEST:
            continue
        pts = simplify(pts, EPSILON)
        if len(pts) >= 2:
            strokes.append(pts)
    strokes = stitch(strokes)
    # Down the page in bands, and inside a band the long lines before the short ones: the walls of the ruin come first and
    # the arches, windows and texture fill them in, which is how the card's pen should read as it draws.
    def order(s):
        y = min(p[1] for p in s) / (y1 - y0)
        span = math.dist(s[0], s[-1])
        length = sum(math.dist(a, b) for a, b in zip(s, s[1:]))
        return (int(y / 0.055), -round(length, 1), min(p[0] for p in s))
    strokes.sort(key=order)
    return strokes, x1 - x0, y1 - y0


def kotlin(strokes, w, h, name, package='app.styli.ink'):
    """The same drawing for the Android app: integer tables in a Kotlin object (DESIGN: the apps follow one another)."""
    rows = []
    for stroke in strokes:
        nums = ', '.join('%d, %d' % (int(round(x / w * UNITS)), int(round(y / h * UNITS))) for x, y in stroke)
        rows.append('        intArrayOf(%s),' % nums)
    parts = 4
    size = (len(rows) + parts - 1) // parts
    chunks = [rows[i * size:(i + 1) * size] for i in range(parts)]
    out = ['// Generated by apple/tools/trace_update_art.py from the same mockup as the iPhone\'s %s.swift: do not edit by hand.' % name,
           'package %s' % package, '', 'object %s {' % name,
           '    /** Width over height of the drawing. */', '    const val ASPECT = %.6ff' % (h / w)]
    for n, chunk in enumerate(chunks, start=1):
        out.append('    private fun part%d(): Array<IntArray> = arrayOf(' % n)
        out += chunk
        out.append('    )')
    out.append('    /** The strokes in the order they are drawn: runs of x, y pairs out of %d of the width and height. */' % UNITS)
    out.append('    val strokes: List<IntArray> by lazy { (%s).toList() }' % ' + '.join('part%d()' % n for n in range(1, parts + 1)))
    out.append('}')
    return '\n'.join(out) + '\n'


def swift(strokes, w, h, name='UpdateColosseumArt', what="the hand-drawn Colosseum"):
    """The Swift file: the drawing as integer tables, and the paths it makes."""
    def rows_of(chunk):
        rows = []
        for stroke in chunk:
            nums = ['%d, %d' % (int(round(x / w * UNITS)), int(round(y / h * UNITS))) for x, y in stroke]
            lines, line = [], []
            for n in nums:
                line.append(n)
                if len(line) == 8:
                    lines.append(', '.join(line))
                    line = []
            if line:
                lines.append(', '.join(line))
            rows.append('        [%s],' % ',\n         '.join(lines))
        return rows

    # Four tables rather than one: a single literal of this many nested arrays is slow for the Swift type checker.
    parts = 4
    size = (len(strokes) + parts - 1) // parts
    chunks = [strokes[i * size:(i + 1) * size] for i in range(parts)]

    out = ['import CoreGraphics', 'import SwiftUI', '', 'enum %s {' % name,
           "    /// Width over height of the drawing, so the card can size it without knowing the mockup's pixels.",
           '    static let aspect: CGFloat = %.6f' % (h / w)]
    for n, chunk in enumerate(chunks, start=1):
        out.append('')
        if n == 1:
            out.append("    /// Part one of the drawing: the ruin's highest line first, the scribble at the foot last.")
        else:
            out.append('    /// Part %d of it.' % n)
        out.append('    private static let part%d: [[Int]] = [' % n)
        out += rows_of(chunk)
        out.append('    ]')
    out += [
        '',
        '    /// The drawing, in the order it is drawn. Each stroke is a run of x, y pairs out of %d of its width and height.'
        % UNITS,
        '    static let strokes: [[Int]] = ' + ' + '.join('part%d' % n for n in range(1, parts + 1)),
        '',
        '    /// The strokes as paths for a drawing [width] across.',
        '    static func paths(width: CGFloat) -> [Path] {',
        '        let kx = width / CGFloat(%d), ky = width * aspect / CGFloat(%d)' % (UNITS, UNITS),
        '        return strokes.map { flat in',
        '            var path = Path()',
        '            path.move(to: CGPoint(x: CGFloat(flat[0]) * kx, y: CGFloat(flat[1]) * ky))',
        '            for i in stride(from: 2, to: flat.count, by: 2) {',
        '                path.addLine(to: CGPoint(x: CGFloat(flat[i]) * kx, y: CGFloat(flat[i + 1]) * ky))',
        '            }',
        '            return path',
        '        }',
        '    }',
        '}',
        '',
    ]
    head = """// Traced from a card's mockup (%s) and drawn by the card as it appears,
// stroke by stroke from the top of the page to the scribble at its foot. Coordinates are integers out of %d, x across
// the drawing and y down it; the drawing itself is %d by %d (width by height, in the mockup's pixels).
//
// Generated: `python3 apple/tools/trace_update_art.py --mockup <the mockup>` reads that image, thins its ink to one-pixel
// lines, walks them into strokes and joins the fragments, and writes this file. Change the drawing by changing the mockup
// and running that, not by hand here.
""" % (what, UNITS, w, h)
    return head + '\n'.join(out)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--mockup', required=True, help='the update card mockup (a JPEG or PNG of the whole card)')
    ap.add_argument('--out', default='apple/Styli/Sources/Update/UpdateColosseumArt.swift')
    ap.add_argument('--name', default='UpdateColosseumArt', help='the Swift enum (and Kotlin object) to write')
    ap.add_argument('--what', default='the hand-drawn Colosseum', help='what the drawing is, for the file\'s header')
    ap.add_argument('--crop', help='x0,y0,x1,y1 of the drawing in the mockup (the update card\'s by default)')
    ap.add_argument('--erase', help='x0,y0,x1,y1 in crop space of a label to leave out, or "none"')
    ap.add_argument('--threshold', type=float, default=THRESHOLD)
    ap.add_argument('--light', action='store_true', help='the drawing is light lines on a dark page')
    ap.add_argument('--kotlin', help='also write the drawing as a Kotlin object to this path')
    args = ap.parse_args()

    crop_box = tuple(int(v) for v in args.crop.split(',')) if args.crop else CROP
    label = None if args.erase == 'none' else (tuple(int(v) for v in args.erase.split(',')) if args.erase else LABEL)
    strokes, w, h = strokes_of(args.mockup, crop_box, label, args.threshold, args.light)
    print('%d strokes, %d points' % (len(strokes), sum(len(s) for s in strokes)))
    text = swift(strokes, w, h, args.name, args.what)
    with open(args.out, 'w') as f:
        f.write(text)
    print('wrote %s (%.1f KiB)' % (args.out, len(text) / 1024))
    if args.kotlin:
        kt = kotlin(strokes, w, h, args.name)
        with open(args.kotlin, 'w') as f:
            f.write(kt)
        print('wrote %s (%.1f KiB)' % (args.kotlin, len(kt) / 1024))


if __name__ == '__main__':
    main()
