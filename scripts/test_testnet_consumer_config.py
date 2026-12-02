#!/usr/bin/env python3
"""Offline tests of scripts/testnet_consumer_config.py: a fake chain answers the reads, nothing goes to a network.

Usage: python3 -B scripts/test_testnet_consumer_config.py
"""

import argparse
import json
import re
import sys
import unittest
from pathlib import Path

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).resolve().parent))

import testnet_consumer_config as config  # noqa: E402

SETTLEMENT, ESCROW, KRW_ESCROW = "0x" + "a1" * 20, "0x" + "b2" * 20, "0x" + "c3" * 20
USD, KRW, SPONSOR = "0x" + "d4" * 20, "0x" + "e5" * 20, "0x" + "f6" * 20
HOLDER, PEER = "0xF62B0bF2c5e411456b4cc5bAEEad2B337D597Aa7", "0xDD6FF7beF8e96896f7a64E7eC4375B4aAE9Bdcd4"
HASHES = {"SettlementV2": "11" * 32, "OrderEscrow": "22" * 32}
UUID = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")


def entry(address, height):
    return {"address": address, "deployTx": "0x" + f"{height:064x}", "block": height}


RECORD = {"chainId": 8283, "network": "StableNet testnet", "contracts": {
    "SettlementV2": entry(SETTLEMENT, 100), "OrderEscrow tUSDC": entry(ESCROW, 101), "OrderEscrow tKRW": entry(KRW_ESCROW, 102),
    "TestUSDC3009": entry(USD, 98), "TestKRW3009": entry(KRW, 99), "GasSponsor": entry(SPONSOR, 103)}}


def word(value: int) -> str:
    return f"{value:064x}"


def text(value: str) -> str:
    raw = value.encode()
    return word(32) + word(len(raw)) + raw.ljust(32 * ((len(raw) + 31) // 32), b"\0").hex()


class FakeChain:
    """Answers the four read methods the generator uses, and records every call."""

    tokens = {USD: ("NU54 Test USD", "tUSDC", 6), KRW: ("NU54 Test KRW", "tKRW", 2)}
    assets = {SETTLEMENT: USD, ESCROW: USD, KRW_ESCROW: KRW}

    def __init__(self, chain=8283):
        self.chain, self.calls = chain, []

    def __call__(self, method, params):
        self.calls.append(method)
        if method == "eth_chainId":
            return hex(self.chain)
        if method == "eth_getBlockByNumber":
            height = int(params[0], 16)
            return {"number": params[0], "hash": "0x" + word(0xB10C00 + height), "timestamp": hex(1_800_000_000 + height)}
        if method == "eth_getCode":
            return "0x60" + params[0][2:]
        if method == "eth_call":
            to, data = params[0]["to"], params[0]["data"]
            if data == config.SELECTOR["asset"]:
                return "0x" + word(int(self.assets[to], 16))
            name, symbol, decimals = self.tokens[to]
            return "0x" + {config.SELECTOR["name"]: text(name), config.SELECTOR["symbol"]: text(symbol),
                           config.SELECTOR["decimals"]: word(decimals)}[data]
        raise AssertionError(method)


def options(**values):
    defaults = {"list_issued_at": None, "list_days": 365, "list_sequence": 1}
    return argparse.Namespace(**{**defaults, **values})


class Keccak(unittest.TestCase):
    def test_matches_known_digests(self):
        self.assertEqual(config.keccak256(b"").hex(), "c5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470")
        self.assertEqual(config.keccak256(b"abc").hex(), "4e03657aea45a94fc7d47ba826c8d667c0d1e6e33a64a036ec44f58fa12d6c45")
        # 300 bytes span three blocks of 136; the digest is cast keccak's.
        self.assertEqual(config.keccak256((bytes(range(256)) * 2)[:300]).hex(),
                         "a679e749a6af300c36e7ff2255d220864eab27b382f9cfdc5aa4d13563ba36ff")


class Reads(unittest.TestCase):
    def test_rpc_refuses_anything_but_reads(self):
        rpc = config.Rpc("https://127.0.0.1:9/")
        for method in ("eth_sendRawTransaction", "eth_sendTransaction", "eth_sign", "personal_sign"):
            with self.assertRaisesRegex(ValueError, "not a read"):
                rpc(method, [])

    def test_only_read_methods_are_used(self):
        chain = FakeChain()
        config.render(RECORD, chain, "https://rpc.example/", None, None, options(), HASHES)
        self.assertLessEqual(set(chain.calls), config.READ_METHODS)

    def test_other_chain_is_refused(self):
        with self.assertRaisesRegex(RuntimeError, "not chain 8283"):
            config.render(RECORD, FakeChain(1), "https://rpc.example/", None, None, options(), HASHES)


class Profiles(unittest.TestCase):
    def setUp(self):
        self.files, self.found = config.render(RECORD, FakeChain(), "https://rpc.example/", None, None, options(), HASHES)
        self.profiles = json.loads(self.files["deployment-profiles.json"])

    def test_one_profile_per_payment_contract(self):
        self.assertEqual([(p["contract"], p["version"], p["asset"], p["assetDecimals"]) for p in self.profiles],
                         [(SETTLEMENT, 2, USD, 6), (ESCROW, 3, USD, 6), (KRW_ESCROW, 3, KRW, 2)])
        for profile, height in zip(self.profiles, (100, 101, 102)):
            self.assertEqual(profile["startHeight"], height)
            self.assertEqual(profile["startHash"], "0x" + word(0xB10C00 + height))
            self.assertEqual(profile["codeHash"], "0x" + config.keccak256(bytes.fromhex("60" + profile["contract"][2:])).hex())
            self.assertRegex(profile["streamId"], UUID)
            self.assertRegex(profile["generationId"], UUID)
            self.assertRegex(profile["manifestSha256"], r"^[0-9a-f]{64}$")

    def test_fields_are_the_indexer_profile(self):
        fields = ["streamId", "generationId", "version", "chainId", "contract", "asset", "assetDecimals", "abiSha256",
                  "manifestSha256", "codeHash", "startHeight", "startHash"]
        for profile in self.profiles:
            self.assertEqual(list(profile), fields)
        self.assertEqual([p["abiSha256"] for p in self.profiles], [HASHES["SettlementV2"]] + [HASHES["OrderEscrow"]] * 2)

    def test_same_record_same_bytes(self):
        again, _ = config.render(RECORD, FakeChain(), "https://rpc.example/", None, None, options(), HASHES)
        self.assertEqual(again, self.files)

    def test_a_redeployed_contract_is_a_new_stream(self):
        moved = json.loads(json.dumps(RECORD))
        moved["contracts"]["OrderEscrow tUSDC"] = entry("0x" + "99" * 20, 200)
        FakeChain.assets["0x" + "99" * 20] = USD
        files, _ = config.render(moved, FakeChain(), "https://rpc.example/", None, None, options(), HASHES)
        new = json.loads(files["deployment-profiles.json"])
        self.assertNotEqual(new[1]["streamId"], self.profiles[1]["streamId"])
        self.assertNotEqual(new[1]["manifestSha256"], self.profiles[1]["manifestSha256"])
        self.assertEqual(new[0], self.profiles[0])

    def test_network_list_and_app_pins(self):
        listed = json.loads(self.files["network-list.json"])
        self.assertEqual((listed["v"], listed["sequence"], listed["issuedAt"]), (1, 1, 1_800_000_000 + 103))
        self.assertEqual(listed["expiresAt"] - listed["issuedAt"], 365 * 86400)
        self.assertEqual([t["symbol"] for t in listed["networks"][0]["tokens"]], ["tUSDC", "tKRW"])
        pins = json.loads(self.files["app-order-payment.json"])
        self.assertEqual(pins["OrderEscrow tUSDC"], {"chain": 8283, "contract": ESCROW, "asset": USD, "rpc": "https://rpc.example/"})
        self.assertEqual(pins["OrderEscrow tKRW"]["token"], {"name": "NU54 Test KRW", "symbol": "tKRW", "label": "tKRW", "decimals": 2})


class Merchants(unittest.TestCase):
    def setUp(self):
        _, self.found = config.render(RECORD, FakeChain(), "https://rpc.example/", None, None, options(), HASHES)

    def branches(self, **extra):
        base = {"merchantId": "0x" + "7e" * 32, "signer": HOLDER, "beneficiary": PEER}
        return {"branches": {"b-v2": {**base, "contract": "SettlementV2", "refundSigner": HOLDER, "refundKeyVersion": 1},
                             "b-usd": {**base, "contract": "OrderEscrow tUSDC"},
                             "b-krw": {**base, "contract": "OrderEscrow tKRW", **extra}}}

    def test_targets_and_profiles(self):
        targets, commerce = config.merchant_outputs(RECORD, self.found, FakeChain(), self.branches())
        self.assertEqual(targets["b-v2"]["refundSigner"], HOLDER.lower())
        self.assertNotIn("abiSha256", targets["b-v2"])
        self.assertNotIn("refundSigner", targets["b-usd"])
        self.assertEqual(targets["b-usd"]["gasSponsor"], SPONSOR)
        self.assertNotIn("token", targets["b-usd"])
        self.assertEqual(targets["b-krw"]["token"]["symbol"], "tKRW")
        self.assertEqual(commerce["b-krw"]["token"], targets["b-krw"]["token"])
        self.assertEqual(commerce["b-usd"]["merchantId"], "7e" * 32)
        for branch in targets:
            self.assertEqual(targets[branch]["streamId"], next(p["streamId"] for p in self.found if p["contract"] == targets[branch]["contract"]))

    def test_settlement_branch_needs_refund_signer(self):
        merchants = self.branches()
        del merchants["branches"]["b-v2"]["refundSigner"]
        with self.assertRaisesRegex(ValueError, "refundSigner"):
            config.merchant_outputs(RECORD, self.found, FakeChain(), merchants)

    def test_unknown_contract_is_refused(self):
        merchants = self.branches()
        merchants["branches"]["b-usd"]["contract"] = "GasSponsor"
        with self.assertRaisesRegex(ValueError, "not a payment contract"):
            config.merchant_outputs(RECORD, self.found, FakeChain(), merchants)

    def test_example_file_is_marked_test_only(self):
        example = json.loads((Path(__file__).parent / "testnet_consumer_merchants.TEST-ONLY.json").read_text())
        self.assertIn("TEST ONLY", example["testOnly"])
        for branch in example["branches"].values():
            self.assertEqual({branch["signer"], branch["beneficiary"]}, {HOLDER, PEER})


if __name__ == "__main__":
    unittest.main()
