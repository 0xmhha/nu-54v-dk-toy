"""Bilingual article 09 diagrams; reuse the series drawing helpers. Data: gate records, contract events, acceptance log."""
from datetime import date
from pathlib import Path
import importlib.util
from PIL import Image, ImageDraw

OUT = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location('series_style', OUT.parent / '06' / 'build-diagrams.py')
style = importlib.util.module_from_spec(spec)
spec.loader.exec_module(style)
text, arrow, footer = style.text, style.arrow, style.footer
BG, INK, MUTED, TEAL, PALE, GOLD, LINE = style.BG, style.INK, style.MUTED, style.TEAL, style.PALE, style.GOLD, style.LINE
BROWN = '#9A7031'


def base(title, sub):
    im = Image.new('RGB', (1600, 1100), BG)
    d = ImageDraw.Draw(im)
    text(d, 65, 38, 'NU-54V-DK / 09', 24, TEAL)
    text(d, 65, 92, title, 42, height=70)
    text(d, 65, 170, sub, 27, MUTED, height=80)
    return im, d


def gates(en):
    im, d = base('Three gates passed; week 12 has no result' if en else '게이트 세 개는 통과, 12주차는 결과가 없습니다',
                 'Planned deadline and actual pass date' if en else '계획 기한과 실제 통과일')
    start, end = date(2026, 9, 24), date(2026, 11, 25)
    x0, x1 = 560, 1480

    def px(day):
        return x0 + (x1 - x0) * (day - start).days / (end - start).days

    for day in [date(2026, 10, 1), date(2026, 10, 15), date(2026, 11, 1), date(2026, 11, 15)]:
        d.line((px(day), 300, px(day), 890), fill=LINE, width=1)
        text(d, px(day) - 32, 262, f'{day.month}/{day.day}', 24, MUTED, width=90, height=40)
    rows = [
        ('Week 4', 'Basic board functions', '4주차', '보드 기본 동작', date(2026, 9, 30), date(2026, 9, 30)),
        ('Week 6', 'Software-signed settlement', '6주차', '소프트웨어 서명 정산', date(2026, 10, 1), date(2026, 10, 14)),
        ('Week 7', 'Button-approved payment', '7주차', '버튼 승인 결제', date(2026, 10, 5), date(2026, 10, 21)),
        ('Week 12', '12 acceptance items', '12주차', '수용 항목 12개', None, date(2026, 11, 25)),
    ]
    for i, (we, te, wk, tk, done, due) in enumerate(rows):
        y = 335 + i * 140
        text(d, 70, y, we if en else wk, 30, TEAL, width=450, height=45)
        text(d, 70, y + 45, te if en else tk, 27, width=470, height=45)
        cy = y + 42
        if done and done != due:
            d.line((px(done), cy, px(due), cy), fill=TEAL, width=4)
        d.ellipse((px(due) - 15, cy - 15, px(due) + 15, cy + 15), fill=BG, outline=BROWN, width=5)
        if done:
            d.ellipse((px(done) - 11, cy - 11, px(done) + 11, cy + 11), fill=TEAL)
        if done is None:
            label = 'Due 11/25 · not run' if en else '기한 11/25 · 미실행'
            w = d.textlength(label, font=style.font(26))
            d.rectangle((1500 - w - 8, y + 66, 1508, y + 106), fill=BG)
            text(d, 1500 - w, y + 70, label, 26, BROWN, width=w + 5, height=45)
        else:
            same = done == due
            label = (f'Passed {done.month}/{done.day}' + ('' if same else f' · due {due.month}/{due.day}')) if en else \
                    (f'{done.month}/{done.day} 통과' + (' (기한 당일)' if same else f' · 기한 {due.month}/{due.day}'))
            if en and same:
                label += ' (deadline)'
            w = d.textlength(label, font=style.font(26))
            d.rectangle((px(due) + 22, cy - 22, px(due) + 38 + w, cy + 22), fill=BG)
            text(d, px(due) + 30, cy - 19, label, 26, TEAL, width=500, height=45)
    d.ellipse((70, 925, 94, 949), fill=TEAL)
    text(d, 108, 920, 'Passed' if en else '통과일', 26, width=200, height=45)
    d.ellipse((300, 922, 330, 952), fill=BG, outline=BROWN, width=5)
    text(d, 345, 920, 'Planned deadline' if en else '계획 기한', 26, width=300, height=45)
    footer(d, 'Original diagram · gate records and week-12 log · axis proportional to dates' if en else
           '직접 작성 · 게이트 기록과 12주차 기록지 기준 · 가로축은 날짜에 비례')
    return im


def payments(en):
    im, d = base('Nine settled payments, 12.5 tUSDC in total' if en else '정산된 결제 9건, 합계 12.5 tUSDC',
                 'PaymentSettled events · queried on 2026-11-25 · no settlement after 10/5' if en else
                 'PaymentSettled 이벤트 · 2026-11-25 조회 · 10/5 이후 정산 없음')
    rows = [('SOFTWARE DEVICE', '소프트웨어 기기', [('4.5', '10/1'), ('1', '10/1'), ('1', '10/2')], GOLD, BROWN,
             '3 payments · 6.5 tUSDC', '3건 · 6.5 tUSDC'),
            ('BOARD', '보드', [('1', '10/1')] + [('1', '10/5')] * 5, PALE, TEAL,
             '6 payments · 6.0 tUSDC', '6건 · 6.0 tUSDC')]
    for r, (e, k, items, fill, edge, se, sk) in enumerate(rows):
        y = 285 + r * 190
        text(d, 70, y + 10, e if en else k, 30, edge, width=390, height=50)
        text(d, 70, y + 60, se if en else sk, 27, width=390, height=50)
        for i, (amt, day) in enumerate(items):
            x = 490 + i * 170
            d.ellipse((x, y, x + 110, y + 110), fill=fill, outline=edge, width=4)
            w = d.textlength(amt, font=style.font(38))
            text(d, x + 55 - w / 2, y + 30, amt, 38, edge, width=100, height=60)
            w = d.textlength(day, font=style.font(24))
            text(d, x + 55 - w / 2, y + 118, day, 24, MUTED, width=100, height=40)
    d.line((65, 672, 1535, 672), fill=LINE, width=2)
    text(d, 70, 690, 'BOARD ACCOUNT · 10 tUSDC deposited on 10/1' if en else '보드 계정 · 10/1에 10 tUSDC 예치', 30, TEAL, width=1400, height=50)
    x0, unit = 70, 146
    d.rounded_rectangle((x0, 755, x0 + 6 * unit, 835), 12, fill=PALE, outline=TEAL, width=3)
    d.rounded_rectangle((x0 + 6 * unit, 755, x0 + 10 * unit, 835), 12, fill=GOLD, outline=BROWN, width=3)
    text(d, x0 + 25, 773, '6 tUSDC paid in six payments' if en else '결제 6건 6 tUSDC', 29, TEAL, width=6 * unit - 50, height=50)
    text(d, x0 + 6 * unit + 25, 773, '4 tUSDC withdrawn' if en else '4 tUSDC 출금', 29, BROWN, width=4 * unit - 50, height=50)
    text(d, 70, 865, '10/5  19:26 account closed, withdrawal requested  →  20:27 withdrawal executed' if en else
         '10/5  19:26 계정 종료·출금 요청  →  20:27 출금 실행', 28, width=1440, height=50)
    text(d, 70, 918, '60 min 58 s between events · configured delay 3,600 s · KST' if en else
         '이벤트 간격 60분 58초 · 설정한 지연 3,600초', 27, MUTED, width=1440, height=50)
    footer(d, 'Original diagram · contract events · circles count payments; bar lengths follow amounts' if en else
           '직접 작성 · 컨트랙트 이벤트 기준 · 동그라미는 건수, 막대 길이는 금액에 비례')
    return im


def acceptance(en):
    im, d = base('Twelve acceptance items: none run' if en else '수용 항목 12개는 모두 미실행입니다',
                 'Runs observed separately do not replace acceptance results' if en else
                 '따로 관찰한 실행은 수용 결과를 대신하지 않습니다')
    heads = [(70, 'ITEM', '항목'), (620, 'RESULT', '수용 결과'), (820, 'OBSERVED SEPARATELY', '따로 관찰한 실행')]
    for x, e, k in heads:
        text(d, x, 255, e if en else k, 25, TEAL, width=700, height=40)
    rows = [
        ('Connection', '연결', '10/7 phone bonding and setup', '10/7 폰 본딩과 설정 과정'),
        ('Phone display', '폰 표시', '10/5 outcome screen, 1 payment', '10/5 결과 화면, 결제 1건'),
        ('Settlement', '정산', '9 settled payments', '정산된 결제 9건'),
        ('20 payments in a row', '연속 20회 결제', '-', '-'),
        ('8 refusal demonstrations', '거절 시연 8종', '10/3 revoked merchant, software device (simulated)', '10/3 철회 가맹점 1종, 소프트웨어 기기(모의 호출)'),
        ('Receipt lookup', '영수증 조회', '10/2 query on testnet', '10/2 테스트넷 조회'),
        ('Low kiosk gas', '키오스크 가스 부족', '-', '-'),
        ('Key generation by TRNG', 'TRNG 키 생성', '-', '-'),
        ('No plaintext key', '평문 키 없음', '-', '-'),
        ('Debug lock', '디버그 잠금', '-', '-'),
        ('Unsigned firmware refused', '서명 없는 펌웨어 거부', '-', '-'),
        ('No key export command', '키 반출 명령 없음', '-', '-'),
    ]
    y = 298
    for i, (e, k, oe, ok) in enumerate(rows):
        if i == 7:
            y += 14
        fill = PALE if i < 7 else GOLD
        d.rounded_rectangle((55, y, 1545, y + 50), 8, fill=fill)
        text(d, 75, y + 9, e if en else k, 26, width=530, height=42)
        text(d, 620, y + 9, 'Not run' if en else '미실행', 26, BROWN, width=190, height=42)
        text(d, 820, y + 9, oe if en else ok, 26, MUTED if oe == '-' else INK, width=700, height=42)
        y += 55
    d.rectangle((70, 980, 92, 1000), fill=PALE, outline=LINE)
    text(d, 102, 974, '7 functional' if en else '기능 7개', 22, width=200, height=32)
    d.rectangle((300, 980, 322, 1000), fill=GOLD, outline=LINE)
    text(d, 332, 974, '5 security' if en else '보안 5개', 22, width=200, height=32)
    footer(d, 'Original diagram · week-12 acceptance log as of 2026-11-25' if en else
           '직접 작성 · 2026-11-25 기준 12주차 수용 기록지')
    return im


if __name__ == '__main__':
    for en in (False, True):
        for stem, fn in (('01-gates-planned-and-actual', gates), ('02-settled-payments', payments), ('03-acceptance-status', acceptance)):
            p = OUT / f'{stem}{"-en" if en else ""}.png'
            fn(en).save(p)
            print(p.name)
