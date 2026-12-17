"""Run the end-to-end scenarios against the local stack started by `make up`.

    python3 dev/scenarios.py            # all eight, about 30 minutes
    python3 dev/scenarios.py quick      # the five that take about 10 minutes
    python3 dev/scenarios.py normal     # one scenario

The local witnesses only print the calls they would make. This script plays
the part of whoever submits them: it reads the calls from the witness logs and
broadcasts them with gnokey as test1, then checks the realm state.
"""

import base64
import calendar
import difflib
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import threading
import time
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
COMPOSE = ["docker", "compose", "-f", str(ROOT / "dev" / "compose.yaml")]
RPC = "http://127.0.0.1:26657"
FIXTURES = "http://127.0.0.1:8095/_fixtures"
REALM = "gno.land/r/stele/stele"
CHAIN_ID = "dev"
WINDOW = 300
CAPTURE_PRICE = 250_000
# The local chain lets a watchlist be checked every window (5 minutes).
LIST_MINUTES = 5
# Public test mnemonic of gnodev's test1 account, which deploys the local realm.
TEST1_MNEMONIC = (
    "source bonus chronic canvas draft south burst lottery vacant surface solve "
    "popular case indicate oppose farm nothing bullet exhibit title speed wink action roast"
)
HONEST = ["w1", "w2", "w3", "w4", "w5"]
RUN = str(int(time.time()))

output_lock = threading.Lock()
tx_lock = threading.Lock()


class ScenarioError(Exception):
    pass


def log(name, message):
    with output_lock:
        print(f"[{time.strftime('%H:%M:%S')}] {name}: {message}", flush=True)


def check(condition, message):
    if not condition:
        raise ScenarioError(message)


# Chain reads

def rpc(method, params):
    body = json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params}).encode()
    req = urllib.request.Request(RPC, body, {"Content-Type": "application/json"})
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.load(r)["result"]


def qeval(expr):
    data = base64.b64encode(f"{REALM}.{expr}".encode()).decode()
    res = rpc("abci_query", {"path": "vm/qeval", "data": data})["response"]["ResponseBase"]
    if res["Error"]:
        raise ScenarioError(f"qeval {expr}: {res['Log'] or res['Error']}")
    return base64.b64decode(res["Data"]).decode()


def qstring(expr):
    out = qeval(expr)
    m = re.fullmatch(r'\((".*") string\)\s*', out, re.S)
    check(m, f"{expr} did not return a string: {out[:200]}")
    return json.loads(m[1])


def qint(expr):
    m = re.match(r"\((-?\d+) \w+\)", qeval(expr))
    check(m, f"{expr} did not return a number")
    return int(m[1])


def qbool(expr):
    return qeval(expr).startswith("(true bool)")


def block_time():
    stamp = rpc("status", {})["sync_info"]["latest_block_time"]
    day, clock = stamp.rstrip("Z").split("T")
    seconds = clock.split(".")[0]
    return calendar.timegm(time.strptime(f"{day} {seconds}", "%Y-%m-%d %H:%M:%S"))


def capture_line(capture_id):
    line = qstring(f"Captures({capture_id - 1}, 1)").strip()
    fields = line.split(" ")
    check(len(fields) == 9 and fields[0] == str(capture_id), f"no Captures line for {capture_id}")
    keys = ["id", "kind", "every", "start", "last", "status", "norm", "hash", "url"]
    return dict(zip(keys, fields))


def receipts(capture_id):
    lines = qstring(f"Receipts({capture_id}, 0, 100)").splitlines()
    return [dict(zip(["window", "status", "norm", "hash", "onchain", "att"], l.split(" "))) for l in lines]


def realm_key(b64):
    raw = base64.b64decode(b64)
    return "[32]byte{" + ",".join(str(b) for b in raw) + "}"


# Transactions

class Wallet:
    def __init__(self):
        self.gnokey = os.environ.get("GNOKEY") or shutil.which("gnokey")
        if not self.gnokey:
            raise SystemExit("gnokey not found: install it from the gno commit in GNO_REF, or set GNOKEY")
        self.home = tempfile.mkdtemp(prefix="stele-scenarios-")
        subprocess.run([self.gnokey, "add", "--recover", "--insecure-password-stdin", "-home", self.home, "test1"],
                       input=TEST1_MNEMONIC + "\n\n\n", capture_output=True, text=True, check=True)

    def call(self, func, args, send=""):
        cmd = [self.gnokey, "maketx", "call", "-pkgpath", REALM, "-func", func]
        for a in args:
            cmd += ["-args", str(a)]
        if send:
            cmd += ["-send", send]
        cmd += ["-gas-fee", "1000000ugnot", "-gas-wanted", "400000000", "-broadcast",
                "-chainid", CHAIN_ID, "-remote", RPC, "-home", self.home,
                "-insecure-password-stdin", "test1"]
        with tx_lock:
            p = subprocess.run(cmd, input="\n", capture_output=True, text=True)
        out = p.stdout + p.stderr
        if p.returncode != 0 or "OK!" not in out:
            raise ScenarioError(f"{func} failed: {out.strip()[-600:]}")
        events = []
        m = re.search(r"^EVENTS:\s+(.*)$", out, re.M)
        if m:
            events = [e for e in json.loads(m[1]) if "type" in e]
        # gnokey prints the returned values first, before "OK!".
        return events, p.stdout.split("OK!")[0].strip()

    def submit(self, call):
        # A witness signs as soon as its clock enters the window, which can be
        # before the next block does: wait for the chain to catch up.
        for _ in range(10):
            try:
                return self.call(call["func"], call["args"])
            except ScenarioError as e:
                if "is not the current or previous window" not in str(e) or block_time() >= int(call["args"][1]):
                    raise
            time.sleep(1)
        raise ScenarioError(f"the chain never reached window {call['args'][1]}")


def event(events, kind):
    found = [dict((a["key"], a["value"]) for a in e["attrs"]) for e in events if e["type"] == kind]
    check(found, f"no {kind} event")
    return found[0]


# Stack

def compose_env():
    env = dict(os.environ)
    if not env.get("GNO_REF"):
        ci = (ROOT / ".github" / "workflows" / "ci.yml").read_text()
        env["GNO_REF"] = re.search(r"^  GNO_REF: (\S+)", ci, re.M)[1]
    return env


def compose(*args):
    p = subprocess.run(COMPOSE + list(args), capture_output=True, text=True, env=compose_env())
    if p.returncode != 0:
        raise ScenarioError(f"docker compose {' '.join(args)}: {p.stderr.strip()[-400:]}")
    return p.stdout


def witness_calls(service):
    calls = []
    for line in compose("logs", "--no-log-prefix", "--no-color", service).splitlines():
        if line.startswith("{"):
            try:
                calls.append(json.loads(line))
            except json.JSONDecodeError:
                pass
    return calls


def find_call(func, capture_id, services, window=None, status=None):
    for service in services:
        for call in witness_calls(service):
            args = call.get("args", [])
            if (call.get("func") == func and args and args[0] == str(capture_id)
                    and (window is None or args[1] == str(window))
                    and (status is None or args[2] == str(status))):
                return service, call
    return None, None


def wait_call(name, func, capture_id, services=HONEST, window=None, status=None, until=None):
    until = until or time.time() + 900
    while time.time() < until:
        service, call = find_call(func, capture_id, services, window, status)
        if call:
            log(name, f"{service} printed {func} for capture {capture_id}, window {call['args'][1]}")
            return call
        time.sleep(5)
    raise ScenarioError(f"no {func} for capture {capture_id} from {', '.join(services)}")


def stop(*services):
    compose("stop", *services)


def start(*services):
    compose("up", "-d", "--wait", *services)


def set_fixture(path, body=None, status=200, only=None):
    fixture = {"path": path, "status": status, "body": body or ""}
    if body:
        fixture["headers"] = {"Content-Type": "text/html"}
    if only:
        fixture["for"] = only
    req = urllib.request.Request(FIXTURES, json.dumps(fixture).encode(), {"Content-Type": "application/json"})
    urllib.request.urlopen(req, timeout=10).read()


def article(title, text):
    return (f"<html><head><title>{title}</title></head><body><article><h1>{title}</h1>"
            f"<p>{text}</p></article></body></html>")


def page(name):
    path = f"/scenarios/{name}-{RUN}"
    return path, "https://example.org" + path


def new_capture(wallet, name, url):
    events, data = wallet.call("Capture", [url], f"{CAPTURE_PRICE}ugnot")
    capture_id = int(re.match(r"\((\d+) uint64\)", data)[1])
    window = int(event(events, "CaptureRequested")["windowStart"])
    log(name, f"capture {capture_id} of {url}, first window {window}")
    return capture_id, window


def require_committee(n):
    count = qint("activeWitnessCount")
    if count != n:
        raise ScenarioError(f"{count} active witnesses, this scenario needs {n}: restart with make down && make up")


class Schedule:
    """Times when a scenario needs a number of witnesses up, so that others
    don't stop more than that."""

    def __init__(self):
        self.lock = threading.Lock()
        self.busy = []

    def reserve(self, start, end, needed):
        slot = (start, end, needed)
        with self.lock:
            self.busy.append(slot)
        return slot

    def release(self, slot):
        with self.lock:
            self.busy.remove(slot)

    def wait_clear(self, name, seconds, stopped):
        told = None
        while True:
            now = time.time()
            with self.lock:
                clash = [b for b in self.busy
                         if b[0] < now + seconds and now < b[1] and len(HONEST) - stopped < b[2]]
            if not clash:
                return
            until = max(b[1] for b in clash)
            if until != told:
                log(name, f"waiting until {time.strftime('%H:%M', time.localtime(until))}, "
                          "at the latest, when no other scenario needs these witnesses")
                told = until
            time.sleep(10)


# Scenarios

def normal(wallet, schedule):
    """1. Normal capture: the committee certifies it and the escrow pays the signers."""
    name = "normal"
    require_committee(5)
    path, url = page(name)
    text = f"Run {RUN}: we will never raise prices for existing customers on any plan we sell today."
    set_fixture(path, article("Prices", text))
    capture_id, window = new_capture(wallet, name, url)
    call = wait_call(name, "SubmitReceipt", capture_id, until=window + 600)
    events, _ = wallet.submit(call)
    certified = event(events, "ReceiptCertified")
    paid = event(events, "EscrowPaid")
    check(paid["amount"] == str(CAPTURE_PRICE), "the escrow was not paid to the signers")
    check(qbool(f"IsCertified({capture_id})"), "IsCertified is false")
    line = capture_line(capture_id)
    check(line["status"] == "1" and line["last"] == certified["windowStart"], "Captures does not show the receipt")
    stored = qstring(f"ReceiptText({capture_id}, {certified['windowStart']})")
    check(text in stored, "the certified text is not the page text")
    check(hashlib.sha256(stored.encode()).hexdigest() == certified["textHash"], "the text does not hash to textHash")
    log(name, f"certified by {len(certified['witnesses'].split(','))} witnesses, escrow paid")
    return capture_id


def two_off(wallet, schedule):
    """2. Two witnesses off: still certified, by the three left."""
    name = "two-off"
    require_committee(5)
    schedule.wait_clear(name, 700, 2)
    stop("w4", "w5")
    log(name, "stopped w4 and w5")
    try:
        path, url = page(name)
        set_fixture(path, article("Terms", f"Run {RUN}: you can cancel your subscription at any time, online."))
        capture_id, window = new_capture(wallet, name, url)
        call = wait_call(name, "SubmitReceipt", capture_id, ["w1", "w2", "w3"], until=window + 600)
        check(len(base64.b64decode(call["args"][6])) == 3 * 96, "the bundle does not have 3 attestations")
        events, _ = wallet.submit(call)
        certified = event(events, "ReceiptCertified")
        check(len(certified["witnesses"].split(",")) == 3, "the receipt is not signed by 3 witnesses")
        check(qbool(f"IsCertified({capture_id})"), "IsCertified is false")
        log(name, "certified by w1, w2 and w3")
    finally:
        start("w4", "w5")
        log(name, "w4 and w5 are back")


def three_off(wallet, schedule):
    """3. Three witnesses off: no receipt, and the escrow waits for its refund."""
    name = "three-off"
    require_committee(5)
    schedule.wait_clear(name, 1000, 3)
    stop("w3", "w4", "w5")
    log(name, "stopped w3, w4 and w5")
    try:
        path, url = page(name)
        set_fixture(path, article("Refunds", f"Run {RUN}: refunds are paid within fourteen days."))
        capture_id, window = new_capture(wallet, name, url)
        while block_time() < window + 2 * WINDOW + 5:
            time.sleep(10)
        _, call = find_call("SubmitReceipt", capture_id, HONEST)
        check(call is None, "the two witnesses left printed a receipt")
        check(not qbool(f"IsCertified({capture_id})"), "the capture is certified")
        check(capture_line(capture_id)["last"] == "0", "Captures shows a receipt")
        log(name, f"window {window} closed at {window + 2 * WINDOW} with no receipt")
        check(qint(f"getCapture({capture_id}).Escrow") == CAPTURE_PRICE, "the escrow is not held")
        try:
            wallet.call("RefundCapture", [capture_id])
            raise ScenarioError("RefundCapture paid before the deadline")
        except ScenarioError as e:
            check("capture can still be certified" in str(e), str(e))
        log(name, "escrow held; RefundCapture opens 24 h + 600 s after the first window "
                  "(the refund itself is tested in realm/r/stele/settle_test.gno)")
    finally:
        start("w3", "w4", "w5")
        log(name, "w3, w4 and w5 are back")


def next_list_check(window, every_minutes):
    """The first check of a watchlist page after its start window: witnesses
    check it in every window that is a multiple of the list's interval."""
    every = every_minutes * 60
    return (window // every + 1) * every


def watched_page(wallet, schedule, name, first, then, label):
    """A watchlist page certified once, then changed before a later check."""
    check(qint("activeWitnessCount") >= 3, "fewer than 3 active witnesses: restart with make down && make up")
    path, url = page(name)
    set_fixture(path, article(label, first))
    now = block_time()
    # The list starts in the first window at or after the block that includes
    # CreateWatchlist, which can be the window after this one. Its first
    # receipt can be certified until 600 s after that window starts, and the
    # page changes only then. Keep the witnesses for the latest check that
    # can follow, then schedule from the window the realm returns. A deletion
    # is confirmed 600 s after it is seen, and signed in the window after.
    latest = next_list_check((now // WINDOW + 2) * WINDOW + 600, LIST_MINUTES)
    guess = schedule.reserve(time.time(), time.time() + (latest - now) + 1260, 3)
    events, data = wallet.call("CreateWatchlist", [f"Scenario {name}", url, LIST_MINUTES],
                               f"{CAPTURE_PRICE}ugnot")
    list_id = int(re.match(r"\((\d+) uint64\)", data)[1])
    capture_id = int(event(events, "CaptureRequested")["id"])
    window = int(event(events, "CaptureRequested")["windowStart"])
    check(window % WINDOW == 0 and window >= now, f"the list started in window {window}, before block time {now}")
    latest = next_list_check(window + 600, LIST_MINUTES)
    slot = schedule.reserve(time.time(), time.time() + (latest - now) + 1260, 3)
    schedule.release(guess)
    # A witness can check the page again before the change, in the window
    # the first receipt lands in, so fund one more receipt than needed.
    wallet.call("Fund", [list_id], f"{3 * CAPTURE_PRICE}ugnot")
    log(name, f"watchlist {list_id} checks capture {capture_id} every {LIST_MINUTES} minutes, "
              "funded with 4 receipts")
    events, _ = wallet.submit(wait_call(name, "SubmitReceipt", capture_id, window=window, until=window + 600))
    first_receipt = event(events, "ReceiptCertified")
    log(name, f"first receipt certified in window {window}")
    then(path)
    # Witnesses may have checked the window the change landed in before it,
    # so the first check that is sure to see it starts after that window.
    changed = max(time.time(), block_time())
    next_check = next_list_check(max(window, int(changed) // WINDOW * WINDOW), LIST_MINUTES)
    exact = schedule.reserve(time.time(), time.time() + (next_check - changed) + 1260, 3)
    schedule.release(slot)
    log(name, f"changed the page; next check in window {next_check}")
    return list_id, capture_id, first_receipt, next_check, exact


def receipts_before(capture_id, first, window):
    """The receipts certified before window. Besides the first one, there can
    be receipts of the same text from checks made before the change."""
    rows = [r for r in receipts(capture_id) if int(r["window"]) < int(window)]
    check(rows and rows[0]["window"] == first["windowStart"], "Receipts misses the first receipt")
    check(all(r["status"] == "1" and r["hash"] == rows[0]["hash"] for r in rows),
          "a receipt before the change has another text")
    return rows


def check_change(events, kind, list_id, capture_id, window, previous):
    changed = event(events, "ContentChanged")
    fields = [kind, str(capture_id), window, previous, str(list_id)]
    check([changed[k] for k in ("kind", "id", "windowStart", "previousWindow", "listID")] == fields,
          f"ContentChanged: {changed}")
    line = qstring(f"Changes({int(changed['changeID']) - 1}, 1)").split(" ")
    check(line[1:6] == fields, f"Changes does not list the change: {line}")
    listed = qstring(f'Render("list/{list_id}")').replace("\\", "")
    check(f"[{kind.capitalize()}](" in listed, "the gnoweb list page does not show the change")
    feed = qstring('Render("changes")').replace("\\", "")
    check(f"[capture #{capture_id}]" in feed and f"## {kind.capitalize()} · " in feed,
          "the gnoweb feed does not show the change")


def modified(wallet, schedule):
    """4. Modified page: a new receipt, and the diff between the two texts."""
    name = "modified"
    before = f"Run {RUN}: we will never sell your personal data to anyone, for any reason."
    after = f"Run {RUN}: we may share your personal data with our partners for advertising."
    list_id, capture_id, first, check_at, slot = watched_page(
        wallet, schedule, name, before,
        lambda path: set_fixture(path, article("Privacy", after)), "Privacy")
    call = wait_call(name, "SubmitReceipt", capture_id, window=check_at, until=check_at + 900)
    events, _ = wallet.submit(call)
    schedule.release(slot)
    second = event(events, "ReceiptCertified")
    check(second["status"] == "1" and second["textHash"] != first["textHash"], "the new receipt has the old text")
    earlier = receipts_before(capture_id, first, second["windowStart"])
    check_change(events, "modified", list_id, capture_id, second["windowStart"], earlier[-1]["window"])
    event(events, "EscrowPaid")
    rows = receipts(capture_id)
    check([r["window"] for r in rows] == [r["window"] for r in earlier] + [second["windowStart"]],
          "Receipts misses a version")
    old = qstring(f"ReceiptText({capture_id}, {first['windowStart']})")
    new = qstring(f"ReceiptText({capture_id}, {second['windowStart']})")
    check(before in old and after in new, "the receipts do not hold the two versions")
    for line in difflib.unified_diff(old.split(". "), new.split(". "), "before", "after", lineterm="", n=0):
        log(name, f"  {line}")
    pot = re.search(r"\((\d+) int64\)", qeval(f"GetWatchlist({list_id})"))
    check(pot and int(pot[1]) == (4 - len(rows)) * CAPTURE_PRICE, f"the pot did not pay the {len(rows)} receipts")
    log(name, f"modification certified; both versions readable; the pot paid the {len(rows)} receipts")


def deleted(wallet, schedule):
    """5. Deleted page: the deletion is certified and the earlier text stays readable."""
    name = "deleted"
    text = f"Run {RUN}: our chief executive will not take a bonus this year."
    list_id, capture_id, first, check_at, slot = watched_page(
        wallet, schedule, name, text, lambda path: set_fixture(path, status=410), "Pay")
    call = wait_call(name, "SubmitReceipt", capture_id, window=check_at + 600, status=2, until=check_at + 1500)
    events, _ = wallet.submit(call)
    schedule.release(slot)
    gone = event(events, "ReceiptCertified")
    check(gone["status"] == "2", "the receipt is not a deletion")
    previous = receipts_before(capture_id, first, gone["windowStart"])[-1]["window"]
    check_change(events, "deleted", list_id, capture_id, gone["windowStart"], previous)
    log(name, f"deletion seen at {check_at} and confirmed in window {check_at + 600}")
    check(capture_line(capture_id)["status"] == "2", "Captures does not show the deletion")
    last_text = qeval(f"LastText({capture_id})")
    check(text in last_text and "(true bool)" in last_text, "LastText lost the text")
    check(text in qstring(f"ReceiptText({capture_id}, {first['windowStart']})"), "the first receipt lost its text")
    rendered = qstring(f'Render("receipt/{capture_id}")').replace("\\", "")
    check("before it was deleted" in rendered and text in rendered, "the gnoweb page does not show the text")
    log(name, "deletion certified; the earlier text is still readable")


def disagreement(wallet, schedule):
    """6. Two witnesses see another version: certified, and their dissents recorded."""
    name = "disagreement"
    require_committee(5)
    path, url = page(name)
    text = f"Run {RUN}: the service is free for students."
    set_fixture(path, article("Students", text))
    for service in ("w4", "w5"):
        set_fixture(path, article("Students", f"Run {RUN}: the service costs 5 euros for students."), only=service)
    capture_id, window = new_capture(wallet, name, url)
    call = wait_call(name, "SubmitReceipt", capture_id, ["w1", "w2", "w3"], until=window + 600)
    events, _ = wallet.submit(call)
    certified = event(events, "ReceiptCertified")
    check(len(certified["witnesses"].split(",")) == 3, "the receipt is not signed by w1, w2 and w3")
    for service in ("w4", "w5"):
        dissent = wait_call(name, "SubmitAttestation", capture_id, [service],
                            window=certified["windowStart"], until=window + 1800)
        event(wallet.submit(dissent)[0], "DissentRecorded")
    lines = qstring(f"Dissents({capture_id}, {certified['windowStart']})").splitlines()
    check(len(lines) == 2, f"{len(lines)} dissents recorded, want 2")
    rendered = qstring(f'Render("receipt/{capture_id}")')
    check(rendered.count("- Dissent:") == 2, "the gnoweb page does not show both dissents")
    log(name, "certified by w1, w2 and w3; the dissents of w4 and w5 are recorded and shown")


def cheat(wallet, schedule):
    """7. A witness signs two versions of the same window: reported and slashed."""
    cheat_report(cheat_prepare(wallet, schedule), wallet)


def cheat_prepare(wallet, schedule):
    """Certify a receipt that carries w5's honest signature, so that w-cheat
    can report w5. The report can be sent any time later."""
    name = "cheat"
    require_committee(5)
    path, url = page(name)
    set_fixture(path, article("Fees", f"Run {RUN}: there is no fee to close an account."))
    w5 = re.search(r"w5 public key ([0-9a-f]{64})", compose("logs", "--no-color", "w5"))
    check(w5, "no public key in the w5 logs")
    capture_id, window = new_capture(wallet, name, url)
    # w-cheat learns w5's honest signature from the certified receipt, so
    # certify the bundle w5 printed, which carries it.
    honest = wait_call(name, "SubmitReceipt", capture_id, ["w5"], until=window + 600)
    bundle = base64.b64decode(honest["args"][6])
    check(w5[1] in [bundle[i:i + 32].hex() for i in range(0, len(bundle), 96)], "w5 did not sign its bundle")
    event(wallet.submit(honest)[0], "ReceiptCertified")
    log(name, "certified the receipt signed by w5")
    return capture_id, window, w5[1]


def cheat_report(prepared, wallet):
    name = "cheat"
    capture_id, window, w5_key = prepared
    call = wait_call(name, "ReportEquivocation", capture_id, ["w-cheat"], until=max(window + 900, time.time() + 60))
    events, _ = wallet.submit(call)
    slashed = event(events, "WitnessSlashed")
    key = base64.b64decode(call["args"][2]).hex()
    check(slashed["pubkey"] == key == w5_key, "the slashed key is not w5's")
    check(qeval(f"GetSlashedWitness({realm_key(call['args'][2])})").rstrip().endswith("(true bool)"),
          "GetSlashedWitness does not know the slash")
    require_committee(4)
    page = qstring(f'Render("witness/{key}")').replace("\\", "")
    check("**Status:** Slashed" in page and f"[capture #{capture_id}]" in page,
          "the gnoweb witness page does not show the slash")
    log(name, f"w5 signed two versions of window {call['args'][1]}: slashed, {slashed['bond']} ugnot "
              "confiscated, 4 active witnesses left")


def reverify(wallet, schedule, capture_id=None):
    """8. Anyone checks a receipt from the chain alone, with docs/verify.py."""
    name = "reverify"
    if capture_id is None:
        capture_id = normal(wallet, schedule)
    openssl = next((c for c in [os.environ.get("OPENSSL"), "openssl", "/opt/homebrew/opt/openssl/bin/openssl",
                                "/usr/local/opt/openssl/bin/openssl"]
                    if c and shutil.which(c) and
                    subprocess.run([c, "version"], capture_output=True, text=True).stdout.startswith("OpenSSL")),
                   None)
    check(openssl, "verify.py needs OpenSSL 3 or later: set OPENSSL")
    p = subprocess.run([sys.executable, str(ROOT / "docs" / "verify.py"), "--rpc", RPC, "--chain-id", CHAIN_ID,
                        "--realm", REALM, "--capture", str(capture_id), "--openssl", openssl],
                       capture_output=True, text=True)
    for line in p.stdout.splitlines():
        log(name, f"  {line}")
    check(p.returncode == 0, f"verify.py exited with {p.returncode}: {p.stderr.strip()[-300:]}")
    row = receipts(capture_id)[0]
    text = qstring(f"ReceiptText({capture_id}, {row['window']})")
    check(hashlib.sha256(text.encode()).hexdigest() == row["hash"], "the text does not hash to the receipt")
    log(name, f"capture {capture_id}: signatures and text hash verified without the realm or Stele")


SCENARIOS = {
    "normal": normal, "two-off": two_off, "three-off": three_off, "modified": modified,
    "deleted": deleted, "disagreement": disagreement, "cheat": cheat, "reverify": reverify,
}


def run(name, fn, *args):
    started = time.time()
    try:
        result = fn(*args)
        log(name, f"PASS ({(time.time() - started) / 60:.1f} min)")
        return True, result
    except Exception as e:  # report every failure, then go on with the others
        log(name, f"FAIL: {e}")
        return False, None


def run_plan(wallet, schedule, full):
    """quick: normal, disagreement, cheat, two-off and reverify, about 10 minutes.
    full: all eight, about 30 minutes."""
    results, prepared = {}, {}

    def background(name, fn, label=None):
        ok, value = run(label or name, fn, wallet, schedule)
        results[name] = ok
        prepared[name] = value

    first = ["disagreement"] + (["modified", "deleted"] if full else [])
    threads = [threading.Thread(target=background, args=(n, SCENARIOS[n])) for n in first]
    threads.append(threading.Thread(target=background, args=("cheat", cheat_prepare, "cheat setup")))
    for t in threads:
        t.start()
    results["normal"], capture_id = run("normal", normal, wallet, schedule)
    results["reverify"] = run("reverify", reverify, wallet, schedule, capture_id)[0] if capture_id else False
    for t in threads[:1] + threads[-1:]:
        t.join()
    results["two-off"] = run("two-off", two_off, wallet, schedule)[0]
    if full:
        results["three-off"] = run("three-off", three_off, wallet, schedule)[0]
    for t in threads:
        t.join()
    # Last: it slashes w5 for good.
    if results["cheat"]:
        results["cheat"] = run("cheat", cheat_report, prepared["cheat"], wallet)[0]
    return results


def main():
    names = sys.argv[1:]
    plan = None
    if names in (["quick"], ["all"], []):
        plan, names = (names or ["all"])[0], []
    unknown = [n for n in names if n not in SCENARIOS]
    if unknown:
        raise SystemExit(f"unknown scenario {', '.join(unknown)}; choose quick, all or "
                         f"some of {', '.join(SCENARIOS)}")
    try:
        qint("activeWitnessCount")
    except OSError as e:
        raise SystemExit(f"no local chain at {RPC} ({e}): run make up first")
    wallet, schedule = Wallet(), Schedule()
    try:
        if plan:
            results = run_plan(wallet, schedule, plan == "all")
        else:
            results = {n: run(n, SCENARIOS[n], wallet, schedule)[0] for n in names}
    finally:
        shutil.rmtree(wallet.home, ignore_errors=True)
    print()
    for n in SCENARIOS:
        if n in results:
            print(f"{'PASS' if results[n] else 'FAIL'}  {n}")
    sys.exit(0 if all(results.values()) else 1)


if __name__ == "__main__":
    main()
