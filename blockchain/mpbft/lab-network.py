"""Generate an isolated sixteen-orderer acceptance network (no existing services)."""
from pathlib import Path
import json

network = Path(__file__).resolve().parent.parent / "network"
lab = network / ".mpbft" / "lab"
if not (lab / "genesis.block").exists():
    raise SystemExit("Prepare lab identities, shares, and genesis.block first.")

services, volumes = {}, {}
for i in range(1, 17):
    hostname = "orderer.example.com" if i == 1 else f"orderer{i}.example.com"
    service = f"orderer{i}"
    volume = f"orderer{i}-data"
    volumes[volume] = {}
    tls = "/var/hyperledger/orderer/tls"
    env = {
        "FABRIC_LOGGING_SPEC": "INFO:orderer.consensus.mpbft=debug",
        "ORDERER_GENERAL_LISTENADDRESS": "0.0.0.0",
        "ORDERER_GENERAL_LISTENPORT": "7050",
        "ORDERER_GENERAL_LOCALMSPID": "OrdererMSP",
        "ORDERER_GENERAL_LOCALMSPDIR": "/var/hyperledger/orderer/msp",
        "ORDERER_GENERAL_TLS_ENABLED": "true",
        "ORDERER_GENERAL_TLS_PRIVATEKEY": f"{tls}/server.key",
        "ORDERER_GENERAL_TLS_CERTIFICATE": f"{tls}/server.crt",
        "ORDERER_GENERAL_TLS_ROOTCAS": f"[{tls}/ca.crt]",
        "ORDERER_GENERAL_CLUSTER_CLIENTCERTIFICATE": f"{tls}/server.crt",
        "ORDERER_GENERAL_CLUSTER_CLIENTPRIVATEKEY": f"{tls}/server.key",
        "ORDERER_GENERAL_CLUSTER_ROOTCAS": f"[{tls}/ca.crt]",
        "ORDERER_GENERAL_BOOTSTRAPMETHOD": "none",
        "ORDERER_CHANNELPARTICIPATION_ENABLED": "true",
        "ORDERER_ADMIN_TLS_ENABLED": "true",
        "ORDERER_ADMIN_TLS_CERTIFICATE": f"{tls}/server.crt",
        "ORDERER_ADMIN_TLS_PRIVATEKEY": f"{tls}/server.key",
        "ORDERER_ADMIN_TLS_ROOTCAS": f"[{tls}/ca.crt]",
        "ORDERER_ADMIN_TLS_CLIENTROOTCAS": f"[{tls}/ca.crt]",
        "ORDERER_ADMIN_LISTENADDRESS": "0.0.0.0:7053",
        "ORDERER_OPERATIONS_LISTENADDRESS": "0.0.0.0:9443",
        "MPBFT_SECRET_FILE": "/run/mpbft/node.json",
        "MPBFT_LISTEN_ADDRESS": "0.0.0.0:7080",
    }
    identity = f"./organizations/ordererOrganizations/example.com/orderers/{hostname}"
    services[service] = {
        "image": "fabric-trace-orderer:mpbft-v1",
        "container_name": f"mpbft-lab-orderer{i}",
        "environment": env,
        "command": "orderer",
        "volumes": [
            "../../../fabric-source/sampleconfig/orderer.yaml:/etc/hyperledger/fabric/orderer.yaml:ro",
            f"{identity}/msp:/var/hyperledger/orderer/msp:ro",
            f"{identity}/tls:/var/hyperledger/orderer/tls:ro",
            f"./shares/node{i}.json:/run/mpbft/node.json:ro",
            f"{volume}:/var/hyperledger/production/orderer",
        ],
        "ports": [f"127.0.0.1:{27000+i}:7050", f"127.0.0.1:{28000+i}:7053", f"127.0.0.1:{29000+i}:7080"],
        "networks": {"lab": {"aliases": [hostname]}},
    }

volumes["peer-data"] = {}
services["peer"] = {
    "image": "hyperledger/fabric-peer:2.5.16",
    "container_name": "mpbft-lab-peer",
    "environment": {
        "FABRIC_CFG_PATH": "/etc/hyperledger/peercfg",
        "FABRIC_LOGGING_SPEC": "INFO",
        "CORE_PEER_ID": "mpbft-lab-peer",
        "CORE_PEER_ADDRESS": "peer0.org1.example.com:7051",
        "CORE_PEER_LISTENADDRESS": "0.0.0.0:7051",
        "CORE_PEER_LOCALMSPID": "Org1MSP",
        "CORE_PEER_MSPCONFIGPATH": "/etc/hyperledger/fabric/msp",
        "CORE_PEER_TLS_ENABLED": "true",
        "CORE_PEER_TLS_CERT_FILE": "/etc/hyperledger/fabric/tls/server.crt",
        "CORE_PEER_TLS_KEY_FILE": "/etc/hyperledger/fabric/tls/server.key",
        "CORE_PEER_TLS_ROOTCERT_FILE": "/etc/hyperledger/fabric/tls/ca.crt",
        "CORE_PEER_GOSSIP_EXTERNALENDPOINT": "peer0.org1.example.com:7051",
        "CORE_PEER_GOSSIP_BOOTSTRAP": "peer0.org1.example.com:7051",
        "CORE_PEER_GOSSIP_USELEADERELECTION": "false",
        "CORE_PEER_GOSSIP_ORGLEADER": "true",
        "CORE_OPERATIONS_LISTENADDRESS": "0.0.0.0:9443",
    },
    "command": "peer node start",
    "volumes": [
        "../../compose/docker/peercfg:/etc/hyperledger/peercfg:ro",
        "../../organizations/peerOrganizations/org1.example.com/peers/peer0.org1.example.com:/etc/hyperledger/fabric:ro",
        "peer-data:/var/hyperledger/production",
    ],
    "ports": ["127.0.0.1:27051:7051"],
    "networks": {"lab": {"aliases": ["peer0.org1.example.com"]}},
}
compose = {"name": "fabric-trace-mpbft-lab", "services": services,
           "volumes": volumes, "networks": {"lab": {"name": "fabric_mpbft_lab"}}}
target = lab / "compose.json"
target.write_text(json.dumps(compose, indent=2) + "\n", encoding="utf-8")
print(f"Prepared {len(services)} isolated services: {target}")
