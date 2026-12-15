"""Quiesce and back up only this project's two Compose projects. Run in WSL."""
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from pathlib import Path
import gzip
import hashlib
import json
import os
import re
import shutil
import subprocess

root = Path(__file__).resolve().parent.parent.parent
network = root / "blockchain/network"
protected = root / "application/.runtime/revocation-signing.key"
if protected.exists() and not os.access(protected, os.R_OK):
    raise SystemExit("Run this backup as root to read the protected signing key; its permissions must remain unchanged.")
projects = {"fabric-trace": root / "blockchain/network/compose",
            "fabric-trace-app": root / "application"}

def run(args, **kwargs):
    return subprocess.check_output([str(a) for a in args], **kwargs)

def normalize(path):
    value = path.replace("\\", "/").rstrip("/")
    value = re.sub(r"^([A-Za-z]):", lambda m: "/mnt/" + m[1].lower(), value)
    return value.lower()

containers = []
for project, directory in projects.items():
    ids = run(["docker", "ps", "-q", "--filter", f"label=com.docker.compose.project={project}"], text=True).split()
    if not ids:
        raise SystemExit(f"No running containers for expected project {project}")
    found = json.loads(run(["docker", "inspect", *ids], text=True))
    for container in found:
        labels = container["Config"]["Labels"]
        if normalize(labels["com.docker.compose.project.working_dir"]) != normalize(str(directory)):
            raise SystemExit("Compose ownership check failed: " + container["Name"])
    containers.extend(found)

if len([c for c in containers if c["Config"]["Labels"]["com.docker.compose.project"] == "fabric-trace"]) != 13:
    raise SystemExit("Expected the original 3-orderer / 10-peer network before migration")
stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
backup = network / ".mpbft/backups" / stamp
backup.mkdir(mode=0o700, parents=True, exist_ok=False)
if not backup.resolve().is_relative_to(root.resolve()):
    raise SystemExit("Backup target is outside the workspace")
(network / ".mpbft/migration-state.json").write_text(json.dumps({"phase":"backing-up", "backup":str(backup), "created":stamp}, indent=2))
(backup / "source-containers.json").write_text(json.dumps(containers, indent=2))

app = next(c for c in containers if c["Name"] == "/fabric-trace-app")
run(["docker", "stop", "-t", "15", app["Id"]])
print("Quiesced application writes.", flush=True)

# Fetch the old chain tip and config while peers/orderers remain available.
env = os.environ.copy()
env.update(PATH=str(network / "bin") + os.pathsep + env["PATH"],
           FABRIC_CFG_PATH=str(network / "config"), CORE_PEER_LOCALMSPID="Org1MSP",
           CORE_PEER_MSPCONFIGPATH=str(network / "organizations/peerOrganizations/org1.example.com/users/Admin@org1.example.com/msp"))
ca = network / "organizations/ordererOrganizations/example.com/tlsca/tlsca.example.com-cert.pem"
for kind in ("newest", "config"):
    run([network / "bin/peer", "channel", "fetch", kind, backup / f"{kind}.block", "-c", "mychannel",
         "-o", "localhost:7050", "--ordererTLSHostnameOverride", "orderer.example.com", "--tls", "--cafile", ca], env=env, stderr=subprocess.PIPE)

settings = {}
for line in (root / "application/.env").read_text().splitlines():
    if line and not line.startswith("#") and "=" in line:
        key, value = line.split("=", 1)
        settings[key] = value.strip("\"'")
dumpenv = os.environ.copy()
dumpenv["MYSQL_PWD"] = settings["MYSQL_PASSWORD"]
with (backup / "fabrictrace.sql").open("wb") as output:
    subprocess.run(["docker", "exec", "-e", "MYSQL_PWD", "fabrictrace-mysql", "mysqldump", "-uroot",
                    "--single-transaction", "--routines", "--triggers", "--events", "--no-tablespaces", "fabrictrace"],
                   env=dumpenv, stdout=output, stderr=subprocess.PIPE, check=True)

remaining = [c["Id"] for c in containers if c["Id"] != app["Id"]]
run(["docker", "stop", "-t", "15", *remaining])
print(f"Stopped {len(containers)} owned containers; unrelated projects remain running.", flush=True)
volumes = sorted({m["Name"] for c in containers for m in c["Mounts"] if m["Type"] == "volume"})
if any(not re.fullmatch(r"[A-Za-z0-9_.-]+", v) for v in volumes):
    raise SystemExit("Unexpected volume name")
image = json.loads(run(["docker", "image", "inspect", "alpine:latest"], text=True))[0]["Id"]

def archive(volume):
    name = volume + ".tgz"
    run(["docker", "run", "--rm", "-v", f"{volume}:/source:ro", "-v", f"{backup}:/backup", image,
         "tar", "-czf", "/backup/" + name, "-C", "/source", "."], stderr=subprocess.PIPE)
    path = backup / name
    with gzip.open(path, "rb") as handle:
        while handle.read(1 << 20):
            pass  # Decode all bytes, including gzip integrity validation.
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return {"volume": volume, "file": name, "bytes": path.stat().st_size, "sha256": digest.hexdigest()}

with ThreadPoolExecutor(max_workers=3) as pool:
    archives = list(pool.map(archive, volumes))
shutil.copytree(network / "organizations", backup / "organizations")
shutil.copytree(network / ".mpbft/native", backup / "native-material")
shutil.copytree(root / "application/.runtime", backup / "application-runtime")
shutil.copyfile(root / "application/.env", backup / "application.env")
shutil.copyfile(root / "application/compose.yaml", backup / "application-compose.yaml")
shutil.copytree(network / "compose", backup / "network-compose")
manifest = {"created": datetime.now(timezone.utc).isoformat(), "containers": containers,
            "archives": archives, "state": "quiesced-before-migration", "backup": str(backup)}
(backup / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
(network / ".mpbft/backup-latest.json").write_text(json.dumps({"backup": str(backup), "archives": len(archives)}, indent=2))
print(json.dumps({"backup": str(backup), "containers": len(containers), "verifiedArchives": len(archives),
                  "servicesLeftStopped": True}, indent=2), flush=True)
