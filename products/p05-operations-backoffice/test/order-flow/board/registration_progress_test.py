#!/usr/bin/env python3
"""The registering phone hears at once when SW1 took its registration (owner decision of 2026-12-02).

Usage: registration_progress_test.py ORDER_BOARD

A phone that offered it (op 0x76 with the generation the registration gives) gets one APPROVAL_PROGRESS message
(command 6, payload [1, generation]) for its proof request as soon as SW1 is pressed, before the PIN, then the
registration's reply. A phone that did not offer it gets the reply only, as before. The requests go through the
board's own manage(), device_pilot_button() and transport (board_pilot.h).
"""

import hashlib
import sys

from recovery_test import PAYLOAD, Key, Session
from restart_test import MANAGE, POLICY, Board, check

PROGRESS_OFFER = 0x76  # NU54_V2_APPROVAL_PROGRESS_OP
PROGRESS, REPLY = 6, 5  # nu54_v2_command: NU54_V2_APPROVAL_PROGRESS, NU54_V2_REPLY
COMMAND = 2 + 16 + 4 + 2  # stream length, epoch, sequence, chunk index and count


def press_and_collect(board):
    """SW1 (and the PIN): every frame the board sends until it is done."""
    board.child.stdin.write("press\n")
    board.child.stdin.flush()
    frames = []
    while True:
        line = board.child.stdout.readline().strip()
        if not line:
            raise SystemExit("FAIL the board ended")
        word, *rest = line.split(" ")
        if word == "out":
            frames.append(bytes.fromhex(rest[0]))
        if word == "ok":
            return frames


def registration(program, offer):
    key = Key()
    board = Board(program)
    board.until("booted")
    fingerprint = hashlib.sha256(key.spki).digest()
    board.ask(" ".join(POLICY.split(" ")[:-1] + [fingerprint.hex()]))
    assert board.grant(3000, 2)
    now = board.clock[0]
    session = Session(board, fingerprint, "c1" * 16)
    if offer is not None:
        word, reply = session.ask(MANAGE, bytes([PROGRESS_OFFER]) + offer.to_bytes(8, "big"), now + 60, "out", "ended")
        if word != "out":
            board.child.stdin.close()
            return word, []
        assert reply[COMMAND] == REPLY
    word, reply = session.ask(MANAGE, bytes([1, 1]) + fingerprint, now + 60)
    challenge = reply[PAYLOAD:PAYLOAD + 130]
    signature = key.sign(challenge)
    proof = bytes([2]) + challenge + bytes([len(key.spki)]) + key.spki + bytes([len(signature)]) + signature
    assert session.ask(MANAGE, proof, now + 60)[0] == "prompt"
    frames = press_and_collect(board)
    board.child.stdin.close()
    board.child.wait(timeout=5)
    return "out", frames


def main(program):
    word, frames = registration(program, 1)
    commands = [frame[COMMAND] for frame in frames]
    check("a phone that offered it hears SW1 at once, then the registration's reply", commands == [PROGRESS, REPLY])
    progress = frames[0][PAYLOAD:]
    check("the message is [1, the registration's generation]", progress == bytes([1]) + (1).to_bytes(8, "big"))
    word, frames = registration(program, None)
    check("a phone that did not offer it gets the reply only", [frame[COMMAND] for frame in frames] == [REPLY])
    check("an offer for another generation is refused", registration(program, 2)[0] == "ended")


if __name__ == "__main__":
    main(sys.argv[1])
