#!/usr/bin/env python3
"""Weekly health check: what went wrong in encore since the last look.

Reads encore's bridge.log, the macOS system log and the crash reports, and asks
macOS whether an update waits. Changes nothing except its own state file, and
that only with --save (remember this week) or --tested (this macOS build passed
the end-to-end test). Prints a report; exit code 1 when something needs a look.

    python3 tools/health/health.py [--days 7] [--save] [--tested]
"""
import argparse
import collections
import concurrent.futures as cf
import datetime as dt
import json
import os
import re
import subprocess
import sys

HOME = os.path.expanduser("~")
LOGS = os.path.join(HOME, "Library/Logs/encore")
STATE = os.path.join(LOGS, "health.json")
STAMP = re.compile(r"^(?:encore:|\[bridge\]) (\d{4}/\d\d/\d\d \d\d:\d\d:\d\d)\.\d+ ")

# name, pattern in bridge.log, whether one of them alone deserves a look
CHECKS = [
    ("helper died and was restarted", r"process exited: .*restarting", True),
    ("helper hung (3 calls timed out)", r"calls in a row timed out", True),
    ("couldn't read Music's player", r"player read failed", False),
    ("switching outputs timed out", r"set current AirPlay devices failed", True),
    ("HomePod dropped while idle, noticed", r"Music dropped .* while idle", False),
    ("fell back to the Mac's speakers, noticed", r"airplay route: reconnecting ", False),
    ("HomePod came back", r"airplay route: reconnected:", False),
    ("HomePod did not come back", r"still playing locally|can't select .* again|again failed|reconnect failed|can't reconnect", True),
    ("library read failed", r"snapshot from ITLibrary failed", False),
    ("pause/play ignored by Music", r"Music is still \w+, sent again", False),
]
# More than this many in a week deserves a look even when one alone doesn't.
MANY = 10


def run(args, timeout):
    try:
        p = subprocess.run(args, capture_output=True, text=True, errors="replace", timeout=timeout)
        return p.stdout + p.stderr
    except (subprocess.TimeoutExpired, OSError):
        return None


def shape(line):
    """The line without what varies, to spot messages never seen before."""
    s = re.sub(r"^(encore:|\[bridge\]) (\d{4}/\d\d/\d\d [\d:.]+ )?", r"\1 ", line)
    s = re.sub(r"\[[^\]]*\]|\([^)]*\)|\"[^\"]*\"", "_", s[len(s.split(" ")[0]):])
    s = re.sub(r"\S*\d\S*", "N", s)
    return " ".join(s.split())[:60]


def bridge_log(since):
    """Lines of bridge.log from `since` on. Lines without a time of their own
    (helpers before December 2026) count as the time of the last line that had one."""
    out, at = [], None
    for name in sorted(f for f in os.listdir(LOGS) if f.startswith("bridge.log")) if os.path.isdir(LOGS) else []:
        with open(os.path.join(LOGS, name), errors="replace") as f:
            for line in f:
                m = STAMP.match(line)
                if m:
                    at = dt.datetime.strptime(m.group(1), "%Y/%m/%d %H:%M:%S")
                if at and at >= since:
                    out.append((at, line.rstrip("\n")))
    out.sort(key=lambda x: x[0])
    return out


def silent_moves(lines):
    """Times playback moved from an AirPlay device to the Mac and encore neither
    made the change nor noticed. Picking the Mac in Music itself looks the same."""
    last, ours, out = None, False, []
    for at, line in lines:
        if re.search(r"AirPlay selection changed|reconnecting|Music dropped", line):
            ours = True
        m = re.search(r"state playing; selected \[(.*?)\]", line)
        if m:
            sel = m.group(1)
            if last and "(computer)" not in last and sel.endswith("(computer)") and "," not in sel and not ours:
                out.append(at)
            last, ours = sel, False
    return out


STALL = ('process == "AirPlayXPCHelper" AND subsystem == "com.apple.airplay" AND '
         'eventMessage CONTAINS "Network recovered after"')


def stalls(start, end):
    """Seconds of every AirPlay network stall in the slice, None when the read timed out."""
    fmt = "%Y-%m-%d %H:%M:%S"
    text = run(["/usr/bin/log", "show", "--start", start.strftime(fmt), "--end", end.strftime(fmt),
                "--style", "compact", "--predicate", STALL], 50)
    if text is None:
        return None
    # log show sometimes answers with entries from outside the range it was given.
    return sorted({(m.group(1), float(m.group(2))) for m in
                   re.finditer(r"^(\S+ [\d:]+)\.\d+ .*Network recovered after ([\d.]+) seconds", text, re.M)
                   if start.strftime(fmt) <= m.group(1) < end.strftime(fmt)})


def crashes(since):
    out = []
    for d in (HOME + "/Library/Logs/DiagnosticReports", "/Library/Logs/DiagnosticReports"):
        try:
            for f in os.listdir(d):
                p = os.path.join(d, f)
                if re.match(r"(encore|Music[-_])", f) and f.endswith((".ips", ".crash", ".hang", ".spin")) \
                        and os.path.getmtime(p) >= since.timestamp():
                    out.append(p)
        except OSError:
            pass
    return sorted(out)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--days", type=int, default=7)
    ap.add_argument("--save", action="store_true", help="remember this week's numbers and message shapes")
    ap.add_argument("--tested", action="store_true", help="record that this macOS build passed the end-to-end test")
    a = ap.parse_args()
    now = dt.datetime.now()
    since = now - dt.timedelta(days=a.days)
    try:
        with open(STATE) as f:
            state = json.load(f)
    except (OSError, ValueError):
        state = {}

    def save():
        os.makedirs(LOGS, exist_ok=True)
        with open(STATE + ".tmp", "w") as f:
            json.dump(state, f, indent=1, ensure_ascii=False)
        os.replace(STATE + ".tmp", STATE)

    build = (run(["/usr/bin/sw_vers", "-buildVersion"], 5) or "?").strip()
    version = (run(["/usr/bin/sw_vers", "-productVersion"], 5) or "?").strip()
    if a.tested:
        state["tested"] = {"build": build, "version": version, "at": now.isoformat(timespec="seconds")}
        save()
        print("recorded: macOS %s (%s) passed the end-to-end test" % (version, build))
        return 0

    with cf.ThreadPoolExecutor(5) as ex:
        update = ex.submit(run, ["/usr/sbin/softwareupdate", "--list"], 55)
        days = [(since + dt.timedelta(days=i), min(since + dt.timedelta(days=i + 1), now)) for i in range(a.days)]
        slices = list(ex.map(lambda d: stalls(*d), days))
        update = update.result()

    look = []
    print("encore health, %s to %s" % (since.strftime("%b %d"), now.strftime("%b %d %Y %H:%M")))

    print("\n## macOS")
    print("running %s (%s)" % (version, build))
    tested = state.get("tested")
    print("last tested end to end: %s" % ("%(version)s (%(build)s) on %(at)s" % tested if tested else "never"))
    if not tested or tested["build"] != build:
        look.append("macOS %s (%s) hasn't been tested end to end" % (version, build))
    if update is None:
        look.append("softwareupdate didn't answer, so it's unknown whether an update waits")
    else:
        for t in re.findall(r"Title: (macOS [^,]+), Version", update):
            look.append("update waiting: %s" % t)

    lines = bridge_log(since)
    print("\n## bridge.log (%d lines)" % len(lines))
    if not lines:
        look.append("bridge.log has nothing in this period")
    counts = collections.OrderedDict()
    for name, pat, one in CHECKS:
        hits = [(t, l) for t, l in lines if re.search(pat, l)]
        counts[name] = len(hits)
        was = state.get("counts", {}).get(name)
        print("%5d  %s%s%s" % (len(hits), name, "" if was is None else " (last time %d)" % was,
                               "; latest around %s" % hits[-1][0].strftime("%b %d %H:%M") if hits else ""))
        if hits and (one or len(hits) > MANY):
            look.append("%s: %d" % (name, len(hits)))
    moves = silent_moves(lines)
    name = "moved from HomePod to the Mac unnoticed"
    counts[name] = len(moves)
    print("%5d  %s%s" % (len(moves), name, ": " + ", ".join(t.strftime("%b %d %H:%M") for t in moves) if moves else ""))
    if moves:
        look.append("%s: %d (or picked in Music by hand)" % (name, len(moves)))

    known = set(state.get("shapes", []))
    shapes = collections.OrderedDict()
    for _, l in lines:
        shapes.setdefault(shape(l), l)
    new = [l for s, l in shapes.items() if s not in known]
    if known and new:
        print("\nmessages never seen before (%d):" % len(new))
        for l in new[:15]:
            print("  " + l[:220])
        look.append("new kinds of log messages: %d" % len(new))

    print("\n## AirPlay network (system log)")
    missing = sum(s is None for s in slices)
    found = [x for s in slices if s for x in s]
    counts["AirPlay network stalls"] = len(found)
    print("%d stalls of 10 s or more%s" % (len(found), ", longest %.0f s" % max(s for _, s in found) if found else ""))
    for at, s in found[-10:]:
        print("  %s  back after %.0f s" % (at, s))
    print("macOS drops old log entries, so this is a minimum")
    if missing:
        look.append("the system log for %d of %d days took too long to read" % (missing, a.days))
    if len(found) >= 3:
        look.append("AirPlay network stalls: %d (Wi-Fi or the HomePod, not encore)" % len(found))

    reports = crashes(since)
    print("\n## crash and hang reports: %d" % len(reports))
    for p in reports:
        print("  " + p)
    if reports:
        look.append("crash or hang reports: %d" % len(reports))

    print("\n## needs a look" if look else "\nAll quiet.")
    for l in look:
        print("- " + l)
    if a.save:
        state["counts"] = counts
        state["shapes"] = sorted(known | set(shapes))
        state["at"] = now.isoformat(timespec="seconds")
        save()
    return 1 if look else 0


if __name__ == "__main__":
    sys.exit(main())
