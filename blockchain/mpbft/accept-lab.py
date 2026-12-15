"""Run in WSL/Linux after lab setup. Only the isolated lab services are changed."""
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from pathlib import Path
import json
import ssl
import subprocess
import time
import urllib.request
import uuid

root = Path(__file__).resolve().parent.parent.parent
network = root / "blockchain/network"
lab = network / ".mpbft/lab"
helper = root / "blockchain/mpbft/lab-channel.sh"
ctl = root / "blockchain/build/mpbftctl"
compose = ["docker", "compose", "-f", str(lab / "compose.json")]
tls = lab / "organizations/ordererOrganizations/example.com/orderers/orderer.example.com/tls"
context = ssl.create_default_context(cafile=str(tls / "ca.crt"))
context.load_cert_chain(str(tls / "server.crt"), str(tls / "server.key"))
report = {"started": datetime.now(timezone.utc).isoformat(), "channel": "mpbft-lab",
          "checks": [], "blocks": []}

def run(args):
    p = subprocess.run([str(a) for a in args], cwd=network, capture_output=True, text=True)
    if p.returncode:
        raise RuntimeError(p.stdout[-3000:] + p.stderr[-3000:])
    return p.stdout

def status(node):
    with urllib.request.urlopen(f"https://localhost:{29000+node}/mpbft/mpbft-lab?status=1",
                                context=context, timeout=4) as response:
        return json.load(response)

def states(nodes=range(1, 17)):
    with ThreadPoolExecutor(max_workers=16) as pool:
        return list(pool.map(status, nodes))

def wait(height, excluded=(), timeout=60):
    nodes = [n for n in range(1, 17) if n not in excluded]
    deadline = time.monotonic() + timeout
    latest = []
    while time.monotonic() < deadline:
        try:
            latest = states(nodes)
            if all(s["height"] >= height for s in latest):
                assert all(s["type"] == "mpbft" and s["quorum"] == 11 for s in latest)
                return latest
        except (OSError, TimeoutError):
            pass
        time.sleep(0.5)
    raise RuntimeError("consensus timeout: " + json.dumps([
        {k: s[k] for k in ("node", "height", "view", "election")} for s in latest]))

def tick(excluded=()):
    token = uuid.uuid4().hex[:12]
    source = lab / f"config-{token}.block"
    update = lab / f"tick-{token}.pb"
    before = status(1)["height"]
    run(["bash", helper, "fetch", source])
    run([ctl, "-mode", "tick", "-block", source, "-out", update])
    started = time.monotonic()
    run(["bash", helper, "update", update])
    result = wait(before + 1, excluded)
    report["blocks"].append({"number": before, "seconds": round(time.monotonic()-started, 3),
                             "offline": list(excluded)})
    print(f"Committed native block {before}, offline={list(excluded)}", flush=True)
    return result

def stop(nodes):
    assert all(1 <= n <= 16 for n in nodes)
    run(compose + ["stop", "-t", "3"] + [f"orderer{n}" for n in nodes])

def start(nodes):
    run(compose + ["start"] + [f"orderer{n}" for n in nodes])

def check(name, **evidence):
    report["checks"].append({"name": name, "passed": True, **evidence})
    print("PASS", name, flush=True)

stopped = set()
try:
    initial = states()
    height = max(s["height"] for s in initial)
    wait(height)
    check("sixteen native orderers ready", height=height, configHash=initial[0]["configHash"])
    for _ in range(3):
        tick()
    check("continuous native configuration commits")

    election = status(1)["election"]
    primary = election["primary"]
    offline = [n for n in election["leaders"] if n not in (1, primary)][:2]
    assert len(offline) == 2
    offline += [n for n in range(2, 17) if n != primary and n not in offline][:3]
    stopped.update(offline)
    stop(offline)
    tick(offline)
    check("five unavailable nodes including two group leaders", offline=offline, primary=primary)
    start(offline)
    stopped.difference_update(offline)
    restored = wait(status(1)["height"])
    assert all(s["scores"] == restored[0]["scores"] for s in restored)
    check("restarted nodes catch up with identical reputation")

    election = status(1)["election"]
    primary = election["primary"]
    six = [n for n in range(2, 17) if n != primary][:6]
    stop(six)
    stopped.update(six)
    token = uuid.uuid4().hex[:12]
    source, update = lab / f"minority-{token}.block", lab / f"minority-{token}.pb"
    before = status(1)["height"]
    run(["bash", helper, "fetch", source])
    run([ctl, "-mode", "tick", "-block", source, "-out", update])
    run(["bash", helper, "update", update])
    time.sleep(6)
    active = states([n for n in range(1, 17) if n not in six])
    assert all(s["height"] == before for s in active), "ten nodes committed without quorum"
    check("ten nodes cannot commit", height=before, offline=six)
    start([six[0]])
    stopped.remove(six[0])
    wait(before + 1, stopped)
    check("eleventh node restores progress", block=before)
    start(six[1:])
    stopped.difference_update(six[1:])
    wait(before + 1)

    for _ in range(7):
        tick()
    final = wait(status(1)["height"])
    assert final[0]["height"] >= 12
    assert all(s["scores"] == final[0]["scores"] and s["election"] == final[0]["election"] for s in final)
    check("elections and reputation agree across interval boundaries", height=final[0]["height"])
    info = run(["bash", helper, "info"])
    assert f'"height":{final[0]["height"]}' in info, info
    check("real peer committed the native blocks", height=final[0]["height"])
    latest = lab / f"audit-{uuid.uuid4().hex[:12]}.block"
    run(["bash", helper, "fetch", latest])
    audit = json.loads(run([ctl, "-mode", "audit", "-block", latest,
                           "-metadata", lab / "shares/metadata.json"]))
    assert audit["quorum"] == 11 and len(audit["voters"]) >= 11 and audit["blsBytes"] == 48
    check("offline audit verifies QC and Fabric signatures", **audit)
    report["final"] = {"height": final[0]["height"], "election": final[0]["election"], "scores": final[0]["scores"]}
    report["passed"] = True
finally:
    if stopped:
        start(sorted(stopped))
    report["finished"] = datetime.now(timezone.utc).isoformat()
    output = root / "tmp/implementation/mpbft-lab-acceptance.json"
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_text(json.dumps(report, indent=2) + "\n")
    print("Acceptance report:", output, flush=True)
