#!/bin/sh
set -eu
ipfs config --json AutoConf.Enabled false
ipfs config Routing.Type dht
# Private peers discover each other on this Docker network. Public bootstraps
# must not be used by a private swarm.
ipfs bootstrap rm --all
ipfs config --json Discovery.MDNS.Enabled true
# The public "server" profile filters RFC1918 addresses. This swarm deliberately
# uses Docker private addresses, protected by its shared private-network key.
ipfs config --json Swarm.AddrFilters '[]'
ipfs config --json Addresses.NoAnnounce '[]'
ipfs config Addresses.API /ip4/0.0.0.0/tcp/5001
ipfs config Addresses.Gateway /ip4/0.0.0.0/tcp/8080
ipfs config --json Addresses.Swarm '["/ip4/0.0.0.0/tcp/4001"]'
ipfs config --json AutoTLS.Enabled false
