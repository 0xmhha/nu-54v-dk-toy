#!/usr/bin/env python3
"""Contract tests for deploy/demo/seed-attraction-branches.sh (dry-run only)."""

from __future__ import annotations

import hashlib
import json
import os
import re
import stat
import struct
import subprocess
import tempfile
import unittest
from pathlib import Path

DEMO_DIR = Path(__file__).resolve().parent
REPO_ROOT = DEMO_DIR.parents[1]
SCRIPT = DEMO_DIR / "seed-attraction-branches.sh"
DEV_ATTRACTIONS = REPO_ROOT / "products/p05-operations-backoffice/cmd/opsd/devmode_attractions.go"

TENANT = "11111111-1111-4111-8111-111111111111"
TEMPLATE = "22222222-2222-4222-8222-222222222222"
ASSET = "0x" + "ab" * 20
SLOTS_PER_DAY = 3
WON = 100  # decimals default 2
MERCHANT = "0x" + "cd" * 32
ESCROW = "0x" + "12" * 20
RPC_URL = "http://rpc.invalid:8545"
KEY_FILE = "/run/test/commitment.key"
LEAD_SECONDS = 7 * 86400
ESCROW_ABI = "59373002ebf06dcdaa3ab586f32b818d6025cd9d026871ec476824769b2f144b"
GO_QUOTE = REPO_ROOT / "products/p05-operations-backoffice/internal/settlement/quote.go"

# Vector from the real Go Profile.Digest() (internal/commerce/store.go, run from a throwaway program outside the
# repo) with made-up inputs: chain 8283; contract/asset/beneficiary/signer = 0x11../0x22../0x33../0x44.. (20 bytes);
# merchantId bytes A0..AF twice; key/beneficiary versions 1; commitment key bytes 0x10..0x2f.
VECTOR_MERCHANT = "a0a1a2a3a4a5a6a7a8a9aaabacadaeafa0a1a2a3a4a5a6a7a8a9aaabacadaeaf"
VECTOR_KEY = "101112131415161718191a1b1c1d1e1f202122232425262728292a2b2c2d2e2f"
VECTOR_DIGEST = "d347d04e21219421eb3a893d92342e1f20e89bb104e2d0e920e5da2f393d8956"
VECTOR_ENTRY = {"chainId": 8283, "contract": "0x" + "11" * 20, "asset": "0x" + "22" * 20, "beneficiary": "0x" + "33" * 20,
                "signer": "0x" + "44" * 20, "merchantId": VECTOR_MERCHANT, "keyVersion": 1, "beneficiaryVersion": 1}
CAST_OK = ["0x" + "44" * 20, "0x" + "33" * 20, "1", "1", "3600", "691200 [6.912e5]", "true"]


def dev_prices() -> dict[str, int]:
    """Ticket price per attraction branch, read from the dev-mode Go table."""
    text = DEV_ATTRACTIONS.read_text(encoding="utf-8")
    ids = dict(re.findall(r'(dev\w+ID)\s*=\s*"(a7000000-0000-4000-8000-\d{12})"', text))
    rows = re.findall(r'\{(dev\w+ID),\s*"[^"]+",\s*(\d+)\}', text)
    guided = int(re.search(r"devGuidedTourKRW int64 = (\d+)", text).group(1))
    return {ids[name]: int(price) or guided for name, price in rows}


class SeedAttractionBranchesTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        bin_dir = Path(self.tmp.name)
        self.marker = bin_dir / "gcloud-called"
        fake = bin_dir / "gcloud"
        fake.write_text(f"#!/usr/bin/env bash\necho called >> '{self.marker}'\nexit 1\n", encoding="utf-8")
        fake.chmod(fake.stat().st_mode | stat.S_IXUSR)
        self.env = {**os.environ, "PATH": f"{bin_dir}:{os.environ['PATH']}"}

    def run_script(self, *extra: str, dry: bool = True) -> subprocess.CompletedProcess[str]:
        args = ["bash", str(SCRIPT), "--tenant", TENANT, "--asset", ASSET, "--template-branch", TEMPLATE,
                "--start-date", "2030-01-01", *extra]
        if dry:
            args.append("--dry-run")
        return subprocess.run(args, capture_output=True, text=True, env=self.env, check=False)

    def test_dry_run_is_idempotent_and_makes_no_remote_call(self) -> None:
        result = self.run_script()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertFalse(self.marker.exists(), "dry-run must not call gcloud")
        statements = [s for s in result.stdout.split(";") if s.lstrip().startswith("INSERT")]
        self.assertTrue(statements)
        for statement in statements:
            if "ledger.travel_escrow_branch" in statement:
                self.assertIn("ON CONFLICT (branch_id) DO UPDATE", statement)  # converging upsert, not insert-once
            else:
                self.assertIn("ON CONFLICT DO NOTHING", statement)

    def test_eight_branches_under_tenant(self) -> None:
        out = self.run_script().stdout
        branches = re.findall(r"INSERT INTO ledger\.branch\(id,tenant_ref,timezone,close_local\) VALUES \('([^']+)','([^']+)'", out)
        self.assertEqual(len(branches), 8)
        self.assertEqual({t for _, t in branches}, {TENANT})
        self.assertEqual(sorted(b for b, _ in branches), sorted(dev_prices()))
        self.assertEqual(out.count("INSERT INTO ledger.branch_store_page"), 8)
        self.assertEqual(out.count("INSERT INTO ledger.issuance_profile"), 8)

    def test_slot_count_and_amounts_match_dev(self) -> None:
        days = 5
        out = self.run_script("--days", str(days)).stdout
        prices = dev_prices()
        rows = re.findall(
            r"\('(a7000000-[^']+)','([^']+)','[^']+'::timestamptz,(\d+),1,'[^']+','(0x[0-9a-f]{40})',(\d+),(\d+),true,(\d+),10000,\d+,1,'[^']+',8283\)",
            out,
        )
        self.assertEqual(len(rows), 8 * days * SLOTS_PER_DAY)
        self.assertEqual(len({(b, s) for b, s, *_ in rows}), len(rows), "slot ids must be unique per branch")
        for branch, _, capacity, asset, deposit, balance, cutoff in rows:
            deposit, balance = int(deposit), int(balance)
            total = prices[branch]
            self.assertEqual(asset, ASSET)
            self.assertGreater(deposit, 0)
            self.assertEqual(deposit % WON, 0)
            self.assertEqual(balance % WON, 0)
            self.assertEqual(deposit + balance, total * WON)
            self.assertEqual(deposit, max(total // 2, 1) * WON)
            self.assertEqual((int(capacity), int(cutoff)), (20, 7200))

    def test_rerun_renders_identical_sql(self) -> None:
        self.assertEqual(self.run_script().stdout, self.run_script().stdout)

    def test_rejects_bad_input(self) -> None:
        self.assertNotEqual(self.run_script("--days", "0").returncode, 0)
        self.assertNotEqual(self.run_script("--chain-id", "1").returncode, 0)
        bad = subprocess.run(["bash", str(SCRIPT), "--tenant", "x", "--asset", ASSET, "--template-branch", TEMPLATE, "--dry-run"],
                             capture_output=True, text=True, env=self.env, check=False)
        self.assertNotEqual(bad.returncode, 0)
        no_target = self.run_script(dry=False)
        self.assertNotEqual(no_target.returncode, 0)
        self.assertFalse(self.marker.exists())

    def test_sql_is_one_transaction(self) -> None:
        lines = self.run_script().stdout.splitlines()
        body = [l for l in lines if not l.startswith("-- ") and l.strip()]
        self.assertEqual(body[0], "BEGIN;")
        sql = self.run_script().stdout.split("-- === profiles.json")[0]
        self.assertEqual(sql.count("BEGIN;"), 1)
        self.assertEqual(sql.count("COMMIT;"), 1)
        self.assertLess(sql.index("BEGIN;"), sql.index("INSERT INTO ledger.branch("))
        self.assertGreater(sql.index("COMMIT;"), sql.rindex("ON CONFLICT"))

    def test_rejects_trailing_newline_and_bad_gcloud_values(self) -> None:
        for flag, value in (("--tenant", TENANT + "\n"), ("--asset", ASSET + "\n"), ("--gcloud-vm", "-vm"),
                            ("--gcloud-zone", "Zone"), ("--gcloud-project", "-proj1")):
            args = ["bash", str(SCRIPT), "--tenant", TENANT, "--asset", ASSET, "--template-branch", TEMPLATE,
                    "--gcloud-vm", "vm-1", "--gcloud-zone", "zone-a", "--gcloud-project", "proj-12345", "--dry-run"]
            args[args.index(flag) + 1] = value
            res = subprocess.run(args, capture_output=True, text=True, env=self.env, check=False)
            self.assertNotEqual(res.returncode, 0, flag)
        self.assertFalse(self.marker.exists())

    def worker(self, etc: Path, branches: list[str], asset: str = ASSET) -> subprocess.CompletedProcess[str]:
        text = SCRIPT.read_text(encoding="utf-8")
        code = text.split("<<'PY_WORKER' || true\n", 1)[1].split("\nPY_WORKER", 1)[0]
        req = {"etcDir": str(etc), "templateBranch": TEMPLATE, "asset": asset, "chainId": 8283, "branches": branches}
        return subprocess.run(["python3", "-B", "-c", code], input=json.dumps(req), capture_output=True, text=True, check=False)

    def test_profiles_merge_worker(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            etc = Path(d)
            template = {"chainId": 8283, "asset": ASSET, "merchantId": "ab" * 32}
            existing = {"chainId": 8283, "asset": ASSET, "merchantId": "cd" * 32}
            b1, b2 = sorted(dev_prices())[:2]
            (etc / "profiles.json").write_text(json.dumps({TEMPLATE: template, b1: existing}), encoding="utf-8")
            res = self.worker(etc, [b1, b2])
            self.assertEqual(res.returncode, 0, res.stderr)
            marker = [l for l in res.stdout.splitlines() if l.startswith("NU54_SEED_RESULT ")]
            self.assertEqual(len(marker), 1)
            result = json.loads(marker[0].split(" ", 1)[1])
            self.assertEqual((result["changed"], result["added"]), (True, 1))
            merged = json.loads((etc / "profiles.json").read_text(encoding="utf-8"))
            self.assertEqual(merged[b1], existing, "existing entry must not be overwritten")
            self.assertEqual(merged[b2], template)
            self.assertTrue((etc / result["backup"]).is_file())
            again = self.worker(etc, [b1, b2])
            self.assertIn('"changed": false', again.stdout)
            self.assertEqual(len(list(etc.glob("profiles.json.bak-*"))), 1)

    def test_profiles_merge_worker_aborts_on_bad_input(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            etc = Path(d)
            (etc / "profiles.json").write_text("{not json", encoding="utf-8")
            self.assertNotEqual(self.worker(etc, [sorted(dev_prices())[0]]).returncode, 0)
            self.assertEqual(list(etc.glob("profiles.json.bak-*")), [])
            (etc / "profiles.json").write_text(json.dumps({TEMPLATE: {"chainId": 8283, "asset": "0x" + "11" * 20}}), encoding="utf-8")
            self.assertNotEqual(self.worker(etc, [sorted(dev_prices())[0]]).returncode, 0)

    # ---- escrow merchant, digest, pay-now window -------------------------------------------------------------

    def plan_code(self) -> str:
        text = SCRIPT.read_text(encoding="utf-8")
        return text.split("<<'PY_PLAN' || true\n", 1)[1].split("\nPY_PLAN", 1)[0]

    def worker_namespace(self) -> dict[str, object]:
        text = SCRIPT.read_text(encoding="utf-8")
        code = text.split("<<'PY_WORKER' || true\n", 1)[1].split("\nPY_WORKER", 1)[0]
        namespace: dict[str, object] = {"__name__": "seed_worker_under_test"}
        exec(compile(code, "seed-worker", "exec"), namespace)  # noqa: S102 - the script's own embedded worker
        return namespace

    def test_merchant_id_validation(self) -> None:
        for bad in ("0x" + "00" * 32, "0x" + "cd" * 31, "0x" + "cd" * 33, "cd" * 32, "0x" + "zz" * 32, MERCHANT + "\n", ""):
            if not bad:
                continue
            res = self.run_script("--merchant-id", bad)
            self.assertNotEqual(res.returncode, 0, repr(bad))
        good = self.run_script("--merchant-id", MERCHANT.upper().replace("0X", "0x"))
        self.assertEqual(good.returncode, 0, good.stderr)
        self.assertIn('"merchantId": "' + "cd" * 32 + '"', good.stdout, "profiles.json form is bare lowercase hex")

    def test_max_lead_days_validation(self) -> None:
        for bad in ("0", "61", "x", "-1", "7.5"):
            self.assertNotEqual(self.run_script("--max-lead-days", bad).returncode, 0, bad)
        out = self.run_script("--max-lead-days", "60").stdout
        self.assertIn("lead=5184000", out)
        self.assertIn("lead=%d" % LEAD_SECONDS, self.run_script().stdout, "default is 7 days")

    def test_digest_matches_go_vector(self) -> None:
        ns = self.worker_namespace()
        digest = ns["profile_digest"](VECTOR_ENTRY, bytes.fromhex(VECTOR_KEY))  # type: ignore[operator]
        self.assertEqual(digest, VECTOR_DIGEST)
        # Independent restatement of the formula, so a change to either side shows up.
        h = hashlib.sha256(b"nu54-p05-profile-v2" + struct.pack(">Q", 8283))
        for name in ("contract", "asset", "beneficiary", "signer"):
            h.update(bytes.fromhex(VECTOR_ENTRY[name][2:]))
        h.update(bytes.fromhex(VECTOR_MERCHANT) + struct.pack(">QQ", 1, 1) + hashlib.sha256(bytes.fromhex(VECTOR_KEY)).digest())
        self.assertEqual(h.hexdigest(), VECTOR_DIGEST)
        changed = dict(VECTOR_ENTRY, keyVersion=2)
        self.assertNotEqual(ns["profile_digest"](changed, bytes.fromhex(VECTOR_KEY)), VECTOR_DIGEST)  # type: ignore[operator]

    def merge_request(self, etc: Path, branches: list[str], key_file: Path) -> subprocess.CompletedProcess[str]:
        text = SCRIPT.read_text(encoding="utf-8")
        code = text.split("<<'PY_WORKER' || true\n", 1)[1].split("\nPY_WORKER", 1)[0]
        req = {"etcDir": str(etc), "templateBranch": TEMPLATE, "asset": ASSET, "chainId": 8283, "branches": branches,
               "merchantId": "cd" * 32, "keyVersion": 1, "beneficiaryVersion": 1, "commitmentKeyFile": str(key_file)}
        return subprocess.run(["python3", "-B", "-c", code], input=json.dumps(req), capture_output=True, text=True,
                              timeout=60, check=False)

    def test_profiles_update_existing_entries_and_digests(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            etc = Path(d)
            key_file = etc / "commitment.key"
            key_file.write_text(VECTOR_KEY + "\n", encoding="utf-8")
            base = {"chainId": 8283, "asset": ASSET, "contract": "0x" + "11" * 20, "beneficiary": "0x" + "33" * 20,
                    "signer": "0x" + "44" * 20, "merchantId": "ab" * 32, "keyVersion": 5, "beneficiaryVersion": 3,
                    "abiSha256": ESCROW_ABI}
            b1, b2 = sorted(dev_prices())[:2]
            (etc / "profiles.json").write_text(json.dumps({TEMPLATE: base, b1: dict(base)}), encoding="utf-8")
            res = self.merge_request(etc, [b1, b2], key_file)
            self.assertEqual(res.returncode, 0, res.stderr)
            result = json.loads([l for l in res.stdout.splitlines() if l.startswith("NU54_SEED_RESULT ")][0].split(" ", 1)[1])
            self.assertEqual((result["changed"], result["added"], result["updated"]), (True, 1, 1))
            merged = json.loads((etc / "profiles.json").read_text(encoding="utf-8"))
            for branch in (b1, b2):
                self.assertEqual(merged[branch], dict(base, merchantId="cd" * 32, keyVersion=1, beneficiaryVersion=1))
            self.assertEqual(merged[TEMPLATE], base, "template entry must not change")
            self.assertEqual(set(result["digests"]), {b1, b2})
            ns = self.worker_namespace()
            for branch in (b1, b2):
                self.assertEqual(result["digests"][branch], ns["profile_digest"](merged[branch], bytes.fromhex(VECTOR_KEY)))  # type: ignore[operator]
            self.assertNotIn(VECTOR_KEY, res.stdout + res.stderr, "the commitment key must never be printed")
            again = self.merge_request(etc, [b1, b2], key_file)
            parsed = json.loads([l for l in again.stdout.splitlines() if l.startswith("NU54_SEED_RESULT ")][0].split(" ", 1)[1])
            self.assertFalse(parsed["changed"], "second run is a no-op")
            self.assertEqual(parsed["digests"], result["digests"], "digests are still returned when nothing changed")
            self.assertEqual(len(list(etc.glob("profiles.json.bak-*"))), 1)

    def test_escrow_abi_constant_matches_go(self) -> None:
        go = re.search(r'const EscrowABIHash = "([0-9a-f]{64})"', GO_QUOTE.read_text(encoding="utf-8"))
        self.assertIsNotNone(go)
        self.assertEqual(self.worker_namespace()["ESCROW_ABI_HASH"], go.group(1))  # type: ignore[union-attr]

    def test_profiles_update_requires_escrow_abi(self) -> None:
        base = {"chainId": 8283, "asset": ASSET, "contract": "0x" + "11" * 20, "beneficiary": "0x" + "33" * 20,
                "signer": "0x" + "44" * 20, "merchantId": "ab" * 32, "keyVersion": 5, "beneficiaryVersion": 3,
                "abiSha256": ESCROW_ABI}
        b1, b2 = sorted(dev_prices())[:2]
        cases = {"template": ({TEMPLATE: dict(base, abiSha256="feed"), b1: dict(base)}, "template profile is not an escrow profile"),
                 "existing": ({TEMPLATE: base, b1: {k: v for k, v in base.items() if k != "abiSha256"}}, "existing profile")}
        for name, (doc, message) in cases.items():
            with tempfile.TemporaryDirectory() as d:
                etc = Path(d)
                (etc / "k").write_text(VECTOR_KEY, encoding="utf-8")
                (etc / "profiles.json").write_text(json.dumps(doc), encoding="utf-8")
                before = (etc / "profiles.json").read_text(encoding="utf-8")
                res = self.merge_request(etc, [b1, b2], etc / "k")
                self.assertNotEqual(res.returncode, 0, name)
                self.assertIn(message, res.stderr)
                self.assertEqual((etc / "profiles.json").read_text(encoding="utf-8"), before)
                self.assertEqual(list(etc.glob("profiles.json.bak-*")), [])

    def test_profiles_update_rejects_bad_key_file(self) -> None:
        with tempfile.TemporaryDirectory() as d:
            etc = Path(d)
            (etc / "profiles.json").write_text(json.dumps({TEMPLATE: {"chainId": 8283, "asset": ASSET}}), encoding="utf-8")
            for content in ("zz", "00" * 32, "ab" * 31):
                key_file = etc / "k"
                key_file.write_text(content, encoding="utf-8")
                self.assertNotEqual(self.merge_request(etc, [sorted(dev_prices())[0]], key_file).returncode, 0, content)
            self.assertNotEqual(self.merge_request(etc, [sorted(dev_prices())[0]], etc / "missing").returncode, 0)
            self.assertEqual(list(etc.glob("profiles.json.bak-*")), [])

    def test_escrow_sql_uses_variables_only(self) -> None:
        out = self.run_script("--merchant-id", MERCHANT, "--max-lead-days", "9").stdout
        sql = out.split("-- === profiles.json")[0]
        self.assertIn("INSERT INTO ledger.travel_escrow_branch(branch_id,max_lead_seconds) VALUES", sql)
        self.assertEqual(sql.count(":lead"), 8)
        for n in range(1, 9):
            self.assertIn(f"(:'b{n}'::uuid,:lead)", sql)
            self.assertIn(f"decode(:'d{n}','hex')", sql)
        escrow_part = sql[sql.index("DO $escrow$"):]
        self.assertNotRegex(escrow_part, r"a7000000-|[0-9a-f]{64}|777600|\b604800\b")
        self.assertNotIn("cd" * 32, sql)
        self.assertIn("ON CONFLICT (branch_id) DO UPDATE", sql)
        self.assertIn("lead=777600", out)
        without = self.run_script().stdout.split("-- === profiles.json")[0]
        self.assertNotIn("decode(:'d1'", without, "no digest rewrite without --merchant-id")
        self.assertIn("travel_escrow_branch", without)

    def test_slot_deposit_refund_stays_full(self) -> None:
        out = self.run_script("--days", "1").stdout
        rows = re.findall(r",true,\d+,(\d+),(\d+),1,'full_deposit_forfeit',8283\)", out)
        self.assertEqual(len(rows), 8 * SLOTS_PER_DAY)
        self.assertEqual({r[0] for r in rows}, {"10000"})

    def test_dry_run_shows_merchant_change_and_makes_no_call(self) -> None:
        res = self.run_script("--merchant-id", MERCHANT, "--check-delivery-window", "--rpc-url", RPC_URL, "--escrow", ESCROW)
        self.assertEqual(res.returncode, 0, res.stderr)
        self.assertFalse(self.marker.exists())
        self.assertEqual(res.stdout.count(f"merchantId {MERCHANT}, keyVersion 1, beneficiaryVersion 1"), 8)
        self.assertIn("issuance digest = <computed on the host", res.stdout)
        self.assertIn("merchants(bytes32)(address,address,uint64,uint64,uint32,uint32,bool)", res.stdout)
        self.assertEqual(self.run_script("--merchant-id", MERCHANT).stdout, self.run_script("--merchant-id", MERCHANT).stdout)

    def test_check_delivery_window_requires_its_inputs(self) -> None:
        for extra in (["--check-delivery-window"], ["--check-delivery-window", "--merchant-id", MERCHANT],
                      ["--check-delivery-window", "--merchant-id", MERCHANT, "--rpc-url", RPC_URL, "--escrow", "0x12"],
                      ["--check-delivery-window", "--merchant-id", MERCHANT, "--rpc-url", "ftp://x", "--escrow", ESCROW],
                      ["--check-delivery-window", "--merchant-id", MERCHANT, "--rpc-url", "http://x'y", "--escrow", ESCROW]):
            self.assertNotEqual(self.run_script(*extra).returncode, 0, extra)

    def test_remote_cast_path_is_validated(self) -> None:
        base = ["--check-delivery-window", "--merchant-id", MERCHANT, "--rpc-url", RPC_URL, "--escrow", ESCROW]
        for bad in ("relative/cast", "/opt/cast; id", "/opt/ca st", "$(id)", "/opt/`id`"):
            result = self.run_script(*base, "--remote-cast", bad, dry=False)
            self.assertNotEqual(result.returncode, 0, bad)
            self.assertIn("--remote-cast must be cast or an absolute path", result.stderr, bad)
            self.assertFalse(self.marker.exists(), "an invalid --remote-cast must stop before any remote call")
        self.assertEqual(self.run_script(*base, "--remote-cast", "/opt/tools/cast").returncode, 0)

    def window_check(self, lines: list[str], lead_days: int = 7) -> subprocess.CompletedProcess[str]:
        return subprocess.run(
            ["python3", "-B", "-c", self.plan_code(), TENANT, ASSET, TEMPLATE, "8283", "2", "7", "", "", str(lead_days), "window"],
            input="\n".join(lines) + "\n", capture_output=True, text=True, timeout=60, check=False)

    def test_delivery_window_parsing(self) -> None:
        ok = self.window_check(CAST_OK)
        self.assertEqual(ok.returncode, 0, ok.stderr)
        self.assertIn("691200s >= 691200s", ok.stdout)
        short = self.window_check(CAST_OK[:5] + ["691199", "true"])
        self.assertNotEqual(short.returncode, 0)
        self.assertIn("deliveryWindow 691199s", short.stderr)
        inactive = self.window_check(CAST_OK[:6] + ["false"])
        self.assertNotEqual(inactive.returncode, 0)
        self.assertIn("not active", inactive.stderr)
        self.assertNotEqual(self.window_check(CAST_OK[:5]).returncode, 0, "too few values")
        self.assertNotEqual(self.window_check(CAST_OK[:5] + ["abc", "true"]).returncode, 0)
        self.assertNotEqual(self.window_check(CAST_OK[:6] + ["maybe"]).returncode, 0)
        self.assertEqual(self.window_check(CAST_OK[:5] + ["259200", "true"], lead_days=2).returncode, 0, "scales with --max-lead-days")

    def fake_gcloud(self, table: str, cast: list[str]) -> dict[str, str]:
        """A gcloud stand-in that logs each remote command and answers the few queries the script makes."""
        bin_dir = Path(self.tmp.name)
        self.log = bin_dir / "remote.log"
        self.stdin_log = bin_dir / "stdin.log"
        digest = "ee" * 32
        marker = "NU54_SEED_RESULT " + json.dumps({"changed": False, "added": 0, "updated": 0, "backup": "",
                                                    "digests": {f"a7000000-0000-4000-8000-00000000000{n}": digest for n in range(1, 9)}})
        fake = bin_dir / "gcloud"
        fake.write_text(
            "#!/usr/bin/env python3\n"
            "import os, sys\n"
            "cmd = sys.argv[-1]\n"
            "open(os.environ['FAKE_LOG'], 'a').write(cmd + '\\n')\n"
            "if 'to_regclass' in cmd:\n    print(os.environ['FAKE_TABLE'])\n"
            "elif 'cast call' in cmd:\n    print(os.environ['FAKE_CAST'])\n"
            "elif 'exec(base64' in cmd:\n    sys.stdin.read(); print(os.environ['FAKE_MARKER'])\n"
            "elif 'psql' in cmd:\n    open(os.environ['FAKE_STDIN'], 'w').write(sys.stdin.read())\n",
            encoding="utf-8")
        fake.chmod(fake.stat().st_mode | stat.S_IXUSR)
        return {"FAKE_LOG": str(self.log), "FAKE_STDIN": str(self.stdin_log), "FAKE_TABLE": table,
                "FAKE_CAST": "\n".join(cast), "FAKE_MARKER": marker}

    def run_apply(self, extra_env: dict[str, str], *extra: str) -> subprocess.CompletedProcess[str]:
        args = ["bash", str(SCRIPT), "--tenant", TENANT, "--asset", ASSET, "--template-branch", TEMPLATE, "--start-date", "2030-01-01",
                "--gcloud-vm", "vm-1", "--gcloud-zone", "zone-a", "--gcloud-project", "proj-12345", *extra]
        return subprocess.run(args, capture_output=True, text=True, env={**self.env, **extra_env}, timeout=120, check=False)

    def test_missing_table_stops_before_any_change(self) -> None:
        env = self.fake_gcloud("f", CAST_OK)
        res = self.run_apply(env, "--merchant-id", MERCHANT, "--commitment-key-file", KEY_FILE)
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("apply migration 135 first", res.stderr)
        log = self.log.read_text(encoding="utf-8")
        self.assertNotIn("exec(base64", log, "profiles.json must not be touched")
        self.assertNotIn("systemctl", log)
        self.assertFalse(self.stdin_log.exists(), "no SQL may run")

    def test_apply_passes_values_as_psql_variables(self) -> None:
        env = self.fake_gcloud("t", CAST_OK)
        res = self.run_apply(env, "--merchant-id", MERCHANT, "--commitment-key-file", KEY_FILE, "--check-delivery-window",
                             "--rpc-url", RPC_URL, "--escrow", ESCROW)
        self.assertEqual(res.returncode, 0, res.stderr)
        log = self.log.read_text(encoding="utf-8").splitlines()
        order = [next(i for i, l in enumerate(log) if needle in l) for needle in ("cast call", "to_regclass", "exec(base64", "-v 'lead=")]
        self.assertEqual(order, sorted(order), "window check, table check, profiles merge, then SQL")
        psql = next(l for l in log if "-v 'lead=" in l)
        self.assertIn("-v 'lead=604800'", psql)
        self.assertIn("-v 'd1=" + "ee" * 32 + "'", psql)
        self.assertNotIn("cast call", psql)
        self.assertNotIn(KEY_FILE, "\n".join(log), "the key path travels in the request on stdin, not in a command line")
        sql = self.stdin_log.read_text(encoding="utf-8")
        self.assertNotIn("ee" * 32, sql)
        self.assertNotIn("cd" * 32, sql)
        self.assertIn(":'d1'", sql)

    def test_apply_refuses_short_delivery_window_before_changes(self) -> None:
        env = self.fake_gcloud("t", CAST_OK[:5] + ["100", "true"])
        res = self.run_apply(env, "--merchant-id", MERCHANT, "--commitment-key-file", KEY_FILE, "--check-delivery-window",
                             "--rpc-url", RPC_URL, "--escrow", ESCROW)
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("deliveryWindow 100s", res.stderr)
        log = self.log.read_text(encoding="utf-8")
        self.assertNotIn("exec(base64", log)
        self.assertNotIn("to_regclass", log)

    def test_apply_with_merchant_needs_key_file(self) -> None:
        env = self.fake_gcloud("t", CAST_OK)
        res = self.run_apply(env, "--merchant-id", MERCHANT)
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("--commitment-key-file", res.stderr)
        self.assertFalse(self.log.exists())

    def test_script_syntax(self) -> None:
        res = subprocess.run(["bash", "-n", str(SCRIPT)], capture_output=True, text=True, timeout=30, check=False)
        self.assertEqual(res.returncode, 0, res.stderr)

    def test_no_environment_specific_values(self) -> None:
        for path in (SCRIPT, Path(__file__)):
            text = path.read_text(encoding="utf-8")
            self.assertNotRegex(text, r"\b\d{1,3}(\.\d{1,3}){3}\b|[\w-]+@[\w-]+\.\w+|/" + "Users/", str(path))


if __name__ == "__main__":
    unittest.main()
