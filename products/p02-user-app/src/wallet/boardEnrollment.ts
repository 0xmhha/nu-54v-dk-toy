import {p256} from '@noble/curves/p256';
import {approvedEnrollmentAuthorities} from './enrollmentAuthorityDeployment.ts';

/**
 * The enrollment authority keys of this build (enrollmentAuthorityDeployment.ts), as the app takes them: one or two
 * distinct uncompressed P-256 points. A list it would not take is no list: the build then registers no board.
 * build-tools/enrollment-authority.js stops a bundle with such a list before it is made.
 */
export function enrollmentAuthorities(bound: readonly string[] | undefined = approvedEnrollmentAuthorities): string[] {
  if (!Array.isArray(bound) || bound.length < 1 || bound.length > 2 || new Set(bound).size !== bound.length) return [];
  try {
    for (const point of bound) {
      if (typeof point !== 'string' || !/^04[0-9a-f]{128}$/.test(point)) return [];
      p256.ProjectivePoint.fromHex(point).assertValidity();
    }
  } catch {
    return [];
  }
  return [...bound];
}

/**
 * How a board found in a search of the owner service is named: the name it answers a scan with (NU54-HW-Wallet) as
 * NU54 하드월렛, another name as it is, and no name as 하드월렛 보드. The name proves nothing; only a pinned TLS
 * session says which board it is.
 */
export function boardName(name: string) {
  const suffix = boardNameSuffix(name);
  return suffix ? `NU54 하드월렛 · ${suffix}` : name === 'NU54-HW-Wallet' ? 'NU54 하드월렛' : name || '하드월렛 보드';
}

/**
 * The last six hex digits of its device ID that a board puts in its scan-response name ("NU54 e18f0a"), or undefined.
 * A display hint only: anyone can advertise any name, and only the pinned TLS session and the board's document say
 * which board it is.
 */
export function boardNameSuffix(name: string) {
  return /^NU54 ([0-9a-f]{6})$/.exec(name)?.[1];
}

/**
 * The SW4 window in a board's scan response (firmware 4ce7a320): manufacturer data of company 0xFFFF, 'N', '5', flags,
 * bit 0 set while the window is open. The scan reports the bytes after the company id in hex. Undefined when the board
 * sends none (earlier firmware) or something else.
 */
export function boardWindowOpen(maker: unknown): boolean | undefined {
  const flags = typeof maker === 'string' ? /^4e35([0-9a-f]{2})$/.exec(maker)?.[1] : undefined;
  return flags === undefined ? undefined : (parseInt(flags, 16) & 1) === 1;
}

/** The last six hex digits of the board's ID, which the board's label shows (board-held-enrollment.md 11, decision 2). */
export const boardIdSuffix = (device: string) => device.slice(-6);

/**
 * Where the search, the check of a board and, after its registration, the setting of its clock stand: one line on the
 * W04 and W06 screens, so the owner sees which step a board is at and at which step it failed.
 */
export type BoardCheckStep = 'scanning' | 'scanned' | 'connecting' | 'secure' | 'status' | 'document' | 'checked' |
  'register' | 'clock' | 'registered' | 'registered-late';
/** `left`: seconds the search still runs. */
export type BoardCheckState = {stage: BoardCheckStep; count?: number; device?: string; left?: number} | {stage: 'failed'; at: BoardCheckStep; reason: string};

/** The steps that are under way: a spinner stands beside their line. */
export const boardCheckBusy = (state: BoardCheckState) =>
  ['scanning', 'connecting', 'secure', 'status', 'document', 'clock'].includes(state.stage);

/** The board refused to start a registration in a session not opened while its SW4 window was open. */
export const registrationWindowSentence = '보드의 SW4를 1초 이상 누른 뒤 120초 안에 다시 찾고 등록을 시작하세요.';

/** The PIN rule the board enforces on a first entry; the registration PIN screens and a refused registration both say it. */
export const weakPinSentence = '0000처럼 같은 숫자 넷이나 1234, 9876처럼 이어지는 숫자는 PIN으로 쓸 수 없습니다.';

/** How far a registration got, after the clock, before the board ended the session. */
export type RegistrationReach = 'approve' | 'pin';

/** Why a registration that the board ended without a reason most likely stopped, by the last step the app saw. */
export function registrationFailureReason(reached: RegistrationReach, lastPin?: {entry: 1 | 2; kept: number}): string {
  if (reached === 'pin' && lastPin?.kept === 4) {
    if (lastPin.entry === 1) return `보드가 첫 PIN을 받지 않았습니다. 너무 단순한 PIN이었을 수 있습니다. ${weakPinSentence} 보드의 SW4를 누르고 다른 PIN으로 다시 등록하세요.`;
    return '두 번 입력한 PIN이 서로 달랐을 수 있습니다. 등록을 다시 하세요.';
  }
  if (reached === 'approve') return '보드에서 SW2로 거절했거나 승인 시간이 지났습니다. 등록을 다시 하세요.';
  return '보드가 PIN 입력을 끝내기 전에 멈췄습니다. PIN 입력 제한 시간이 지났을 수 있습니다. 등록을 다시 하세요.';
}

const stepNames: Record<BoardCheckStep, string> = {
  scanning: '검색', scanned: '검색', connecting: '연결', secure: '보안 연결', status: '상태 요청', document: '등록서 요청',
  checked: '보드 확인', register: '등록 시작', clock: '시각 맞추기', registered: '등록', 'registered-late': '등록',
};

export function boardCheckLine(state: BoardCheckState): string {
  switch (state.stage) {
    case 'scanning': return `하드월렛 기기를 찾는 중… ${state.left ?? 0}초`;
    case 'scanned': return state.count ? `찾은 보드 ${state.count}대` : '보드를 찾지 못했습니다. 보드의 SW4를 1초 이상 누른 뒤 다시 찾으세요.';
    case 'register': return '등록 시작';
    case 'connecting': return '연결 중';
    case 'secure': return '연결됨 · 보안 연결 중';
    case 'status': case 'document': return '보드 확인 중';
    case 'checked': return `보드 확인됨 · ID 끝 6자리 ${boardIdSuffix(state.device ?? '')}`;
    case 'clock': return '보드 시각 맞추는 중';
    case 'registered': return '등록 완료 · 보드 시각을 휴대전화 시각으로 맞췄습니다';
    case 'registered-late': return '등록 완료 · 보드 시각은 등록 뒤 맞추지 못했습니다';
    case 'failed': return `실패 · ${stepNames[state.at]}: ${state.reason}`;
  }
}

/** Why a step failed, naming the request a silent board did not answer. */
export function boardCheckReason(at: BoardCheckStep, error: unknown): string {
  const reason = error instanceof Error ? error.message : '';
  if (reason === 'OWNER_DISCONNECTED' || reason === 'BOARD_TAKEN') {
    if (at === 'status' || at === 'document') return `보드가 응답하지 않음(${stepNames[at]})`;
    if (at === 'connecting') return '블루투스 연결이 끝나지 않음';
    if (at === 'secure') return '보안 연결이 끝나지 않음';
    if (at === 'clock') return '보드가 시각 맞추기에 응답하지 않음';
  }
  return boardCheckFailure(error);
}

/** What the owner is told when a board was not taken, by the check that refused it (board-held-enrollment.md 6). */
export function boardCheckFailure(error: unknown): string {
  const reason = error instanceof Error ? error.message : '';
  return ({
    BOARD_DOCUMENT_AUTHORITY: '이 앱 빌드에는 운영자 공개키가 없어 보드를 확인할 수 없습니다. 보드를 등록하지 않았습니다.',
    BOARD_DOCUMENT_SIGNATURE: '이 보드는 이 앱이 아는 운영자가 발급하지 않았습니다. 보드를 등록하지 않았습니다.',
    BOARD_DOCUMENT_SHAPE: '보드가 보낸 등록서를 읽을 수 없습니다. 보드를 등록하지 않았습니다.',
    BOARD_DOCUMENT_PROFILE: '이 보드의 운영자 허가는 소유자 등록용이 아닙니다. 운영자에게 확인하세요.',
    BOARD_DOCUMENT_EXPIRED: '이 보드의 운영자 허가 기간이 끝났습니다. 운영자에게 새 허가를 받으세요.',
    BOARD_DOCUMENT_BOARD: '연결한 보드가 등록서에 적힌 보드와 다릅니다. 이 보드를 등록하지 않았습니다.',
    BOARD_DOCUMENT_GENERATION: '보드의 등록서가 지금 보드 상태와 맞지 않습니다. 운영자에게 허가를 다시 받으세요.',
    OWNER_ALREADY_BOUND: '다른 휴대전화에 등록된 보드입니다.',
    BOARD_PERMIT: '보드가 연결을 받지 않았습니다. 운영자가 보드를 아직 준비하지 않았거나, 보드 펌웨어를 업데이트해야 합니다.',
  } as Record<string, string>)[reason] ?? '보드를 확인하지 못했습니다. 보드의 SW4를 다시 길게 누르고 하드월렛 기기 찾기부터 다시 하세요.';
}
