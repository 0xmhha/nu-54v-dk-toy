#!/usr/bin/env python3
"""Contract tests for deploy/demo/rollout-go-services.sh using stub gcloud/go."""

from __future__ import annotations

import os
import stat
import subprocess
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / "rollout-go-services.sh"
TARGET = ["--vm", "test-vm", "--zone", "test-zone", "--project", "test-proj"]

FAKE_GO = """#!/usr/bin/env bash
echo "$*" >> "$FAKE_LOG_DIR/go.log"
out=""
while [ $# -gt 0 ]; do [ "$1" = -o ] && out="$2"; shift; done
printf 'fake-binary' > "$out"
"""

FAKE_GCLOUD = """#!/usr/bin/env bash
echo "$*" >> "$FAKE_LOG_DIR/gcloud.log"
case "$*" in
  *"uname -m"*) echo "${FAKE_UNAME:-x86_64}" ;;
  *"mktemp -d"*) echo "${NU54_ROLLOUT_REMOTE_TMP_ROOT:-/tmp}/nu54-rollout.FAKE" ;;
esac
case "$*" in *"_ apply"*) [ -z "${FAKE_FAIL_APPLY:-}" ] || exit 255 ;; esac
exit 0
"""

# Exec mode: the stub gcloud runs the remote command locally with stubbed
# sudo/systemctl/install/stat/curl so the real remote script is exercised.
EXEC_GCLOUD = """#!/usr/bin/env bash
echo "$*" >> "$FAKE_LOG_DIR/gcloud.log"
sub=$2
if [ "$sub" = scp ]; then
  shift 2; pos=()
  while [ $# -gt 0 ]; do case "$1" in --*) [ "$1" = --tunnel-through-iap ] || shift ;; *) pos+=("$1") ;; esac; shift; done
  dest=${pos[1]#*:}
  if [ -n "${FAKE_CORRUPT:-}" ]; then echo junk > "$dest"; else cp "${pos[0]}" "$dest"; fi
  exit 0
fi
while [ $# -gt 0 ]; do [ "$1" = --command ] && { cmd=$2; break; }; shift; done
case "$cmd" in "uname -m") echo x86_64; exit 0 ;; esac
exec bash -c "$cmd"
"""

STUBS = {
    "sudo": '#!/usr/bin/env bash\nexec "$@"\n',
    "stat": '#!/usr/bin/env bash\necho root\n',
    "curl": '#!/usr/bin/env bash\nexit 0\n',
    "sha256sum": '#!/usr/bin/env bash\nexec shasum -a 256 "$@"\n',
    "install": '#!/usr/bin/env bash\necho "install $*" >> "$FAKE_LOG_DIR/install.log"\nargs=("$@"); n=${#args[@]}\ncp "${args[n-2]}" "${args[n-1]}"\n',
    "systemctl": """#!/usr/bin/env bash
echo "systemctl $*" >> "$FAKE_LOG_DIR/systemctl.log"
if [ "$1" = is-active ]; then
  [ -z "${FAKE_ALWAYS_UNHEALTHY:-}" ] || exit 3
  if [ -n "${FAKE_NEW_UNHEALTHY:-}" ] && [ -f "$FAKE_DST" ] && [ "$(cat "$FAKE_DST")" = fake-binary ]; then exit 3; fi
fi
exit 0
""",
}


class RolloutTest(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.dir = Path(self._tmp.name)
        for name, body in (("go", FAKE_GO), ("gcloud", FAKE_GCLOUD), *STUBS.items()):
            path = self.dir / name
            path.write_text(body)
            path.chmod(path.stat().st_mode | stat.S_IXUSR)

    def run_script(self, *args: str, **env: str) -> subprocess.CompletedProcess[str]:
        merged = {k: v for k, v in os.environ.items() if not k.startswith("NU54_ROLLOUT_")}
        merged.update(PATH=f"{self.dir}:{merged['PATH']}", FAKE_LOG_DIR=str(self.dir), TMPDIR=str(self.dir))
        merged.update(env)
        return subprocess.run(["bash", str(SCRIPT), *args], capture_output=True, text=True, env=merged, check=False)

    def use_exec_mode(self) -> Path:
        (self.dir / "gcloud").write_text(EXEC_GCLOUD)
        bindir = self.dir / "bin"
        bindir.mkdir()
        (self.dir / "rtmp").mkdir()
        self.remote_tmp_root = str(self.dir / "rtmp")
        return bindir

    def exec_run(self, bindir: Path, *extra: str, **env: str) -> subprocess.CompletedProcess[str]:
        return self.run_script(
            *TARGET, "--services", "placesd", "--remote-bin-dir", str(bindir), "--wait", "1", *extra,
            FAKE_DST=str(bindir / "placesd"), NU54_ROLLOUT_REMOTE_TMP_ROOT=self.remote_tmp_root, **env,
        )

    def log(self, name: str) -> list[str]:
        path = self.dir / f"{name}.log"
        return path.read_text().splitlines() if path.exists() else []

    def test_required_flags(self) -> None:
        for missing in ("--vm", "--zone", "--project"):
            args = list(TARGET)
            i = args.index(missing)
            del args[i : i + 2]
            res = self.run_script(*args, "--dry-run")
            self.assertNotEqual(res.returncode, 0)
            self.assertIn(missing, res.stderr)
        self.assertEqual(self.log("go"), [])

    def test_unknown_service_rejected(self) -> None:
        res = self.run_script(*TARGET, "--dry-run", "--services", "bogus")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("unknown service", res.stderr)

    def test_help(self) -> None:
        res = self.run_script("--help")
        self.assertEqual(res.returncode, 0)
        self.assertIn("--dry-run", res.stdout)

    def test_dry_run_builds_only_selected(self) -> None:
        res = self.run_script(*TARGET, "--dry-run", "--services", "recordsd")
        self.assertEqual(res.returncode, 0, res.stderr)
        builds = self.log("go")
        self.assertEqual(len(builds), 1)
        self.assertIn("cmd/recordsd", builds[0])
        self.assertNotIn("opsd", "".join(builds))

    def test_dry_run_runs_nothing_remote(self) -> None:
        res = self.run_script(*TARGET, "--dry-run")
        self.assertEqual(res.returncode, 0, res.stderr)
        self.assertEqual(self.log("gcloud"), [])
        gcloud_lines = [l for l in res.stderr.splitlines() if l.startswith("DRY-RUN: gcloud")]
        self.assertGreater(len(gcloud_lines), 0)
        for line in gcloud_lines:
            self.assertIn("--tunnel-through-iap", line)

    def test_opsd_maps_to_both_units(self) -> None:
        res = self.run_script(*TARGET, "--dry-run", "--services", "opsd")
        self.assertIn("nu54-opsd-dev", res.stderr)
        self.assertIn("nu54-opsd-commerce", res.stderr)
        self.assertNotIn("nu54-recordsd-dev", res.stderr)
        self.assertNotIn("nu54-placesd-dev", res.stderr)

    def test_real_mode_every_gcloud_call_uses_iap(self) -> None:
        res = self.run_script(*TARGET, "--services", "placesd")
        self.assertEqual(res.returncode, 0, res.stderr)
        calls = self.log("gcloud")
        self.assertGreaterEqual(len(calls), 4)
        for call in calls:
            self.assertIn("--tunnel-through-iap", call)
        self.assertIn("GOARCH=amd64", res.stderr)

    def test_arch_detection_and_refusal(self) -> None:
        res = self.run_script(*TARGET, "--services", "placesd", FAKE_UNAME="aarch64")
        self.assertIn("GOARCH=arm64", res.stderr)
        res = self.run_script(*TARGET, "--services", "placesd", FAKE_UNAME="riscv64")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("unsupported remote architecture", res.stderr)

    def test_failure_triggers_rollback_and_nonzero(self) -> None:
        res = self.run_script(*TARGET, "--services", "placesd", FAKE_FAIL_APPLY="1")
        self.assertNotEqual(res.returncode, 0)
        self.assertTrue(any("_ rollback" in c for c in self.log("gcloud")))
        self.assertIn("restoring backup", res.stderr)

    def test_invalid_names_rejected(self) -> None:
        cases = {
            "--vm": ["Bad_Name", "-x", "a" * 64, "1abc"],
            "--zone": ["UPPER", "--evil", "x y"],
            "--project": ["short", "Bad_Project", "-abcdef", "a" * 31],
        }
        for flag, values in cases.items():
            for value in values:
                args = list(TARGET)
                args[args.index(flag) + 1] = value
                res = self.run_script(*args, "--dry-run")
                self.assertNotEqual(res.returncode, 0, (flag, value))
                self.assertEqual(self.log("gcloud"), [])

    def test_checksum_mismatch_aborts_before_install(self) -> None:
        bindir = self.use_exec_mode()
        (bindir / "placesd").write_text("old")
        res = self.exec_run(bindir, FAKE_CORRUPT="1")
        self.assertNotEqual(res.returncode, 0)
        self.assertEqual(self.log("install"), [])
        self.assertEqual((bindir / "placesd").read_text(), "old")
        self.assertEqual(self.log("systemctl"), [])

    def test_backup_created_before_overwrite(self) -> None:
        bindir = self.use_exec_mode()
        (bindir / "placesd").write_text("old")
        res = self.exec_run(bindir)
        self.assertEqual(res.returncode, 0, res.stderr)
        baks = list(bindir.glob("placesd.bak-*"))
        self.assertEqual(len(baks), 1)
        self.assertEqual(baks[0].read_text(), "old")
        self.assertEqual((bindir / "placesd").read_text(), "fake-binary")
        self.assertIn("-o root -g root", self.log("install")[0])

    def test_health_timeout_rolls_back_and_rechecks(self) -> None:
        bindir = self.use_exec_mode()
        (bindir / "placesd").write_text("old")
        res = self.exec_run(bindir, FAKE_NEW_UNHEALTHY="1")
        self.assertNotEqual(res.returncode, 0)
        self.assertEqual((bindir / "placesd").read_text(), "old")
        sc = self.log("systemctl")
        last_restart = max(i for i, l in enumerate(sc) if "restart" in l)
        self.assertTrue(any("is-active" in l for l in sc[last_restart + 1 :]))
        self.assertNotIn("ROLLBACK FAILED", res.stderr)

    def test_unhealthy_rollback_reported_distinctly(self) -> None:
        bindir = self.use_exec_mode()
        (bindir / "placesd").write_text("old")
        res = self.exec_run(bindir, FAKE_ALWAYS_UNHEALTHY="1")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("ROLLBACK FAILED", res.stderr)

    def test_first_install_rollback_removes_new_file(self) -> None:
        bindir = self.use_exec_mode()
        res = self.exec_run(bindir, FAKE_NEW_UNHEALTHY="1")
        self.assertNotEqual(res.returncode, 0)
        self.assertFalse((bindir / "placesd").exists())

    def test_script_contains_rollback_and_safety(self) -> None:
        text = SCRIPT.read_text()
        self.assertIn("set -euo pipefail", text)
        self.assertIn("bak-", text)
        self.assertIn("restore", text)
        self.assertIn("trap cleanup EXIT", text)


if __name__ == "__main__":
    unittest.main()
