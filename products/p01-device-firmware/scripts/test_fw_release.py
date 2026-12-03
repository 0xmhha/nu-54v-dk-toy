import hashlib
import json
import os
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import fw
import mbedtls_input

from fw import release_debug_configuration


class CapabilityCacheTest(unittest.TestCase):
    def test_test_build_uses_owned_cache_and_keeps_caller_output(self):
        for exit_code in (0, 7):
            with self.subTest(exit_code=exit_code), TemporaryDirectory() as root:
                output = Path(root) / "output"
                caches = []

                def configure(*args, runner):
                    self.assertTrue(callable(runner))
                    self.assertIn(str(output), args)
                    self.assertIn(f"-DEXTRA_ZEPHYR_MODULES={fw.HERE / 'capability-cache'}", args)
                    cache_arg = next(value for value in args if value.startswith("-DUSER_CACHE_DIR:PATH="))
                    cache = Path(cache_arg.split("=", 1)[1])
                    caches.append(cache)
                    (cache / "probe").touch()
                    output.mkdir()
                    (output / "artifact").touch()
                    return exit_code

                with patch.dict("os.environ", {"P01_BUILD_DIR": str(output), "TMPDIR": root}), \
                        patch.object(fw, "BUILD_DIR", output), patch.object(fw, "in_toolchain", configure):
                    self.assertEqual(exit_code, fw.main(["build", "--test-capability-cache"]))
                    with self.assertRaisesRegex(SystemExit, "fresh, explicit"):
                        fw.main(["build", "--test-capability-cache"])
                self.assertEqual(1, len(caches))
                self.assertFalse(caches[0].exists())
                self.assertTrue((output / "artifact").is_file())

    def test_product_build_keeps_default_cache_selection(self):
        with patch.object(fw, "in_toolchain", return_value=0) as toolchain:
            self.assertEqual(0, fw.main(["build"]))
        self.assertFalse(any("USER_CACHE_DIR" in arg or "capability-cache" in arg
                             for arg in toolchain.call_args.args))


class SpendingBuildTest(unittest.TestCase):
    environment = {"NU54_INSTALL_AUTHORITY_HEX": "04" + "Ab" * 64, "NU54_RECOVERY_OVERLAY": "",
                   "NU54_LAB_WALLET_CHAINS": "", "NU54_COMMISSIONED_WALLET_CHAINS": ""}

    def configured(self, *flags):
        """The app configuration files of a release build, without running the toolchain."""
        with TemporaryDirectory() as root, patch.dict("os.environ", self.environment), \
                patch.object(fw, "BUILD_DIR", Path(root)), patch.object(fw, "signing_key", return_value=Path("key.pem")), \
                patch.object(fw, "release_signer", return_value=(Path("public.pem"), "0")), \
                patch.object(fw.mbedtls_input, "prepare", return_value=Path("mbedtls")), \
                patch.object(fw.mcuboot_input, "prepare", return_value=Path("mcuboot")), \
                patch.object(fw, "in_toolchain", return_value=1) as toolchain:
            self.assertEqual(1, fw.main(["build", "--release", *flags]))
        conf = next(arg for arg in toolchain.call_args.args if arg.startswith("-Dapp_EXTRA_CONF_FILE="))
        return [Path(path).name for path in conf.split("=", 1)[1].split(";")]

    def test_profile_replaces_hd_recovery(self):
        self.assertEqual(["release.conf", "pilot-tls.conf", "spending.conf", "approtect.conf", "enrollment-pin.conf",
                          "counted-update.conf"], self.configured("--spending", "--approtect", "--security-counter=1"))
        self.assertEqual(["release.conf", "pilot-tls.conf", "hd-recovery.conf", "enrollment-pin.conf"], self.configured())

    def test_refused_combinations(self):
        for flags, changed in (([], {}), (["--release", "--rental"], {}), (["--release", "--approtect", "--official"], {}),
                               (["--release"], {"NU54_INSTALL_AUTHORITY_HEX": ""}),
                               (["--release"], {"NU54_RECOVERY_OVERLAY": "accessory.overlay"}),
                               (["--release"], {"NU54_COMMISSIONED_WALLET_CHAINS": "1"})):
            with self.subTest(flags=flags, changed=changed), \
                    patch.dict("os.environ", {**self.environment, **changed}), \
                    patch.object(fw, "in_toolchain", side_effect=AssertionError("must not build")), \
                    self.assertRaises(SystemExit):
                fw.main(["build", "--spending", *flags])


class ReleaseDebugConfigurationTest(unittest.TestCase):
    def setUp(self):
        temporary = TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.configs = {
            name: Path(temporary.name) / name for name in ("app", "mcuboot")
        }
        self.diagnostic = "CONFIG_NRF_APPROTECT_DISABLE=y\nCONFIG_NRF_SECURE_APPROTECT_DISABLE=y\n"
        self.locked = "CONFIG_NRF_APPROTECT_LOCK=y\nCONFIG_NRF_SECURE_APPROTECT_LOCK=y\n"

    def write(self, app, mcuboot):
        self.configs["app"].write_text(app)
        self.configs["mcuboot"].write_text(mcuboot)

    def test_diagnostic_and_locked(self):
        self.write(self.diagnostic, self.diagnostic)
        self.assertEqual({"app": "diagnostic", "mcuboot": "diagnostic"}, release_debug_configuration(self.configs, False))
        self.write(self.locked, self.locked)
        self.assertEqual({"app": "locked", "mcuboot": "locked"}, release_debug_configuration(self.configs, True))

    def test_reject_disagreement_between_images(self):
        self.write(self.locked, self.diagnostic)
        with self.assertRaisesRegex(SystemExit, "mcuboot.*diagnostic.*locked"):
            release_debug_configuration(self.configs, True)

    def test_reject_missing_or_conflicting_generated_options(self):
        for altered in ("", self.locked + "CONFIG_NRF_APPROTECT_DISABLE=y\n"):
            with self.subTest(altered=altered):
                self.write(altered, self.locked)
                with self.assertRaisesRegex(SystemExit, "app.*invalid"):
                    release_debug_configuration(self.configs, True)


class ReleaseMbedTLSInputTest(unittest.TestCase):
    def test_reject_archive_before_extraction(self):
        with TemporaryDirectory() as directory:
            root = Path(directory)
            source = root / "changed.tar.bz2"
            source.write_bytes(b"obsolete or altered vendor input")
            with patch.dict("os.environ", {"NU54_MBEDTLS_ARCHIVE": str(source)}):
                with self.assertRaisesRegex(SystemExit, "SHA-256 does not match"):
                    mbedtls_input.prepare(root)
            self.assertFalse((root / mbedtls_input.NAME).exists())


class HwV2CommissioningPinsTest(unittest.TestCase):
    VALID_VAULT = "0x105d94e2690E5d672Fbff63C2fc11117527885Ba"
    VALID_VAULT_NORM = "105d94e2690e5d672fbff63c2fc11117527885ba"
    ALT_VAULT = "0x2222222222222222222222222222222222222222"
    ALT_VAULT_NORM = "2222222222222222222222222222222222222222"
    VALID_OP_PUB = "0x" + "Ab" * 32
    VALID_OP_PUB_NORM = "ab" * 32
    ALT_OP_PUB = "cd" * 32
    ENROLL_HEX = "04" + "Ab" * 64
    BASE_ENV = {
        "NU54_INSTALL_AUTHORITY_HEX": ENROLL_HEX,
        "NU54_RECOVERY_OVERLAY": "",
        "NU54_LAB_WALLET_CHAINS": "",
        "NU54_COMMISSIONED_WALLET_CHAINS": "",
        "NU54_HW_V2_RETURN_VAULT_HEX": "",
        "NU54_HW_V2_OPERATOR_PUB_HEX": "",
    }

    def capture_build(self, argv, env_override=None):
        """Run fw.main(argv) with mocked toolchain and return (conf_names, pin_conf_text)."""
        captured = {}

        def fake_toolchain(*args, runner=None):
            del runner
            conf_arg = next(arg for arg in args if arg.startswith("-Dapp_EXTRA_CONF_FILE="))
            paths = [Path(p) for p in conf_arg.split("=", 1)[1].split(";")]
            captured["names"] = [p.name for p in paths]
            pin_path = next((p for p in paths if p.name == "enrollment-pin.conf"), None)
            captured["pin_text"] = pin_path.read_text() if pin_path and pin_path.is_file() else ""
            return 1

        env = {**self.BASE_ENV, **(env_override or {})}
        with TemporaryDirectory() as root, patch.dict("os.environ", env), \
                patch.object(fw, "BUILD_DIR", Path(root)), \
                patch.object(fw, "signing_key", return_value=Path("key.pem")), \
                patch.object(fw, "release_signer", return_value=(Path("public.pem"), "0")), \
                patch.object(fw.mbedtls_input, "prepare", return_value=Path("mbedtls")), \
                patch.object(fw.mcuboot_input, "prepare", return_value=Path("mcuboot")), \
                patch.object(fw, "in_toolchain", fake_toolchain):
            self.assertEqual(1, fw.main(argv))
        return captured["names"], captured["pin_text"]

    def test_cli_pins_injected_into_enrollment_pin_conf_and_preserve_conf_names(self):
        for extra in (
            ["--return-vault-hex", self.VALID_VAULT, "--operator-pub-hex", self.VALID_OP_PUB],
            [f"--return-vault-hex={self.VALID_VAULT}", f"--operator-pub-hex={self.VALID_OP_PUB}",
             "--require-hw-v2-pins"],
        ):
            with self.subTest(extra=extra):
                names, pin_text = self.capture_build(
                    ["build", "--release", "--spending", "--approtect", "--security-counter=1", *extra]
                )
                self.assertEqual(
                    ["release.conf", "pilot-tls.conf", "spending.conf", "approtect.conf",
                     "enrollment-pin.conf", "counted-update.conf"],
                    names,
                )
                lines = pin_text.splitlines()
                self.assertIn(f'CONFIG_NU54_INSTALL_AUTHORITY_HEX="{self.ENROLL_HEX.lower()}"', lines)
                self.assertIn(f'CONFIG_NU54_HW_V2_RETURN_VAULT_HEX="{self.VALID_VAULT_NORM}"', lines)
                self.assertIn(f'CONFIG_NU54_HW_V2_OPERATOR_PUB_HEX="{self.VALID_OP_PUB_NORM}"', lines)

    def test_env_pins_fallback_and_cli_overrides_env(self):
        names, pin_text = self.capture_build(
            ["build", "--release", "--spending", "--approtect", "--security-counter=1", "--require-hw-v2-pins"],
            env_override={
                "NU54_HW_V2_RETURN_VAULT_HEX": self.VALID_VAULT,
                "NU54_HW_V2_OPERATOR_PUB_HEX": self.VALID_OP_PUB,
            },
        )
        self.assertIn("enrollment-pin.conf", names)
        self.assertIn(f'CONFIG_NU54_HW_V2_RETURN_VAULT_HEX="{self.VALID_VAULT_NORM}"', pin_text)
        self.assertIn(f'CONFIG_NU54_HW_V2_OPERATOR_PUB_HEX="{self.VALID_OP_PUB_NORM}"', pin_text)

        _, overridden = self.capture_build(
            ["build", "--release", "--spending", "--approtect", "--security-counter=1",
             "--return-vault-hex", self.ALT_VAULT, "--operator-pub-hex", self.ALT_OP_PUB],
            env_override={
                "NU54_HW_V2_RETURN_VAULT_HEX": self.VALID_VAULT,
                "NU54_HW_V2_OPERATOR_PUB_HEX": self.VALID_OP_PUB,
            },
        )
        self.assertIn(f'CONFIG_NU54_HW_V2_RETURN_VAULT_HEX="{self.ALT_VAULT_NORM}"', overridden)
        self.assertIn(f'CONFIG_NU54_HW_V2_OPERATOR_PUB_HEX="{self.ALT_OP_PUB}"', overridden)

    def test_negative_validation_rejects_invalid_and_partial_pins_before_toolchain(self):
        base = ["build", "--release", "--spending", "--approtect", "--security-counter=1"]
        cases = [
            # Partial pairs (CLI and env)
            (base + ["--return-vault-hex", self.VALID_VAULT], {}, "together"),
            (base + ["--operator-pub-hex", self.VALID_OP_PUB], {}, "together"),
            (base, {"NU54_HW_V2_RETURN_VAULT_HEX": self.VALID_VAULT}, "together"),
            (base, {"NU54_HW_V2_OPERATOR_PUB_HEX": self.VALID_OP_PUB}, "together"),
            # --require-hw-v2-pins without pins
            (base + ["--require-hw-v2-pins"], {}, "HW V2 commissioning pins required"),
            # Zero and placeholder addresses
            (base + ["--return-vault-hex", "0x" + "0" * 40, "--operator-pub-hex", self.VALID_OP_PUB], {}, "zero|placeholder"),
            (base + ["--return-vault-hex", "0" * 40, "--operator-pub-hex", self.VALID_OP_PUB], {}, "zero|placeholder"),
            (base + ["--return-vault-hex", "0x0000000000000000000000000000000000008283",
                     "--operator-pub-hex", self.VALID_OP_PUB], {}, "zero|placeholder"),
            (base + ["--return-vault-hex", "0000000000000000000000000000000000008283",
                     "--operator-pub-hex", self.VALID_OP_PUB], {}, "zero|placeholder"),
            (base + ["--return-vault-hex", self.VALID_VAULT, "--operator-pub-hex", "0x" + "0" * 64], {}, "zero"),
            (base + ["--return-vault-hex", self.VALID_VAULT, "--operator-pub-hex", "0" * 64], {}, "zero"),
            # Wrong lengths & non-hex
            (base + ["--return-vault-hex", "11" * 19, "--operator-pub-hex", self.VALID_OP_PUB], {}, "40"),
            (base + ["--return-vault-hex", "11" * 21, "--operator-pub-hex", self.VALID_OP_PUB], {}, "40"),
            (base + ["--return-vault-hex", "zz" * 20, "--operator-pub-hex", self.VALID_OP_PUB], {}, "40"),
            (base + ["--return-vault-hex", self.VALID_VAULT, "--operator-pub-hex", "22" * 31], {}, "64"),
            (base + ["--return-vault-hex", self.VALID_VAULT, "--operator-pub-hex", "22" * 33], {}, "64"),
            (base + ["--return-vault-hex", self.VALID_VAULT, "--operator-pub-hex", "gg" * 32], {}, "64"),
            # Duplicate / missing CLI option values
            (base + ["--return-vault-hex", self.VALID_VAULT, "--return-vault-hex", self.ALT_VAULT,
                     "--operator-pub-hex", self.VALID_OP_PUB], {}, "--return-vault-hex"),
            (base + ["--return-vault-hex", self.VALID_VAULT,
                     "--operator-pub-hex", self.VALID_OP_PUB, "--operator-pub-hex", self.ALT_OP_PUB], {}, "--operator-pub-hex"),
            (base + ["--return-vault-hex"], {}, "--return-vault-hex"),
            (base + ["--return-vault-hex="], {}, "--return-vault-hex"),
            (base + ["--operator-pub-hex"], {}, "--operator-pub-hex"),
            # Profile guards (non-spending / official / rental / dev)
            (["build", "--release", "--return-vault-hex", self.VALID_VAULT,
              "--operator-pub-hex", self.VALID_OP_PUB], {}, "HW V2 pins require"),
            (["build", "--release", "--require-hw-v2-pins"], {}, "HW V2"),
            (["build", "--rental", "--return-vault-hex", self.VALID_VAULT,
              "--operator-pub-hex", self.VALID_OP_PUB], {}, "HW V2 pins require"),
            (["build", "--release", "--approtect", "--official", "--security-counter=1",
              "--return-vault-hex", self.VALID_VAULT, "--operator-pub-hex", self.VALID_OP_PUB], {}, "HW V2 pins require"),
            (["build", "--return-vault-hex", self.VALID_VAULT, "--operator-pub-hex", self.VALID_OP_PUB], {}, "HW V2 pins require"),
        ]
        for argv, env_override, pattern in cases:
            with self.subTest(argv=argv, env_override=env_override), \
                    patch.dict("os.environ", {**self.BASE_ENV, **env_override}), \
                    patch.object(fw, "signing_key", side_effect=AssertionError("must fail before signing_key")), \
                    patch.object(fw, "in_toolchain", side_effect=AssertionError("must not invoke toolchain")), \
                    self.assertRaisesRegex(SystemExit, pattern):
                fw.main(argv)

    def test_hw_v2_evidence_reads_back_generated_config(self):
        with TemporaryDirectory() as root, patch.object(fw, "BUILD_DIR", Path(root)):
            config = Path(root) / "app/zephyr/.config"
            with self.assertRaises(SystemExit):
                fw.hw_v2_evidence(self.VALID_VAULT_NORM, self.VALID_OP_PUB_NORM)

            config.parent.mkdir(parents=True)
            good = (
                "CONFIG_NU54_HW_V2=y\n"
                f'CONFIG_NU54_HW_V2_RETURN_VAULT_HEX="{self.VALID_VAULT_NORM}"\n'
                f'CONFIG_NU54_HW_V2_OPERATOR_PUB_HEX="{self.VALID_OP_PUB_NORM}"\n'
            )
            config.write_text(good)
            fw.hw_v2_evidence(self.VALID_VAULT_NORM, self.VALID_OP_PUB_NORM)

            for bad in (
                good.replace("CONFIG_NU54_HW_V2=y\n", ""),
                good.replace(self.VALID_VAULT_NORM, self.ALT_VAULT_NORM),
                good.replace(self.VALID_OP_PUB_NORM, self.ALT_OP_PUB),
                "CONFIG_NU54_HW_V2=y\n",
            ):
                with self.subTest(bad=bad):
                    config.write_text(bad)
                    with self.assertRaises(SystemExit):
                        fw.hw_v2_evidence(self.VALID_VAULT_NORM, self.VALID_OP_PUB_NORM)

    def test_release_manifest_records_hw_v2_provenance_and_null_when_omitted(self):
        for pins in ((self.VALID_VAULT_NORM, self.VALID_OP_PUB_NORM), (None, None)):
            vault_hex, op_pub_hex = pins
            with self.subTest(pins=pins), TemporaryDirectory() as root_str:
                root = Path(root_str)
                build_dir = root / "build"
                app_dir = build_dir / "app/zephyr"
                boot_dir = build_dir / "mcuboot/zephyr"
                ncs_dir = root / "ncs"
                psa_dir = ncs_dir / "modules/crypto/oberon-psa-crypto"
                app_dir.mkdir(parents=True)
                boot_dir.mkdir(parents=True)
                psa_dir.mkdir(parents=True)

                compiler = root / "fake-gcc"
                compiler.write_text("#!/bin/sh\n")
                os.chmod(compiler, 0o755)
                nm_tool = root / "fake-nm"
                nm_tool.write_text("#!/bin/sh\n")
                os.chmod(nm_tool, 0o755)

                pub_bytes = b"\x01\x02\x03\x04"
                fingerprint = hashlib.sha256(pub_bytes).hexdigest()
                public_pem = root / "public.pem"
                public_pem.write_text("PUBLIC KEY")

                app_cfg_lines = [
                    "CONFIG_NRF_APPROTECT_LOCK=y",
                    "CONFIG_NRF_SECURE_APPROTECT_LOCK=y",
                    f'CONFIG_NU54_INSTALL_AUTHORITY_HEX="{self.ENROLL_HEX.lower()}"',
                    f'CONFIG_TF_PSA_CRYPTO_MODULE_DIR="{psa_dir}"',
                ]
                if vault_hex and op_pub_hex:
                    app_cfg_lines.extend([
                        "CONFIG_NU54_HW_V2=y",
                        f'CONFIG_NU54_HW_V2_RETURN_VAULT_HEX="{vault_hex}"',
                        f'CONFIG_NU54_HW_V2_OPERATOR_PUB_HEX="{op_pub_hex}"',
                    ])
                (app_dir / ".config").write_text("\n".join(app_cfg_lines) + "\n")
                (boot_dir / ".config").write_text(
                    "CONFIG_NRF_APPROTECT_LOCK=y\nCONFIG_NRF_SECURE_APPROTECT_LOCK=y\n"
                )
                (boot_dir / "autogen-pubkey.c").write_text(
                    "const unsigned char k[] = { 0x01, 0x02, 0x03, 0x04 };\n"
                )
                (build_dir / "app/CMakeCache.txt").write_text(
                    f"CMAKE_C_COMPILER:FILEPATH={compiler}\nCMAKE_NM:FILEPATH={nm_tool}\n"
                )
                for p in (
                    boot_dir / "zephyr.elf", boot_dir / "zephyr.hex", boot_dir / "zephyr.map",
                    app_dir / "zephyr.elf", app_dir / "zephyr.bin", app_dir / "zephyr.signed.bin",
                    app_dir / "zephyr.signed.hex", app_dir / "zephyr.map",
                    build_dir / "app_provision.hex",
                ):
                    p.write_bytes(b"artifact")

                def fake_toolchain(*cmd, runner=None):
                    del runner
                    if cmd[:2] == ("west", "manifest"):
                        (build_dir / "west-frozen.yml").write_text("manifest: {}\n")
                    return 0

                def fake_write_sbom(dest, tls_comp, psa_path):
                    del tls_comp, psa_path
                    dest.write_text("{}\n")

                with patch.object(fw, "BUILD_DIR", build_dir), \
                        patch.object(fw, "NCS_DIR", ncs_dir), \
                        patch.object(fw, "in_toolchain", fake_toolchain), \
                        patch.object(fw.subprocess, "check_output", return_value="deadbeef\n"), \
                        patch.object(fw.mbedtls_input, "evidence", return_value={"name": "mbedtls"}), \
                        patch.object(fw.mbedtls_input, "write_sbom", fake_write_sbom), \
                        patch.object(fw.mcuboot_input, "evidence", return_value={"name": "mcuboot"}):
                    fw.release_manifest(
                        False, True, public_pem, fingerprint, 1, self.ENROLL_HEX,
                        root / "mbedtls", root / "mcuboot",
                        hw_v2_vault_hex=vault_hex, hw_v2_op_pub_hex=op_pub_hex,
                    )

                manifest = json.loads((build_dir / "release-manifest.json").read_text())
                if vault_hex and op_pub_hex:
                    self.assertEqual(vault_hex, manifest["hwV2ReturnVaultHex"])
                    self.assertEqual(op_pub_hex, manifest["hwV2OperatorPubHex"])
                    self.assertEqual(
                        hashlib.sha256(bytes.fromhex(op_pub_hex)).hexdigest(),
                        manifest["hwV2OperatorPubSha256"],
                    )
                else:
                    self.assertIsNone(manifest["hwV2ReturnVaultHex"])
                    self.assertIsNone(manifest["hwV2OperatorPubHex"])
                    self.assertIsNone(manifest["hwV2OperatorPubSha256"])

    def test_ci_backward_compatibility_without_hw_v2_pins(self):
        captured = {}

        def fake_toolchain(*args, runner=None):
            del runner
            if args and args[0] == "west":
                conf_arg = next(arg for arg in args if arg.startswith("-Dapp_EXTRA_CONF_FILE="))
                paths = [Path(p) for p in conf_arg.split("=", 1)[1].split(";")]
                captured["names"] = [p.name for p in paths]
                pin_path = next(p for p in paths if p.name == "enrollment-pin.conf")
                captured["pin_text"] = pin_path.read_text()
            return 0

        with TemporaryDirectory() as root, patch.dict("os.environ", self.BASE_ENV), \
                patch.object(fw, "BUILD_DIR", Path(root)), \
                patch.object(fw, "signing_key", return_value=Path("key.pem")), \
                patch.object(fw, "release_signer", return_value=(Path("public.pem"), "0")), \
                patch.object(fw.mbedtls_input, "prepare", return_value=Path("mbedtls")), \
                patch.object(fw.mcuboot_input, "prepare", return_value=Path("mcuboot")), \
                patch.object(fw, "standby_evidence") as standby_ev, \
                patch.object(fw, "in_toolchain", fake_toolchain):
            self.assertEqual(0, fw.main(["build", "--release", "--spending", "--standby"]))
        standby_ev.assert_called_once()
        self.assertEqual(
            ["release.conf", "pilot-tls.conf", "spending.conf", "enrollment-pin.conf", "standby.conf"],
            captured["names"],
        )
        self.assertNotIn("CONFIG_NU54_HW_V2_RETURN_VAULT_HEX", captured["pin_text"])
        self.assertNotIn("CONFIG_NU54_HW_V2_OPERATOR_PUB_HEX", captured["pin_text"])

    def test_build_verifies_hw_v2_config_readback_when_pins_supplied(self):
        with TemporaryDirectory() as root, patch.dict("os.environ", self.BASE_ENV), \
                patch.object(fw, "BUILD_DIR", Path(root)), \
                patch.object(fw, "signing_key", return_value=Path("key.pem")), \
                patch.object(fw, "release_signer", return_value=(Path("public.pem"), "0")), \
                patch.object(fw.mbedtls_input, "prepare", return_value=Path("mbedtls")), \
                patch.object(fw.mcuboot_input, "prepare", return_value=Path("mcuboot")), \
                patch.object(fw, "standby_evidence"), \
                patch.object(fw, "in_toolchain", return_value=0):
            # Missing .config must fail closed when HW V2 pins were supplied
            with self.assertRaisesRegex(SystemExit, "HW V2 commissioning pins"):
                fw.main([
                    "build", "--release", "--spending", "--standby",
                    "--return-vault-hex", self.VALID_VAULT,
                    "--operator-pub-hex", self.VALID_OP_PUB,
                    "--require-hw-v2-pins",
                ])
            # Matching .config succeeds cleanly
            config = Path(root) / "app/zephyr/.config"
            config.parent.mkdir(parents=True)
            config.write_text(
                "CONFIG_NU54_HW_V2=y\n"
                f'CONFIG_NU54_HW_V2_RETURN_VAULT_HEX="{self.VALID_VAULT_NORM}"\n'
                f'CONFIG_NU54_HW_V2_OPERATOR_PUB_HEX="{self.VALID_OP_PUB_NORM}"\n'
            )
            self.assertEqual(0, fw.main([
                "build", "--release", "--spending", "--standby",
                "--return-vault-hex", self.VALID_VAULT,
                "--operator-pub-hex", self.VALID_OP_PUB,
                "--require-hw-v2-pins",
            ]))


if __name__ == "__main__":
    unittest.main()
