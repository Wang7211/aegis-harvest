"""Render native ordering deployment while retaining the ten existing peer volumes."""
from pathlib import Path
import copy
import json
import os
import subprocess

network = Path(__file__).resolve().parent.parent / "network"
env = os.environ.copy()
env["COMPOSE_PROJECT_NAME"] = "fabric-trace"
for image, variable in (("fabric-trace-ccenv:local", "FABRIC_CCENV_IMAGE"),
                        ("fabric-trace-chaincode-runtime:local", "FABRIC_RUNTIME_IMAGE")):
    if subprocess.run(["docker", "image", "inspect", image], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL).returncode == 0:
        env[variable] = image
        env["FABRIC_GOLANG_DYNAMIC_LINK"] = "true"
raw = subprocess.check_output(["docker", "compose", "-p", "fabric-trace", "-f", str(network / "compose/compose-test-net.yaml"),
                               "config", "--no-path-resolution", "--format", "json"], env=env)
base = json.loads(raw)
template = copy.deepcopy(base["services"]["orderer.example.com"])

def orderer(config, number):
    hostname = "orderer.example.com" if number == 1 else f"orderer{number}.example.com"
    node = copy.deepcopy(template)
    node["container_name"] = hostname
    node["image"] = "fabric-trace-orderer:mpbft-v1"
    env = node["environment"]
    port = {1: 7050, 2: 7052, 3: 7054}.get(number, 7050)
    host = {1: 7050, 2: 7052, 3: 7054}.get(number, 17500 + number)
    admin = {1: 7053, 2: 7055, 3: 7057}.get(number, 18500 + number)
    env.update(ORDERER_GENERAL_LISTENPORT=str(port), ORDERER_ADMIN_LISTENADDRESS="0.0.0.0:7053",
               ORDERER_OPERATIONS_LISTENADDRESS="0.0.0.0:9443", MPBFT_SECRET_FILE="/run/mpbft/node.json",
               MPBFT_LISTEN_ADDRESS="0.0.0.0:7080")
    prefix = f"../.mpbft/native/organizations/ordererOrganizations/example.com/orderers/{hostname}"
    node["volumes"] = [
        {"type": "bind", "source": "../../fabric-source/sampleconfig/orderer.yaml", "target": "/etc/hyperledger/fabric/orderer.yaml", "read_only": True},
        {"type": "bind", "source": prefix + "/msp", "target": "/var/hyperledger/orderer/msp", "read_only": True},
        {"type": "bind", "source": prefix + "/tls", "target": "/var/hyperledger/orderer/tls", "read_only": True},
        {"type": "bind", "source": f"../.mpbft/native/shares/node{number}.json", "target": "/run/mpbft/node.json", "read_only": True},
        {"type": "volume", "source": hostname, "target": "/var/hyperledger/production/orderer"},
    ]
    node["ports"] = [{"host_ip": "127.0.0.1", "target": port, "published": str(host), "protocol": "tcp"},
                     {"host_ip": "127.0.0.1", "target": 7053, "published": str(admin), "protocol": "tcp"},
                     {"host_ip": "127.0.0.1", "target": 7080, "published": str(20500+number), "protocol": "tcp"}]
    if number <= 3:
        node["ports"].append({"host_ip": "127.0.0.1", "target": 9443, "published": str(9441+number*2), "protocol": "tcp"})
    config["services"][hostname] = node
    config["volumes"][hostname] = {"name": "fabric-trace_" + hostname}

for count, name in ((16, "compose-mpbft.json"),):
    config = copy.deepcopy(base)
    for number in range(1, count+1):
        orderer(config, number)
    output = network / "compose" / name
    output.write_text(json.dumps(config, indent=2) + "\n", encoding="utf-8")
    print(f"Prepared {name}: {count} orderers, 10 existing peers; no containers changed.")
