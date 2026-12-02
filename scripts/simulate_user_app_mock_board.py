#!/usr/bin/env python3
"""The user app on an Android emulator against the host board, with the board's replies changed on request.

The world is the one of simulate_user_app.py; its host is test/order-flow/mock-board/mockBoardHost.test.ts, which can
change one reply of the board process (the firmware compiled for the host) before the phone gets it. With no change
the phone gets the board's own bytes. This walks the phone's side of the PIN lock (#79), the board seed accounts (#84)
and 체인과 계정 (#85) with the board's correct values and with error values, and keeps a screenshot of each screen.
--pre-seed runs the walk's first flows on a board built without the seed (NU54_ORDER_FLOW_SEED=OFF), the earlier
firmware.
"""

import argparse
import json
import os
from pathlib import Path
import sys
import time
import urllib.request

if __name__ == "__main__":
    sys.dont_write_bytecode = True

import simulate_user_app as simulation
from simulate_user_app_walk import Walk
import test_order_flow as flow

CONTROL = "http://127.0.0.1:8791/mock"
# Payload offsets of the replies (ownerWire.ts): 0x82 op, count, chains of 24 bytes; 0x84 op, count, entries of 58
# bytes (code, index(4), key(33), hash(20)); 0x7f pinWait at 58. The 0x85 proof is changed in the app's Jest test
# (mockBoardVerification.test.tsx): this stand-in does not sign one.
BASE_CHAIN_ID = 2 + 24 + 9
SECOND_ENTRY_INDEX = 2 + 58 + 4
PIN_WAIT = 58


def mock(*changes):
    """Asks the host to change the board's replies; no argument puts the board's own replies back."""
    request = urllib.request.Request(CONTROL, json.dumps({"changes": list(changes)}).encode(), method="POST")
    with urllib.request.urlopen(request, timeout=10) as reply:
        return json.load(reply)


def seen():
    with urllib.request.urlopen(CONTROL, timeout=10) as reply:
        return json.load(reply)["seen"]


class MockWalk(Walk):
    NEEDED = ("agree", "connect")

    def __init__(self, adb, step, evidence, pre_seed=False):
        super().__init__(adb, step, evidence)
        self.pre_seed = pre_seed
        self.results = []

    # ---- helpers ----
    def choose(self, label):
        """A button of the board chooser: the board is looked for first when the list is empty."""
        if not self.find(label):
            self.tap("내 보드 찾기")
        self.tap(label, 40)

    def accounts_page(self):
        self.tap("설정")
        self.tap("내 보드")
        self.tap("체인과 계정")
        self.sees("보드가 직접 만든 시드")

    def leave_page(self):
        """Back to the settings tab: the page forgets the addresses it proved."""
        self.tap("돌아가기")
        self.tap("설정")

    def absent(self, *texts):
        words = " | ".join(self.words())
        for text in texts:
            assert text not in words, f"on the screen: {text}"

    def stable_account(self):
        return self.step("state")["account"].lower()

    # ---- flows ----
    def connect(self):
        self.connect_board()

    def chains_correct(self):
        self.accounts_page()
        self.choose("보드 연결해 체인 읽기")
        self.sees("StableNet 테스트넷")
        self.sees("계정 1개 · StableNet 시험 토큰")
        self.sees("사용 안 함")
        self.shot("10-chains-correct")
        assert [entry["asked"] for entry in seen()][-2:] == [0x82, 0x84], seen()[-4:]

    def proof_unanswered(self):
        """0x85 on this stand-in: board_host.c signs no 0x85 statement with the board identity key (its
        device_install_account_statement takes the 0x79 statement alone), so the board ends the session silently."""
        self.tap("StableNet 테스트넷")
        self.sees("0번은 결제와 반납에 쓰는 보드 계정")
        started = time.monotonic()
        self.choose("보드 연결해 주소 확인")
        self.sees("보드의 답을 받지 못했습니다", 40)
        self.results.append(("11-proof-unanswered", round(time.monotonic() - started)))
        self.absent(self.stable_account(), "0번 주소 공유")
        assert 0x85 not in [entry["asked"] for entry in seen()], "the board answered 0x85"
        self.shot("11-proof-unanswered-stand-in")

    def add_refused(self):
        self.step("board", change={"answer": "refuse"})
        self.choose("보드에서 1번 계정 열기")
        self.sees("보드에서 거절했습니다. 바뀐 것은 없습니다.", 60)
        self.sees("1개 / 8개")
        self.shot("12-add-refused-sw2")

    def add_account(self):
        """SW1 opens the account on the board (its own 0x83 answer); the proof after it is unanswered here."""
        self.step("board", change={"answer": "press"})
        self.choose("보드에서 1번 계정 열기")
        self.sees("보드의 답을 받지 못했습니다", 60)
        assert 0x83 in [entry["asked"] for entry in seen()], "no 0x83 answer"
        self.shot("13-add-sw1-then-proof-unanswered")
        self.leave_page()
        self.accounts_page()
        self.choose("보드 연결해 체인 읽기")
        self.sees("계정 2개 · StableNet 시험 토큰")
        self.tap("StableNet 테스트넷")
        self.sees("2개 / 8개")
        self.sees("보드에서 2번 계정 열기")
        self.shot("14-add-sw1-reread")
        self.leave_page()

    def read_fails(self, name, change, text, seconds=30):
        mock(change)
        try:
            self.accounts_page()
            self.choose("보드 연결해 체인 읽기")
            started = time.monotonic()
            self.sees(text, seconds)
            self.results.append((name, round(time.monotonic() - started)))
            self.absent("계정 1개 · StableNet 시험 토큰")
            self.shot(name)
        finally:
            mock()
            self.leave_page()

    def chains_wrong_chain_id(self):
        self.read_fails("23-chains-wrong-chain-id", {"op": 0x82, "kind": "flip", "at": BASE_CHAIN_ID}, "보드의 답이 이 앱이 아는 형식과 다릅니다")

    def accounts_gap(self):
        self.read_fails("24-accounts-gap", {"op": 0x84, "kind": "flip", "at": SECOND_ENTRY_INDEX}, "보드의 답이 이 앱이 아는 형식과 다릅니다")

    def no_seed_link_lost(self):
        """The link ends at once on 0x82: what the app takes for a board without the seed."""
        self.read_fails("25-no-seed-link-lost", {"op": 0x82, "kind": "drop"}, "이 보드는 체인별 계정을 지원하지 않습니다")

    def no_seed_session_ended(self):
        """The firmware's way: the session ends without a word and the link stays (device_pilot.c reset_link)."""
        self.read_fails("26-no-seed-session-ended", {"op": 0x82, "kind": "end"}, "이 보드는 체인별 계정을 지원하지 않습니다", 60)

    def no_seed_connection_lost(self):
        """0x82 unanswered and the board out of reach for the next session: a connection failure, not "not supported"."""
        mock({"op": 0x82, "kind": "end"})
        try:
            self.accounts_page()
            self.choose("보드 연결해 체인 읽기")
            self.step("around", change={"board": False})
            started = time.monotonic()
            self.sees("보드의 답을 받지 못했습니다", 60)
            self.results.append(("27-no-seed-connection-lost", round(time.monotonic() - started)))
            self.shot("27-no-seed-connection-lost")
            self.absent("이 보드는 체인별 계정을 지원하지 않습니다")
        finally:
            self.step("around", change={"board": True})
            mock()
            self.leave_page()

    def address_refreshed(self):
        """내 보드 right after the return address was stored at the registration: no status read in between."""
        self.tap("설정")
        self.tap("내 보드")
        self.sees("반납받을 주소 저장됨", 20)
        self.shot("03-board-page-after-address")

    def board_page_status(self, name, pin_wait, text):
        """The status (0x7f) read again with this pinWait, then 내 보드 as it shows it."""
        mock({"op": 0x7f, "kind": "set", "at": PIN_WAIT, "value": list(pin_wait.to_bytes(4, "big"))})
        try:
            self.tap("설정")
            self.tap("내 보드")
            self.tap("보드 연결·상태 확인")
            if not self.find("등록 상태 확인"):
                self.tap("하드월렛 기기 찾기")
            self.tap("등록 상태 확인", 40)
            deadline = time.monotonic() + 40
            while 0x7f not in [entry["asked"] for entry in seen()] and time.monotonic() < deadline:
                time.sleep(1)
            time.sleep(3)
            self.tap("설정")
            self.tap("내 보드")
            self.sees(text, 20)
            self.shot(name)
        finally:
            mock()

    def pin_wait(self):
        self.board_page_status("30-pin-wait-300", 300, "PIN 입력 대기 중 · 5분")
        self.tap("PIN 바꾸기")
        mock({"op": 0x7f, "kind": "set", "at": PIN_WAIT, "value": [0, 0, 1, 0x2c]})
        try:
            self.choose("보드에서 PIN 바꾸기")
            self.sees("PIN을 여러 번 틀려 보드가 입력을 막았습니다", 30)
            self.shot("31-pin-change-during-wait")
        finally:
            mock()
            self.tap("돌아가기")

    def pin_locked(self):
        self.board_page_status("32-pin-locked", 0x7fffffff, "PIN 잠김 · 반납만 할 수 있습니다")
        self.tap("PIN 바꾸기")
        self.sees("PIN이 잠겼습니다")
        self.absent("보드에서 PIN 바꾸기")
        self.shot("33-pin-page-locked")
        self.tap("돌아가기")
        self.tap("공장 초기화")
        time.sleep(2)
        self.shot("34-reset-page-locked")
        self.absent("앱에서 초기화 계속")
        self.tap("돌아가기")

    def pin_change(self):
        # The status says the board is no longer locked once the change is put back: read it again first.
        self.board_page_status("35-status-again", 0, "반납받을 주소 저장됨")
        self.tap("PIN 바꾸기")
        self.sees("1234, 9876처럼 이어지는 숫자는 새 PIN으로 받지 않습니다")
        self.step("board", change={"answer": "refuse"})
        self.choose("보드에서 PIN 바꾸기")
        self.sees("보드에서 거절했습니다. 바뀐 것은 없습니다.", 60)
        self.shot("36-pin-change-sw2")
        self.step("board", change={"answer": "press"})
        self.choose("보드에서 PIN 바꾸기")
        self.sees("보드의 PIN을 바꿨습니다.", 60)
        self.shot("37-pin-changed")

    def pin_change_wrong(self):
        """A wrong old PIN (or a weak new one): the board ends the session without an answer."""
        self.step("board", change={"answer": "wrongpin"})
        started = time.monotonic()
        self.choose("보드에서 PIN 바꾸기")
        self.sees("보드가 PIN을 바꾸지 않았습니다", 170)
        self.results.append(("38-pin-change-wrong-pin", round(time.monotonic() - started)))
        self.shot("38-pin-change-wrong-pin")
        self.step("board", change={"answer": "press"})
        self.tap("돌아가기")

    def pre_seed_board(self):
        """A board of the earlier firmware: its own answer to 0x82, unchanged."""
        self.accounts_page()
        started = time.monotonic()
        self.choose("보드 연결해 체인 읽기")
        deadline = time.monotonic() + 40
        while time.monotonic() < deadline:
            words = " | ".join(self.words())
            if "지원하지 않습니다" in words or "답을 받지 못했습니다" in words:
                break
            time.sleep(1)
        self.results.append(("40-pre-seed-board", round(time.monotonic() - started)))
        self.shot("40-pre-seed-board")
        self.sees("이 보드는 체인별 계정을 지원하지 않습니다", 5)

    def flows(self):
        if self.pre_seed:
            return (self.agree, self.connect, self.pre_seed_board)
        return (self.agree, self.connect, self.address_refreshed, self.chains_correct, self.proof_unanswered, self.add_refused, self.add_account,
                self.chains_wrong_chain_id, self.accounts_gap, self.no_seed_link_lost, self.no_seed_session_ended, self.no_seed_connection_lost,
                self.pin_wait, self.pin_locked, self.pin_change, self.pin_change_wrong)


def main(arguments=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("serial", help="the emulator, for example emulator-5554")
    parser.add_argument("--walk", type=Path, required=True, metavar="DIRECTORY", help="a new directory for the screenshots")
    parser.add_argument("--pre-seed", action="store_true", help="a board of the earlier firmware, built without the seed")
    parser.add_argument("--pre-seed-board", type=Path, help="that board, built already (cmake -DNU54_ORDER_FLOW_SEED=OFF)")
    parser.add_argument("--postgres-bin", type=Path, default=os.environ.get("POSTGRES_BIN"), help="directory with the PostgreSQL tools")
    parser.add_argument("--build", action="store_true", help="build the debug app from the current sources and install it on this emulator")
    parser.add_argument("--allow-stale-app", action="store_true", help="run although the installed app is not known to be built from the current sources")
    args = parser.parse_args(arguments)
    args.walk = args.walk.absolute()
    if args.walk.exists():
        raise SystemExit(f"{args.walk} is there already: --walk takes a new directory")
    args.route, args.token = "registration", "usd"
    simulation.SIMULATOR = flow.FLOW / "mock-board"
    if args.pre_seed:
        board = args.pre_seed_board
        if not board or not board.is_file():
            raise SystemExit("--pre-seed needs --pre-seed-board, the order-board built with -DNU54_ORDER_FLOW_SEED=OFF")
        build = flow.build
        flow.build = lambda *given: {**build(*given), "board": board.absolute()}
    adb, stale = simulation.emulator(args.serial, args.build, args.allow_stale_app)
    mark = simulation.STALE_MARK if stale else ""
    args.walk.mkdir(parents=True)
    with simulation.world(args, adb):
        walk = MockWalk(adb, simulation.step, args.walk, args.pre_seed)
        walk.mark = mark
        failed = walk.run()
        for name, seconds in walk.results:
            print(f"TIME {name}: {seconds}s", flush=True)
    if failed:
        raise SystemExit(f"FAIL mock board{mark}: {failed} flows failed; see {args.walk}")
    print(f"PASS mock board{mark}", flush=True)


if __name__ == "__main__":
    main()
