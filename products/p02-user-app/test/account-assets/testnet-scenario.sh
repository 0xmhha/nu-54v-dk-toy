#!/usr/bin/env bash
# The board-account asset scenario on the public StableNet test network, with test keys instead of a board.
#
#   holder (stands in for a board account) sends a little KRWC to peer, peer sends half of it back; then the app's read
#   path (src/wallet/accountAssets.ts, run by Jest in Node) must show the balances and the in/out transfers that `cast`
#   reads on its own, and the holder's balance change must equal the transfers less the gas the holder paid.
#
# It sends two transactions on a public network, so it runs only when the owner sets NU54_TESTNET_SMOKE=1, and only
# against a node that answers chain id 8283. Keys stay in their encrypted keystores (~/.nu54/keystores); each password
# is read from the macOS Keychain into a file only this user can read, passed to cast with --password-file, and deleted
# on exit (as products/p06-stablenet-contracts/script/testnet-forge.sh does). Nothing secret is printed.
#
#   cd products/p02-user-app
#   NU54_TESTNET_SMOKE=1 test/account-assets/testnet-scenario.sh            # or: make test-account-assets-testnet
#
# Settings: NU54_SMOKE_RPC (default https://api.test.stablenet.network/), NU54_SMOKE_AMOUNT in wei (default 0.01 KRWC),
# NU54_SMOKE_HOLDER / NU54_SMOKE_PEER and their keystore names NU54_SMOKE_HOLDER_KEY / NU54_SMOKE_PEER_KEY.
set -euo pipefail

if [[ "${NU54_TESTNET_SMOKE:-}" != "1" ]]; then
  echo "This scenario sends transactions on the StableNet test network. Set NU54_TESTNET_SMOKE=1 to run it." >&2
  exit 2
fi
app="$(cd "$(dirname "$0")/../.." && pwd)"
NU54_HOME="${NU54_HOME:-$HOME/.nu54}"
rpc="${NU54_SMOKE_RPC:-https://api.test.stablenet.network/}"
holder="${NU54_SMOKE_HOLDER:-0xF62B0bF2c5e411456b4cc5bAEEad2B337D597Aa7}"
peer="${NU54_SMOKE_PEER:-0xDD6FF7beF8e96896f7a64E7eC4375B4aAE9Bdcd4}"
holder_key="${NU54_SMOKE_HOLDER_KEY:-nu54-test-holder-stablenet}"
peer_key="${NU54_SMOKE_PEER_KEY:-nu54-test-peer-stablenet}"
amount="${NU54_SMOKE_AMOUNT:-10000000000000000}"
back=$(( amount / 2 ))

chain="$(cast chain-id --rpc-url "$rpc")"
if [[ "$chain" != "8283" ]]; then
  echo "The node at $rpc answers chain id $chain, not 8283. Nothing was sent." >&2
  exit 1
fi

run_dir="$(mktemp -d "$NU54_HOME/run.XXXXXX")"
chmod 700 "$run_dir"
trap 'rm -rf "$run_dir"' EXIT
for name in "$holder_key" "$peer_key"; do
  [[ -f "$NU54_HOME/keystores/$name" ]] || { echo "missing keystore $NU54_HOME/keystores/$name" >&2; exit 1; }
  (umask 077 && security find-generic-password -a nu54 -s "$name" -w > "$run_dir/$name")
done

# StableNet refuses a tip below its minimum; use the tip the node suggests and a fee cap of 2 x base fee + tip.
tip="$(cast to-dec "$(cast rpc eth_maxPriorityFeePerGas --rpc-url "$rpc" | tr -d '"')")"
fee_cap=$(( 2 * $(cast base-fee --rpc-url "$rpc") + tip ))

before="$(cast block-number --rpc-url "$rpc")"
holder_before="$(cast balance "$holder" --block "$before" --rpc-url "$rpc")"
if [[ "$(python3 -c "import sys; print(1 if int(sys.argv[1]) < int(sys.argv[2]) + 10**18 else 0)" "$holder_before" "$amount")" == "1" ]]; then
  echo "The holder $holder has $holder_before wei at block $before; fund it from the faucet first. Nothing was sent." >&2
  exit 1
fi
send() { # keystore, to, value -> transaction hash
  cast send --json --keystore "$NU54_HOME/keystores/$1" --password-file "$run_dir/$1" --rpc-url "$rpc" \
    --priority-gas-price "$tip" --gas-price "$fee_cap" "$2" --value "$3" |
    python3 -c 'import json,sys; r=json.load(sys.stdin); r=r.get("data", r) if "schema_version" in r else r; assert r["status"] in ("0x1", 1, "1"), r["status"]; print(r["transactionHash"])'
}
send_tx="$(send "$holder_key" "$peer" "$amount")"
return_tx="$(send "$peer_key" "$holder" "$back")"
echo "sent $send_tx (holder -> peer, $amount wei) and $return_tx (peer -> holder, $back wei) after block $before"

evidence="$(mktemp "${TMPDIR:-/tmp}/nu54-account-assets.XXXXXX")"
python3 -c 'import json,sys; print(json.dumps(dict(zip(["holder","peer","amount","back","before","sendTx","returnTx"], sys.argv[1:]))))' \
  "$holder" "$peer" "$amount" "$back" "$before" "$send_tx" "$return_tx" > "$evidence"

cd "$app"
NU54_TESTNET_SMOKE=1 NU54_SMOKE_ACCOUNT="$holder" NU54_SMOKE_RPC="$rpc" NU54_SMOKE_EVIDENCE="$evidence" \
  node ../../scripts/test-jest.cjs --runInBand --config test/account-assets/testnet.jest.config.cjs
echo "evidence: $evidence"
