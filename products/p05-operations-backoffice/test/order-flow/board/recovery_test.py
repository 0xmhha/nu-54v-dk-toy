#!/usr/bin/env python3
"""The host board's SW3 recovery session (board-held-enrollment.md, decision of 2026-12-02): a new phone may read
the enrollment document (0x86) to check the original board, and nothing that moves money or changes the wallet.

Usage: recovery_test.py ORDER_BOARD

A phone registers first (P-256 key, the board's challenge, SW1 and the PIN), so that the board has an owner and a
wallet key, as a board in a lost-phone replacement has. The requests go through the board's own manage() and frame()
(board_pilot.h); "recover" turns the open session into one of the recovery window, as poll_tls binds it there.
"""

import hashlib
import secrets
import sys
import time

from restart_test import MANAGE, MANAGEMENT, POLICY, Board, check

# ---- P-256 and ECDSA with SHA-256, plain Python: the test needs no package beyond the standard library ----
P = 2**256 - 2**224 + 2**192 + 2**96 - 1
N = 0xFFFFFFFF00000000FFFFFFFFFFFFFFFFBCE6FAADA7179E84F3B9CAC2FC632551
A = P - 3
G = (0x6B17D1F2E12C4247F8BCE6E563A440F277037D812DEB33A0F4A13945D898C296,
     0x4FE342E2FE1A7F9B8EE7EB4A7C0F9E162BCE33576B315ECECBB6406837BF51F5)
SPKI_HEADER = bytes.fromhex("3059301306072a8648ce3d020106082a8648ce3d030107034200")


def add(p1, p2):
    if p1 is None:
        return p2
    if p2 is None:
        return p1
    if p1[0] == p2[0] and (p1[1] + p2[1]) % P == 0:
        return None
    if p1 == p2:
        slope = (3 * p1[0] * p1[0] + A) * pow(2 * p1[1], -1, P) % P
    else:
        slope = (p2[1] - p1[1]) * pow(p2[0] - p1[0], -1, P) % P
    x = (slope * slope - p1[0] - p2[0]) % P
    return x, (slope * (p1[0] - x) - p1[1]) % P


def multiply(k, point):
    result = None
    while k:
        if k & 1:
            result = add(result, point)
        point, k = add(point, point), k >> 1
    return result


def der_integer(value):
    raw = value.to_bytes(32, "big").lstrip(b"\0") or b"\0"
    if raw[0] & 0x80:
        raw = b"\0" + raw
    return bytes([2, len(raw)]) + raw


class Key:
    def __init__(self):
        self.secret = secrets.randbelow(N - 1) + 1
        x, y = multiply(self.secret, G)
        self.spki = SPKI_HEADER + b"\x04" + x.to_bytes(32, "big") + y.to_bytes(32, "big")

    def sign(self, message):
        digest = int.from_bytes(hashlib.sha256(message).digest(), "big")
        while True:
            k = secrets.randbelow(N - 1) + 1
            r = multiply(k, G)[0] % N
            s = pow(k, -1, N) * (digest + r * self.secret) % N
            if r and s:
                body = der_integer(r) + der_integer(s)
                return bytes([0x30, len(body)]) + body

PAY_PREPARE = 2  # packages/protocol/v2/transport.md
DOCUMENT = 0x86  # NU54_OWNER_DOCUMENT_OP
CHUNK = 192  # NU54_V2_CHUNK_SIZE
# The reply's payload in an "out": stream length (2), epoch (16), sequence (4), chunk index and count (2), then the
# body: command (1), request id (16), expiry (8).
PAYLOAD = 2 + 16 + 4 + 2 + 1 + 16 + 8


class Session:
    """One TLS session of a phone with `peer`'s key: frames numbered from 0, request ids that differ."""

    def __init__(self, board, peer, epoch):
        self.board, self.epoch, self.sent, self.asked = board, bytes.fromhex(epoch), 0, 0
        self.open = board.ask(f"connect {epoch} {peer.hex()}", "open", "denied") == "open"

    def ask(self, command, payload, expires, *answers):
        self.asked += 1
        body = bytes([command]) + bytes([command, self.asked] + [0] * 14) + expires.to_bytes(8, "big") + payload
        chunks = [body[i:i + CHUNK] for i in range(0, len(body), CHUNK)]
        stream = bytes([MANAGEMENT]) if self.sent == 0 else b""
        # Every chunk of a message carries the message's number (nu54_transport_v2.c counts messages).
        for index, chunk in enumerate(chunks):
            frame = self.epoch + self.sent.to_bytes(4, "big") + bytes([index, len(chunks)]) + chunk
            stream += len(frame).to_bytes(2, "big") + frame
        self.sent += 1
        line = self.board.ask("data " + stream.hex(), *(answers or ("out", "ended", "prompt")))
        word, *rest = line.split(" ")
        return (word, bytes.fromhex(rest[0])) if word == "out" else (word, b"")


def register(board, key, fingerprint, now):
    spki = key.spki
    session = Session(board, fingerprint, "a1" * 16)
    word, reply = session.ask(MANAGE, bytes([1, 1]) + fingerprint, now + 60)
    challenge = reply[PAYLOAD:PAYLOAD + 130]
    check("the board gives a registration challenge", word == "out" and len(challenge) == 130 and challenge[0] == 1)
    signature = key.sign(challenge)
    proof = bytes([2]) + challenge + bytes([len(spki)]) + spki + bytes([len(signature)]) + signature
    check("the proof waits for SW1", session.ask(MANAGE, proof, now + 60)[0] == "prompt")
    board.ask("press")
    word, status = Session(board, fingerprint, "a2" * 16).ask(MANAGE, bytes([3]), now + 60)
    check("the phone is the owner", word == "out" and status[PAYLOAD + 1] == 1)
    board.ask("close")


def recovery(board, fingerprint, epoch):
    session = Session(board, fingerprint, epoch)
    board.ask("recover")
    return session


def main(program):
    board = Board(program)
    board.until("booted")
    key = Key()
    fingerprint = hashlib.sha256(key.spki).digest()
    # The host board still pins the phone a grant names (its own `start`); the grant here names this phone.
    board.ask(" ".join(POLICY.split(" ")[:-1] + [fingerprint.hex()]))
    check("the operator's grant", board.grant(3000, 2))
    now = int(time.time())
    register(board, key, fingerprint, now)

    word, reply = recovery(board, fingerprint, "b1" * 16).ask(MANAGE, bytes([DOCUMENT]), now + 60)
    check("a recovery session gets the enrollment document",
          word == "out" and len(reply) > PAYLOAD + 3 and reply[PAYLOAD] == DOCUMENT and
          int.from_bytes(reply[PAYLOAD + 1:PAYLOAD + 3], "big") > 0)
    board.ask("close")
    check("the document asks for the op alone",
          recovery(board, fingerprint, "b2" * 16).ask(MANAGE, bytes([DOCUMENT, 0]), now + 60)[0] == "ended")

    actions = {
        "set the return address (0x7a)": bytes([0x7a]) + bytes([0xcd] * 20),
        "reset from the app (0x7c)": bytes([0x7c]),
        "add an account (0x83)": bytes([0x83, 1]) + (1).to_bytes(4, "big"),
        "change the PIN (0x8a)": bytes([0x8a]),
    }
    for number, (what, payload) in enumerate(actions.items()):
        # The owner's own session is asked for SW1, so the refusal below is the recovery session's.
        word, _ = Session(board, fingerprint, f"{0xc0 + number:02x}" * 16).ask(MANAGE, payload, now + 60)
        check(f"the owner's session may {what}: SW1 is asked for", word == "prompt")
        board.ask("close")
        word, _ = recovery(board, fingerprint, f"{0xd0 + number:02x}" * 16).ask(MANAGE, payload, now + 60)
        check(f"a recovery session may not {what}", word == "ended")
    # Reads of the owner's wallet: answered to the owner, not in a recovery session.
    for number, (what, payload) in enumerate({"the wallet status (0x7f)": bytes([0x7f]),
                                              "the accounts (0x84)": bytes([0x84]),
                                              "the seed's chains (0x82)": bytes([0x82])}.items()):
        word, _ = Session(board, fingerprint, f"{0xa4 + number:02x}" * 16).ask(MANAGE, payload, now + 60)
        check(f"the owner's session reads {what}", word == "out")
        board.ask("close")
        word, _ = recovery(board, fingerprint, f"{0xb4 + number:02x}" * 16).ask(MANAGE, payload, now + 60)
        check(f"a recovery session does not read {what}", word == "ended")
    returning = bytes([0x7b]) + (1).to_bytes(8, "big") + (now + 300).to_bytes(8, "big") + bytes([1] * 32)
    check("a recovery session may not sign the return (0x7b)",
          recovery(board, fingerprint, "e1" * 16).ask(MANAGE, returning, now + 60)[0] == "ended")
    check("a recovery session may not pay",
          recovery(board, fingerprint, "e2" * 16).ask(PAY_PREPARE, bytes(64), now + 60)[0] == "ended")


if __name__ == "__main__":
    main(sys.argv[1])
