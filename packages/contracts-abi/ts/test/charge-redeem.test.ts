import assert from "node:assert/strict";
import test from "node:test";
import {
  chargeDepositAbi,
  fixedRateProviderAbi,
  wonPoolAbi,
  wonRedeemAbi,
  wonReturnVaultAbi,
} from "../src/index.ts";

test("charge and reverse-swap ABIs expose required events and functions", () => {
  for (const name of ["Deposited", "Completed", "Contested", "Refunded", "Spent"]) {
    assert.ok(chargeDepositAbi.some((item) => item.type === "event" && item.name === name), `ChargeDeposit.${name}`);
  }
  assert.ok(wonPoolAbi.some((item) => item.type === "event" && item.name === "Paid"));
  assert.ok(fixedRateProviderAbi.some((item) => item.type === "function" && item.name === "latestRate"));

  const initiated = wonReturnVaultAbi.find((item) => item.type === "event" && item.name === "RedeemInitiated");
  assert.ok(initiated);
  assert.deepEqual(
    initiated.inputs.filter((i) => i.indexed).map((i) => i.name),
    ["redeemId", "originDepositId", "board"],
  );
  assert.ok(wonReturnVaultAbi.some((item) => item.type === "event" && item.name === "RedeemCompleted"));
  assert.ok(wonReturnVaultAbi.some((item) => item.type === "event" && item.name === "RedeemRefunded"));
  assert.ok(
    wonReturnVaultAbi.some((item) => item.type === "function" && item.name === "initiateRedeemWithAuthorization"),
  );

  const redeemed = wonRedeemAbi.find((item) => item.type === "event" && item.name === "Redeemed");
  assert.ok(redeemed);
  assert.deepEqual(
    redeemed.inputs.filter((i) => i.indexed).map((i) => i.name),
    ["redeemId", "originDepositId", "beneficiary"],
  );
  assert.ok(wonRedeemAbi.some((item) => item.type === "function" && item.name === "redeem"));
  assert.ok(wonRedeemAbi.some((item) => item.type === "function" && item.name === "redeemFromMultipleDeposits"));
});
