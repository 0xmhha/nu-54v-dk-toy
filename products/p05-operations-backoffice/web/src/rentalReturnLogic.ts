/** Pure validation, 0x8d 128-byte wipe attestation inspection, and request payload builders for RentalReturnConsole. */

export type RentalRedeemRecord = {
  assignmentId: string;
  branchId: string;
  deviceId: string;
  generation: number;
  boardAddr: string;
  returnEvmAddr?: string;
  remainingKrwc: string;
  usdcRedeemed: string;
  redeemId?: string;
  txHash8283?: string;
  txHash11155111?: string;
  wipeAttestationHex?: string;
  wipeProofDigest?: string;
  wipeVerified: boolean;
  openOrders: number;
  state: string;
  updatedAt: string;
};

export type RentalRedeemWipeInput = {
  branchId: string;
  deviceId: string;
  assignmentId: string;
  generation: string;
  boardAddr: string;
  returnEvmAddr: string;
  residualWonAmount: string;
  originDepositId?: string;
  validAfter?: string;
  validBefore?: string;
  authNonce?: string;
  eip3009AuthSig?: string;
  wipeNonce?: string;
  wipeAttestationHex?: string;
};

export type WipeInspection = {
  valid: boolean;
  error?: string;
  opcode?: number;
  subOp?: number;
  deviceMode?: number;
  zeroizedFlag?: number;
  rentalGen?: bigint;
  fwVersion?: number;
  hwUidHex?: string;
  prevSeedDigestHex?: string;
};

const uuidV4 = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
const evmAddr = /^0x[0-9a-fA-F]{40}$/;
const hex16 = /^0x[0-9a-fA-F]{32}$/;
const hex32 = /^0x[0-9a-fA-F]{64}$/;
const hexSig64 = /^0x[0-9a-fA-F]{128}$/;
const hexSig65 = /^0x[0-9a-fA-F]{130}$/;
const nonNegDigits = /^[0-9]{1,36}$/;

export type RentalWipeAuthInput = {
  branchId: string;
  deviceId: string;
  assignmentId: string;
  generation: string;
  hwUidHex: string;
  boardAddr?: string;
};

export type RentalWipeAuthBundle = {
  status?: string;
  branchId?: string;
  deviceId?: string;
  assignmentId?: string;
  generation?: number;
  hwUidHex?: string;
  wipeNonce: string;
  operatorWipeSigHex: string;
  expiresAt: string;
};

/** Validates and builds strict JSON payload matching Go RentalWipeAuthRequest (Contract C). */
export function buildWipeAuthPayload(input: RentalWipeAuthInput): {
  path?: string;
  payload?: Record<string, unknown>;
  error?: string;
} {
  const branchId = input.branchId.trim();
  const deviceId = input.deviceId.trim();
  const assignmentId = input.assignmentId.trim();
  const generation = Number(input.generation.trim());
  const hwUidHex = input.hwUidHex.trim();
  const boardAddr = input.boardAddr?.trim() ?? "";

  if (!uuidV4.test(branchId)) return { error: "지점 참조(UUID v4)를 확인하세요." };
  if (!deviceId || deviceId.length > 120) return { error: "기기 ID를 입력하세요." };
  if (!uuidV4.test(assignmentId)) return { error: "대여 배정 ID(UUID v4)를 확인하세요." };
  if (!Number.isSafeInteger(generation) || generation <= 0) return { error: "대여 세대는 1 이상의 정수여야 합니다." };
  if (!hex16.test(hwUidHex) || /^0x0{32}$/i.test(hwUidHex)) {
    return { error: "하드웨어 UID(hwUidHex)는 0이 아닌 16바이트 0x hex(32자리)여야 합니다." };
  }
  if (boardAddr && (!evmAddr.test(boardAddr) || /^0x0{40}$/i.test(boardAddr))) {
    return { error: "보드 EVM 주소(0x...)를 확인하세요." };
  }

  const payload: Record<string, unknown> = {
    assignmentId,
    generation,
    hwUidHex: hwUidHex.toLowerCase(),
  };
  if (boardAddr) {
    payload.boardAddr = boardAddr.toLowerCase();
  }
  return {
    path: `/v2/operations/rental/${encodeURIComponent(branchId)}/${encodeURIComponent(deviceId)}/wipe-authorization`,
    payload,
  };
}

/** Parses either a raw 128B 0x8d attestation hex or a mobile-copied JSON bundle `{assignmentId, generation, wipeNonce, wipeAttestationHex}`. */
export function parseMobileWipeAttestationBundle(raw: string): {
  wipeAttestationHex?: string;
  wipeNonce?: string;
  assignmentId?: string;
  generation?: string;
  error?: string;
} {
  const trimmed = raw.trim();
  if (!trimmed) return { error: "붙여넣을 초기화 증명 또는 JSON 번들이 비어 있습니다." };
  if (!trimmed.startsWith("{")) {
    return { wipeAttestationHex: trimmed };
  }
  try {
    const parsed = JSON.parse(trimmed) as Record<string, unknown>;
    const wipeAttestationHex = typeof parsed.wipeAttestationHex === "string" ? parsed.wipeAttestationHex.trim() : "";
    const wipeNonce = typeof parsed.wipeNonce === "string" ? parsed.wipeNonce.trim() : "";
    const assignmentId = typeof parsed.assignmentId === "string" ? parsed.assignmentId.trim() : "";
    const genVal = parsed.generation;
    const generation =
      typeof genVal === "number" && Number.isSafeInteger(genVal) && genVal > 0
        ? String(genVal)
        : typeof genVal === "string" && /^[1-9][0-9]*$/.test(genVal.trim())
          ? genVal.trim()
          : "";
    if (!wipeAttestationHex) {
      return { error: "JSON 번들에 wipeAttestationHex 필드가 없습니다." };
    }
    return {
      wipeAttestationHex,
      ...(wipeNonce ? { wipeNonce } : {}),
      ...(assignmentId ? { assignmentId } : {}),
      ...(generation ? { generation } : {}),
    };
  } catch {
    return { error: "초기화 증명 JSON 번들 형식을 해석할 수 없습니다." };
  }
}

export function isValidOperatorWipeBundle(bundle: Partial<RentalWipeAuthBundle> | null | undefined): bundle is RentalWipeAuthBundle {
  if (!bundle) return false;
  return (
    typeof bundle.wipeNonce === "string" &&
    hex32.test(bundle.wipeNonce.trim()) &&
    !/^0x0{64}$/i.test(bundle.wipeNonce.trim()) &&
    typeof bundle.operatorWipeSigHex === "string" &&
    hexSig64.test(bundle.operatorWipeSigHex.trim()) &&
    typeof bundle.expiresAt === "string" &&
    bundle.expiresAt.trim().length > 0
  );
}

export function rentalStateMeta(state: string): { label: string; tone: "ok" | "warn" | "danger" | "neutral" } {
  switch (state) {
    case "pending_sweep":
      return { label: "잔액 회수 대기", tone: "warn" };
    case "swept_8283":
      return { label: "8283 KRWC 반납 완료", tone: "neutral" };
    case "redeemed_11155111":
      return { label: "Sepolia USDC 역환전 완료", tone: "ok" };
    case "wiped_factory":
      return { label: "공장 초기화 증명 확인", tone: "ok" };
    case "closed":
      return { label: "반납·역환전·초기화 종결", tone: "ok" };
    default:
      return { label: state || "확인 필요", tone: "neutral" };
  }
}

/**
 * Client-side structural verification mirroring Go VerifyWipeAttestation (128-byte 0x8d reply):
 * [0]=0x8d, [1]=0x04 (ZEROIZE_FACTORY_RESET), [2]=0x00 (FACTORY), [3]=0x01 (zeroized),
 * [4..19]=hwUid, [20..51]=prevSeedDigest (non-zero), [52..59]=rentalGen(u64 BE), [60..63]=fwVersion(u32 BE), [64..127]=sig.
 */
export function inspectWipeAttestationHex(hexProof: string, expectedGen?: bigint): WipeInspection {
  const clean = hexProof.trim().toLowerCase().replace(/^0x/, "");
  if (!clean) return { valid: false, error: "0x8d 초기화 증명이 비어 있습니다." };
  if (clean.length !== 256 || !/^[0-9a-f]{256}$/.test(clean)) {
    return { valid: false, error: `0x8d 초기화 증명은 정확히 128바이트(256 hex)여야 합니다. (현재 ${clean.length} hex)` };
  }
  const bytes = new Uint8Array(128);
  for (let i = 0; i < 128; i++) {
    bytes[i] = parseInt(clean.slice(i * 2, i * 2 + 2), 16);
  }
  const opcode = bytes[0];
  const subOp = bytes[1];
  const deviceMode = bytes[2];
  const zeroizedFlag = bytes[3];
  let rentalGen = 0n;
  for (let i = 52; i < 60; i++) rentalGen = (rentalGen << 8n) | BigInt(bytes[i]);
  const fwVersion = ((bytes[60] << 24) | (bytes[61] << 16) | (bytes[62] << 8) | bytes[63]) >>> 0;
  const hwUidHex = "0x" + clean.slice(8, 40);
  const prevSeedDigestHex = "0x" + clean.slice(40, 104);

  if (opcode !== 0x8d || subOp !== 0x04) {
    return { valid: false, opcode, subOp, error: `Opcode/SubOp 불일치 (0x${opcode.toString(16)}/0x${subOp.toString(16)}, 기대값 0x8d/0x04)` };
  }
  if (deviceMode !== 0x00 || zeroizedFlag !== 0x01) {
    return { valid: false, opcode, subOp, deviceMode, zeroizedFlag, error: "기기가 공장 초기화(FACTORY, zeroized=1) 상태가 아닙니다." };
  }
  if (/^0+$/.test(clean.slice(40, 104))) {
    return { valid: false, opcode, subOp, deviceMode, zeroizedFlag, error: "이전 시드 해시(prevSeedDigest)가 비어 있습니다." };
  }
  if (expectedGen !== undefined && expectedGen > 0n && rentalGen !== expectedGen) {
    return {
      valid: false,
      opcode,
      subOp,
      deviceMode,
      zeroizedFlag,
      rentalGen,
      error: `대여 세대 불일치 (증명 ${rentalGen.toString()}, 입력 ${expectedGen.toString()})`,
    };
  }
  return { valid: true, opcode, subOp, deviceMode, zeroizedFlag, rentalGen, fwVersion, hwUidHex, prevSeedDigestHex };
}

/** Validates and builds strict JSON payload matching Go RentalRedeemWipeRequest (DisallowUnknownFields). */
export function buildRedeemWipePayload(input: RentalRedeemWipeInput): {
  path?: string;
  payload?: Record<string, unknown>;
  error?: string;
} {
  const branchId = input.branchId.trim();
  const deviceId = input.deviceId.trim();
  const assignmentId = input.assignmentId.trim();
  const generation = Number(input.generation.trim());
  const boardAddr = input.boardAddr.trim();
  const returnEvmAddr = input.returnEvmAddr.trim();
  const residualRaw = input.residualWonAmount.trim();

  if (!uuidV4.test(branchId)) return { error: "지점 참조(UUID v4)를 확인하세요." };
  if (!deviceId || deviceId.length > 120) return { error: "기기 ID를 입력하세요." };
  if (!uuidV4.test(assignmentId)) return { error: "대여 배정 ID(UUID v4)를 확인하세요." };
  if (!Number.isSafeInteger(generation) || generation <= 0) return { error: "대여 세대는 1 이상의 정수여야 합니다." };
  if (!evmAddr.test(boardAddr) || /^0x0{40}$/i.test(boardAddr)) return { error: "보드 EVM 주소(0x...)를 확인하세요." };
  if (returnEvmAddr && (!evmAddr.test(returnEvmAddr) || /^0x0{40}$/i.test(returnEvmAddr))) {
    return { error: "반환 목적지 Sepolia 주소(0x...)를 확인하세요." };
  }
  if (residualRaw !== "" && !nonNegDigits.test(residualRaw)) {
    return { error: "잔여 KRWC 금액은 0 이상의 정수(0.01원 단위)로 입력하세요." };
  }

  const residualBig = residualRaw ? BigInt(residualRaw) : 0n;
  const payload: Record<string, unknown> = {
    assignmentId,
    generation,
    boardAddr: boardAddr.toLowerCase(),
    returnEvmAddr: returnEvmAddr ? returnEvmAddr.toLowerCase() : "",
  };
  if (residualRaw !== "") {
    payload.residualWonAmount = residualRaw;
  }

  const nonce = input.authNonce?.trim() ?? "";
  const sig = input.eip3009AuthSig?.trim() ?? "";
  const dep = input.originDepositId?.trim() ?? "";
  const validAfterRaw = input.validAfter?.trim() ?? "";
  const validBeforeRaw = input.validBefore?.trim() ?? "";
  const hasAuthPair = nonce !== "" || sig !== "";
  const hasAnyReverseField = hasAuthPair || dep !== "" || validAfterRaw !== "" || validBeforeRaw !== "";

  if (residualBig > 0n || hasAnyReverseField) {
    if (residualBig > 0n || hasAuthPair) {
      if (!returnEvmAddr) {
        return { error: "잔여 KRWC가 있을 때는 반환 목적지 Sepolia 주소를 입력해야 합니다." };
      }
      if (!hex32.test(nonce) || !hexSig65.test(sig)) {
        return { error: "잔여 KRWC 역환전에는 0x87 EIP-3009 authNonce(32B)와 서명(65B)이 필요합니다." };
      }
      payload.authNonce = nonce.toLowerCase();
      payload.eip3009AuthSig = sig.toLowerCase();
    }
    if (dep) {
      if (!hex32.test(dep)) return { error: "원본 예치 ID(originDepositId)는 32바이트 0x hex여야 합니다." };
      payload.originDepositId = dep.toLowerCase();
    }
    if (validAfterRaw) {
      const va = Number(validAfterRaw);
      if (!Number.isSafeInteger(va) || va < 0) return { error: "validAfter는 0 이상의 유닉스 초여야 합니다." };
      payload.validAfter = va;
    }
    if (validBeforeRaw) {
      const vb = Number(validBeforeRaw);
      if (!Number.isSafeInteger(vb) || vb <= 0) return { error: "validBefore는 양의 유닉스 초여야 합니다." };
      payload.validBefore = vb;
    }
  }

  const wipeHex = input.wipeAttestationHex?.trim() ?? "";
  if (wipeHex) {
    const inspected = inspectWipeAttestationHex(wipeHex, BigInt(generation));
    if (!inspected.valid) return { error: inspected.error ?? "0x8d 초기화 증명이 올바르지 않습니다." };
    const wipeNonce = input.wipeNonce?.trim() ?? "";
    if (!hex32.test(wipeNonce) || /^0x0{64}$/i.test(wipeNonce)) {
      return { error: "0x8d 초기화 증명 검증에는 0이 아닌 32바이트 wipeNonce(0x... 64 hex)가 필요합니다." };
    }
    payload.wipeNonce = wipeNonce.toLowerCase();
    payload.wipeAttestationHex = "0x" + wipeHex.toLowerCase().replace(/^0x/, "");
  }

  return {
    path: `/v2/operations/rental/${encodeURIComponent(branchId)}/${encodeURIComponent(deviceId)}/redeem-wipe`,
    payload,
  };
}
