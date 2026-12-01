#!/usr/bin/env python3
"""W04 without anything typed (board-held-enrollment.md 6), on an Android emulator against the host board.

The world is the one of simulate_user_app_mock_board.py: the board process with a host that can change its replies.
The board's enrollment document (0x86) is the stand-in of test/order-flow/app/boardDocument.ts, signed by the
simulation's own authority, which only this simulation's bundle trusts. The walk finds the board with nothing typed,
is refused a board whose document is forged and one that ends the session on 0x86 (firmware without it), then registers
the board: SW1, the PIN twice, the board ID suffix, the signing test and the return address. Screenshots go into --walk.
"""

import argparse
import os
from pathlib import Path
import sys
import time

if __name__ == "__main__":
    sys.dont_write_bytecode = True

import simulate_user_app as simulation
from simulate_user_app_mock_board import mock, seen
from simulate_user_app_walk import Walk
import test_order_flow as flow

FIND = "하드월렛 기기 찾기"
REMOVED = ("발급 등록서", "기기 식별값", "발급 문서의 서버 공개키 지문")


class BoardDocumentWalk(Walk):
    NEEDED = ("agree", "register")

    def absent(self, *texts):
        words = " | ".join(self.words())
        for text in texts:
            assert text not in words, f"on the screen: {text}"

    def pressed_when_asked(self, label, name):
        """As pressed_late, but SW1 is pressed once the app asks for it: the board is checked before it is asked."""
        self.step("board", change={"answer": "ignore"})
        self.tap(label, 40)
        self.sees("승인하려면 SW1, 거절하려면 SW2를 짧게 누르세요.", 60)
        self.shot(name)
        self.step("press")
        self.step("board", change={"answer": "press"})

    def refused(self, name, change, text):
        """The board picked from the list, with its document changed on the way: nothing is kept, nothing registered."""
        mock(change)
        try:
            self.tap(FIND)
            assert self.find("기기 등록 시작"), "no board in the list"
            self.tap("기기 등록 시작", 40)
            self.sees(text, 60)
            self.shot(name)
            self.absent("보드 ID 끝자리", "등록을 기기에서 확인했습니다")
            assert 0x86 in [entry["asked"] for entry in seen()], "the document was not asked for"
        finally:
            mock()

    def find_without_input(self):
        self.tap("보드 연결 시작")
        self.absent(*REMOVED)
        self.shot("01-nothing-to-type")
        self.tap(FIND)
        assert self.find("기기 등록 시작"), "no board in the list"
        self.shot("02-found-with-nothing-typed")

    def forged_document(self):
        self.refused("03-forged-document", {"op": 0x86, "kind": "flip", "at": -1}, "이 보드는 이 앱이 아는 운영자가 발급하지 않았습니다")

    def firmware_without_document(self):
        self.refused("04-no-document", {"op": 0x86, "kind": "end"}, "보드를 확인하지 못했습니다")

    def register(self):
        device = self.step("state")["device"]
        self.tap(FIND)
        self.pressed_when_asked("기기 등록 시작", "05-register-sw1")
        self.sees("등록을 기기에서 확인했습니다")
        self.sees(device[-6:])
        self.sees("보드 라벨의 끝 6자리와 같은지 확인하세요")
        self.shot("06-registered-board-id")
        asked = [entry["asked"] for entry in seen()]
        assert 0x86 in asked and asked.index(0x86) > asked.index(3), asked

    def signing_test_and_address(self):
        """The rest of register_board in simulate_user_app_walk.py: the board kept is the one later sessions pin."""
        home = self.step("state")["home"]
        self.tap("보드 설정 이어서 하기")
        self.tap("내 보드 찾기")
        self.tap("서명 시험 하기")
        self.sees("보드 서명을 확인했습니다")
        self.tap("반납받을 주소 등록")
        self.type("원래 지갑 주소", home)
        self.type("원래 지갑 주소 다시", home)
        self.tap("주소 확인")
        self.pressed_late("보드에 저장", "07-return-address")
        self.sees("반납받을 주소를 저장했습니다")
        self.shot("08-return-address-saved")

    def flows(self):
        return (self.agree, self.find_without_input, self.forged_document, self.firmware_without_document, self.register,
                self.signing_test_and_address)


def main(arguments=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("serial", help="the emulator, for example emulator-5554")
    parser.add_argument("--walk", type=Path, required=True, metavar="DIRECTORY", help="a new directory for the screenshots")
    parser.add_argument("--postgres-bin", type=Path, default=os.environ.get("POSTGRES_BIN"), help="directory with the PostgreSQL tools")
    parser.add_argument("--build", action="store_true", help="build the debug app from the current sources and install it on this emulator")
    parser.add_argument("--allow-stale-app", action="store_true", help="run although the installed app is not known to be built from the current sources")
    args = parser.parse_args(arguments)
    args.walk = args.walk.absolute()
    if args.walk.exists():
        raise SystemExit(f"{args.walk} is there already: --walk takes a new directory")
    args.route, args.token = "registration", "usd"
    simulation.SIMULATOR = flow.FLOW / "mock-board"
    adb, stale = simulation.emulator(args.serial, args.build, args.allow_stale_app)
    mark = simulation.STALE_MARK if stale else ""
    args.walk.mkdir(parents=True)
    started = time.monotonic()
    with simulation.world(args, adb):
        walk = BoardDocumentWalk(adb, simulation.step, args.walk)
        walk.mark = mark
        failed = walk.run()
    print(f"TIME board document walk: {round(time.monotonic() - started)}s", flush=True)
    if failed:
        raise SystemExit(f"FAIL board document{mark}: {failed} flows failed; see {args.walk}")
    print(f"PASS board document{mark}", flush=True)


if __name__ == "__main__":
    main()
