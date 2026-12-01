#!/usr/bin/env bash
# Rehearse the StableNet testnet deployment on two local Anvil chains, through the same wrapper and scripts.
#
# Two Anvil chains stand in for StableNet (chain id 8283) and the top-up source chain (Ethereum Sepolia, 11155111). Every
# step runs script/testnet-forge.sh exactly as the testnet run does, with role keystores, in the testnet order:
#   1. DeployTestTokens (tUSDC, tUSDT, tKRWC)       deploy-stablenet
#   2. DeploySettlementV2                           deploy-stablenet
#   3. DeployOrderEscrow (tUSDC escrow, tKRW + its escrow, trust in tUSDC)   deploy-stablenet, usdc-owner-stablenet
#   4. DeployGasSponsor (actions, relays last, endSetup sent by the owner key)  deploy-stablenet, sponsor-owner-stablenet
#   5. DeployTestTokens on the source chain (the dollar of the top-up deposit)  deploy-base
#   6. DeployCharge deposit step on the source chain, naming the pool at deploy-stablenet's next nonce   deploy-base
#   7. DeployCharge pool step on StableNet, reading the hand-off file of step 6   deploy-stablenet
# The seats are keys (NU54_ALLOW_KEY_SEATS=true), each seat its own key, none of them the deployer: the testnet
# setup the owner chose on 2026-12-01. Production seats are multisig wallets and the scripts refuse keys without the flag.
#
# Nothing here touches the real keystores or the Keychain. The keystores are made from Anvil's public development
# mnemonic in <work dir>/nu54-home, and a stand-in `security` on PATH answers the keystore password from a file in
# the work dir. The broadcast files and the charge hand-off file are moved into the work dir, so the product folder
# holds no record of a local chain afterwards.
#
# Usage:
#   script/anvil-rehearsal.sh <work dir>
# Needs anvil, cast and forge of the pinned Foundry release on PATH. Leaves both chains running and prints their
# process ids; <work dir>/8283-v2.json is the draft deployment record and <work dir>/gas-by-account.json the gas
# each account spent. Ports: NU54_REHEARSAL_PORT (StableNet, default 18283) and NU54_REHEARSAL_SOURCE_PORT (18532).
set -euo pipefail

[[ $# -eq 1 ]] || { sed -n '2,27p' "$0"; exit 2; }
here="$(cd "$(dirname "$0")/.." && pwd)"
mkdir -p "$1"
work="$(cd "$1" && pwd)"
port="${NU54_REHEARSAL_PORT:-18283}"
source_port="${NU54_REHEARSAL_SOURCE_PORT:-18532}"
rpc="http://127.0.0.1:$port"
source_rpc="http://127.0.0.1:$source_port"
mnemonic="test test test test test test test test test test test junk" # Anvil's public development mnemonic

# Role keystores, in Anvil account order. Seat names follow the testnet keystore names (nu54-<role>). The source
# chain was Base Sepolia when the *-base keys were made; the owner moved it to Ethereum Sepolia on 2026-12-02 and
# kept the key names, so the *-base keys act on chain 11155111.
roles=(
  deploy-stablenet sponsor-stablenet
  usdc-owner-stablenet usdt-owner-stablenet krwc-owner-stablenet krw-owner-stablenet
  v2-governor-stablenet escrow-governor-stablenet escrow-arbiter-stablenet sponsor-owner-stablenet
  charge-quoter charge-witness charge-pauser charge-signer-0 charge-signer-1 charge-signer-2 charge-treasury
  deploy-base sponsor-base usdc-owner-base usdt-owner-base krwc-owner-base
)

for p in "$port" "$source_port"; do
  if cast chain-id --rpc-url "http://127.0.0.1:$p" >/dev/null 2>&1; then
    echo "port $p already answers: stop that chain or choose another port" >&2
    exit 1
  fi
done
anvil --chain-id 8283 --port "$port" --accounts 40 --balance 1000000 >"$work/anvil-8283.log" 2>&1 &
echo $! >"$work/anvil-8283.pid"
anvil --chain-id 11155111 --port "$source_port" --accounts 40 --balance 1000000 >"$work/anvil-11155111.log" 2>&1 &
echo $! >"$work/anvil-11155111.pid"
for url in "$rpc" "$source_rpc"; do
  for _ in $(seq 50); do cast chain-id --rpc-url "$url" >/dev/null 2>&1 && break; sleep 0.2; done
done
[[ "$(cast chain-id --rpc-url "$rpc")" == 8283 && "$(cast chain-id --rpc-url "$source_rpc")" == 11155111 ]]

# Keystores and the password stand-in.
home="$work/nu54-home"
mkdir -p "$home/keystores" "$work/stub-bin"
chmod 700 "$home" "$home/keystores"
password="$work/keystore-password"
(umask 077 && openssl rand -hex 16 >"$password")
cat >"$work/stub-bin/security" <<'STUB'
#!/bin/sh
# Rehearsal stand-in for macOS `security`: answers find-generic-password with the rehearsal keystore password only.
[ "$1" = find-generic-password ] || { echo "rehearsal security stand-in: $1 not supported" >&2; exit 1; }
cat "$NU54_REHEARSAL_PASSWORD"
STUB
chmod 755 "$work/stub-bin/security"
: >"$home/testnet-accounts.env"
for i in "${!roles[@]}"; do
  role="${roles[$i]}"
  key="$(cast wallet private-key "$mnemonic" "$i")"
  address="$(cast wallet address --private-key "$key")"
  [[ -f "$home/keystores/nu54-$role" ]] ||
    cast wallet import "nu54-$role" --keystore-dir "$home/keystores" --private-key "$key" \
      --unsafe-password "$(cat "$password")" >/dev/null
  echo "NU54_ADDR_$(echo "$role" | tr 'a-z-' 'A-Z_')=$address" >>"$home/testnet-accounts.env"
done
# testnet-forge.sh also reads the v1 role addresses (the real file has them); unused accounts stand in.
for i in 35 36 37; do
  names=([35]=OPERATOR [36]=REGISTRY_ADMIN [37]=TOKEN_OWNER)
  echo "NU54_ADDR_${names[$i]}=$(cast wallet address --private-key "$(cast wallet private-key "$mnemonic" "$i")")" \
    >>"$home/testnet-accounts.env"
done
set -a
# shellcheck disable=SC1091
source "$home/testnet-accounts.env"
set +a

# Runs one step through the testnet wrapper and keeps its broadcast file in the work dir.
step() {
  local name="$1" url="$2" script="$3"
  shift 3
  echo "== $name"
  (cd "$here" && PATH="$work/stub-bin:$PATH" NU54_HOME="$home" NU54_REHEARSAL_PASSWORD="$password" \
    NU54_RPC_URL="$url" script/testnet-forge.sh "$script" "$@") >"$work/$name.log" 2>&1 ||
    { tail -30 "$work/$name.log" >&2; exit 1; }
  local chain
  chain="$(cast chain-id --rpc-url "$url")"
  mkdir -p "$work/broadcast/$name"
  mv "$here/broadcast/$(basename "$script")/$chain/run-latest.json" "$work/broadcast/$name/"
  rm -rf "$here/broadcast/$(basename "$script")" "$here/cache/$(basename "$script")"
  rmdir "$here/broadcast" 2>/dev/null || true
}

# The address of the n-th contract of a name created in a step (n counts from 0).
created() {
  python3 - "$work/broadcast/$1/run-latest.json" "$2" "${3:-0}" <<'PY'
import json, sys
run, name, n = json.load(open(sys.argv[1])), sys.argv[2], int(sys.argv[3])
found = [t["contractAddress"] for t in run["transactions"] if t["transactionType"] == "CREATE" and t["contractName"] == name]
print(found[n])
PY
}

export NU54_ALLOW_KEY_SEATS=true
export NU54_USDC_OWNER="$NU54_ADDR_USDC_OWNER_STABLENET" NU54_USDT_OWNER="$NU54_ADDR_USDT_OWNER_STABLENET"
export NU54_KRWC_OWNER="$NU54_ADDR_KRWC_OWNER_STABLENET"
step 01-test-tokens "$rpc" script/DeployTestTokens.s.sol deploy-stablenet
usdc="$(created 01-test-tokens TestUSDC3009)"
usdt="$(created 01-test-tokens TestToken3009 0)"
krwc="$(created 01-test-tokens TestToken3009 1)"
export NU54_SYSTEM_TOKENS="$usdc,$usdt,$krwc"

NU54_V2_DEPLOYER="$NU54_ADDR_DEPLOY_STABLENET" NU54_V2_ASSET="$usdc" NU54_V2_GOVERNOR="$NU54_ADDR_V2_GOVERNOR_STABLENET" \
  NU54_V2_DIRECT=false step 02-settlement-v2 "$rpc" script/DeploySettlementV2.s.sol deploy-stablenet
settlement="$(created 02-settlement-v2 SettlementV2)"
export NU54_SYSTEM_SETTLEMENT="$settlement"

NU54_ESCROW_DEPLOYER="$NU54_ADDR_DEPLOY_STABLENET" NU54_ESCROW_GOVERNOR="$NU54_ADDR_ESCROW_GOVERNOR_STABLENET" \
  NU54_ESCROW_ARBITER="$NU54_ADDR_ESCROW_ARBITER_STABLENET" NU54_ESCROW_USDC="$usdc" \
  NU54_KRW_OWNER="$NU54_ADDR_KRW_OWNER_STABLENET" \
  step 03-order-escrow "$rpc" script/DeployOrderEscrow.s.sol deploy-stablenet usdc-owner-stablenet
escrow_usd="$(created 03-order-escrow OrderEscrow 0)"
krw="$(created 03-order-escrow TestKRW3009)"
escrow_won="$(created 03-order-escrow OrderEscrow 1)"
export NU54_SYSTEM_TOKENS="$NU54_SYSTEM_TOKENS,$krw"

NU54_SPONSOR_OWNER="$NU54_ADDR_SPONSOR_OWNER_STABLENET" NU54_SPONSOR_RELAY="$NU54_ADDR_SPONSOR_STABLENET" \
  NU54_ORDER_ESCROW="$escrow_usd" NU54_ORDER_ESCROWS="$escrow_won" \
  step 04-gas-sponsor "$rpc" script/DeployGasSponsor.s.sol deploy-stablenet sponsor-owner-stablenet
sponsor="$(created 04-gas-sponsor GasSponsor)"

# The top-up pair. The deposit contract names the pool at deploy-stablenet's next nonce, so nothing else may be sent
# from deploy-stablenet between step 6 and step 7.
NU54_USDC_OWNER="$NU54_ADDR_USDC_OWNER_BASE" NU54_USDT_OWNER="$NU54_ADDR_USDT_OWNER_BASE" \
  NU54_KRWC_OWNER="$NU54_ADDR_KRWC_OWNER_BASE" NU54_SYSTEM_TOKENS= NU54_SYSTEM_SETTLEMENT= \
  step 05-source-tokens "$source_rpc" script/DeployTestTokens.s.sol deploy-base
source_usdc="$(created 05-source-tokens TestUSDC3009)"
pool_nonce="$(cast nonce "$NU54_ADDR_DEPLOY_STABLENET" --rpc-url "$rpc")"
export NU54_CHARGE_QUOTER="$NU54_ADDR_CHARGE_QUOTER" NU54_CHARGE_WITNESS="$NU54_ADDR_CHARGE_WITNESS"
export NU54_CHARGE_PAUSER="$NU54_ADDR_CHARGE_PAUSER" NU54_CHARGE_SIGNER_0="$NU54_ADDR_CHARGE_SIGNER_0"
export NU54_CHARGE_SIGNER_1="$NU54_ADDR_CHARGE_SIGNER_1" NU54_CHARGE_SIGNER_2="$NU54_ADDR_CHARGE_SIGNER_2"
export NU54_CHARGE_TREASURY="$NU54_ADDR_CHARGE_TREASURY"
export NU54_CHARGE_RATE="${NU54_CHARGE_RATE:-140000}" NU54_CHARGE_MIN_WON="${NU54_CHARGE_MIN_WON:-100000}"
export NU54_CHARGE_POOL_DEPLOYER="$NU54_ADDR_DEPLOY_STABLENET" NU54_CHARGE_POOL_NONCE="$pool_nonce"
export NU54_CHARGE_HANDOFF=deployments/charge-deposit.anvil-rehearsal.json
NU54_CHARGE_DEPLOYER="$NU54_ADDR_DEPLOY_BASE" NU54_CHARGE_RELAY="$NU54_ADDR_SPONSOR_BASE" \
  NU54_CHARGE_USDC="$source_usdc" NU54_CHARGE_WON="$krw" NU54_CHARGE_MAX_WON="${NU54_CHARGE_MAX_WON:-30000000}" \
  step 06-charge-deposit "$source_rpc" script/DeployCharge.s.sol deploy-base
deposit="$(created 06-charge-deposit ChargeDeposit)"

NU54_CHARGE_DEPLOYER="$NU54_ADDR_DEPLOY_STABLENET" NU54_CHARGE_RELAY="$NU54_ADDR_SPONSOR_STABLENET" \
  NU54_CHARGE_ASSET="$krw" NU54_CHARGE_ASSET_DECIMALS=2 NU54_CHARGE_ASSET_IS_COIN=false \
  NU54_CHARGE_LIMITS="${NU54_CHARGE_LIMITS:-30000000,100000000,300000000,5000000,50000000}" \
  NU54_CHARGE_RATE_NAME="${NU54_CHARGE_RATE_NAME:-USDC/KRW fixed}" \
  step 07-charge-pool "$rpc" script/DeployCharge.s.sol deploy-stablenet
pool="$(created 07-charge-pool WonPool)"
rates="$(created 07-charge-pool FixedRateProvider)"
mv "$here/$NU54_CHARGE_HANDOFF" "$work/charge-deposit.json"

# The draft record and the gas each account spent, from the broadcast receipts.
python3 - "$work" <<PY
import json, glob, os, sys
work = sys.argv[1]
contracts = {"TestUSDC3009": "$usdc", "TestToken3009 tUSDT": "$usdt", "TestToken3009 tKRWC": "$krwc",
             "SettlementV2": "$settlement", "OrderEscrow tUSDC": "$escrow_usd", "TestKRW3009": "$krw",
             "OrderEscrow tKRW": "$escrow_won", "GasSponsor": "$sponsor", "WonPool": "$pool",
             "FixedRateProvider": "$rates"}
source = {"TestUSDC3009": "$source_usdc", "ChargeDeposit": "$deposit"}
names = {line.split("=")[1].strip().lower(): line.split("=")[0][len("NU54_ADDR_"):].lower().replace("_", "-")
         for line in open(os.path.join(work, "nu54-home/testnet-accounts.env"))}
gas, record = {}, {"chainId": 8283, "network": "Anvil rehearsal of the StableNet testnet", "seats": "keys",
                   "roles": {v: k for k, v in names.items()}, "contracts": {}, "sourceChain": {"chainId": 11155111, "contracts": {}}}
for path in sorted(glob.glob(os.path.join(work, "broadcast/*/run-latest.json"))):
    step = os.path.basename(os.path.dirname(path))
    run = json.load(open(path))
    for tx, receipt in zip(run["transactions"], run["receipts"]):
        who = names.get(receipt["from"].lower(), receipt["from"])
        entry = gas.setdefault(f"{who}@{run['chain']}", {"transactions": 0, "gasUsed": 0, "steps": []})
        entry["transactions"] += 1
        entry["gasUsed"] += int(receipt["gasUsed"], 16)
        entry["gasLimitMax"] = max(entry.get("gasLimitMax", 0), int(tx["transaction"]["gas"], 16))
        step in entry["steps"] or entry["steps"].append(step)
        if tx["transactionType"] == "CREATE":
            target = record["contracts"] if run["chain"] == 8283 else record["sourceChain"]["contracts"]
            label = next((k for k, v in (contracts if run["chain"] == 8283 else source).items()
                          if v.lower() == tx["contractAddress"].lower()), f'{tx["contractName"]} {tx["contractAddress"][:10]}')
            target[label] = {"address": tx["contractAddress"], "deployTx": tx["hash"],
                             "block": int(receipt["blockNumber"], 16), "gasUsed": int(receipt["gasUsed"], 16),
                             "deployer": who, "step": step}
json.dump(record, open(os.path.join(work, "8283-v2.json"), "w"), indent=2)
json.dump(gas, open(os.path.join(work, "gas-by-account.json"), "w"), indent=2)
PY
echo "draft record: $work/8283-v2.json"
echo "gas by account: $work/gas-by-account.json"
echo "chains: $rpc (pid $(cat "$work/anvil-8283.pid")), $source_rpc (pid $(cat "$work/anvil-11155111.pid"))"
