import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { keccak_256 } from "@noble/hashes/sha3";
import {
  bytesToHex,
  canonicalDeploymentConfigPayload,
  deploymentConfigDigest,
  DeploymentConfigError,
  deploymentConfigLimit,
  orderEscrowAbiSha256,
  readDeploymentConfig,
  utf8Encode,
  type DeploymentConfig,
  type DeploymentConfigErrorCode,
} from "../src/index.ts";
import { addressOfPrivateKey, signDigest } from "../src/signature.ts";

type ValidVector = {
  name: string;
  payload: string;
  digest: string;
  signature: string;
  now: number;
  lastSequence: number;
};

type InvalidVector = {
  name: string;
  raw: string;
  operator: string;
  now: number;
  lastSequence: number;
  expectedError: "SHAPE" | "SIGNATURE" | "TIME" | "ROLLBACK" | "ABI";
};

type VectorFile = {
  description: string;
  testKeySeed: string;
  operator: string;
  now: number;
  valid: ValidVector[];
  invalid: InvalidVector[];
};

const vectors = JSON.parse(
  readFileSync(new URL("../../vectors/deployment-config.vectors.json", import.meta.url), "utf8"),
) as VectorFile;

const testKey = keccak_256(utf8Encode(vectors.testKeySeed));
const trust = { operator: vectors.operator };

function sealPayload(payload: string): string {
  const signature = bytesToHex(signDigest(deploymentConfigDigest(payload), testKey));
  return JSON.stringify({ payload, signature });
}

function expectedCode(code: InvalidVector["expectedError"]): DeploymentConfigErrorCode {
  switch (code) {
    case "SHAPE":
      return "DEPLOYMENT_CONFIG_SHAPE";
    case "SIGNATURE":
      return "DEPLOYMENT_CONFIG_SIGNATURE";
    case "TIME":
      return "DEPLOYMENT_CONFIG_TIME";
    case "ROLLBACK":
      return "DEPLOYMENT_CONFIG_ROLLBACK";
    case "ABI":
      return "DEPLOYMENT_CONFIG_ABI";
  }
}

test("shared valid vectors verify identically in TypeScript", () => {
  assert.equal(addressOfPrivateKey(testKey).toLowerCase(), vectors.operator.toLowerCase());

  for (const tc of vectors.valid) {
    assert.equal(bytesToHex(deploymentConfigDigest(tc.payload)), tc.digest, `${tc.name}: digest`);
    const sealed = sealPayload(tc.payload);
    assert.equal(
      sealed,
      JSON.stringify({ payload: tc.payload, signature: tc.signature }),
      `${tc.name}: deterministic signature`,
    );

    const parsed = readDeploymentConfig(sealed, trust, tc.now, tc.lastSequence);
    assert.equal(canonicalDeploymentConfigPayload(parsed), tc.payload, `${tc.name}: canonical round-trip`);
    assert.equal(parsed.v, 1);
    assert.equal(parsed.chainId, 8283);
  }
});

test("shared invalid vectors fail with matching error codes", () => {
  for (const tc of vectors.invalid) {
    const code = expectedCode(tc.expectedError);
    assert.throws(
      () => readDeploymentConfig(tc.raw, { operator: tc.operator }, tc.now, tc.lastSequence),
      (err: unknown) => err instanceof DeploymentConfigError && err.code === code,
      `${tc.name}: expected ${code}`,
    );
  }
});

test("supports custom allowedAbiSha256 allowlist and rejects unknown or malformed allowlists", () => {
  const customAbi = "b".repeat(64);
  const config: DeploymentConfig = {
    v: 1,
    issuedAt: 1799999000,
    expiresAt: 1802592000,
    sequence: 12,
    chainId: 8283,
    contract: "0x7f331e90121513ec0246331509bdc58a15668997",
    asset: "0x0000000000000000000000000000000000001000",
    token: {
      name: "WKRC",
      symbol: "WKRC",
      label: "KRWC",
      decimals: 18,
      boardDecimals: 2,
    },
    rpc: "https://api.test.stablenet.network/",
    abiSha256: customAbi,
  };
  const payload = canonicalDeploymentConfigPayload(config);
  const raw = sealPayload(payload);

  // Default allowlist rejects custom ABI hash.
  assert.throws(
    () => readDeploymentConfig(raw, trust, vectors.now, 0),
    (err: unknown) => err instanceof DeploymentConfigError && err.code === "DEPLOYMENT_CONFIG_ABI",
  );

  // Custom allowlist accepts it.
  const got = readDeploymentConfig(raw, { operator: vectors.operator, allowedAbiSha256: [customAbi] }, vectors.now, 11);
  assert.deepEqual(got, config);

  // Empty allowlist rejects with ABI error.
  assert.throws(
    () => readDeploymentConfig(raw, { operator: vectors.operator, allowedAbiSha256: [] }, vectors.now, 0),
    (err: unknown) => err instanceof DeploymentConfigError && err.code === "DEPLOYMENT_CONFIG_ABI",
  );

  // Malformed allowlist entry rejects with SHAPE error.
  assert.throws(
    () => readDeploymentConfig(raw, { operator: vectors.operator, allowedAbiSha256: ["not-hex"] }, vectors.now, 0),
    (err: unknown) => err instanceof DeploymentConfigError && err.code === "DEPLOYMENT_CONFIG_SHAPE",
  );
});

test("rejects malformed envelopes, invalid inputs, and invalid token or field shapes", () => {
  const base = vectors.valid[0];
  const validRaw = JSON.stringify({ payload: base.payload, signature: base.signature });

  for (const badRaw of [
    "",
    "null",
    "{}",
    JSON.stringify({ payload: base.payload }),
    JSON.stringify({ payload: "", signature: base.signature }),
    JSON.stringify({ payload: base.payload, signature: base.signature.toUpperCase() }),
    JSON.stringify({ payload: base.payload, signature: "0x" + "11".repeat(64) + "00" }),
    " ".repeat(deploymentConfigLimit + 1),
  ]) {
    assert.throws(
      () => readDeploymentConfig(badRaw, trust, vectors.now, 0),
      (err: unknown) => err instanceof DeploymentConfigError && err.code === "DEPLOYMENT_CONFIG_SHAPE",
    );
  }

  // Invalid signature recovery bytes with valid hex format -> SIGNATURE.
  assert.throws(
    () =>
      readDeploymentConfig(
        JSON.stringify({ payload: base.payload, signature: "0x" + "00".repeat(64) + "1b" }),
        trust,
        vectors.now,
        0,
      ),
    (err: unknown) => err instanceof DeploymentConfigError && err.code === "DEPLOYMENT_CONFIG_SIGNATURE",
  );

  // Invalid trust/time/lastSequence arguments -> SHAPE.
  assert.throws(
    () => readDeploymentConfig(validRaw, { operator: "" }, vectors.now, 0),
    (err: unknown) => err instanceof DeploymentConfigError && err.code === "DEPLOYMENT_CONFIG_SHAPE",
  );
  assert.throws(
    () => readDeploymentConfig(validRaw, { operator: "0x" + "0".repeat(40) }, vectors.now, 0),
    (err: unknown) => err instanceof DeploymentConfigError && err.code === "DEPLOYMENT_CONFIG_SHAPE",
  );
  assert.throws(
    () => readDeploymentConfig(validRaw, trust, 0, 0),
    (err: unknown) => err instanceof DeploymentConfigError && err.code === "DEPLOYMENT_CONFIG_SHAPE",
  );
  assert.throws(
    () => readDeploymentConfig(validRaw, trust, vectors.now, -1),
    (err: unknown) => err instanceof DeploymentConfigError && err.code === "DEPLOYMENT_CONFIG_SHAPE",
  );

  // Signed payloads with invalid field shapes -> SHAPE.
  const krwPayload = vectors.valid[2].payload;
  const edits: ReadonlyArray<readonly [string, string]> = [
    ['network/"', 'network/?key=1"'],
    ["https://api", "https://user@api"],
    ['"rpc":"https://api.test.stablenet.network/"', '"rpc":""'],
    ["0x7f331e90121513ec0246331509bdc58a15668997", "0x" + "0".repeat(40)],
    ["0x6cc9a40694b62d37708c498f4f767f13807765ea", "0x" + "0".repeat(40)],
    ['"decimals":2', '"decimals":0'],
    ['"decimals":2', '"decimals":19'],
    ['"decimals":2', '"decimals":2,"boardDecimals":2'],
    ['"symbol":"tKRW"', '"symbol":"1KRW"'],
    ['"label":"tKRW"', '"label":"t KRW"'],
    ['"label":"tKRW"', '"label":""'],
    ['"name":"NU54 Test KRW"', '"name":" NU54 Test KRW"'],
    ['"token":{"name":"NU54 Test KRW","symbol":"tKRW","label":"tKRW","decimals":2}', '"token":null'],
    ['"decimals":2}', '"decimals":2,"extra":1}'],
    ['"v":1,"issuedAt":1799999000', '"issuedAt":1799999000,"v":1'],
    ['"v":1', '"v":2'],
    ['"chainId":8283', '"chainId":0'],
    [orderEscrowAbiSha256, "abcd"],
    [orderEscrowAbiSha256, orderEscrowAbiSha256.toUpperCase()],
  ];
  for (const [from, to] of edits) {
    const changed = krwPayload.replace(from, to);
    assert.notEqual(changed, krwPayload, `edit did not apply: ${from}`);
    assert.throws(
      () => readDeploymentConfig(sealPayload(changed), trust, vectors.now, 0),
      (err: unknown) => err instanceof DeploymentConfigError && err.code === "DEPLOYMENT_CONFIG_SHAPE",
      `expected SHAPE for ${to}`,
    );
  }
});
