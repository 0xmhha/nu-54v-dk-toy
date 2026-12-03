// Strict validation & handoff bundle helpers for rental-mode 0x8d factory zeroization (98B operator-signed wipe).

export interface RentalWipeContext {
  branchId: string;
  deviceId: string;
  assignmentId: string;
  generation: number;
  wipeNonce?: string;
  operatorWipeSigHex?: string;
  expiresAt?: string;
}

export interface OperatorWipeAuthorizationBundle {
  /** Normalized 0x + 64 lowercase hex non-zero 32-byte challenge nonce issued by the operator console. */
  wipeNonce: `0x${string}`;
  /** Normalized 0x + 128 lowercase hex 64-byte Ed25519 signature over the canonical 76-byte wipe digest. */
  operatorWipeSigHex: `0x${string}`;
  branchId?: string;
  deviceId?: string;
  assignmentId?: string;
  generation?: number;
  hwUidHex?: `0x${string}`;
  expiresAt?: string;
}

export interface RentalWipeAttestationBundle {
  assignmentId?: string;
  branchId?: string;
  deviceId?: string;
  generation: number;
  boardAddr: string;
  returnEvmAddr: string;
  wipeNonce: `0x${string}`;
  wipeAttestationHex: `0x${string}`;
}

export type OperatorWipeAuthErrorCode =
  | 'OPERATOR_WIPE_AUTH_REQUIRED'
  | 'OPERATOR_WIPE_AUTH_INVALID'
  | 'OPERATOR_WIPE_NONCE_INVALID'
  | 'OPERATOR_WIPE_SIG_INVALID'
  | 'OPERATOR_WIPE_AUTH_EXPIRED'
  | 'OPERATOR_WIPE_CONTEXT_MISMATCH';

export class OperatorWipeAuthError extends Error {
  readonly code: OperatorWipeAuthErrorCode;

  constructor(code: OperatorWipeAuthErrorCode, message: string) {
    super(message);
    this.name = 'OperatorWipeAuthError';
    this.code = code;
  }
}

export function normalizeNonZeroHexBytes(raw: unknown, byteLength: number): `0x${string}` | undefined {
  if (typeof raw !== 'string') return undefined;
  const trimmed = raw.trim();
  const body = trimmed.startsWith('0x') || trimmed.startsWith('0X') ? trimmed.slice(2) : trimmed;
  if (body.length !== byteLength * 2 || !/^[0-9a-f]+$/i.test(body)) return undefined;
  const lower = body.toLowerCase();
  if (/^0+$/.test(lower)) return undefined;
  return `0x${lower}`;
}

function readOptionalLabel(raw: unknown, field: string): string | undefined {
  if (raw === undefined || raw === null || raw === '') return undefined;
  if (typeof raw !== 'string') {
    throw new OperatorWipeAuthError('OPERATOR_WIPE_AUTH_INVALID', `Invalid ${field}`);
  }
  const trimmed = raw.trim();
  if (!trimmed || trimmed.length > 128) {
    throw new OperatorWipeAuthError('OPERATOR_WIPE_AUTH_INVALID', `Invalid ${field}`);
  }
  return trimmed;
}

function readOptionalGeneration(raw: unknown): number | undefined {
  if (raw === undefined || raw === null) return undefined;
  if (typeof raw !== 'number' || !Number.isSafeInteger(raw) || raw <= 0) {
    throw new OperatorWipeAuthError('OPERATOR_WIPE_AUTH_INVALID', 'Invalid generation');
  }
  return raw;
}

/**
 * Parses and validates an operator-issued wipe authorization JSON string or RentalWipeContext.
 * Fails closed on missing/zero nonce, malformed signature, expired TTL, or mismatched rental binding.
 */
export function parseOperatorWipeAuthorization(
  source: string | RentalWipeContext | undefined,
  nowMs: number = Date.now(),
  expectedContext?: RentalWipeContext,
): OperatorWipeAuthorizationBundle {
  if (source === undefined || (typeof source === 'string' && source.trim() === '')) {
    throw new OperatorWipeAuthError(
      'OPERATOR_WIPE_AUTH_REQUIRED',
      'Operator wipe authorization bundle is required',
    );
  }

  let candidate: Record<string, unknown>;
  if (typeof source === 'string') {
    let parsed: unknown;
    try {
      parsed = JSON.parse(source);
    } catch {
      throw new OperatorWipeAuthError('OPERATOR_WIPE_AUTH_INVALID', 'Malformed JSON authorization bundle');
    }
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      throw new OperatorWipeAuthError('OPERATOR_WIPE_AUTH_INVALID', 'Authorization bundle must be a JSON object');
    }
    candidate = parsed as Record<string, unknown>;
  } else {
    candidate = source as unknown as Record<string, unknown>;
  }

  const wipeNonce = normalizeNonZeroHexBytes(candidate.wipeNonce, 32);
  if (!wipeNonce) {
    throw new OperatorWipeAuthError('OPERATOR_WIPE_NONCE_INVALID', 'wipeNonce must be a non-zero 32-byte hex value');
  }

  const operatorWipeSigHex = normalizeNonZeroHexBytes(candidate.operatorWipeSigHex, 64);
  if (!operatorWipeSigHex) {
    throw new OperatorWipeAuthError(
      'OPERATOR_WIPE_SIG_INVALID',
      'operatorWipeSigHex must be a non-zero 64-byte hex signature',
    );
  }

  let expiresAt: string | undefined;
  if (candidate.expiresAt !== undefined && candidate.expiresAt !== null && candidate.expiresAt !== '') {
    if (typeof candidate.expiresAt !== 'string') {
      throw new OperatorWipeAuthError('OPERATOR_WIPE_AUTH_INVALID', 'Invalid expiresAt');
    }
    const parsedTime = Date.parse(candidate.expiresAt);
    if (!Number.isFinite(parsedTime)) {
      throw new OperatorWipeAuthError('OPERATOR_WIPE_AUTH_INVALID', 'Invalid expiresAt timestamp');
    }
    if (parsedTime <= nowMs) {
      throw new OperatorWipeAuthError('OPERATOR_WIPE_AUTH_EXPIRED', 'Operator wipe authorization has expired');
    }
    expiresAt = candidate.expiresAt.trim();
  }

  const branchId = readOptionalLabel(candidate.branchId, 'branchId');
  const deviceId = readOptionalLabel(candidate.deviceId, 'deviceId');
  const assignmentId = readOptionalLabel(candidate.assignmentId, 'assignmentId');
  const generation = readOptionalGeneration(candidate.generation);

  let hwUidHex: `0x${string}` | undefined;
  if (candidate.hwUidHex !== undefined && candidate.hwUidHex !== null && candidate.hwUidHex !== '') {
    hwUidHex = normalizeNonZeroHexBytes(candidate.hwUidHex, 16);
    if (!hwUidHex) {
      throw new OperatorWipeAuthError('OPERATOR_WIPE_AUTH_INVALID', 'Invalid hwUidHex');
    }
  }

  if (expectedContext) {
    if (expectedContext.assignmentId && assignmentId && expectedContext.assignmentId !== assignmentId) {
      throw new OperatorWipeAuthError('OPERATOR_WIPE_CONTEXT_MISMATCH', 'assignmentId does not match active rental');
    }
    if (expectedContext.branchId && branchId && expectedContext.branchId !== branchId) {
      throw new OperatorWipeAuthError('OPERATOR_WIPE_CONTEXT_MISMATCH', 'branchId does not match active rental');
    }
    if (expectedContext.deviceId && deviceId && expectedContext.deviceId !== deviceId) {
      throw new OperatorWipeAuthError('OPERATOR_WIPE_CONTEXT_MISMATCH', 'deviceId does not match active rental');
    }
    if (
      expectedContext.generation > 0 &&
      generation !== undefined &&
      expectedContext.generation !== generation
    ) {
      throw new OperatorWipeAuthError('OPERATOR_WIPE_CONTEXT_MISMATCH', 'generation does not match active rental');
    }
  }

  return {
    wipeNonce,
    operatorWipeSigHex,
    ...(branchId ?? expectedContext?.branchId ? {branchId: branchId ?? expectedContext?.branchId} : {}),
    ...(deviceId ?? expectedContext?.deviceId ? {deviceId: deviceId ?? expectedContext?.deviceId} : {}),
    ...(assignmentId ?? expectedContext?.assignmentId
      ? {assignmentId: assignmentId ?? expectedContext?.assignmentId}
      : {}),
    ...(generation ?? (expectedContext && expectedContext.generation > 0 ? expectedContext.generation : undefined)
      ? {generation: generation ?? expectedContext!.generation}
      : {}),
    ...(hwUidHex ? {hwUidHex} : {}),
    ...(expiresAt ? {expiresAt} : {}),
  };
}

/** Formats pre-populated RentalWipeContext operator authorization into JSON for editable display. */
export function formatInitialWipeAuthJson(ctx?: RentalWipeContext): string {
  if (!ctx?.wipeNonce || !ctx?.operatorWipeSigHex) return '';
  return JSON.stringify(
    {
      ...(ctx.branchId ? {branchId: ctx.branchId} : {}),
      ...(ctx.deviceId ? {deviceId: ctx.deviceId} : {}),
      ...(ctx.assignmentId ? {assignmentId: ctx.assignmentId} : {}),
      ...(ctx.generation > 0 ? {generation: ctx.generation} : {}),
      wipeNonce: ctx.wipeNonce,
      operatorWipeSigHex: ctx.operatorWipeSigHex,
      ...(ctx.expiresAt ? {expiresAt: ctx.expiresAt} : {}),
    },
    null,
    2,
  );
}

/** User-facing localized error description for operator wipe authorization failures. */
export function operatorWipeAuthErrorMessage(error: unknown, lang: 'ko' | 'en' = 'ko'): string | undefined {
  if (!(error instanceof OperatorWipeAuthError)) return undefined;
  switch (error.code) {
    case 'OPERATOR_WIPE_AUTH_REQUIRED':
      return lang === 'ko'
        ? '운영자 콘솔에서 발급한 초기화 승인 번들(wipeNonce, operatorWipeSigHex)을 먼저 입력해 주세요.'
        : 'Enter the operator wipe authorization bundle (wipeNonce and operatorWipeSigHex) before zeroizing.';
    case 'OPERATOR_WIPE_NONCE_INVALID':
      return lang === 'ko'
        ? '운영자 승인 번들의 wipeNonce가 올바른 32바이트 0이 아닌 16진수가 아닙니다.'
        : 'Operator authorization wipeNonce must be a valid non-zero 32-byte hex string.';
    case 'OPERATOR_WIPE_SIG_INVALID':
      return lang === 'ko'
        ? '운영자 초기화 서명(operatorWipeSigHex)이 올바른 64바이트 16진수가 아닙니다.'
        : 'Operator wipe signature must be a valid 64-byte hex string.';
    case 'OPERATOR_WIPE_AUTH_EXPIRED':
      return lang === 'ko'
        ? '운영자 초기화 승인 번들의 유효 시간이 만료되었습니다. 운영자에게 새 승인을 요청하세요.'
        : 'Operator wipe authorization has expired. Request a fresh authorization from the operator.';
    case 'OPERATOR_WIPE_CONTEXT_MISMATCH':
      return lang === 'ko'
        ? '입력한 운영자 승인 번들이 현재 활성 대여 정보와 일치하지 않습니다.'
        : 'Operator wipe authorization does not match the active rental assignment.';
    case 'OPERATOR_WIPE_AUTH_INVALID':
    default:
      return lang === 'ko'
        ? '운영자 초기화 승인 JSON 형식이 올바르지 않습니다.'
        : 'Operator wipe authorization JSON is malformed.';
  }
}
