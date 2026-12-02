#!/usr/bin/env python3
"""The phone tells its time at its registration (owner decision of 2026-12-02).

Usage: clock_registration_test.py ORDER_BOARD

A board without an owner is behind the phone by ten minutes and by a day. In its registration session, after the start
(op 1) and before the proof (op 2), the phone sends the time command. The board keeps the time and answers that it
waits; it takes the time, without a second SW1, when this session's registration completes (SW1 and the PIN). The
owner's next session is then answered for a request that ends by the phone's clock. Without a registration the time
moves nothing. The requests go through the board's own frame(), manage() and clock code (board_pilot.h).
"""

import hashlib
import sys

from recovery_test import PAYLOAD, Key, Session
from restart_test import MANAGE, POLICY, Board, check

CLOCK = 8  # packages/protocol/v2/transport.md
CLOCK_SET = 0x81  # NU54_CLOCK_SET_OP
MOVED, NOT_FORWARD, BUTTON = 1, 2, 5  # NU54_CLOCK_MOVED, NU54_CLOCK_NOT_FORWARD, NU54_CLOCK_BUTTON


def told(reply):
    """Result and the board's earliest time from the reply to the time command."""
    body = reply[PAYLOAD:]
    assert body[0] == CLOCK_SET, body.hex()
    return body[1], int.from_bytes(body[2:10], "big")


def tell(session, phone):
    # The time as the phone reads it, ending 90 seconds later by its own word (NU54_PILOT_BRIEF_SECONDS is 95).
    return session.ask(CLOCK, bytes([CLOCK_SET]) + phone.to_bytes(8, "big"), phone + 90, "out", "ended")


def fresh_board(program, key):
    board = Board(program)
    board.until("booted")
    fingerprint = hashlib.sha256(key.spki).digest()
    board.ask(" ".join(POLICY.split(" ")[:-1] + [fingerprint.hex()]))
    assert board.grant(3 * 86400, 2)
    return board, fingerprint


def begin(session, fingerprint, phone):
    word, reply = session.ask(MANAGE, bytes([1, 1]) + fingerprint, phone + 60)
    assert word == "out", word
    return reply[PAYLOAD:PAYLOAD + 130]


def prove(session, key, challenge, phone):
    signature = key.sign(challenge)
    proof = bytes([2]) + challenge + bytes([len(key.spki)]) + key.spki + bytes([len(signature)]) + signature
    return session.ask(MANAGE, proof, phone + 60)[0]


def finish(board):
    board.child.stdin.close()
    board.child.wait(timeout=5)


def main(program):
    for behind in (600, 86400 + 600):
        name = "ten minutes" if behind < 86400 else "a day"
        key = Key()
        board, fingerprint = fresh_board(program, key)
        phone = board.clock[0] + behind

        check(f"{name} behind: a session that started no registration may not tell the time",
              tell(Session(board, fingerprint, "f1" * 16), phone)[0] == "ended")

        session = Session(board, fingerprint, "f2" * 16)
        challenge = begin(session, fingerprint, phone)
        word, reply = tell(session, phone + 1)
        result, earliest = told(reply) if word == "out" else (None, None)
        check(f"{name} behind: the time told in the registration waits for it", result == BUTTON and earliest < phone)
        check(f"{name} behind: the time is told once", tell(session, phone + 2)[0] == "ended")

        session = Session(board, fingerprint, "f3" * 16)
        challenge = begin(session, fingerprint, phone)
        assert tell(session, phone + 1)[0] == "out"
        check(f"{name} behind: the proof waits for SW1", prove(session, key, challenge, phone) == "prompt")
        board.ask("press")  # SW1 and the PIN twice: the registration completes, the session ends

        owner = Session(board, fingerprint, "f4" * 16)
        check(f"{name} behind: the owner's next session is answered for a request that ends by the phone's clock",
              owner.ask(MANAGE, bytes([3]), phone + 60)[0] == "out")
        word, reply = tell(owner, phone + 1)
        result, earliest = told(reply) if word == "out" else (None, None)
        check(f"{name} behind: the board took the phone's time at the registration, with no second SW1",
              word == "out" and phone <= earliest <= phone + 30)
        board.ask("close")
        finish(board)

    # SW1 and the PINs take 100 s: the time told before them still counts (its end moves with it).
    key = Key()
    board, fingerprint = fresh_board(program, key)
    phone = board.clock[0] + 600
    session = Session(board, fingerprint, "b1" * 16)
    challenge = begin(session, fingerprint, phone)
    assert tell(session, phone)[0] == "out"
    assert prove(session, key, challenge, phone) == "prompt"
    board.ask("later 100")
    board.ask("press")
    # The owner's session is not a late link: a request ending 60 s ahead by the phone's clock is answered only
    # if the board took the phone's time (it would be 600 s behind otherwise).
    check("100 s for SW1 and the PINs: the registration's time is taken all the same",
          Session(board, fingerprint, "b2" * 16).ask(MANAGE, bytes([3]), phone + 100 + 60)[0] == "out")
    board.ask("close")
    finish(board)

    # SW1 and the PINs take 200 s: past the session's 120 s, the registration still completes (it lives until its
    # own expiry) and its time is taken.
    key = Key()
    board, fingerprint = fresh_board(program, key)
    phone = board.clock[0] + 600
    session = Session(board, fingerprint, "b3" * 16)
    challenge = begin(session, fingerprint, phone)
    assert tell(session, phone)[0] == "out"
    assert prove(session, key, challenge, phone) == "prompt"
    board.ask("later 200")
    board.ask("press")
    # Only an owner's session may tell the time outside a registration, and the board's earliest time shows the
    # phone's time was taken.
    word, reply = tell(Session(board, fingerprint, "b4" * 16), phone + 201)
    check("200 s for SW1 and the PINs: the registration completes and its time is taken",
          word == "out" and phone + 200 <= told(reply)[1] <= phone + 230)
    board.ask("close")
    finish(board)

    # A registration that SW2 refused takes no time; nor does a registration without the time.
    key = Key()
    board, fingerprint = fresh_board(program, key)
    phone = board.clock[0] + 600
    session = Session(board, fingerprint, "e1" * 16)
    challenge = begin(session, fingerprint, phone)
    assert tell(session, phone)[0] == "out"
    assert prove(session, key, challenge, phone) == "prompt"
    board.ask("refuse")
    session = Session(board, fingerprint, "e2" * 16)
    challenge = begin(session, fingerprint, phone)
    assert prove(session, key, challenge, phone) == "prompt"
    board.ask("press")
    check("a refused registration and one without the time leave the board behind",
          Session(board, fingerprint, "e3" * 16).ask(MANAGE, bytes([3]), phone + 60)[0] == "ended")
    # The owner's own later session: a day ahead needs SW1, as before.
    word, reply = tell(Session(board, fingerprint, "e4" * 16), phone + 86400)
    check("the owner's later session needs SW1 for a day", word == "out" and told(reply)[0] == BUTTON)
    board.ask("close")
    finish(board)


if __name__ == "__main__":
    main(sys.argv[1])
