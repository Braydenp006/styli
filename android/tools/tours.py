"""Runs the welcome tour and the mini tours on the emulator that is connected, the way a person does: real taps, a picture
of each point (.github/workflows/tours.yml), as ToursUITests.swift does on an iPhone and an iPad.

    python3 android/tools/tours.py <apk> <folder for the pictures>
"""

import re
import subprocess
import sys
import time
import xml.etree.ElementTree as ET
from pathlib import Path

APP = "app.styli.ink"
apk, out = sys.argv[1], Path(sys.argv[2])
out.mkdir(parents=True, exist_ok=True)


def adb(*args, **kw):
    return subprocess.run(["adb", *args], capture_output=True, timeout=120, **kw).stdout


def sh(line):
    return adb("shell", line).decode(errors="replace")


def nodes():
    """What is on screen: (text, class, (left, top, right, bottom)) of every node with words, and every field."""
    for _ in range(8):  # a screen that is still moving can't be read
        sh("rm -f /sdcard/ui.xml; uiautomator dump /sdcard/ui.xml")
        raw = adb("exec-out", "cat", "/sdcard/ui.xml")
        try:
            tree = ET.fromstring(raw)
        except ET.ParseError:
            time.sleep(1)
            continue
        found = []
        for n in tree.iter("node"):
            words = n.get("text") or n.get("content-desc") or ""
            box = tuple(map(int, re.findall(r"-?\d+", n.get("bounds"))))
            if (words or "EditText" in n.get("class", "")) and box[2] > box[0] and box[3] > box[1]:
                found.append((words, n.get("class", ""), box))
        return found
    return []


def find(text, on=None):
    """The last one of that name: the tour's own come after the screen's that it lies over."""
    return next((b for t, _, b in reversed(nodes() if on is None else on) if t == text), None)


def wait(text, seconds=30):
    end = time.time() + seconds
    while time.time() < end:
        box = find(text)
        if box:
            return box
        alive(f"waiting for {text!r}")
        time.sleep(0.5)
    shoot("missing")
    print("on screen:", *[t for t, _, _ in nodes()], sep="\n  ")
    raise AssertionError(f"{text!r} never showed")


def tap(box, times=1):
    x, y = (box[0] + box[2]) // 2, (box[1] + box[3]) // 2
    sh("; ".join([f"cmd input tap {x} {y}"] * times))  # in one shell, so several come as fast as the device takes them


def shoot(name):
    (out / f"{name}.png").write_bytes(adb("exec-out", "screencap", "-p"))


def alive(what):
    crash = adb("logcat", "-b", "crash", "-d").decode(errors="replace")
    if APP in crash:
        shoot("crash")
        print(crash[-6000:])
        raise AssertionError(f"the app closed: {what}")


def fresh():
    """The app as it is right after an install: the welcome is offered."""
    sh(f"am force-stop {APP}; pm clear {APP}; rm -rf /sdcard/Styli")
    adb("logcat", "-b", "crash", "-c")
    sh(f"appops set {APP} MANAGE_EXTERNAL_STORAGE allow")
    for p in ("RECORD_AUDIO", "POST_NOTIFICATIONS", "CAMERA"):
        sh(f"pm grant {APP} android.permission.{p}")
    sh(f"am start -W -n {APP}/.MainActivity")
    wait("Welcome to Styli", 120)


ASKS = {"Nexus": "tap Nexus", "Audire": "tap Audire", "Trash": "Tap Trash", "Settings": "tap Settings"}


def advance(times=1):
    """One step on: Next, or a tap on the section the point asks for."""
    alive("on the way")
    now = nodes()
    box = find("Next", now)
    if box:
        return tap(box, times)
    for section, words in ASKS.items():
        if any(words in t for t, _, _ in now):
            # The bar's own word for it: the lowest (or, on a side bar, leftmost) of those that say it.
            boxes = [b for t, _, b in now if t == section]
            if boxes:
                tap(max(boxes, key=lambda b: b[3] - b[0]))
            time.sleep(1)


def until(text, times=1, most=60):
    for _ in range(most):
        if find(text):
            return
        advance(times)
        time.sleep(0.3)
    wait(text, 5)


def walk(name, last):
    """A mini tour from its first point to its last, with Back once on the way."""
    wait("Next")
    for k in range(1, 12):
        time.sleep(1.5)
        alive(name)
        shoot(f"{name}-{k}")
        now = nodes()
        end, box = find(last, now), find("Next", now)
        if end or not box:  # the end first: Settings has a Next of its own under the tour
            tap(end or wait(last, 5))
            return
        if k == 2:
            tap(wait("Back", 5))
            time.sleep(0.5)
            tap(wait("Next", 5))
            time.sleep(0.5)
            box = wait("Next", 5)
        tap(box)
    raise AssertionError(f"{name} never ended")


def fast_taps():
    fresh()
    shoot("welcome")
    tap(wait("Show me around"))
    wait("Start with something of yours")
    for i, words in enumerate(("Lisbon", "Trams", "Train")):
        fields = [b for _, c, b in nodes() if "EditText" in c][1:]  # the first is the Tabularium's search, under the tour
        tap(fields[i])
        time.sleep(0.5)
        sh(f"input text {words}")
        if "mInputShown=true" in sh("dumpsys input_method"):  # it covers the fields below
            sh("input keyevent KEYCODE_BACK")
        time.sleep(1)
    shoot("first")
    tap(wait("Make my notes"))
    until("The Nexus")
    tap(wait("Next"), 6)
    time.sleep(3)
    alive("fast taps from the join step")
    shoot("fast-paths")
    for _ in range(3):
        box = find("Back")
        if box:
            tap(box, 4)
        alive("fast taps on Back")
        advance(5)
    until("Keeping your devices in step", times=4)
    until("That's the whole of it")  # one at a time: its own button is where Next was
    tap(next(b for t, _, b in nodes() if t.startswith("Open Lisbon")), 3)
    time.sleep(2)
    alive("fast taps on the last button")
    shoot("fast-end")


def welcome_to_markdown():
    fresh()
    tap(wait("Show me around"))
    tap(wait("Look around with sample notes instead"))
    until("Keeping your devices in step")
    for k in range(1, 5):
        time.sleep(5)
        shoot(f"syncing-{k}")
        advance()
    until("That's the whole of it")
    shoot("closing-list")
    tap(wait("See the Markdown editor"))
    walk("real-markdown", "New note")
    time.sleep(3)
    alive("a note after the Markdown editor's tour")
    shoot("real-markdown-after")


def mini_tours():
    fresh()
    tap(wait("Not now"))
    time.sleep(1)
    box = find("Not now")  # where a copy of the notes should go
    if box:
        tap(box)
    tap(wait("Settings"))
    scroll_to("For developers")
    rows = {"markdown": "See the Markdown editor", "ink": "See the ink editor", "folder": "Make your first folder",
            "daily": "Open today's daily note", "import": "Import notes from another app", "record": "Record your first meeting",
            "pair": "Link another device"}
    for name, row in rows.items():
        scroll_to(row, tap_it=False)
        if name == "markdown":
            shoot("developers")
        scroll_to(row)
        walk(f"mini-{name}", "Done")
        time.sleep(1.5)
    scroll_to("Link another device", tap_it=False)  # the last one ended back at For developers too


def scroll_to(text, tap_it=True):
    w, h = map(int, re.findall(r"(\d+)x(\d+)", sh("wm size"))[-1])
    if int(re.findall(r"mCurrentRotation=ROTATION_(\d+)", sh("dumpsys window displays"))[0] or 0) % 180:
        w, h = h, w
    for _ in range(10):
        box = find(text)
        if box and box[3] < h * 0.88:  # clear of the bar
            if tap_it:
                tap(box)
            return
        for x in (w // 2, w // 5):  # the page, or a wide screen's list at its side
            sh(f"input swipe {x} {int(h * 0.7)} {x} {int(h * 0.4)} 400")
        time.sleep(0.7)
    wait(text, 1)


adb("install", "-r", "-g", apk)
failed = 0
for run in (fast_taps, mini_tours, welcome_to_markdown):
    try:
        run()
        print("PASSED", run.__name__, flush=True)
    except Exception as e:  # the next run starts afresh, whatever stopped this one
        failed += 1
        print("FAILED", run.__name__, repr(e), flush=True)
        shoot(f"failed-{run.__name__}")
sys.exit(1 if failed else 0)
