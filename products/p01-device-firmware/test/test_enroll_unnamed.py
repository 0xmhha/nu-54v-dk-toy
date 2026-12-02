"""A grant names no phone (board-held enrollment, owner decision 2 of 2026-12-02).

The real issuer (scripts/enroll_board.py issue) writes the owner field all zero and refuses a policy that still names a
phone; the board's own grant reader (test_install --grants, nu54_install_accept) takes such a grant.

Usage: test_enroll_unnamed.py TEST_INSTALL
"""

import hashlib
import json
from pathlib import Path
import secrets
import subprocess
import sys
import tempfile
import time

from cryptography import x509
from cryptography.hazmat.primitives import serialization

from test_runtime_enrollment import SCRIPTS, cert, key
from enroll_board import point, signed, spki

# The owner field of a grant: magic (4), challenge, identity and payer (117), time (8), counters and role (49),
# contract, token, beneficiary and merchant signer (20 each), merchant (32).
OWNER = 4 + 117 + 8 + 49 + 80 + 32


def write_key(path, private):
    path.touch(mode=0o600)
    path.write_bytes(private.private_bytes(serialization.Encoding.PEM, serialization.PrivateFormat.PKCS8,
                                           serialization.NoEncryption()))


def public(path, private):
    path.write_bytes(private.public_key().public_bytes(serialization.Encoding.PEM,
                                                       serialization.PublicFormat.SubjectPublicKeyInfo))


def main(runner):
    with tempfile.TemporaryDirectory(prefix="nu54-unnamed-") as directory:
        paths = Path(directory)
        authority, ca = key(), key()
        write_key(paths / "authority.pem", authority)
        public(paths / "authority.pub", authority)
        public(paths / "display.pub", key())
        public(paths / "recovery.pub", key())
        issuer = x509.Name([x509.NameAttribute(x509.NameOID.COMMON_NAME, "P01 local test CA")])
        (paths / "ca.pem").write_bytes(cert(issuer, issuer, ca.public_key(), ca, root=True))
        boards = []
        for index in range(2):
            board = key()
            write_key(paths / f"board{index}.key", board)
            (paths / f"board{index}.pem").write_bytes(cert(
                x509.Name([x509.NameAttribute(x509.NameOID.COMMON_NAME, "P01 test board")]), issuer, board.public_key(), ca))
            boards.append((index, board, secrets.token_bytes(20), secrets.token_bytes(32)))
        policy = {
            "revision": 1, "payer_generation": 1, "not_after": int(time.time()) + 1800, "max_amount": 30_000_000,
            "payer_role": 1, "merchant_key_version": 1, "beneficiary_version": 1,
            "contract": "11" * 20, "token": "22" * 20, "beneficiary": "33" * 20, "merchant_signer": "44" * 20,
            "merchant": "55" * 32, "terminal": "77" * 32,
        }

        def issue(document, board, offer, out):
            index, private, _, device = board
            (paths / "policy.json").write_text(json.dumps(document))
            return subprocess.run([sys.executable, str(SCRIPTS / "enroll_board.py"), "issue", "--commercial-testnet",
                                   "--spending", "--offer", str(offer), "--policy", str(paths / "policy.json"),
                                   "--ca", str(paths / "ca.pem"), "--board-certificate", str(paths / f"board{index}.pem"),
                                   "--display-public", str(paths / "display.pub"),
                                   "--recovery-public", str(paths / "recovery.pub"),
                                   "--board-pin", hashlib.sha256(spki(private.public_key())).hexdigest(),
                                   "--device", device.hex(), "--authority", str(paths / "authority.pem"),
                                   "--out", str(out)], capture_output=True, text=True)

        # As test_runtime_enrollment.py: board 0, board 1, then board 0 again with a new challenge.
        pairs = []
        for turn, board in enumerate((boards[0], boards[1], boards[0])):
            index, private, payer, device = board
            offer, grant = paths / f"offer{turn}.bin", paths / f"grant{turn}.bin"
            body = b"N54E" + secrets.token_bytes(32) + point(private.public_key()) + payer + device
            offer.write_bytes(body + signed(paths / f"board{index}.key", body))
            done = issue(policy, board, offer, grant)
            assert done.returncode == 0, done.stderr
            data = grant.read_bytes()
            assert data[:4] == b"N54Q" and data[OWNER:OWNER + 32] == bytes(32), "the grant must name no phone"
            assert data[OWNER + 32:OWNER + 64] == bytes.fromhex(policy["terminal"]), "the field after it is the terminal"
            pairs += [str(offer), str(grant)]
        print("ok   the issuer writes grants that name no phone")

        for named in ("66" * 32, "00" * 32):
            refused = issue({**policy, "owner": named}, boards[0], paths / "offer0.bin", paths / "named.bin")
            assert refused.returncode != 0 and "no longer names a phone" in refused.stderr, refused.stderr
            assert not (paths / "named.bin").exists()
        print("ok   a policy that still names a phone is refused, with the reason")

        # The board's own reader takes them, as test_runtime_enrollment.py runs it.
        subprocess.run([runner, "--grants", str(paths / "authority.pub"), *pairs], check=True)
        print("ok   the board's grant reader takes them")


if __name__ == "__main__":
    main(sys.argv[1])
