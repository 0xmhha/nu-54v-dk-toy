#!/usr/bin/env bash
# The board-account asset scenario on the public StableNet test network, with test keys instead of a board.
#
#   1. holder (stands in for a board account) sends a little KRWC to peer;
#   2. holder tops peer up so peer can pay the gas of step 3 (a plain transfer costs about 1 KRWC at the testnet's
#      47,600 gwei gas price, 2026-12-01), only when peer has too little;
#   3. peer sends half of step 1 back.
# Then the app's read path (src/wallet/accountAssets.ts, run by Jest in Node) must show the balances and the in/out
# transfers that `cast` reads on its own, and the holder's balance change over this run must equal the transfers less
# the gas the holder paid.
#
# It is resumable: a step already on chain is found from the KRWC Transfer logs (or NU54_SMOKE_SEND_TX) and not sent
# again, and step 2 depends only on peer's balance. A run in which every step is already on chain only verifies.
# NU54_SMOKE_FRESH=1 starts a new round.
#
# It sends transactions on a public network, so it runs only when the owner sets NU54_TESTNET_SMOKE=1, and only against
# a node that answers chain id 8283. Keys stay in their encrypted keystores (~/.nu54/keystores); each password is read
# from the macOS Keychain into a file only this user can read, passed to cast with --password-file, and deleted on exit
# (as products/p06-stablenet-contracts/script/testnet-forge.sh does). Nothing secret is printed.
#
#   cd products/p02-user-app
#   NU54_TESTNET_SMOKE=1 test/account-assets/testnet-scenario.sh            # or: make test-account-assets-testnet
#
# Settings: NU54_SMOKE_RPC (default https://api.test.stablenet.network/), NU54_SMOKE_AMOUNT in wei (default 0.01 KRWC),
# NU54_SMOKE_HOLDER / NU54_SMOKE_PEER and their keystore names NU54_SMOKE_HOLDER_KEY / NU54_SMOKE_PEER_KEY,
# NU54_SMOKE_SEND_TX (step 1 already sent), NU54_SMOKE_LOOKBACK (blocks searched for earlier steps, default 200000),
# NU54_SMOKE_FRESH=1.
set -euo pipefail

die() { echo "testnet scenario: $*" >&2; exit 1; }
if [[ "${NU54_TESTNET_SMOKE:-}" != "1" ]]; then
  echo "This scenario sends transactions on the StableNet test network. Set NU54_TESTNET_SMOKE=1 to run it." >&2
  exit 2
fi
app="$(cd "$(dirname "$0")/../.." && pwd)"
NU54_HOME="${NU54_HOME:-$HOME/.nu54}"
rpc="${NU54_SMOKE_RPC:-https://api.test.stablenet.network/}"
holder="$(echo "${NU54_SMOKE_HOLDER:-0xF62B0bF2c5e411456b4cc5bAEEad2B337D597Aa7}" | tr 'A-F' 'a-f')"
peer="$(echo "${NU54_SMOKE_PEER:-0xDD6FF7beF8e96896f7a64E7eC4375B4aAE9Bdcd4}" | tr 'A-F' 'a-f')"
holder_key="${NU54_SMOKE_HOLDER_KEY:-nu54-test-holder-stablenet}"
peer_key="${NU54_SMOKE_PEER_KEY:-nu54-test-peer-stablenet}"
amount="${NU54_SMOKE_AMOUNT:-10000000000000000}"
lookback="${NU54_SMOKE_LOOKBACK:-200000}"
[[ "$amount" =~ ^[1-9][0-9]*$ && "$lookback" =~ ^[1-9][0-9]*$ ]] || die "NU54_SMOKE_AMOUNT and NU54_SMOKE_LOOKBACK must be positive integers"
(( ${#amount} <= 18 )) || die "NU54_SMOKE_AMOUNT is too large for a test"
back=$(( amount / 2 ))
coin=0x0000000000000000000000000000000000001000
transfer_topic=0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef
topic() { echo "0x000000000000000000000000${1#0x}"; }

# Every cast call goes through here: its output is checked before anything parses it, and a failure stops the run with
# cast's own message.
c() {
  local out
  if ! out="$(cast "$@" --rpc-url "$rpc" 2>&1)"; then die "cast $1 failed: $out"; fi
  printf '%s' "$out"
}
py() { python3 -I -c "$@"; }
# A field of cast's JSON output (newer cast wraps it as {schema_version, success, data}).
field() { py 'import json,sys
try: r=json.loads(sys.argv[1])
except ValueError: sys.exit("not JSON: "+sys.argv[1][:200])
r=r.get("data",r) if isinstance(r,dict) and "schema_version" in r else r
print(r[sys.argv[2]])' "$1" "$2" || die "unexpected cast output"; }
dec() { py 'import sys; print(int(sys.argv[1], 0))' "$1" || die "not a number: $1"; }

chain="$(c chain-id)"
[[ "$chain" == "8283" ]] || die "the node at $rpc answers chain id $chain, not 8283. Nothing was sent."

start="$(c block-number)"
holder_start="$(c balance "$holder" --block "$start")"
peer_start="$(c balance "$peer" --block "$start")"
[[ "$holder_start" != "0" ]] || die "holder $holder has no KRWC at block $start; fund it from the faucet first. Nothing was sent."
gas_price="$(c gas-price)"
tip="$(dec "$(c rpc eth_maxPriorityFeePerGas | tr -d '"')")"
base_fee="$(dec "$(c base-fee)")"
fee_cap=$(( 2 * base_fee + tip ))
transfer_gas="$(c estimate --from "$holder" "$peer" --value 1)"
echo "block $start: gas price $gas_price wei, fee cap $fee_cap wei, a plain transfer $transfer_gas gas"

# Earlier steps of this scenario on chain: the newest KRWC Transfer from -> to of exactly `value`, at or after `after`.
find_transfer() { # from to value after -> "tx block" or nothing
  local from_block to_block logs found
  to_block="$start"
  local floor=$(( start > lookback ? start - lookback : 0 ))
  (( floor < $4 )) && floor=$4
  while (( to_block >= floor )); do
    from_block=$(( to_block - 4999 > floor ? to_block - 4999 : floor ))
    logs="$(c rpc eth_getLogs "{\"fromBlock\":\"$(printf '0x%x' "$from_block")\",\"toBlock\":\"$(printf '0x%x' "$to_block")\",\"address\":\"$coin\",\"topics\":[\"$transfer_topic\",\"$(topic "$1")\",\"$(topic "$2")\"]}")"
    found="$(py 'import json,sys
logs=[l for l in json.loads(sys.argv[1]) if int(l["data"],16)==int(sys.argv[2])]
if logs:
    l=max(logs,key=lambda l:(int(l["blockNumber"],16),int(l["logIndex"],16)))
    print(l["transactionHash"], int(l["blockNumber"],16))' "$logs" "$3")" || die "unexpected eth_getLogs reply"
    if [[ -n "$found" ]]; then echo "$found"; return; fi
    to_block=$(( from_block - 1 ))
  done
}

send_tx="${NU54_SMOKE_SEND_TX:-}"
send_block=""
if [[ -n "$send_tx" ]]; then
  [[ "$send_tx" =~ ^0x[0-9a-fA-F]{64}$ ]] || die "NU54_SMOKE_SEND_TX is not a transaction hash"
  tx="$(c tx "$send_tx" --json)"
  [[ "$(field "$tx" from | tr 'A-F' 'a-f')" == "$holder" && "$(field "$tx" to | tr 'A-F' 'a-f')" == "$peer" && "$(dec "$(field "$tx" value)")" == "$amount" ]] ||
    die "NU54_SMOKE_SEND_TX is not holder -> peer of $amount wei"
  send_block="$(dec "$(field "$(c receipt "$send_tx" --json)" blockNumber)")"
elif [[ "${NU54_SMOKE_FRESH:-}" != "1" ]]; then
  found="$(find_transfer "$holder" "$peer" "$amount" 0)"
  [[ -z "$found" ]] || read -r send_tx send_block <<< "$found"
fi
return_tx="" return_block=""
if [[ -n "$send_tx" && "${NU54_SMOKE_FRESH:-}" != "1" ]]; then
  found="$(find_transfer "$peer" "$holder" "$back" "$send_block")"
  [[ -z "$found" ]] || read -r return_tx return_block <<< "$found"
fi

# What this run still sends, and whether holder can pay for all of it before anything goes out.
# Balances run past 64 bits, so the sums are done in Python. Peer must hold the value of step 3 plus its gas limit at the
# fee cap (a node refuses less), with a fifth more for a rising base fee.
peer_need="$(py 'import sys; print(0 if sys.argv[1] else int(sys.argv[2]) + int(sys.argv[3]) * int(sys.argv[4]) * 12 // 10)' \
  "$return_tx" "$back" "$transfer_gas" "$fee_cap")"
peer_after_send="$(py 'import sys; print(int(sys.argv[1]) + (0 if sys.argv[2] else int(sys.argv[3])))' "$peer_start" "$send_tx" "$amount")"
top_up="$(py 'import sys; n,h=int(sys.argv[1]),int(sys.argv[2]); print(max(0,n-h))' "$peer_need" "$peer_after_send")"
holder_need="$(py 'import sys
amount,top,gas,cap,send=int(sys.argv[1]),int(sys.argv[2]),int(sys.argv[3]),int(sys.argv[4]),sys.argv[5]
txs=(0 if send else 1)+(1 if top else 0)
print((0 if send else amount)+top+txs*gas*cap*12//10)' "$amount" "$top_up" "$transfer_gas" "$fee_cap" "$send_tx")"
if [[ "$(py 'import sys; print(int(int(sys.argv[1]) < int(sys.argv[2])))' "$holder_start" "$holder_need")" == "1" ]]; then
  die "holder $holder has $holder_start wei at block $start and this run needs $holder_need wei; fund it from the faucet first. Nothing was sent."
fi

run_dir="$(mktemp -d "$NU54_HOME/run.XXXXXX")"
chmod 700 "$run_dir"
trap 'rm -rf "$run_dir"' EXIT
unlock() {
  [[ -f "$NU54_HOME/keystores/$1" ]] || die "missing keystore $NU54_HOME/keystores/$1"
  [[ -f "$run_dir/$1" ]] || (umask 077 && security find-generic-password -a nu54 -s "$1" -w > "$run_dir/$1") || die "no Keychain password for $1"
}
send() { # keystore, to, value -> "tx block"
  unlock "$1"
  local out status hash block
  out="$(c send --json --keystore "$NU54_HOME/keystores/$1" --password-file "$run_dir/$1" \
    --priority-gas-price "$tip" --gas-price "$fee_cap" "$2" --value "$3")"
  status="$(field "$out" status)"
  hash="$(field "$out" transactionHash)"
  block="$(dec "$(field "$out" blockNumber)")"
  [[ "$status" == "0x1" || "$status" == "1" ]] || die "transaction $hash failed (status $status)"
  [[ "$hash" =~ ^0x[0-9a-fA-F]{64}$ && "$block" =~ ^[0-9]+$ ]] || die "unexpected cast send output"
  echo "$hash $block"
}

sent=0 fund_tx=""
if [[ -z "$send_tx" ]]; then
  out="$(send "$holder_key" "$peer" "$amount")"; sent=1
  read -r send_tx send_block <<< "$out"
  echo "step 1 sent: $send_tx (holder -> peer, $amount wei)"
else
  echo "step 1 found: $send_tx (block $send_block)"
fi
if [[ "$top_up" != "0" ]]; then
  out="$(send "$holder_key" "$peer" "$top_up")"; sent=1
  read -r fund_tx _ <<< "$out"
  echo "step 2 sent: $fund_tx (holder -> peer, $top_up wei for the gas of step 3)"
fi
if [[ -z "$return_tx" ]]; then
  out="$(send "$peer_key" "$holder" "$back")"; sent=1
  read -r return_tx return_block <<< "$out"
  echo "step 3 sent: $return_tx (peer -> holder, $back wei)"
else
  echo "step 3 found: $return_tx (block $return_block); nothing to send. NU54_SMOKE_FRESH=1 starts a new round."
fi

# The holder's balance at both ends of this run, read now while the node still has that state.
end=""; holder_end=""
if [[ "$sent" == "1" ]]; then
  end="$(c block-number)"
  holder_end="$(c balance "$holder" --block "$end")"
fi

evidence="$(mktemp "${TMPDIR:-/tmp}/nu54-account-assets.XXXXXX")"
py 'import json,sys
keys=["holder","peer","amount","back","sendTx","sendBlock","fundTx","returnTx","start","holderStart","end","holderEnd","gasPrice"]
print(json.dumps({k:v for k,v in zip(keys,sys.argv[1:]) if v}))' \
  "$holder" "$peer" "$amount" "$back" "$send_tx" "$send_block" "$fund_tx" "$return_tx" "$start" "$holder_start" "$end" "$holder_end" "$gas_price" > "$evidence"

cd "$app"
NU54_TESTNET_SMOKE=1 NU54_SMOKE_ACCOUNT="$holder" NU54_SMOKE_RPC="$rpc" NU54_SMOKE_EVIDENCE="$evidence" \
  node ../../scripts/test-jest.cjs --runInBand --config test/account-assets/testnet.jest.config.cjs
echo "evidence: $evidence"
