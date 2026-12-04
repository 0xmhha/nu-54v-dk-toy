#!/usr/bin/env python3
"""Unit and contract tests for deploy/mobile/*.sh helper scripts."""

from __future__ import annotations

import base64
import hashlib
import json
import os
import shutil
import stat
import subprocess
import tempfile
import time
import unittest
from pathlib import Path

DEPLOY_MOBILE_DIR = Path(__file__).resolve().parent
REPO_ROOT = DEPLOY_MOBILE_DIR.parents[1]

INSTALL_SCRIPT = DEPLOY_MOBILE_DIR / "install-android-device.sh"
MARKET_PROFILE_SCRIPT = DEPLOY_MOBILE_DIR / "compute-market-profile.sh"
ENROLL_SCRIPT = DEPLOY_MOBILE_DIR / "enroll-commerce-device.sh"


def find_openssl() -> str:
    env_bin = os.environ.get("OPENSSL_BIN")
    if env_bin:
        return env_bin
    for candidate in (
        "/opt/homebrew/opt/openssl@3/bin/openssl",
        "/usr/local/opt/openssl@3/bin/openssl",
        shutil.which("openssl") or "openssl",
    ):
        if not Path(candidate).exists() and shutil.which(candidate) is None:
            continue
        out = subprocess.run(
            [candidate, "version"],
            capture_output=True,
            text=True,
            check=False,
        )
        if out.returncode == 0 and "LibreSSL" not in out.stdout:
            return candidate
    return shutil.which("openssl") or "openssl"


OPENSSL = find_openssl()


def run_cmd(cmd: list[str], env: dict[str, str] | None = None, input_data: bytes | None = None) -> subprocess.CompletedProcess[bytes]:
    merged_env = os.environ.copy()
    if env is not None:
        merged_env.update(env)
    return subprocess.run(
        cmd,
        input=input_data,
        capture_output=True,
        env=merged_env,
        check=False,
    )


def run_text(cmd: list[str], env: dict[str, str] | None = None) -> subprocess.CompletedProcess[str]:
    merged_env = os.environ.copy()
    if env is not None:
        merged_env.update(env)
    return subprocess.run(
        cmd,
        capture_output=True,
        text=True,
        env=merged_env,
        check=False,
    )


class TestInstallAndroidDevice(unittest.TestCase):
    def test_help_lists_custom_flags(self) -> None:
        res = run_text(["bash", str(INSTALL_SCRIPT), "--help"])
        self.assertEqual(res.returncode, 0, res.stderr)
        for flag in (
            "--build-type",
            "--market-profile",
            "--p03-profile",
            "--build-only",
            "--rerun-js-bundle",
        ):
            self.assertIn(flag, res.stdout)

    def test_never_calls_implicit_install_tasks(self) -> None:
        content = INSTALL_SCRIPT.read_text(encoding="utf-8")
        executable_lines = [
            line
            for line in content.splitlines()
            if not line.lstrip().startswith("#") and "echo " not in line
        ]
        executable = "\n".join(executable_lines)
        self.assertNotIn("installDebug", executable)
        self.assertNotIn("installCustom", executable)

    def test_missing_app_fails(self) -> None:
        res = run_text(["bash", str(INSTALL_SCRIPT)])
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("--app", res.stderr)

    def test_missing_serial_fails_without_build_only(self) -> None:
        res = run_text(["bash", str(INSTALL_SCRIPT), "--app", "p02"])
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("--serial", res.stderr)
        self.assertIn("REQUIRED", res.stderr)

    def test_invalid_build_type_fails(self) -> None:
        res = run_text(
            [
                "bash",
                str(INSTALL_SCRIPT),
                "--app",
                "p02",
                "--build-only",
                "--build-type",
                "release",
            ]
        )
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("build-type", res.stderr)

    def test_market_profile_rejected_for_p04(self) -> None:
        res = run_text(
            [
                "bash",
                str(INSTALL_SCRIPT),
                "--app",
                "p04",
                "--build-only",
                "--build-type",
                "custom",
                "--market-profile",
                "loopback",
            ]
        )
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("p02", res.stderr)

    def test_custom_build_validates_signing_env_without_printing_secrets(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            fake_keystore = Path(tmp) / "missing.jks"
            clean_env = {
                k: v
                for k, v in os.environ.items()
                if not k.startswith("NU54_P02_CUSTOM_") and not k.startswith("NU54_P04_CUSTOM_")
            }
            # Missing all signing vars
            res = subprocess.run(
                [
                    "bash",
                    str(INSTALL_SCRIPT),
                    "--app",
                    "p02",
                    "--build-only",
                    "--build-type",
                    "custom",
                ],
                capture_output=True,
                text=True,
                env=clean_env,
                check=False,
            )
            self.assertNotEqual(res.returncode, 0)
            self.assertIn("NU54_P02_CUSTOM_", res.stderr)

            # Set passwords but missing keystore file -> must fail and NOT leak secret value
            secret_marker = "super-secret-store-pass-do-not-print"
            clean_env.update(
                {
                    "NU54_P02_CUSTOM_KEYSTORE": str(fake_keystore),
                    "NU54_P02_CUSTOM_STORE_PASSWORD": secret_marker,
                    "NU54_P02_CUSTOM_KEY_ALIAS": "custom-alias",
                    "NU54_P02_CUSTOM_KEY_PASSWORD": "super-secret-key-pass",
                }
            )
            res2 = subprocess.run(
                [
                    "bash",
                    str(INSTALL_SCRIPT),
                    "--app",
                    "p02",
                    "--build-only",
                    "--build-type",
                    "custom",
                ],
                capture_output=True,
                text=True,
                env=clean_env,
                check=False,
            )
            self.assertNotEqual(res2.returncode, 0)
            self.assertIn("keystore", res2.stderr.lower())
            self.assertNotIn(secret_marker, res2.stdout + res2.stderr)
            self.assertNotIn("super-secret-key-pass", res2.stdout + res2.stderr)


class TestComputeMarketProfile(unittest.TestCase):
    def test_keccak256_vectors_via_python_helper(self) -> None:
        self.assertTrue(MARKET_PROFILE_SCRIPT.is_file(), f"Missing {MARKET_PROFILE_SCRIPT}")
        # Invoke internal selftest flag or import via python
        res = run_text(["bash", str(MARKET_PROFILE_SCRIPT), "--self-test-keccak"])
        self.assertEqual(res.returncode, 0, res.stderr)
        data = json.loads(res.stdout)
        self.assertEqual(
            data["empty"],
            "0xc5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470",
        )
        self.assertEqual(
            data["abc"],
            "0x4e03657aea45a94fc7d47ba826c8d667c0d1e6e33a64a036ec44f58fa12d6c45",
        )

    def test_synthetic_profile_and_ca_matches_noble_keccak(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            tmp_dir = Path(tmp)
            ca_pem = tmp_dir / "ca.pem"
            ca_key = tmp_dir / "ca.key"
            subprocess.run(
                [
                    OPENSSL,
                    "req",
                    "-x509",
                    "-newkey",
                    "ec",
                    "-pkeyopt",
                    "ec_paramgen_curve:P-256",
                    "-nodes",
                    "-keyout",
                    str(ca_key),
                    "-out",
                    str(ca_pem),
                    "-days",
                    "1",
                    "-subj",
                    "/CN=Test Market Root CA",
                    "-addext",
                    "basicConstraints=critical,CA:TRUE",
                    "-addext",
                    "keyUsage=critical,keyCertSign,cRLSign",
                ],
                check=True,
                capture_output=True,
            )

            # Use mixed-case hex to verify lowercasing matches mobile_profile.go
            profile = {
                "environment": "p08-isolated-8283-v1",
                "chainId": 8283,
                "genesis": "0x" + "A1" * 32,
                "deploymentHeight": 42,
                "deploymentHash": "0x" + "B2" * 32,
                "quoteSigner": "0x" + "C3" * 20,
                "venue": {"address": "0x" + "D4" * 20, "codeHash": "0x" + "E5" * 32},
                "base": {"address": "0x" + "F6" * 20, "codeHash": "0x" + "17" * 32},
                "quote": {"address": "0x" + "28" * 20, "codeHash": "0x" + "39" * 32},
            }
            wrapped = {"profile": profile, "time": 1700000000, "state": "ready"}
            wrapped_json = tmp_dir / "v1-profile.json"
            wrapped_json.write_text(json.dumps(wrapped), encoding="utf-8")

            raw_json = tmp_dir / "raw-profile.json"
            raw_json.write_text(json.dumps(profile), encoding="utf-8")

            # Compute expected digest independently with Node + @noble/hashes
            digest_input = "|".join(
                [
                    profile["environment"],
                    str(profile["chainId"]),
                    profile["genesis"],
                    str(profile["deploymentHeight"]),
                    profile["deploymentHash"],
                    profile["quoteSigner"],
                    profile["venue"]["address"],
                    profile["venue"]["codeHash"],
                    profile["base"]["address"],
                    profile["base"]["codeHash"],
                    profile["quote"]["address"],
                    profile["quote"]["codeHash"],
                ]
            ).lower()
            node_res = run_text(
                [
                    "node",
                    "-e",
                    (
                        "const {keccak_256} = require('@noble/hashes/sha3');"
                        "const input = process.argv[1];"
                        "console.log('0x' + Buffer.from(keccak_256(Buffer.from(input, 'utf8'))).toString('hex'));"
                    ),
                    digest_input,
                ],
                env={"NODE_PATH": str(REPO_ROOT / "node_modules")},
            )
            self.assertEqual(node_res.returncode, 0, node_res.stderr)
            expected_digest = node_res.stdout.strip()

            der_bytes = subprocess.check_output(
                [OPENSSL, "x509", "-in", str(ca_pem), "-outform", "DER"]
            )
            expected_ca_b64 = base64.b64encode(der_bytes).decode("ascii")

            res = run_text(
                [
                    "bash",
                    str(MARKET_PROFILE_SCRIPT),
                    "--origin",
                    "https://market.example.test:8443",
                    "--profile-json",
                    str(wrapped_json),
                    "--ca-pem",
                    str(ca_pem),
                    "--operator-origin",
                    "https://ops.example.test",
                ]
            )
            self.assertEqual(res.returncode, 0, res.stderr)
            parts = res.stdout.strip().split("|")
            self.assertEqual(len(parts), 4)
            self.assertEqual(parts[0], "https://market.example.test:8443")
            self.assertEqual(parts[1], expected_digest)
            self.assertEqual(parts[2], expected_ca_b64)
            self.assertEqual(parts[3], "https://ops.example.test")
            self.assertLessEqual(len(base64.b64decode(parts[2])), 4096)
            self.assertLessEqual(len(parts[2]), 6000)

            # Raw profile JSON without wrapper should produce identical 3-part output when no operator-origin
            res_raw = run_text(
                [
                    "bash",
                    str(MARKET_PROFILE_SCRIPT),
                    "--origin",
                    "https://market.example.test:8443",
                    "--profile-json",
                    str(raw_json),
                    "--ca-pem",
                    str(ca_pem),
                ]
            )
            self.assertEqual(res_raw.returncode, 0, res_raw.stderr)
            self.assertEqual(
                res_raw.stdout.strip(),
                f"https://market.example.test:8443|{expected_digest}|{expected_ca_b64}",
            )

    def test_rejects_non_ca_cert_and_invalid_origins(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            tmp_dir = Path(tmp)
            leaf_pem = tmp_dir / "leaf.pem"
            leaf_key = tmp_dir / "leaf.key"
            subprocess.run(
                [
                    OPENSSL,
                    "req",
                    "-x509",
                    "-newkey",
                    "ec",
                    "-pkeyopt",
                    "ec_paramgen_curve:P-256",
                    "-nodes",
                    "-keyout",
                    str(leaf_key),
                    "-out",
                    str(leaf_pem),
                    "-days",
                    "1",
                    "-subj",
                    "/CN=Not A CA",
                    "-addext",
                    "basicConstraints=critical,CA:FALSE",
                ],
                check=True,
                capture_output=True,
            )
            profile_json = tmp_dir / "p.json"
            profile_json.write_text(
                json.dumps(
                    {
                        "environment": "p08-isolated-8283-v1",
                        "chainId": 8283,
                        "genesis": "0x" + "11" * 32,
                        "deploymentHeight": 1,
                        "deploymentHash": "0x" + "22" * 32,
                        "quoteSigner": "0x" + "33" * 20,
                        "venue": {"address": "0x" + "44" * 20, "codeHash": "0x" + "55" * 32},
                        "base": {"address": "0x" + "66" * 20, "codeHash": "0x" + "77" * 32},
                        "quote": {"address": "0x" + "88" * 20, "codeHash": "0x" + "99" * 32},
                    }
                ),
                encoding="utf-8",
            )
            # Non-CA cert rejected
            res_non_ca = run_text(
                [
                    "bash",
                    str(MARKET_PROFILE_SCRIPT),
                    "--origin",
                    "https://market.example.test",
                    "--profile-json",
                    str(profile_json),
                    "--ca-pem",
                    str(leaf_pem),
                ]
            )
            self.assertNotEqual(res_non_ca.returncode, 0)
            self.assertIn("CA", res_non_ca.stderr)

            # Insecure http:// origin rejected
            res_http = run_text(
                [
                    "bash",
                    str(MARKET_PROFILE_SCRIPT),
                    "--origin",
                    "http://market.example.test",
                    "--profile-json",
                    str(profile_json),
                    "--ca-pem",
                    str(leaf_pem),
                ]
            )
            self.assertNotEqual(res_http.returncode, 0)

            # Matching --operator-origin (even differing only by :443) rejected
            ca_pem = tmp_dir / "ca.pem"
            ca_key = tmp_dir / "ca.key"
            subprocess.run(
                [
                    OPENSSL,
                    "req",
                    "-x509",
                    "-newkey",
                    "ec",
                    "-pkeyopt",
                    "ec_paramgen_curve:P-256",
                    "-nodes",
                    "-keyout",
                    str(ca_key),
                    "-out",
                    str(ca_pem),
                    "-days",
                    "1",
                    "-subj",
                    "/CN=Valid CA",
                    "-addext",
                    "basicConstraints=critical,CA:TRUE",
                ],
                check=True,
                capture_output=True,
            )
            res_same_op = run_text(
                [
                    "bash",
                    str(MARKET_PROFILE_SCRIPT),
                    "--origin",
                    "https://market.example.test:443",
                    "--operator-origin",
                    "https://market.example.test",
                    "--profile-json",
                    str(profile_json),
                    "--ca-pem",
                    str(ca_pem),
                ]
            )
            self.assertNotEqual(res_same_op.returncode, 0)

            # Oversized CA (> 4096 bytes DER) rejected
            big_ca_pem = tmp_dir / "big-ca.pem"
            big_ca_key = tmp_dir / "big-ca.key"
            san_list = ",".join(f"DNS:host{i}.example.test" for i in range(250))
            subprocess.run(
                [
                    OPENSSL,
                    "req",
                    "-x509",
                    "-newkey",
                    "ec",
                    "-pkeyopt",
                    "ec_paramgen_curve:P-256",
                    "-nodes",
                    "-keyout",
                    str(big_ca_key),
                    "-out",
                    str(big_ca_pem),
                    "-days",
                    "1",
                    "-subj",
                    "/CN=Big CA",
                    "-addext",
                    "basicConstraints=critical,CA:TRUE",
                    "-addext",
                    f"subjectAltName={san_list}",
                ],
                check=True,
                capture_output=True,
            )
            res_big_ca = run_text(
                [
                    "bash",
                    str(MARKET_PROFILE_SCRIPT),
                    "--origin",
                    "https://market.example.test",
                    "--profile-json",
                    str(profile_json),
                    "--ca-pem",
                    str(big_ca_pem),
                ]
            )
            self.assertNotEqual(res_big_ca.returncode, 0)
            self.assertIn("4096", res_big_ca.stderr)


class TestEnrollCommerceDevice(unittest.TestCase):
    def _create_ephemeral_ca_and_server(self, etc_dir: Path) -> tuple[str, str, str]:
        ca_pem = etc_dir / "ca.pem"
        ca_key = etc_dir / "ca.key"
        server_pem = etc_dir / "server.pem"
        server_key = etc_dir / "server.key"
        server_csr = etc_dir / "server.csr"
        server_ext = etc_dir / "server.ext"
        server_ext.write_text("subjectAltName=DNS:commerce.example.test\nextendedKeyUsage=serverAuth\n", encoding="utf-8")

        subprocess.run(
            [
                OPENSSL,
                "req",
                "-x509",
                "-newkey",
                "ec",
                "-pkeyopt",
                "ec_paramgen_curve:P-256",
                "-nodes",
                "-keyout",
                str(ca_key),
                "-out",
                str(ca_pem),
                "-days",
                "10",
                "-subj",
                "/CN=Ephemeral Commerce CA",
                "-addext",
                "basicConstraints=critical,CA:TRUE",
                "-addext",
                "keyUsage=critical,keyCertSign,cRLSign",
            ],
            check=True,
            capture_output=True,
        )
        subprocess.run(
            [
                OPENSSL,
                "req",
                "-newkey",
                "ec",
                "-pkeyopt",
                "ec_paramgen_curve:P-256",
                "-nodes",
                "-keyout",
                str(server_key),
                "-out",
                str(server_csr),
                "-subj",
                "/CN=commerce.example.test",
            ],
            check=True,
            capture_output=True,
        )
        subprocess.run(
            [
                OPENSSL,
                "x509",
                "-req",
                "-in",
                str(server_csr),
                "-CA",
                str(ca_pem),
                "-CAkey",
                str(ca_key),
                "-CAcreateserial",
                "-days",
                "10",
                "-extfile",
                str(server_ext),
                "-out",
                str(server_pem),
            ],
            check=True,
            capture_output=True,
        )
        spki_pem = subprocess.check_output([OPENSSL, "x509", "-in", str(server_pem), "-pubkey", "-noout"])
        spki_der = subprocess.check_output(
            [OPENSSL, "pkey", "-pubin", "-outform", "DER"], input=spki_pem
        )
        server_pin = hashlib.sha256(spki_der).hexdigest()

        # Presentation Ed25519 seed (32 bytes)
        pres_seed = bytes.fromhex("22" * 32)
        (etc_dir / "presentation.key").write_text(pres_seed.hex() + "\n", encoding="utf-8")
        pkcs8_der = bytes.fromhex("302e020100300506032b657004220420") + pres_seed
        pres_pub_der = subprocess.check_output(
            [OPENSSL, "pkey", "-inform", "DER", "-pubout", "-outform", "DER"],
            input=pkcs8_der,
        )
        pres_pub_hex = pres_pub_der[-32:].hex()
        proof_pin = hashlib.sha256(bytes.fromhex(pres_pub_hex)).hexdigest()
        return server_pin, pres_pub_hex, proof_pin

    def _gen_ec_pubkey_b64(self, tmp_dir: Path, name: str) -> str:
        key_pem = tmp_dir / f"{name}.key"
        subprocess.run(
            [
                OPENSSL,
                "ecparam",
                "-name",
                "prime256v1",
                "-genkey",
                "-noout",
                "-out",
                str(key_pem),
            ],
            check=True,
            capture_output=True,
        )
        spki_der = subprocess.check_output(
            [OPENSSL, "pkey", "-in", str(key_pem), "-pubout", "-outform", "DER"]
        )
        return base64.b64encode(spki_der).decode("ascii")

    def test_terminal_and_customer_enrollment_atomic_grant_merge(self) -> None:
        self.assertTrue(ENROLL_SCRIPT.is_file(), f"Missing {ENROLL_SCRIPT}")
        with tempfile.TemporaryDirectory() as tmp:
            tmp_dir = Path(tmp)
            etc_dir = tmp_dir / "etc-opsd-commerce"
            etc_dir.mkdir(mode=0o700)
            server_pin, pres_pub_hex, expected_proof_pin = self._create_ephemeral_ca_and_server(etc_dir)

            tenant = "11111111-1111-4111-8111-111111111111"
            branch = "22222222-2222-4222-8222-222222222222"
            term_subject = "33333333-3333-4333-8333-333333333333"
            cust_subject = "44444444-4444-4444-8444-444444444444"
            board_subject = "55555555-5555-4555-8555-555555555555"

            # Existing grant that MUST be preserved!
            existing_fp = "a" * 64
            existing_grant = {
                "tenantRef": tenant,
                "subjectRef": "99999999-9999-4999-8999-999999999999",
                "role": "operator",
                "expiresAt": int(time.time()) + 86400,
            }
            (etc_dir / "grants.json").write_text(
                json.dumps({existing_fp: existing_grant}),
                encoding="utf-8",
            )
            (etc_dir / "profiles.json").write_text(
                json.dumps(
                    {
                        branch: {
                            "chainId": 8283,
                            "contract": "0x" + "A" * 40,
                            "asset": "0x" + "B" * 40,
                            "beneficiary": "0x" + "C" * 40,
                            "signer": "0x" + "D" * 40,
                            "merchantId": "E" * 64,
                            "keyVersion": 1,
                            "beneficiaryVersion": 1,
                        }
                    }
                ),
                encoding="utf-8",
            )

            term_http_pub = self._gen_ec_pubkey_b64(tmp_dir, "term-http")
            term_nearby_pub = self._gen_ec_pubkey_b64(tmp_dir, "term-nearby")
            term_pay_pub = self._gen_ec_pubkey_b64(tmp_dir, "term-pay")
            cust_http_pub = self._gen_ec_pubkey_b64(tmp_dir, "cust-http")
            cust_nearby_pub = self._gen_ec_pubkey_b64(tmp_dir, "cust-nearby")
            board_pub = self._gen_ec_pubkey_b64(tmp_dir, "board")

            cust_nearby_pin = hashlib.sha256(base64.b64decode(cust_nearby_pub)).hexdigest()
            term_nearby_pin = hashlib.sha256(base64.b64decode(term_nearby_pub)).hexdigest()
            board_pin = hashlib.sha256(base64.b64decode(board_pub)).hexdigest()

            out_term = tmp_dir / "out-terminal"
            res_term = run_text(
                [
                    "bash",
                    str(ENROLL_SCRIPT),
                    "--local-etc-dir",
                    str(etc_dir),
                    "--role",
                    "terminal",
                    "--endpoint",
                    "https://commerce.example.test:8443/v2/commerce",
                    "--tenant",
                    tenant,
                    "--branch",
                    branch,
                    "--subject",
                    term_subject,
                    "--pubkey",
                    term_http_pub,
                    "--nearby-pubkey",
                    term_nearby_pub,
                    "--nearby-peer-pin",
                    cust_nearby_pin,
                    "--nearby-peer-subject",
                    cust_subject,
                    "--payment-pubkey",
                    term_pay_pub,
                    "--board-pin",
                    board_pin,
                    "--board-subject",
                    board_subject,
                    "--out-dir",
                    str(out_term),
                ]
            )
            self.assertEqual(res_term.returncode, 0, res_term.stderr)
            self.assertEqual(stat.S_IMODE(out_term.stat().st_mode), 0o700)

            term_enroll = json.loads((out_term / "enrollment.json").read_text(encoding="utf-8"))
            self.assertEqual(term_enroll["endpoint"], "https://commerce.example.test:8443/v2/commerce")
            self.assertEqual(term_enroll["pin"], server_pin)
            self.assertEqual((out_term / "server-pin.txt").read_text(encoding="utf-8").strip(), server_pin)
            self.assertEqual((out_term / "proof-pin.txt").read_text(encoding="utf-8").strip(), expected_proof_pin)
            self.assertEqual(term_enroll["scope"]["role"], "terminal")
            self.assertEqual(term_enroll["scope"]["tenantRef"], tenant)
            self.assertEqual(term_enroll["scope"]["branchRef"], branch)
            self.assertEqual(term_enroll["scope"]["subjectRef"], term_subject)
            self.assertEqual(term_enroll["payment"]["chain"], 8283)
            self.assertEqual(term_enroll["payment"]["contract"], "0x" + "a" * 40)
            self.assertEqual(term_enroll["payment"]["merchantId"], "e" * 64)
            self.assertEqual(term_enroll["payment"]["presentationKey"], pres_pub_hex)
            self.assertIn("nearby", term_enroll)
            self.assertEqual(term_enroll["nearby"]["peers"][0]["pin"], cust_nearby_pin)
            self.assertIn("boardTransport", term_enroll)
            self.assertEqual(term_enroll["boardTransport"]["peers"][0]["pin"], board_pin)

            # Verify terminal cert SAN=URI:urn:nu54:role:terminal & pubkey match
            term_cert_der = base64.b64decode(term_enroll["certificates"][0])
            term_cert_text = subprocess.check_output(
                [OPENSSL, "x509", "-inform", "DER", "-noout", "-text"],
                input=term_cert_der,
            ).decode("utf-8")
            self.assertIn("URI:urn:nu54:role:terminal", term_cert_text)
            term_cert_fp = hashlib.sha256(term_cert_der).hexdigest()

            # Now enroll customer onto the SAME grants.json
            out_cust = tmp_dir / "out-customer"
            res_cust = run_text(
                [
                    "bash",
                    str(ENROLL_SCRIPT),
                    "--local-etc-dir",
                    str(etc_dir),
                    "--role",
                    "customer",
                    "--endpoint",
                    "https://commerce.example.test:8443",
                    "--tenant",
                    tenant,
                    "--branch",
                    branch,
                    "--subject",
                    cust_subject,
                    "--pubkey",
                    cust_http_pub,
                    "--nearby-pubkey",
                    cust_nearby_pub,
                    "--nearby-peer-pin",
                    term_nearby_pin,
                    "--nearby-peer-subject",
                    term_subject,
                    "--out-dir",
                    str(out_cust),
                ]
            )
            self.assertEqual(res_cust.returncode, 0, res_cust.stderr)
            cust_enroll = json.loads((out_cust / "enrollment.json").read_text(encoding="utf-8"))
            self.assertEqual(cust_enroll["endpoint"], "https://commerce.example.test:8443/v2/commerce")
            self.assertEqual(cust_enroll["scope"]["role"], "customer")
            self.assertNotIn("boardTransport", cust_enroll)
            cust_cert_der = base64.b64decode(cust_enroll["certificates"][0])
            cust_cert_text = subprocess.check_output(
                [OPENSSL, "x509", "-inform", "DER", "-noout", "-text"],
                input=cust_cert_der,
            ).decode("utf-8")
            self.assertIn("URI:urn:nu54:role:customer", cust_cert_text)
            cust_cert_fp = hashlib.sha256(cust_cert_der).hexdigest()

            # Verify grants.json preserved existing grant + added terminal + added customer
            merged_grants = json.loads((etc_dir / "grants.json").read_text(encoding="utf-8"))
            self.assertEqual(len(merged_grants), 3)
            self.assertEqual(merged_grants[existing_fp], existing_grant)
            self.assertEqual(merged_grants[term_cert_fp]["role"], "terminal")
            self.assertEqual(merged_grants[term_cert_fp]["subjectRef"], term_subject)
            self.assertEqual(merged_grants[cust_cert_fp]["role"], "customer")
            self.assertEqual(merged_grants[cust_cert_fp]["subjectRef"], cust_subject)

            # Verify @nu54/protocol TS validators accept both generated enrollment JSONs
            ts_check = run_text(
                [
                    "node",
                    "--experimental-strip-types",
                    "--no-warnings",
                    "-e",
                    (
                        "const fs = require('node:fs');"
                        "const {commerceProfile, paymentProfile, presentationFingerprint} = require('./packages/protocol/ts/src/index.ts');"
                        "for (const [role, file, pin, proof] of ["
                        "  ['terminal', process.argv[1], process.argv[3], process.argv[5]],"
                        "  ['customer', process.argv[2], process.argv[4], process.argv[5]],"
                        "]) {"
                        "  const raw = fs.readFileSync(file, 'utf8').trim();"
                        "  commerceProfile(raw, role, pin);"
                        "  const pay = paymentProfile(raw);"
                        "  if (!pay) throw new Error('missing payment');"
                        "  if (presentationFingerprint(pay) !== proof) throw new Error('proof mismatch');"
                        "}"
                    ),
                    str(out_term / "enrollment.json"),
                    str(out_cust / "enrollment.json"),
                    server_pin,
                    server_pin,
                    expected_proof_pin,
                ],
            )
            self.assertEqual(ts_check.returncode, 0, ts_check.stderr)

            # Verify nearby & boardTransport leaf certs carry the expected SAN role URIs
            nearby_term_text = subprocess.check_output(
                [OPENSSL, "x509", "-inform", "DER", "-noout", "-text"],
                input=base64.b64decode(term_enroll["nearby"]["certificates"][0]),
            ).decode("utf-8")
            self.assertIn("URI:urn:nu54:role:terminal", nearby_term_text)
            board_term_text = subprocess.check_output(
                [OPENSSL, "x509", "-inform", "DER", "-noout", "-text"],
                input=base64.b64decode(term_enroll["boardTransport"]["certificates"][0]),
            ).decode("utf-8")
            self.assertIn("URI:urn:nu54:role:terminal", board_term_text)
            nearby_cust_text = subprocess.check_output(
                [OPENSSL, "x509", "-inform", "DER", "-noout", "-text"],
                input=base64.b64decode(cust_enroll["nearby"]["certificates"][0]),
            ).decode("utf-8")
            self.assertIn("URI:urn:nu54:role:customer", nearby_cust_text)

            # Validation failures for invalid enroll options
            bad_role = run_text(
                [
                    "bash",
                    str(ENROLL_SCRIPT),
                    "--local-etc-dir",
                    str(etc_dir),
                    "--role",
                    "admin",
                    "--endpoint",
                    "https://commerce.example.test:8443",
                    "--tenant",
                    tenant,
                    "--branch",
                    branch,
                    "--pubkey",
                    cust_http_pub,
                    "--out-dir",
                    str(tmp_dir / "out-bad"),
                ]
            )
            self.assertNotEqual(bad_role.returncode, 0)

            bad_cust_pay = run_text(
                [
                    "bash",
                    str(ENROLL_SCRIPT),
                    "--local-etc-dir",
                    str(etc_dir),
                    "--role",
                    "customer",
                    "--endpoint",
                    "https://commerce.example.test:8443",
                    "--tenant",
                    tenant,
                    "--branch",
                    branch,
                    "--pubkey",
                    cust_http_pub,
                    "--payment-pubkey",
                    term_pay_pub,
                    "--board-pin",
                    board_pin,
                    "--board-subject",
                    board_subject,
                    "--out-dir",
                    str(tmp_dir / "out-bad2"),
                ]
            )
            self.assertNotEqual(bad_cust_pay.returncode, 0)

    def test_atomic_merge_grants_preserves_owner_under_sudo(self) -> None:
        src = ENROLL_SCRIPT.read_text(encoding="utf-8")
        marker_start = "read -r -d '' REMOTE_WORKER <<'PY_WORKER' || true\n"
        marker_end = "\nPY_WORKER\n"
        start = src.index(marker_start) + len(marker_start)
        end = src.index(marker_end, start)
        worker_ns: dict[str, object] = {}
        exec(compile(src[start:end], str(ENROLL_SCRIPT), "exec"), worker_ns)
        atomic_merge_grants = worker_ns["atomic_merge_grants"]

        with tempfile.TemporaryDirectory(prefix="nu54-chown-test-") as tmp:
            etc_dir = Path(tmp) / "etc"
            etc_dir.mkdir(mode=0o700)
            grants_path = etc_dir / "grants.json"
            grants_path.write_text('{"old": {"role": "terminal"}}\n', encoding="utf-8")
            os.chmod(grants_path, 0o600)
            expected_st = grants_path.stat()

            chown_calls: list[tuple[str, int, int]] = []
            orig_geteuid = os.geteuid
            orig_chown = os.chown
            try:
                os.geteuid = lambda: 0  # type: ignore[assignment]
                os.chown = lambda path, uid, gid: chown_calls.append((str(path), uid, gid))  # type: ignore[assignment]
                atomic_merge_grants(grants_path, "newfp", {"role": "customer"})  # type: ignore[operator]
            finally:
                os.geteuid = orig_geteuid
                os.chown = orig_chown

            self.assertEqual(len(chown_calls), 1)
            self.assertEqual((chown_calls[0][1], chown_calls[0][2]), (expected_st.st_uid, expected_st.st_gid))
            merged = json.loads(grants_path.read_text(encoding="utf-8"))
            self.assertIn("old", merged)
            self.assertIn("newfp", merged)
            self.assertEqual(grants_path.stat().st_mode & 0o777, 0o600)


if __name__ == "__main__":
    unittest.main()
