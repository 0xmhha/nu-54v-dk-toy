import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { bytesToHex } from "../src/bytes.ts";
import { orderMerchantDigest, orderStates } from "../src/order-escrow.ts";

const store = Object.fromEntries(
  readFileSync(new URL("../../v2/testdata/order-store-actions.vectors", import.meta.url), "utf8").trim().split("\n").map((l) => l.split("=")),
) as Record<string, string>;
const order = { escrow: "0x0000000000000000000000000000000000001002", merchantId: "7".padStart(64, "0"), orderKey: "5".padStart(64, "0") };

test("the store's signature names the order state, as the contract does", () => {
  assert.equal(bytesToHex(orderMerchantDigest("delivered", order)), store["delivered-1"]);
  for (const [name, state] of Object.entries(orderStates))
    assert.equal(bytesToHex(orderMerchantDigest("cancel", { ...order, state })), store[`cancel-${state}`], name);
  assert.equal(bytesToHex(orderMerchantDigest("cancel", order)), store["cancel-1"]);
  assert.throws(() => orderMerchantDigest("delivered", { ...order, state: orderStates.delivered }), /ORDER_STATE/);
  assert.throws(() => orderMerchantDigest("cancel", { ...order, state: 4 as never }), /ORDER_STATE/);
});
