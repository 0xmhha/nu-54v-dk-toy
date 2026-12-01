"""The shipping spending wallet of fw.py: debug lock and rollback counter required (decision 2026-12-01)."""

from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import fw

ENVIRONMENT = {"NU54_INSTALL_AUTHORITY_HEX": "04" + "Ab" * 64, "NU54_RECOVERY_OVERLAY": "",
               "NU54_LAB_WALLET_CHAINS": "", "NU54_COMMISSIONED_WALLET_CHAINS": ""}


def west(*flags):
    """The west command of a build, without running the toolchain."""
    with TemporaryDirectory() as root, patch.dict("os.environ", ENVIRONMENT), \
            patch.object(fw, "BUILD_DIR", Path(root)), patch.object(fw, "signing_key", return_value=Path("key.pem")), \
            patch.object(fw, "release_signer", return_value=(Path("public.pem"), "0")), \
            patch.object(fw.mbedtls_input, "prepare", return_value=Path("mbedtls")), \
            patch.object(fw.mcuboot_input, "prepare", return_value=Path("mcuboot")), \
            patch.object(fw, "in_toolchain", return_value=1) as toolchain:
        assert fw.main(["build", *flags]) == 1
    return list(toolchain.call_args.args)


class ShippingBuildTest(unittest.TestCase):
    def test_spending_release_needs_the_lock_and_the_counter(self):
        for flags in (["--release", "--spending"], ["--release", "--spending", "--approtect"],
                      ["--release", "--spending", "--security-counter=2"],
                      ["--release", "--spending", "--pristine", "--security-counter=1"]):
            with self.subTest(flags=flags), patch.dict("os.environ", ENVIRONMENT), \
                    patch.object(fw, "in_toolchain", side_effect=AssertionError("must not build")), \
                    self.assertRaisesRegex(SystemExit, "shipping image"):
                fw.main(["build", *flags])

    def test_the_shipping_build_is_locked_and_counted_on_two_slots(self):
        args = west("--release", "--spending", "--approtect", "--security-counter=2")
        conf = next(arg for arg in args if arg.startswith("-Dapp_EXTRA_CONF_FILE=")).split("=", 1)[1].split(";")
        self.assertIn("approtect.conf", [Path(path).name for path in conf])
        self.assertIn("counted-update.conf", [Path(path).name for path in conf])
        boot = next(arg for arg in args if arg.startswith("-Dmcuboot_EXTRA_CONF_FILE=")).split("=", 1)[1].split(";")
        self.assertEqual(["counted-mcuboot.conf", "approtect.conf"], [Path(path).name for path in boot])
        for option in ("-DSB_CONFIG_MCUBOOT_MODE_SINGLE_APP=n", "-DSB_CONFIG_MCUBOOT_MODE_SWAP_USING_MOVE=y",
                       "-DSB_CONFIG_MCUBOOT_HARDWARE_DOWNGRADE_PREVENTION=y",
                       "-DSB_CONFIG_MCUBOOT_HW_DOWNGRADE_PREVENTION_COUNTER_VALUE=2"):
            self.assertIn(option, args)

    def test_builds_that_are_not_shipped_keep_their_rules(self):
        args = west("--release", "--spending", "--secure-key")
        self.assertEqual("nu54v_dk/nrf54l15/cpuapp/ns", args[args.index("-b") + 1])
        self.assertFalse(any("approtect" in arg for arg in west("--release", "--spending", "--standby")))
        self.assertFalse(any("approtect" in arg for arg in west("--release")))  # the HD release is not the wallet
        with patch.object(fw, "in_toolchain", return_value=0):
            self.assertEqual(0, fw.main(["build"]))  # development builds stay open


class StandbyMeasurementTest(unittest.TestCase):
    def test_a_standby_build_gets_no_release_manifest(self):
        with TemporaryDirectory() as root, patch.dict("os.environ", ENVIRONMENT), \
                patch.object(fw, "BUILD_DIR", Path(root)), patch.object(fw, "signing_key", return_value=Path("key.pem")), \
                patch.object(fw, "release_signer", return_value=(Path("public.pem"), "0")), \
                patch.object(fw.mbedtls_input, "prepare", return_value=Path("mbedtls")), \
                patch.object(fw.mcuboot_input, "prepare", return_value=Path("mcuboot")), \
                patch.object(fw, "standby_evidence") as evidence, \
                patch.object(fw, "release_manifest", side_effect=AssertionError("no manifest")), \
                patch.object(fw, "in_toolchain", return_value=0) as toolchain:
            (Path(root) / "release-manifest.json").write_text("{}")  # an old one must not stay either
            self.assertEqual(0, fw.main(["build", "--release", "--spending", "--standby"]))
            self.assertFalse((Path(root) / "release-manifest.json").exists())
        evidence.assert_called_once()
        self.assertIn("verify_release_image.py", " ".join(toolchain.call_args.args))


if __name__ == "__main__":
    unittest.main()
