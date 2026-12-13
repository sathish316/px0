#!/usr/bin/env python3
"""Smoke test for px0 on dummy data.

Talks to a px0 started by scripts/dummy.sh (dummy workspace, dummy harness
installed as `claude`, fake `gh`) and drives every feature that delegates
work to a coding harness: inline edits, threads (with session resume),
commit messages, PRGrok and CommitGrok. Exits non-zero on the first failure.

    python3 dummy-data/check.py http://127.0.0.1:7788 <workspace>
"""
import json
import os
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

BASE = sys.argv[1].rstrip("/")
WS = sys.argv[2]
passed = []


def call(method, path, body=None, query=None):
    url = BASE + path + ("?" + urllib.parse.urlencode(query) if query else "")
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(url, data=data, method=method)
    req.add_header("Content-Type", "application/json")
    req.add_header("Origin", BASE)  # px0 only takes POSTs from its own page
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return json.loads(r.read() or b"null")
    except urllib.error.HTTPError as e:
        raise SystemExit(f"FAIL {method} {path}: HTTP {e.code} {e.read().decode(errors='replace')}")


def check(name, cond, detail=""):
    if not cond:
        raise SystemExit(f"FAIL {name}: {detail}")
    passed.append(name)
    print(f"ok   {name}")


def wait(fn, what, timeout=30):
    end = time.time() + timeout
    while time.time() < end:
        v = fn()
        if v is not None:
            return v
        time.sleep(0.3)
    raise SystemExit(f"FAIL {what}: timed out")


def thread_done(tid, turns):
    t = call("GET", "/api/threads/get", query={"id": tid})
    if len(t["turns"]) >= turns and not t["turns"][-1]["running"]:
        return t
    return None


# 1. The dummy harness is detected as claude, with its two models.
h = call("GET", "/api/agent/harnesses")
check("harness detected", "claude" in json.dumps(h), h)

# 2. An inline edit runs as a thread and edits the file.
job = call("POST", "/api/agent/edit", query={"path": "greet.go", "l1": 4, "l2": 6, "instruction": "check the punctuation"})
job = wait(lambda: (lambda j: j if not j["running"] else None)(call("GET", "/api/agent/job", query={"id": job["id"]})), "inline edit")
check("inline edit finished", not job.get("error"), job)
check("inline edit changed greet.go", job["changed"] == ["greet.go"], job["changed"])
src = open(os.path.join(WS, "greet.go")).read()
check("inline edit wrote the file", "// Review note: check the punctuation" in src, src)

# 3. A conversation thread resumes the harness's own session on turn 2.
t = call("POST", "/api/threads/create", {"message": "What does this package do?"})
t = wait(lambda: thread_done(t["id"], 1), "thread turn 1")
check("thread turn 1 replied", "turn 1" in t["turns"][0]["reply"], t["turns"][0])
sid = t.get("sessionId")
check("thread has a claude session", bool(sid) and t.get("sessionLive"), t)
call("POST", "/api/threads/send", {"id": t["id"], "message": "And what changed last?"})
t = wait(lambda: thread_done(t["id"], 2), "thread turn 2")
check("thread turn 2 resumed the session", "turn 2" in t["turns"][1]["reply"] and t["sessionId"] == sid, t["turns"][1])

# 4. A commit message for the uncommitted edit.
job = call("POST", "/api/git/commit-message")
job = wait(lambda: (lambda j: j if not j["running"] else None)(call("GET", "/api/agent/job", query={"id": job["id"]})), "commit message")
check("commit message generated", "Add a review note to greet.go" in (job.get("stdout") or job.get("log") or ""), job)


def grok(prefix, req, label):
    r = call("POST", f"/api/{prefix}/run", req)
    if not r.get("cached"):
        r = wait(lambda: (lambda j: j if not j.get("running") else None)(call("GET", f"/api/{prefix}/job", query={"id": r["thread"]})), label)
    check(f"{label} finished", not r.get("error") and r.get("result"), r)
    return r["result"]


# 5. PRGrok on the fake GitHub PR #7.
info = call("GET", "/api/prgrok/info")
check("PRGrok sees dummy-org/greeter", info.get("repo") == "dummy-org/greeter" and info.get("toolOk"), info)
prs = call("GET", "/api/prgrok/prs", query={"state": "open"})
check("PRGrok lists the fake PRs", [p["number"] for p in prs["items"]] == [7, 6], prs)
pr = call("GET", "/api/prgrok/pr", query={"number": 7})
check("PRGrok loads PR #7 and its diff", "Goodbye" in json.dumps(pr), str(pr)[:300])
res = grok("prgrok", {"number": 7, "action": "explain"}, "PRGrok explain")
check("PRGrok explain has the hunk", "Goodbye" in json.dumps(res), res)
res = grok("prgrok", {"number": 7, "action": "visual"}, "PRGrok visual")
check("PRGrok visual has a diagram", "flowchart" in json.dumps(res), res)
res = grok("prgrok", {"number": 7, "action": "narrate", "source": "explain", "minutes": 1}, "PRGrok narrate")
check("PRGrok narrate has talking points", "goodbye" in json.dumps(res).lower(), res)
cached = call("GET", "/api/prgrok/result", query={"number": 7, "action": "explain"})
check("PRGrok explain is cached", cached.get("cached") is True, cached)

# 6. CommitGrok on the workspace's last commit.
sha = subprocess.check_output(["git", "-C", WS, "rev-parse", "HEAD"], text=True).strip()
log = call("GET", "/api/commitgrok/log", query={"branch": "main"})
check("CommitGrok lists commits", sha in json.dumps(log), str(log)[:300])
res = grok("commitgrok", {"ref": sha, "action": "explain"}, "CommitGrok explain")
check("CommitGrok explain has the hunk", "Goodbye" in json.dumps(res), res)

print(f"\nall {len(passed)} checks passed")
