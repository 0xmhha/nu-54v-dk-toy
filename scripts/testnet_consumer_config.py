#!/usr/bin/env python3
"""Write the consumer settings of a contract deployment from its deployment record, reading the chain only.

The deployment record (products/p06-stablenet-contracts/deployments/<chainId>-v2.json) is the one source of the
addresses. This script turns it into what the indexer (P07), the store server (P05) and the phone app (P02) are
configured with. What only the chain knows (runtime code hash, the hash of the deployment block, the asset of each
payment contract, token names, symbols and decimals) is read with eth_chainId, eth_getBlockByNumber, eth_getCode and
eth_call. The script sends no transaction and needs no key.

Chain outputs (no merchant data; committed under deployments/consumers/<record stem>/):
  deployment-profiles.json  P07_CHAINVIEW_PROFILES and P05_SETTLEMENT_DEPLOYMENT_PROFILES: SettlementV2 (version 2)
                            and every OrderEscrow (version 3); P05 picks the one of each target's stream
  network-list.json         unsigned body for `opsctl network-list sign --in` (P05_NETWORK_LIST_FILE once signed)
  app-order-payment.json    candidates for approvedOrderPayment (products/p02-user-app customerEntranceDeployment.ts)

Merchant outputs (only with --merchants; never written into the committed folder):
  settlement-targets.json   P05_SETTLEMENT_TARGETS
  commerce-profiles.json    P05_COMMERCE_PROFILES

Identifiers are derived, so a second run over the same record and chain writes the same bytes:
  streamId / generationId   UUIDv5 of "<chainId>:<contract>:stream" / ":generation:<deployment block>"
  manifestSha256            SHA-256 of the compact sorted JSON of {chainId, label, address, deployTx, block, abiSha256}
  abiSha256                 the contract's entry in packages/contracts-abi/abi/manifest.json

Usage:
  python3 -B scripts/testnet_consumer_config.py                      write the chain outputs of 8283-v2.json
  python3 -B scripts/testnet_consumer_config.py --check              fail if the committed outputs differ
  python3 -B scripts/testnet_consumer_config.py --merchants scripts/testnet_consumer_merchants.TEST-ONLY.json \\
      --merchant-out "$TMPDIR/consumers"                             also write the merchant outputs there
Options: --record <file>, --rpc <StableNet RPC>, --source-rpc <source chain RPC>, --out <folder>,
  --list-sequence N, --list-issued-at <unix>, --list-days N (network list; defaults are derived from the chain).
Test: python3 -B scripts/test_testnet_consumer_config.py (offline).
"""

from __future__ import annotations

import argparse
import hashlib
import json
import sys
import tomllib
import urllib.request
import uuid
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
CONTRACTS = ROOT / "products/p06-stablenet-contracts"
DEFAULT_RECORD = CONTRACTS / "deployments/8283-v2.json"
ABI_MANIFEST = ROOT / "packages/contracts-abi/abi/manifest.json"
# Fixed namespace of every derived stream and generation identifier. Changing it renames every stream.
NAMESPACE = uuid.UUID("6f1d3b8e-54a0-5c1e-9a64-6e7535342d76")
DEFAULT_SOURCE_RPC = "https://ethereum-sepolia-rpc.publicnode.com"
# Token labels of the network list and of P05 (the store's screens); the chain gives name, symbol and decimals.
DOLLAR = {"name": "NU54 Test USD", "symbol": "tUSDC", "label": "TestUSDC", "decimals": 6}
TOKEN_CONTRACTS = ("TestUSDC3009", "TestToken3009", "TestKRW3009")
# Payment contracts the consumers read: record label prefix -> (ABI manifest name, P07 decoder version).
PAYMENT = {"SettlementV2": ("SettlementV2", 2), "OrderEscrow": ("OrderEscrow", 3)}
# Payment contract ABI SHA-256 digests supported by all three consumers (P07 indexer, P05 backoffice,
# and protocol TS / P02 app). Kept in parity by products/p10-platform/harness/test_abi_manifest_parity.py.
KNOWN_CONSUMER_ABI_HASHES: dict[str, frozenset[str]] = {
    "SettlementV2": frozenset({"c1d469235afb4c231347d070e3c501b5d9cd5a5193477cf69d623a2f0dbe4dca"}),
    "OrderEscrow": frozenset({"59373002ebf06dcdaa3ab586f32b818d6025cd9d026871ec476824769b2f144b"}),
}
SELECTOR = {"asset": "0x38d52e0f", "name": "0x06fdde03", "symbol": "0x95d89b41", "decimals": "0x313ce567"}


# --- Keccak-256 (Ethereum's, not SHA3-256): the runtime code hash. The standard library has only SHA3. ---

_ROUND = [0x0000000000000001, 0x0000000000008082, 0x800000000000808A, 0x8000000080008000, 0x000000000000808B,
          0x0000000080000001, 0x8000000080008081, 0x8000000000008009, 0x000000000000008A, 0x0000000000000088,
          0x0000000080008009, 0x000000008000000A, 0x000000008000808B, 0x800000000000008B, 0x8000000000008089,
          0x8000000000008003, 0x8000000000008002, 0x8000000000000080, 0x000000000000800A, 0x800000008000000A,
          0x8000000080008081, 0x8000000000008080, 0x0000000080000001, 0x8000000080008008]
_ROT = [[0, 36, 3, 41, 18], [1, 44, 10, 45, 2], [62, 6, 43, 15, 61], [28, 55, 25, 21, 56], [27, 20, 39, 8, 14]]
_MASK = (1 << 64) - 1


def _rotl(value: int, shift: int) -> int:
    return ((value << shift) | (value >> (64 - shift))) & _MASK if shift else value


def _permute(state: list[list[int]]) -> None:
    for constant in _ROUND:
        column = [state[x][0] ^ state[x][1] ^ state[x][2] ^ state[x][3] ^ state[x][4] for x in range(5)]
        for x in range(5):
            mix = column[(x - 1) % 5] ^ _rotl(column[(x + 1) % 5], 1)
            for y in range(5):
                state[x][y] ^= mix
        moved = [[0] * 5 for _ in range(5)]
        for x in range(5):
            for y in range(5):
                moved[y][(2 * x + 3 * y) % 5] = _rotl(state[x][y], _ROT[x][y])
        for x in range(5):
            for y in range(5):
                state[x][y] = moved[x][y] ^ (~moved[(x + 1) % 5][y] & moved[(x + 2) % 5][y])
        state[0][0] ^= constant


def keccak256(data: bytes) -> bytes:
    rate = 136
    padded = bytearray(data) + b"\x01" + bytes((-len(data) - 1) % rate)
    padded[-1] |= 0x80
    state = [[0] * 5 for _ in range(5)]
    for start in range(0, len(padded), rate):
        block = padded[start:start + rate]
        for i in range(rate // 8):
            state[i % 5][i // 5] ^= int.from_bytes(block[8 * i:8 * i + 8], "little")
        _permute(state)
    out = b"".join(state[i % 5][i // 5].to_bytes(8, "little") for i in range(rate // 8))
    return out[:32]


# --- Read-only JSON-RPC ---

READ_METHODS = {"eth_chainId", "eth_getBlockByNumber", "eth_getCode", "eth_call"}


class Rpc:
    """JSON-RPC over HTTPS that refuses every method that is not a read."""

    def __init__(self, url: str):
        self.url = url
        self.ids = 0

    def __call__(self, method: str, params: list):
        if method not in READ_METHODS:
            raise ValueError(f"{method} is not a read; this script sends nothing")
        self.ids += 1
        body = json.dumps({"jsonrpc": "2.0", "id": self.ids, "method": method, "params": params}).encode()
        request = urllib.request.Request(self.url, body, {"content-type": "application/json", "user-agent": "nu54-config"})
        with urllib.request.urlopen(request, timeout=30) as response:
            answer = json.load(response)
        if "error" in answer:
            raise RuntimeError(f"{method}: {answer['error']}")
        return answer["result"]


def chain_id(rpc) -> int:
    return int(rpc("eth_chainId", []), 16)


def block(rpc, height: int) -> dict:
    found = rpc("eth_getBlockByNumber", [hex(height), False])
    if not found or int(found["number"], 16) != height:
        raise RuntimeError(f"block {height} is missing")
    return found


# Code, assets and token texts are read at the latest block: the public StableNet node keeps state for about an hour
# only (2026-12-02: code at 1,000 blocks back answered, at 5,000 "missing trie node"). The contracts have no upgrade
# path, so the latest code is the deployed code. P07 itself checks the code at the deployment block and therefore
# needs a node that still has that state (see products/p07-indexer/README.md).

def code_hash(rpc, address: str) -> str:
    code = bytes.fromhex(rpc("eth_getCode", [address, "latest"]).removeprefix("0x"))
    if not code:
        raise RuntimeError(f"{address} has no code")
    return "0x" + keccak256(code).hex()


def call(rpc, address: str, what: str) -> bytes:
    return bytes.fromhex(rpc("eth_call", [{"to": address, "data": SELECTOR[what]}, "latest"]).removeprefix("0x"))


def word_address(raw: bytes) -> str:
    if len(raw) != 32 or any(raw[:12]):
        raise RuntimeError("the contract did not answer an address")
    return "0x" + raw[12:].hex()


def word_text(raw: bytes) -> str:
    if len(raw) < 64:
        raise RuntimeError("the token did not answer a string")
    size = int.from_bytes(raw[32:64], "big")
    return raw[64:64 + size].decode()


def token(rpc, address: str) -> dict:
    decimals = int.from_bytes(call(rpc, address, "decimals"), "big")
    return {"address": address.lower(), "name": word_text(call(rpc, address, "name")),
            "symbol": word_text(call(rpc, address, "symbol")), "decimals": decimals}


# --- Building the outputs ---

def abi_hashes() -> dict[str, str]:
    return {name: entry["sha256"] for name, entry in json.loads(ABI_MANIFEST.read_text())["abis"].items()}


def verify_consumer_abi_hashes(
    record: dict,
    hashes: dict[str, str],
    known: dict[str, frozenset[str]] = KNOWN_CONSUMER_ABI_HASHES,
) -> None:
    """Fail closed if any payment contract in record has a missing or unrecognized ABI SHA-256."""
    for label in record["contracts"]:
        kind = payment_kind(label)
        if not kind:
            continue
        name, _ = kind
        digest = hashes.get(name)
        allowed = known.get(name, frozenset())
        if not isinstance(digest, str) or digest not in allowed:
            expected = ", ".join(sorted(allowed)) or "<none>"
            raise ValueError(
                f"{label}: unknown {name} ABI sha256 {digest!r} "
                f"(known consumer hashes: {expected}; update P07, P05, and protocol TS before rollover)"
            )


def default_rpc() -> str:
    return tomllib.loads((CONTRACTS / "foundry.toml").read_text())["rpc_endpoints"]["stablenet_testnet"]


def payment_kind(label: str):
    return PAYMENT.get(label.split(" ")[0])


def manifest_digest(chain: int, label: str, entry: dict, abi: str) -> str:
    body = {"chainId": chain, "label": label, "address": entry["address"].lower(), "deployTx": entry["deployTx"].lower(),
            "block": entry["block"], "abiSha256": abi}
    return hashlib.sha256(json.dumps(body, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


def profiles(record: dict, rpc, hashes: dict[str, str]) -> list[dict]:
    """One chainview profile per payment contract, in record order. Field order is deployment.Profile's."""
    chain = record["chainId"]
    out = []
    for label, entry in record["contracts"].items():
        kind = payment_kind(label)
        if not kind:
            continue
        name, version = kind
        address, height = entry["address"].lower(), entry["block"]
        asset = word_address(call(rpc, address, "asset"))
        decimals = int.from_bytes(call(rpc, asset, "decimals"), "big")
        stream = uuid.uuid5(NAMESPACE, f"{chain}:{address}:stream")
        generation = uuid.uuid5(NAMESPACE, f"{chain}:{address}:generation:{height}")
        out.append({"streamId": str(stream), "generationId": str(generation), "version": version, "chainId": chain,
                    "contract": address, "asset": asset, "assetDecimals": decimals, "abiSha256": hashes[name],
                    "manifestSha256": manifest_digest(chain, label, entry, hashes[name]),
                    "codeHash": code_hash(rpc, address), "startHeight": height,
                    "startHash": block(rpc, height)["hash"].lower(), "label": label})
    return out


def without_labels(items: list[dict]) -> list[dict]:
    return [{key: value for key, value in item.items() if key != "label"} for item in items]


def token_rows(contracts: dict, rpc) -> list[dict]:
    rows = []
    for label, entry in contracts.items():
        if label.split(" ")[0] in TOKEN_CONTRACTS:
            found = token(rpc, entry["address"])
            rows.append({"address": found["address"], "symbol": found["symbol"], "name": found["name"],
                         "decimals": found["decimals"]})
    return rows


def network_list(record: dict, rpc, rpc_url: str, source_rpc, source_url: str | None, args) -> dict:
    newest = max(entry["block"] for entry in record["contracts"].values())
    issued = args.list_issued_at or int(block(rpc, newest)["timestamp"], 16)
    rows = [{"chainId": record["chainId"], "name": record["network"], "rpc": rpc_url,
             "tokens": token_rows(record["contracts"], rpc)}]
    source = record.get("sourceChain")
    if source and source_rpc:
        rows.append({"chainId": source["chainId"], "name": source["network"], "rpc": source_url,
                     "tokens": token_rows(source["contracts"], source_rpc)})
    return {"v": 1, "issuedAt": issued, "expiresAt": issued + args.list_days * 86400, "sequence": args.list_sequence,
            "networks": rows}


def token_setting(asset: dict) -> dict | None:
    """The P05 `token` of a branch: absent for the dollar token, else the chain's name and symbol."""
    if (asset["name"], asset["symbol"], asset["decimals"]) == (DOLLAR["name"], DOLLAR["symbol"], DOLLAR["decimals"]):
        return None
    setting = {"name": asset["name"], "symbol": asset["symbol"], "label": asset["symbol"], "decimals": asset["decimals"]}
    if asset["decimals"] > 8:
        setting["boardDecimals"] = 2
    return setting


def app_pins(record: dict, found: list[dict], rpc, rpc_url: str) -> dict:
    """approvedOrderPayment candidates: one per OrderEscrow. Choosing one is the release owner's decision."""
    pins = {}
    for item in found:
        if item["version"] != 3:
            continue
        asset = token(rpc, item["asset"])
        pin = {"chain": record["chainId"], "contract": item["contract"], "asset": item["asset"]}
        setting = token_setting(asset)
        if setting:
            pin["token"] = setting
        pin["rpc"] = rpc_url
        pins[item["label"]] = pin
    return pins


def merchant_outputs(record: dict, found: list[dict], rpc, merchants: dict) -> tuple[dict, dict]:
    by_label = {item["label"]: item for item in found}
    sponsor = record["contracts"].get("GasSponsor", {}).get("address")
    targets, commerce = {}, {}
    for branch, wanted in merchants["branches"].items():
        item = by_label.get(wanted["contract"])
        if not item:
            raise ValueError(f"branch {branch}: {wanted['contract']} is not a payment contract of the record")
        escrow = item["version"] == 3
        setting = token_setting(token(rpc, item["asset"]))
        if setting and not escrow:
            raise ValueError(f"branch {branch}: only an OrderEscrow branch may pay in another token")
        target = {"streamId": item["streamId"], "manifestSha256": item["manifestSha256"], "contract": item["contract"],
                  "codeHash": item["codeHash"], "asset": item["asset"]}
        if escrow:  # an escrow branch refunds through the contract, so it has no refund signer
            target["abiSha256"] = item["abiSha256"]
            if wanted.get("gasSponsor", True) and sponsor:
                target["gasSponsor"] = sponsor.lower()
        elif not wanted.get("refundSigner") or not wanted.get("refundKeyVersion"):
            raise ValueError(f"branch {branch}: a SettlementV2 branch needs refundSigner and refundKeyVersion")
        else:
            target["refundSigner"], target["refundKeyVersion"] = wanted["refundSigner"].lower(), wanted["refundKeyVersion"]
        if wanted.get("walletSendsPerDay"):
            target["walletSendsPerDay"] = wanted["walletSendsPerDay"]
        if setting:
            target["token"] = setting
        targets[branch] = target
        profile = {"chainId": record["chainId"], "contract": item["contract"], "asset": item["asset"],
                   "beneficiary": wanted["beneficiary"].lower(), "signer": wanted["signer"].lower(),
                   "merchantId": wanted["merchantId"].lower().removeprefix("0x"), "keyVersion": wanted.get("keyVersion", 1),
                   "beneficiaryVersion": wanted.get("beneficiaryVersion", 1)}
        if escrow:
            profile["abiSha256"] = item["abiSha256"]
        if setting:
            profile["token"] = setting
        commerce[branch] = profile
    return targets, commerce


def render(
    record: dict,
    rpc,
    rpc_url: str,
    source_rpc,
    source_url,
    args,
    hashes=None,
    verify_abi: bool | None = None,
) -> tuple[dict[str, str], list[dict]]:
    if chain_id(rpc) != record["chainId"]:
        raise RuntimeError(f"the RPC is not chain {record['chainId']}")
    source = record.get("sourceChain")
    if source_rpc and source and chain_id(source_rpc) != source["chainId"]:
        raise RuntimeError(f"the source RPC is not chain {source['chainId']}")
    resolved_hashes = abi_hashes() if hashes is None else hashes
    if (hashes is None) if verify_abi is None else verify_abi:
        verify_consumer_abi_hashes(record, resolved_hashes)
    found = profiles(record, rpc, resolved_hashes)
    text = lambda value: json.dumps(value, indent=2) + "\n"
    return {"deployment-profiles.json": text(without_labels(found)),
            "network-list.json": text(network_list(record, rpc, rpc_url, source_rpc, source_url, args)),
            "app-order-payment.json": text(app_pins(record, found, rpc, rpc_url))}, found


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n", 1)[0])
    parser.add_argument("--record", type=Path, default=DEFAULT_RECORD)
    parser.add_argument("--rpc")
    parser.add_argument("--source-rpc", default=DEFAULT_SOURCE_RPC, help="'' leaves the source chain out of the list")
    parser.add_argument("--out", type=Path)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--merchants", type=Path)
    parser.add_argument("--merchant-out", type=Path)
    parser.add_argument("--list-sequence", type=int, default=1)
    parser.add_argument("--list-issued-at", type=int)
    parser.add_argument("--list-days", type=int, default=365)
    args = parser.parse_args(argv)
    record = json.loads(args.record.read_text())
    out = args.out or args.record.parent / "consumers" / args.record.stem
    rpc_url = args.rpc or record.get("rpc") or default_rpc()
    source_url = args.source_rpc or None
    files, found = render(record, Rpc(rpc_url), rpc_url, Rpc(source_url) if source_url else None, source_url, args)
    if args.check:
        stale = [name for name, content in files.items()
                 if not (out / name).exists() or (out / name).read_text() != content]
        if stale:
            print("stale consumer settings (run scripts/testnet_consumer_config.py):", *stale, sep="\n  ")
            return 1
        print(f"checked {len(files)} files in {out}")
    else:
        out.mkdir(parents=True, exist_ok=True)
        for name, content in files.items():
            (out / name).write_text(content)
        print(f"wrote {len(files)} files to {out}")
    if args.merchants:
        if not args.merchant_out or args.merchant_out.resolve().is_relative_to((args.record.parent / "consumers").resolve()):
            parser.error("--merchants needs --merchant-out outside the committed consumers folder")
        merchants = json.loads(args.merchants.read_text())
        if merchants.get("testOnly"):
            print("warning: the merchant file is marked testOnly; its accounts are shared test keys, not a store's")
        targets, commerce = merchant_outputs(record, found, Rpc(rpc_url), merchants)
        args.merchant_out.mkdir(parents=True, exist_ok=True)
        (args.merchant_out / "settlement-targets.json").write_text(json.dumps(targets, indent=2) + "\n")
        (args.merchant_out / "commerce-profiles.json").write_text(json.dumps(commerce, indent=2) + "\n")
        print(f"wrote the settings of {len(targets)} branches to {args.merchant_out}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
