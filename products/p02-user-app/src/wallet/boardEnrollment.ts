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

/** The last six hex digits of the board's ID, which the board's label shows (board-held-enrollment.md 11, decision 2). */
export const boardIdSuffix = (device: string) => device.slice(-6);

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
