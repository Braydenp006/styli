#!/usr/bin/env python3
"""Screenshot tools for CI: a gallery README, before-and-after diffs, and framed pictures for the main README.

Part of screenshot-bot (the same file works in any project). Needs Python 3.9+ and Pillow. Everything project-specific
lives in a JSON config (for Styli: tools/screenshots/config.json):

    shots.py gallery SITE --config CONFIG            write SITE/README.md (every picture, by platform and form factor)
                                                     and a README in each platform's folder
    shots.py compare OLD NEW OUT [--config CONFIG]   compare two folders of pictures; changed ones get a red diff in
                                                     OUT, with OUT/README.md showing before, after and diff
    shots.py readme SITE --config CONFIG --out DIR [--readme-file README.md] [--base URL]
                                                     build the framed light-and-dark pictures the main README shows,
                                                     writing a file only when its picture really changed, and refresh
                                                     the README's block between the screenshot-bot markers

With `--base URL` the README links to the pictures at that address instead of a path relative to the README, so they can
live on another branch or folder.

A picture "really changed" when more than `threshold` of its pixels (default 0.1%) differ by more than `tolerance`
(default 32 of 255) in any channel, so PNG re-encoding and tiny anti-aliasing noise never count as a change.
"""
from __future__ import annotations

import argparse
import fnmatch
import json
import re
import shutil
import sys
from datetime import datetime, timezone
from pathlib import Path

from PIL import Image, ImageChops, ImageDraw

PICTURES = (".png", ".jpg", ".jpeg", ".webp")
VIDEOS = (".mp4", ".mov", ".webm")
THEMES = ("light", "dark")


def load_config(path: str | None) -> dict:
    if not path:
        return {}
    return json.loads(Path(path).read_text())


# ---------------------------------------------------------------------------------------------------------------------
# Sorting pictures into platforms, form factors, screens and themes
# ---------------------------------------------------------------------------------------------------------------------

def readable(path: Path) -> bool:
    """False for a file that only claims to be a picture (a failed capture), so it is skipped with a warning."""
    if path.suffix.lower() not in PICTURES:
        return True
    try:
        with Image.open(path) as im:
            im.verify()
        return True
    except Exception:
        print(f"warning: {path} is not a readable picture, skipped")
        return False


def theme_of(stem: str) -> str | None:
    for part in re.split(r"[-_.]", stem.lower()):
        if part in THEMES:
            return part
    return None


def screen_of(stem: str, pattern: str) -> str:
    """The screen's name: the file name without the form's fixed prefix and without the theme word."""
    prefix = Path(pattern).name.split("*", 1)[0]
    name = stem[len(prefix):] if prefix and stem.startswith(prefix) else stem
    parts = [p for p in re.split(r"[-_]", name) if p and p.lower() not in THEMES]
    return "-".join(parts) or stem


def classify(site: Path, config: dict) -> list[dict]:
    """Every picture and video under site, as [{platform, form, items: [{screen, theme, path, video}]}], in config order.

    A folder the config does not name still shows, under its own name, so a new kind of picture is never hidden."""
    platforms = config.get("platforms", [])
    named = {p["folder"] for p in platforms}
    extra = sorted(d.name for d in site.iterdir() if d.is_dir() and not d.name.startswith(".")
                   and d.name not in named and d.name not in config.get("skip_folders", ["changes"])
                   and d.name not in (THUMBS, README_PICTURES))
    platforms = platforms + [{"name": d, "folder": d} for d in extra]
    groups = []
    for plat in platforms:
        folder = site / plat["folder"]
        if not folder.is_dir():
            continue
        files = sorted(f for f in folder.rglob("*") if f.is_file() and f.suffix.lower() in PICTURES + VIDEOS and readable(f))
        forms = plat.get("forms") or [{"name": plat["name"], "match": "*"}]
        buckets: dict[str, list] = {f["name"]: [] for f in forms}
        for f in files:
            rel = f.relative_to(folder).as_posix()
            if any(fnmatch.fnmatch(rel, pat) for pat in plat.get("ignore", [])):
                continue
            for form in forms:
                pat = form.get("match", "*")
                if (re.fullmatch(pat[3:], rel) if pat.startswith("re:") else fnmatch.fnmatch(rel, pat)):
                    buckets[form["name"]].append({
                        "screen": screen_of(f.stem, form.get("prefix", "") + "*" if pat.startswith("re:") else pat),
                        "theme": theme_of(f.stem),
                        "path": f.relative_to(site).as_posix(),
                        "video": f.suffix.lower() in VIDEOS,
                    })
                    break
            else:
                buckets.setdefault("Other", []).append({"screen": f.stem, "theme": theme_of(f.stem),
                                                        "path": f.relative_to(site).as_posix(),
                                                        "video": f.suffix.lower() in VIDEOS})
        widths = {f["name"]: f.get("width") for f in forms}
        for form_name, items in buckets.items():
            if items:
                groups.append({"platform": plat["name"], "folder": plat["folder"], "form": form_name,
                               "width": widths.get(form_name), "items": items})
    return groups


def default_width(site: Path, item: dict) -> int:
    try:
        w, h = Image.open(site / item["path"]).size
    except Exception:
        return 260
    return 240 if h > w * 1.25 else 420  # upright pictures (phones) narrower than wide ones (tablets, desktops)


# ---------------------------------------------------------------------------------------------------------------------
# gallery
# ---------------------------------------------------------------------------------------------------------------------

def nice(screen: str) -> str:
    """tabularium-landscape -> Tabularium landscape (sentence case)."""
    t = screen.replace("-", " ").replace("_", " ").strip()
    return t[:1].upper() + t[1:]


class Slugs:
    """GitHub's heading anchors: lower case, punctuation dropped, spaces to dashes, -1, -2 for repeats."""
    def __init__(self) -> None:
        self.seen: dict[str, int] = {}

    def __call__(self, text: str) -> str:
        base = re.sub(r"[^\w\- ]", "", text.lower()).replace(" ", "-")
        n = self.seen.get(base, 0)
        self.seen[base] = n + 1
        return base if n == 0 else f"{base}-{n}"


THUMBS = "thumbs"
README_PICTURES = "readme"  # the framed pictures the main README shows: never a platform of the gallery


def thumbnail(site: Path, rel: str, size: int) -> str:
    """A small JPEG of the picture for the gallery page (full pictures make the page slow); the link stays full size."""
    src = site / rel
    out = site / THUMBS / (rel.rsplit(".", 1)[0] + ".jpg")
    try:
        if not out.is_file() or out.stat().st_mtime < src.stat().st_mtime:
            im = Image.open(src).convert("RGB")
            im.thumbnail((size, size))
            out.parent.mkdir(parents=True, exist_ok=True)
            im.save(out, "JPEG", quality=82, optimize=True)
        return out.relative_to(site).as_posix()
    except Exception:
        return rel


def render_group(site: Path, g: dict, base: str, cols: int, thumbs: int) -> list[str]:
    """One form factor: a Light | Dark table when most screens have both, otherwise a grid."""
    def rel(p: str) -> str:
        return p[len(base):] if base and p.startswith(base) else (("../" * base.count("/")) + p if base else p)

    def cell(i: dict, width: int, caption: bool) -> str:
        small = thumbnail(site, i["path"], thumbs) if thumbs else i["path"]
        label = nice(i["screen"]) + (f" ({i['theme']})" if caption and i["theme"] else "")
        pic = f'<a href="{rel(i["path"])}"><img src="{rel(small)}" width="{width}" alt="{label}"></a>'
        return pic + (f"<br><sub>{label}</sub>" if caption else "")

    out: list[str] = []
    pictures = [i for i in g["items"] if not i["video"]]
    videos = [i for i in g["items"] if i["video"]]
    width = g.get("width") or (default_width(site, pictures[0]) if pictures else 260)
    screens: dict[str, dict] = {}
    for i in pictures:
        screens.setdefault(i["screen"], {})[i["theme"] or "light"] = i
    paired = sum(1 for by in screens.values() if len(by) == 2)
    if pictures and paired and paired * 2 >= len(screens):
        out += ["<table>", "<tr><th>Screen</th><th>Light</th><th>Dark</th></tr>"]
        for screen, by in screens.items():
            cells = [cell(by[t], width, False) if t in by else "" for t in THEMES]
            out.append(f"<tr><td><b>{nice(screen)}</b></td><td>{cells[0]}</td><td>{cells[1]}</td></tr>")
        out.append("</table>")
    elif pictures:
        per_row = cols if width <= 300 else max(1, cols - 2)
        out.append("<table>")
        for n in range(0, len(pictures), per_row):
            out.append("<tr>" + "".join(f'<td align="center">{cell(i, width, True)}</td>' for i in pictures[n:n + per_row]) + "</tr>")
        out.append("</table>")
    for v in videos:
        out.append(f"- Video: [{Path(v['path']).name}]({rel(v['path'])})")
    return out


def gallery(site: Path, config: dict, source: str = "") -> None:
    if (site / THUMBS).is_dir():
        shutil.rmtree(site / THUMBS)  # rebuilt each time, so a picture that is gone loses its thumbnail too
    groups = classify(site, config)
    cols = config.get("columns", 4)
    thumbs = config.get("thumbnail", 800)
    stamp = datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M UTC")
    total = sum(len(g["items"]) for g in groups)
    title = config.get("title", "Screenshots")
    slug = Slugs()
    slug(title)
    lines = [f"# {title}", ""]
    if config.get("intro"):
        lines += [config["intro"], ""]
    lines += [f"{total} pictures, updated {stamp}." + (f" {source}" if source else ""), ""]
    if (site / "changes" / "README.md").is_file():
        lines += ["**What changed since the run before:** [before and after](changes/)", ""]
    body: list[str] = []
    toc: list[str] = []
    by_folder: dict[str, list[str]] = {}
    current = None
    for g in groups:
        if g["platform"] != current:
            current = g["platform"]
            toc.append(f"- [{current}](#{slug(current)})")
            body += [f"## {current}", ""]
        toc.append(f"  - [{g['form']}](#{slug(g['form'])}) ({len(g['items'])})")
        body += [f"### {g['form']}", ""] + render_group(site, g, "", cols, thumbs) + [""]
        sub = by_folder.setdefault(g["folder"], [f"# {g['platform']}", "", f"Updated {stamp}. [All platforms](../)", ""])
        sub += [f"## {g['form']}", ""] + render_group(site, g, g["folder"] + "/", cols, thumbs) + [""]
    (site / "README.md").write_text("\n".join(lines + toc + [""] + body))
    for folder, sub in by_folder.items():
        (site / folder / "README.md").write_text("\n".join(sub))
    print(f"gallery: {total} pictures in {len(groups)} groups")


# ---------------------------------------------------------------------------------------------------------------------
# compare
# ---------------------------------------------------------------------------------------------------------------------

def changed_mask(a: Image.Image, b: Image.Image, tolerance: int) -> tuple[Image.Image, float]:
    """A black-and-white mask of the pixels that differ by more than tolerance, and the share of pixels that do."""
    d = ImageChops.difference(a.convert("RGB"), b.convert("RGB"))
    r, g, bl = d.split()
    m = ImageChops.lighter(ImageChops.lighter(r, g), bl).point(lambda v: 255 if v > tolerance else 0)
    hist = m.histogram()
    return m, hist[255] / max(1, a.width * a.height)


def diff_picture(after: Image.Image, mask: Image.Image) -> Image.Image:
    """The new picture faded to grey, with every changed pixel in red."""
    base = Image.blend(after.convert("L").convert("RGB"), Image.new("RGB", after.size, "white"), 0.55)
    red = Image.new("RGB", after.size, (230, 30, 30))
    # Thicken the mask a little so one-pixel changes are still visible in a thumbnail.
    from PIL import ImageFilter
    return Image.composite(red, base, mask.filter(ImageFilter.MaxFilter(5)))


def thumb(im: Image.Image, size: int = 700) -> Image.Image:
    im = im.copy()
    im.thumbnail((size, size))
    return im


def pictures_in(d: Path) -> dict[str, Path]:
    if not d.is_dir():
        return {}
    return {f.relative_to(d).as_posix(): f for f in d.rglob("*")
            if f.is_file() and f.suffix.lower() in PICTURES and not f.relative_to(d).as_posix().startswith(("changes/", THUMBS + "/"))
            and readable(f)}


def compare(old: Path, new: Path, out: Path, threshold: float, tolerance: int, source: str = "") -> dict:
    a, b = pictures_in(old), pictures_in(new)
    if out.exists():
        shutil.rmtree(out)
    changed, added, removed = [], sorted(set(b) - set(a)), sorted(set(a) - set(b))
    for rel in sorted(set(a) & set(b)):
        ia, ib = Image.open(a[rel]), Image.open(b[rel])
        if ia.size != ib.size:
            share, mask = 1.0, Image.new("L", ib.size, 255)
        else:
            mask, share = changed_mask(ia, ib, tolerance)
        if share > threshold:
            changed.append((rel, share))
            stem = rel.rsplit(".", 1)[0]
            for kind, im in (("before", ia), ("after", ib), ("diff", diff_picture(ib, mask))):
                p = out / kind / f"{stem}.png"
                p.parent.mkdir(parents=True, exist_ok=True)
                thumb(im.convert("RGB")).save(p, optimize=True)
    for rel in added:
        p = out / "after" / f"{rel.rsplit('.', 1)[0]}.png"
        p.parent.mkdir(parents=True, exist_ok=True)
        thumb(Image.open(b[rel]).convert("RGB")).save(p, optimize=True)
    result = {"changed": [r for r, _ in changed], "added": added, "removed": removed}
    if changed or added or removed:
        lines = ["# What changed", "", f"Compared with the run before.{' ' + source if source else ''} "
                 f"Red marks every pixel that changed.", "",
                 f"{len(changed)} changed, {len(added)} new, {len(removed)} gone.", ""]
        if changed:
            lines += ["## Changed", "", "<table>", "<tr><th>Before</th><th>After</th><th>Diff</th></tr>"]
            for rel, share in changed:
                s = rel.rsplit(".", 1)[0]
                lines.append(f"<tr><td colspan=\"3\"><b>{rel}</b>, {share:.1%} of pixels</td></tr>")
                lines.append("<tr>" + "".join(f'<td><img src="{k}/{s}.png" width="260"></td>' for k in ("before", "after", "diff")) + "</tr>")
            lines += ["</table>", ""]
        if added:
            lines += ["## New", ""] + [f'<img src="after/{r.rsplit(".", 1)[0]}.png" width="200" alt="{r}"> ' for r in added] + [""]
        if removed:
            lines += ["## Gone", ""] + [f"- {r}" for r in removed] + [""]
        out.mkdir(parents=True, exist_ok=True)
        (out / "README.md").write_text("\n".join(lines))
    print(f"compare: {len(changed)} changed, {len(added)} new, {len(removed)} gone")
    return result


# ---------------------------------------------------------------------------------------------------------------------
# readme: framed, light and dark side by side
# ---------------------------------------------------------------------------------------------------------------------

def rounded(size: tuple[int, int], radius: int, fill) -> Image.Image:
    im = Image.new("RGBA", size, (0, 0, 0, 0))
    ImageDraw.Draw(im).rounded_rectangle((0, 0, size[0] - 1, size[1] - 1), radius, fill=fill)
    return im


def frame(shot: Image.Image, kind: str) -> Image.Image:
    """A plain, unbranded device frame: a dark bezel for phones and tablets, a window bar for desktops."""
    shot = shot.convert("RGBA")
    w, h = shot.size
    short = min(w, h)
    if kind in ("phone", "tablet", "watch"):
        bezel = int(short * {"phone": 0.035, "tablet": 0.03, "watch": 0.08}[kind])
        screen_r = int(short * {"phone": 0.09, "tablet": 0.04, "watch": 0.3}[kind])
        outer = rounded((w + 2 * bezel, h + 2 * bezel), screen_r + bezel, (24, 24, 27, 255))
        edge = rounded((w + 2 * bezel - 4, h + 2 * bezel - 4), screen_r + bezel - 2, (52, 52, 58, 255))
        outer.alpha_composite(edge, (2, 2))
        inner = rounded((w + 2 * bezel - 8, h + 2 * bezel - 8), screen_r + bezel - 4, (10, 10, 12, 255))
        outer.alpha_composite(inner, (4, 4))
        mask = rounded((w, h), screen_r, (255, 255, 255, 255)).split()[3]
        outer.paste(shot, (bezel, bezel), mask)
        return outer
    if kind == "desktop":
        bar = max(28, int(h * 0.035))
        r = max(10, int(short * 0.012))
        win = rounded((w + 2, h + bar + 2), r, (60, 60, 66, 255))
        top = rounded((w, h + bar), r, (232, 232, 236, 255))
        win.alpha_composite(top, (1, 1))
        d = ImageDraw.Draw(win)
        for n, c in enumerate(((236, 95, 87), (246, 190, 79), (99, 199, 92))):
            cx, cy, rr = int(bar * 0.7) + n * int(bar * 0.75), bar // 2 + 1, max(5, bar // 5)
            d.ellipse((cx - rr, cy - rr, cx + rr, cy + rr), fill=c)
        mask = Image.new("L", (w, h), 255)
        ImageDraw.Draw(mask).rectangle((0, h - r, w, h), fill=0)
        ImageDraw.Draw(mask).rounded_rectangle((0, 0, w - 1, h - 1), r, fill=255)
        win.paste(shot, (1, bar + 1), mask)
        return win
    return shot


def side_by_side(images: list[Image.Image], height: int, gap_ratio: float = 0.06) -> Image.Image:
    scaled = [im.resize((max(1, round(im.width * height / im.height)), height), Image.LANCZOS) for im in images]
    gap = int(height * gap_ratio)
    out = Image.new("RGBA", (sum(i.width for i in scaled) + gap * (len(scaled) - 1), height), (0, 0, 0, 0))
    x = 0
    for im in scaled:
        out.alpha_composite(im, (x, 0))
        x += im.width + gap
    return out


START, END = "<!-- screenshot-bot:start -->", "<!-- screenshot-bot:end -->"


def readme_block(entries: list[dict], out: Path, readme_path: Path, base: str | None = None) -> str:
    """The README's pictures: narrow ones (phones) two to a row, wide ones (tablets, desktops) a row each."""
    prefix = base.rstrip("/") if base else Path(Path(out).resolve()).relative_to(readme_path.parent.resolve()).as_posix()
    rows: list[list[dict]] = []
    for e in entries:
        narrow = e.get("frame", "none") in ("phone", "watch")
        if narrow and rows and len(rows[-1]) == 1 and rows[-1][0].get("frame", "none") in ("phone", "watch"):
            rows[-1].append(e)
        else:
            rows.append([e])
    lines = [START, "<!-- Made by tools/screenshots/shots.py from CI's pictures: edit the config, not this block. -->", "<table>"]
    for row in rows:
        width = 400 if len(row) == 2 else 820
        cells = "".join(f'<td align="center" colspan="{2 // len(row)}"><img src="{prefix}/{e["name"]}.png" width="{width}" alt="{e.get("caption", e["name"])}">'
                        f'<br><sub>{e.get("caption", e["name"])}</sub></td>' for e in row)
        lines.append(f"<tr>{cells}</tr>")
    lines += ["</table>", END]
    return "\n".join(lines)


def readme(site: Path, config: dict, out: Path, threshold: float, tolerance: int, readme_path: Path | None = None,
           base: str | None = None) -> list[str]:
    spec = config.get("readme", {})
    out.mkdir(parents=True, exist_ok=True)
    written = []
    for entry in spec.get("images", []):
        paths = [site / p for p in entry["shots"]]
        missing = [p for p in paths if not p.is_file() or not readable(p)]
        if missing:
            print(f"readme: {entry['name']}: kept as it was, missing {', '.join(str(m.relative_to(site)) for m in missing)}")
            continue
        framed = [frame(Image.open(p), entry.get("frame", "none")) for p in paths]
        pic = side_by_side(framed, entry.get("height", spec.get("height", 900)))
        cap = spec.get("max_width", 1800)
        if pic.width > cap:
            pic = pic.resize((cap, round(pic.height * cap / pic.width)), Image.LANCZOS)
        target = out / f"{entry['name']}.png"
        if target.is_file():
            old = Image.open(target)
            if old.size == pic.size and changed_mask(old.convert("RGB"), pic.convert("RGB"), tolerance)[1] <= threshold:
                continue
        pic.save(target, optimize=True)
        written.append(target.as_posix())
    if readme_path:
        shown = [e for e in spec.get("images", []) if (out / f"{e['name']}.png").is_file()]
        text = readme_path.read_text()
        block = readme_block(shown, out, readme_path, base)
        if START in text and END in text:
            new_text = text[:text.index(START)] + block + text[text.index(END) + len(END):]
            if new_text != text:
                readme_path.write_text(new_text)
                written.append(readme_path.as_posix())
        else:
            print(f"readme: {readme_path} has no {START} ... {END} block, so only the pictures were updated")
    print(f"readme: {len(written)} file(s) changed" + (": " + ", ".join(written) if written else ""))
    return written


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    g = sub.add_parser("gallery"); g.add_argument("site"); g.add_argument("--config"); g.add_argument("--source", default="")
    c = sub.add_parser("compare"); c.add_argument("old"); c.add_argument("new"); c.add_argument("out"); c.add_argument("--config")
    c.add_argument("--source", default=""); c.add_argument("--json")
    r = sub.add_parser("readme"); r.add_argument("site"); r.add_argument("--config", required=True); r.add_argument("--out", required=True)
    r.add_argument("--readme-file", help="also refresh the block between the screenshot-bot markers in this README")
    r.add_argument("--base", help="address the README's pictures are linked from, instead of a path relative to the README")
    for p in (c, r):
        p.add_argument("--threshold", type=float); p.add_argument("--tolerance", type=int)
    a = ap.parse_args(argv)
    config = load_config(a.config)
    threshold = getattr(a, "threshold", None) or config.get("threshold", 0.001)
    tolerance = getattr(a, "tolerance", None) or config.get("tolerance", 32)
    if a.cmd == "gallery":
        gallery(Path(a.site), config, a.source)
    elif a.cmd == "compare":
        res = compare(Path(a.old), Path(a.new), Path(a.out), threshold, tolerance, a.source)
        if a.json:
            Path(a.json).write_text(json.dumps(res, indent=2))
    else:
        readme(Path(a.site), config, Path(a.out), threshold, tolerance, Path(a.readme_file) if a.readme_file else None, a.base)
    return 0


if __name__ == "__main__":
    sys.exit(main())
