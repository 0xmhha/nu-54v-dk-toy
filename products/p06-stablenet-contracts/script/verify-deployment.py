#!/usr/bin/env python3
"""Check a deployment of the payment, order, gas and top-up contracts against its record, read-only.

For every contract of the record it compares the runtime code on the chain with this checkout's build (immutable
slots masked on both sides), then reads the seats back and compares them with the record's roles, checks that no
seat change is nominated or waiting, that the gas sponsor's setup has ended, and that each escrow is the one the
sponsor serves. It sends nothing and needs no key: `cast` and an RPC endpoint only.

The record is the draft deployments/<chainId>.json the deployment run fills (script/anvil-rehearsal.sh writes the
same shape): "roles" maps the keystore names (deploy-stablenet, v2-governor-stablenet, ...) to addresses, and
"contracts" maps labels ("SettlementV2", "OrderEscrow tUSDC", ...) to {"address", "block"}; "sourceChain" holds the
deposit contract of the top-up pair.

Usage:
  script/verify-deployment.py --record <record.json> --rpc-url <StableNet RPC> [--source-rpc-url <source RPC>]
      [--out out]
Run `make build` (or contract_forge.py p06 build) first, from the commit that was deployed. Exits 1 on any failure.
"""

import argparse
import json
from pathlib import Path
import subprocess
import sys

ZERO = "0x" + "00" * 20
FAILED = []


def cast(*args):
    return subprocess.run(["cast", *args], check=True, capture_output=True, text=True).stdout.strip()


def call(rpc, to, signature, *args):
    return cast("call", to, signature, *args, "--rpc-url", rpc).split(" ")[0].strip()


def check(what, ok, detail=""):
    print(f"[{'PASS' if ok else 'FAIL'}] {what}{'  ' + detail if detail else ''}")
    if not ok:
        FAILED.append(what)


def same(a, b):
    return str(a).lower() == str(b).lower()


def artifact(out, name):
    return json.loads((out / f"{name}.sol" / f"{name}.json").read_text())


def masked(code, references):
    raw = bytearray(bytes.fromhex(code.removeprefix("0x")))
    for spans in references.values():
        for span in spans:
            raw[span["start"]:span["start"] + span["length"]] = bytes(span["length"])
    return bytes(raw)


def code_matches(rpc, out, label, address):
    name = label.split(" ")[0]
    built = artifact(out, name)["deployedBytecode"]
    references = built.get("immutableReferences", {})
    chain = cast("code", address, "--rpc-url", rpc)
    ok = masked(chain, references) == masked(built["object"], references)
    check(f"{label}: runtime code equals the build (immutables masked)", ok,
          f"keccak {cast('keccak', chain)}" if ok else "")


def waiting_changes(rpc, address, block, scheduled="ChangeScheduled", ended=("ChangeApplied", "ChangeCancelled")):
    """Changes scheduled since deployment that were neither applied nor cancelled and have not lapsed."""
    def logs(event):
        topic = cast("keccak", event)
        return json.loads(cast("logs", "--from-block", str(block), "--address", address, topic, "--rpc-url", rpc,
                               "--json"))
    sigs = {"ChangeScheduled": "ChangeScheduled(bytes32,bytes32,bytes32,bytes,uint64,uint64)",
            "ChangeApplied": "ChangeApplied(bytes32)", "ChangeCancelled": "ChangeCancelled(bytes32,address)"}
    closed = {log["topics"][1] for e in ended for log in logs(sigs[e])}
    now = int(cast("block", "latest", "--field", "timestamp", "--rpc-url", rpc))
    # The data is (bytes arguments, uint64 readyAt, uint64 lapsesAt): the third word is lapsesAt.
    return {log["topics"][1] for log in logs(sigs[scheduled])
            if log["topics"][1] not in closed and int(log["data"][2 + 128:2 + 192], 16) >= now}


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--record", type=Path, required=True)
    parser.add_argument("--rpc-url", required=True)
    parser.add_argument("--source-rpc-url")
    parser.add_argument("--out", type=Path, default=Path(__file__).resolve().parents[1] / "out")
    a = parser.parse_args()
    record = json.loads(a.record.read_text())
    roles, contracts = record["roles"], record["contracts"]
    rpc = a.rpc_url

    check("chain id 8283", cast("chain-id", "--rpc-url", rpc) == "8283")
    for label, entry in contracts.items():
        code_matches(rpc, a.out, label, entry["address"])
    at = {label: entry["address"] for label, entry in contracts.items()}
    deployer = roles["deploy-stablenet"]

    for label, owner in (("TestUSDC3009", "usdc-owner-stablenet"), ("TestToken3009 tUSDT", "usdt-owner-stablenet"),
                         ("TestToken3009 tKRWC", "krwc-owner-stablenet"), ("TestKRW3009", "krw-owner-stablenet")):
        if label in at:
            check(f"{label}: owner is {owner}", same(call(rpc, at[label], "owner()(address)"), roles[owner]))

    if "SettlementV2" in at:
        v2 = at["SettlementV2"]
        check("SettlementV2: governor", same(call(rpc, v2, "governor()(address)"), roles["v2-governor-stablenet"]))
        check("SettlementV2: no governor nominated", same(call(rpc, v2, "pendingGovernor()(address)"), ZERO))
        check("SettlementV2: asset is tUSDC", same(call(rpc, v2, "asset()(address)"), at["TestUSDC3009"]))
        check("SettlementV2: direct payments off", call(rpc, v2, "directEnabled()(bool)") == "false")
        check("SettlementV2: no change waiting", not waiting_changes(rpc, v2, contracts["SettlementV2"]["block"]))

    escrows = [label for label in at if label.startswith("OrderEscrow")]
    for label in escrows:
        e = at[label]
        check(f"{label}: governor", same(call(rpc, e, "governor()(address)"), roles["escrow-governor-stablenet"]))
        check(f"{label}: arbiter", same(call(rpc, e, "arbiter()(address)"), roles["escrow-arbiter-stablenet"]))
        check(f"{label}: no governor nominated", same(call(rpc, e, "pendingGovernor()(address)"), ZERO))
        token = at["TestUSDC3009"] if label.endswith("tUSDC") else at.get("TestKRW3009")
        check(f"{label}: asset", same(call(rpc, e, "asset()(address)"), token))
        check(f"{label}: no change waiting", not waiting_changes(rpc, e, contracts[label]["block"]))
    if "OrderEscrow tUSDC" in at:
        check("tUSDC trusts the tUSDC escrow as a sender",
              call(rpc, at["TestUSDC3009"], "trustedSender(address)(bool)", at["OrderEscrow tUSDC"]) == "true")

    if "GasSponsor" in at:
        s = at["GasSponsor"]
        check("GasSponsor: owner", same(call(rpc, s, "owner()(address)"), roles["sponsor-owner-stablenet"]))
        check("GasSponsor: no owner nominated", same(call(rpc, s, "pendingOwner()(address)"), ZERO))
        check("GasSponsor: setup closed", call(rpc, s, "setupOpen()(bool)") == "false")
        check("GasSponsor: sponsor-stablenet relays",
              call(rpc, s, "relays(address)(bool)", roles["sponsor-stablenet"]) == "true")
        for seat in ("deploy-stablenet", "sponsor-owner-stablenet"):
            check(f"GasSponsor: {seat} does not relay", call(rpc, s, "relays(address)(bool)", roles[seat]) == "false")
        selectors = artifact(a.out, "OrderEscrow")["methodIdentifiers"]
        lock = "0x" + next(v for k, v in selectors.items() if k.startswith("lock("))
        resolve = "0x" + selectors["resolve(bytes32,bytes32,bool)"]
        for label in escrows:
            kind = call(rpc, s, "actions(address,bytes4)(uint8)", at[label], lock)
            check(f"GasSponsor: {label} lock is a signed action", kind == "1", f"kind {kind}")
            kind = call(rpc, s, "actions(address,bytes4)(uint8)", at[label], resolve)
            check(f"GasSponsor: {label} resolve is not sponsored", kind == "0", f"kind {kind}")
        check("GasSponsor: no change waiting", not waiting_changes(rpc, s, contracts["GasSponsor"]["block"]))

    def charge_keys(rpc_url, target, relay):
        for view, role in (("relay", relay), ("quoter", "charge-quoter"), ("witness", "charge-witness"),
                           ("pauser", "charge-pauser"), ("treasury", "charge-treasury")):
            check(f"{target}: {view}", same(call(rpc_url, target, f"{view}()(address)"), roles[role]))
        for i in range(3):
            check(f"{target}: signer {i}",
                  same(call(rpc_url, target, "signers(uint256)(address)", str(i)), roles[f"charge-signer-{i}"]))

    if "WonPool" in at:
        pool = at["WonPool"]
        charge_keys(rpc, pool, "sponsor-stablenet")
        check("WonPool: asset is tKRW", same(call(rpc, pool, "asset()(address)"), at.get("TestKRW3009")))
        check("WonPool: payouts not paused", call(rpc, pool, "paysPaused()(bool)") == "false")
        deposit = record.get("sourceChain", {}).get("contracts", {}).get("ChargeDeposit")
        if deposit:
            check("WonPool: the deposit contract is its origin", call(
                rpc, pool, "isOrigin(uint256,address)(bool)", str(record["sourceChain"]["chainId"]),
                deposit["address"]) == "true")
            if a.source_rpc_url:
                src = a.source_rpc_url
                code_matches(src, a.out, "ChargeDeposit", deposit["address"])
                charge_keys(src, deposit["address"], "sponsor-base")
                check("ChargeDeposit: names the pool", same(call(src, deposit["address"], "pool()(address)"), pool))
                check("ChargeDeposit: pays in tKRW", same(call(src, deposit["address"], "won()(address)"),
                                                          at.get("TestKRW3009")))

    print(f"{len(FAILED)} failed")
    sys.exit(1 if FAILED else 0)


if __name__ == "__main__":
    main()
