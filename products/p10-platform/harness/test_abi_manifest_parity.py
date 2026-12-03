#!/usr/bin/env python3
"""Verify ABI SHA-256 parity across manifest.json, all consumers, and the config generator (H-08 §6.3).

Checks:
  1. packages/contracts-abi/abi/manifest.json entries match the actual ABI JSON file digests.
  2. P07 indexer (products/p07-indexer/internal/chainview/decode.go) v1/v2/OrderEscrow ABI hashes.
  3. P05 backoffice (products/p05-operations-backoffice/internal/settlement/quote.go) SettlementV2/OrderEscrow ABI hashes.
  4. Protocol TS / P02 app (packages/protocol/ts/src/commerce-payment.ts) SettlementV2, OrderEscrow, and derived
     namedTokenAbiSha256 hashes.
  5. Consumer config generator (scripts/testnet_consumer_config.py) KNOWN_CONSUMER_ABI_HASHES parity and
     fail-closed rejection of unknown/missing ABI hashes before writing any output files.

Usage:
    python3 -B products/p10-platform/harness/test_abi_manifest_parity.py
"""

from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import re
import sys
import tempfile
import unittest
from unittest.mock import patch

sys.dont_write_bytecode = True

ROOT = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(ROOT / "scripts"))

import testnet_consumer_config as consumer_config  # noqa: E402

ABI_DIR = ROOT / "packages/contracts-abi/abi"
ABI_MANIFEST = ABI_DIR / "manifest.json"
P07_DECODE = ROOT / "products/p07-indexer/internal/chainview/decode.go"
P05_QUOTE = ROOT / "products/p05-operations-backoffice/internal/settlement/quote.go"
PROTOCOL_PAYMENT = ROOT / "packages/protocol/ts/src/commerce-payment.ts"

SHA256_RE = re.compile(r"^[0-9a-f]{64}$")
NAMED_TOKEN_DOMAIN = "NU54 named payment token\n"


def load_manifest_hashes() -> dict[str, str]:
    raw = json.loads(ABI_MANIFEST.read_text(encoding="utf-8"))
    abis = raw.get("abis")
    if not isinstance(abis, dict):
        raise AssertionError(f"{ABI_MANIFEST}: missing 'abis' object")
    out: dict[str, str] = {}
    for name, entry in abis.items():
        digest = entry.get("sha256") if isinstance(entry, dict) else None
        if not isinstance(digest, str) or not SHA256_RE.match(digest):
            raise AssertionError(f"{ABI_MANIFEST}: invalid sha256 for {name}: {digest!r}")
        out[name] = digest
    return out


def extract_single_constant(path: Path, pattern: str, label: str) -> str:
    text = path.read_text(encoding="utf-8")
    matches = re.findall(pattern, text, flags=re.MULTILINE)
    if len(matches) != 1:
        raise AssertionError(f"{path}: expected exactly 1 match for {label}, found {len(matches)}")
    value = matches[0]
    if not SHA256_RE.match(value):
        raise AssertionError(f"{path}: {label} is not a 64-char lowercase hex sha256: {value!r}")
    return value


class _FakeReadRpc:
    """Minimal offline RPC stub for fail-closed render/main tests."""

    def __init__(self, chain_id: int = 8283) -> None:
        self.chain_id = chain_id
        self.calls: list[str] = []

    def __call__(self, method: str, params: list) -> object:
        self.calls.append(method)
        if method == "eth_chainId":
            return hex(self.chain_id)
        raise AssertionError(f"unexpected RPC call before ABI rejection: {method}({params!r})")


class AbiManifestParityTest(unittest.TestCase):
    def setUp(self) -> None:
        self.manifest = load_manifest_hashes()

    def test_manifest_matches_abi_json_files(self) -> None:
        for name in ("IPaymentSettlement", "SettlementV2", "OrderEscrow"):
            with self.subTest(contract=name):
                self.assertIn(name, self.manifest)
                abi_path = ABI_DIR / f"{name}.json"
                self.assertTrue(abi_path.is_file(), f"missing ABI artifact {abi_path}")
                actual = hashlib.sha256(abi_path.read_bytes()).hexdigest()
                self.assertEqual(
                    self.manifest[name],
                    actual,
                    f"manifest.json sha256 for {name} differs from {abi_path.name}",
                )

    def test_p07_chainview_decode_matches_manifest(self) -> None:
        expected = {
            "v1ABIHash": self.manifest["IPaymentSettlement"],
            "v2ABIHash": self.manifest["SettlementV2"],
            "escrowABIHash": self.manifest["OrderEscrow"],
        }
        for const_name, want in expected.items():
            with self.subTest(const=const_name):
                got = extract_single_constant(
                    P07_DECODE,
                    rf'^\s*(?:const\s+)?{re.escape(const_name)}\s*=\s*"([0-9a-fA-F]+)"',
                    const_name,
                )
                self.assertEqual(got, want, f"P07 {const_name} drifted from manifest.json")

    def test_p05_settlement_quote_matches_manifest(self) -> None:
        expected = {
            "ABIHash": self.manifest["SettlementV2"],
            "EscrowABIHash": self.manifest["OrderEscrow"],
        }
        for const_name, want in expected.items():
            with self.subTest(const=const_name):
                got = extract_single_constant(
                    P05_QUOTE,
                    rf'^\s*const\s+{re.escape(const_name)}\s*=\s*"([0-9a-fA-F]+)"',
                    const_name,
                )
                self.assertEqual(got, want, f"P05 {const_name} drifted from manifest.json")

    def test_protocol_ts_commerce_payment_matches_manifest(self) -> None:
        settlement = extract_single_constant(
            PROTOCOL_PAYMENT,
            r'^\s*export\s+const\s+settlementAbiSha256\s*=\s*"([0-9a-fA-F]+)";',
            "settlementAbiSha256",
        )
        escrow = extract_single_constant(
            PROTOCOL_PAYMENT,
            r'^\s*export\s+const\s+orderEscrowAbiSha256\s*=\s*"([0-9a-fA-F]+)";',
            "orderEscrowAbiSha256",
        )
        named = extract_single_constant(
            PROTOCOL_PAYMENT,
            r'^\s*export\s+const\s+namedTokenAbiSha256\s*=\s*"([0-9a-fA-F]+)";',
            "namedTokenAbiSha256",
        )
        expected_named = hashlib.sha256(
            (NAMED_TOKEN_DOMAIN + self.manifest["OrderEscrow"]).encode("utf-8")
        ).hexdigest()
        self.assertEqual(settlement, self.manifest["SettlementV2"], "TS settlementAbiSha256 drifted from manifest.json")
        self.assertEqual(escrow, self.manifest["OrderEscrow"], "TS orderEscrowAbiSha256 drifted from manifest.json")
        self.assertEqual(named, expected_named, "TS namedTokenAbiSha256 drifted from OrderEscrow manifest hash")

    def test_consumer_config_known_hashes_match_manifest(self) -> None:
        known = getattr(consumer_config, "KNOWN_CONSUMER_ABI_HASHES", None)
        self.assertIsInstance(known, dict, "scripts/testnet_consumer_config.py must define KNOWN_CONSUMER_ABI_HASHES")
        payment_names = {abi_name for abi_name, _ in consumer_config.PAYMENT.values()}
        self.assertEqual(set(known.keys()), payment_names)
        for name in payment_names:
            with self.subTest(contract=name):
                self.assertEqual(
                    set(known[name]),
                    {self.manifest[name]},
                    f"testnet_consumer_config KNOWN_CONSUMER_ABI_HASHES[{name!r}] drifted from manifest.json",
                )

    def test_verify_consumer_abi_hashes_accepts_manifest_and_rejects_unknown(self) -> None:
        record = {
            "chainId": 8283,
            "network": "StableNet testnet",
            "contracts": {
                "SettlementV2": {"address": "0x" + "a1" * 20, "deployTx": "0x" + "01" * 32, "block": 100},
                "OrderEscrow tUSDC": {"address": "0x" + "b2" * 20, "deployTx": "0x" + "02" * 32, "block": 101},
                "OrderEscrow tKRW": {"address": "0x" + "c3" * 20, "deployTx": "0x" + "03" * 32, "block": 102},
                "GasSponsor": {"address": "0x" + "d4" * 20, "deployTx": "0x" + "04" * 32, "block": 103},
            },
        }
        # Happy path: exact manifest hashes pass.
        consumer_config.verify_consumer_abi_hashes(record, self.manifest)

        # Unknown SettlementV2 hash fails closed.
        bad_settlement = {**self.manifest, "SettlementV2": "00" * 32}
        with self.assertRaisesRegex(ValueError, r"SettlementV2.*00{32}|SettlementV2.*unknown"):
            consumer_config.verify_consumer_abi_hashes(record, bad_settlement)

        # Unknown OrderEscrow hash fails closed (including prefixed labels like "OrderEscrow tUSDC").
        bad_escrow = {**self.manifest, "OrderEscrow": "ff" * 32}
        with self.assertRaisesRegex(ValueError, r"OrderEscrow.*unknown"):
            consumer_config.verify_consumer_abi_hashes(record, bad_escrow)

        # Missing or empty hash fails closed.
        for bad_hashes in ({}, {"SettlementV2": self.manifest["SettlementV2"]}, {"SettlementV2": "", "OrderEscrow": ""}):
            with self.subTest(bad_hashes=bad_hashes), self.assertRaises(ValueError):
                consumer_config.verify_consumer_abi_hashes(record, bad_hashes)

    def test_generator_fails_closed_before_writing_files_on_unknown_abi(self) -> None:
        record = {
            "chainId": 8283,
            "network": "StableNet testnet",
            "contracts": {
                "SettlementV2": {"address": "0x" + "a1" * 20, "deployTx": "0x" + "01" * 32, "block": 100},
                "OrderEscrow tUSDC": {"address": "0x" + "b2" * 20, "deployTx": "0x" + "02" * 32, "block": 101},
            },
        }
        mutated_manifest = {
            "abis": {
                "SettlementV2": {"sha256": self.manifest["SettlementV2"]},
                "OrderEscrow": {"sha256": "de" * 32},
            }
        }
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            fake_manifest = root / "manifest.json"
            fake_manifest.write_text(json.dumps(mutated_manifest), encoding="utf-8")
            record_file = root / "record.json"
            record_file.write_text(json.dumps(record), encoding="utf-8")
            out_dir = root / "out"

            # Direct render() with manifest-loaded hashes fails closed before making contract RPC calls.
            rpc = _FakeReadRpc()
            args = argparse.Namespace(list_issued_at=None, list_days=365, list_sequence=1)
            with patch.object(consumer_config, "ABI_MANIFEST", fake_manifest):
                with self.assertRaisesRegex(ValueError, r"OrderEscrow tUSDC.*unknown"):
                    consumer_config.render(record, rpc, "https://rpc.example/", None, None, args)
            self.assertEqual(rpc.calls, ["eth_chainId"])

            # CLI main() fails closed and writes zero output files.
            with patch.object(consumer_config, "ABI_MANIFEST", fake_manifest), \
                    patch.object(consumer_config, "Rpc", side_effect=lambda _url: _FakeReadRpc()):
                with self.assertRaisesRegex(ValueError, r"OrderEscrow tUSDC.*unknown"):
                    consumer_config.main([
                        "--record", str(record_file),
                        "--rpc", "https://rpc.example/",
                        "--source-rpc", "",
                        "--out", str(out_dir),
                    ])
            self.assertFalse(out_dir.exists(), "output directory must not be created when ABI verification fails")


if __name__ == "__main__":
    unittest.main()
