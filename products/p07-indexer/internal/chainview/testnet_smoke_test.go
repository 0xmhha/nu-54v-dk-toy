//go:build testnet

package chainview

import (
	"context"
	"encoding/json"
	"io"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"

	escrow "github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/orderescrow"
	v2 "github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/settlementv2"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/headerhash"
)

// TestTestnetChainviewSmoke reads a public test network with the deployment profiles that
// scripts/testnet_consumer_config.py writes. It only reads: chain ID, headers, code, logs, transactions and receipts.
// It runs on demand (make test-chainview-testnet), never in the default test run:
//
//	NU54_TESTNET_SMOKE=1 P07_SMOKE_RPC=https://… P07_SMOKE_PROFILES=<deployment-profiles.json> \
//	  go test ./internal/chainview -run TestTestnetChainviewSmoke -v -count=1
//
// Per profile:
//   - Load: the file reads as the indexer reads it and the profile is valid.
//   - PinnedStart: the indexer's own start (Dial and the asset decimals). Before Dial it checks that the node's
//     block hash is the hash the chain's own rule gives for the header (headerhash: StableNet leaves the WBFT
//     round and seals out), and logs whether the node keeps the deployment block's state; without it the start
//     is anchored by the creation transaction and the code at the finalized block (deployment.StateAnchor).
//     NU54_SMOKE_SKIP_PINNED=1 skips it.
//   - LogsAndReceipts: every log of the contract since its deployment block has an event of the pinned ABI, its
//     transaction receipt is found, and every payment or order log decodes with the indexer's decoder.
func TestTestnetChainviewSmoke(t *testing.T) {
	if os.Getenv("NU54_TESTNET_SMOKE") != "1" {
		t.Skip("set NU54_TESTNET_SMOKE=1, P07_SMOKE_RPC and P07_SMOKE_PROFILES to read the test network")
	}
	endpoint, path := os.Getenv("P07_SMOKE_RPC"), os.Getenv("P07_SMOKE_PROFILES")
	if endpoint == "" || path == "" {
		t.Fatal("P07_SMOKE_RPC and P07_SMOKE_PROFILES are required")
	}
	profiles := loadSmokeProfiles(t, path)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	client, err := ethclient.DialContext(ctx, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	for _, profile := range profiles {
		t.Run(profile.Contract.Hex(), func(t *testing.T) {
			t.Run("Load", func(t *testing.T) {
				if err := profile.validate(); err != nil {
					t.Fatalf("profile does not load: %v", err)
				}
			})
			t.Run("PinnedStart", func(t *testing.T) {
				if os.Getenv("NU54_SMOKE_SKIP_PINNED") == "1" {
					t.Skip("NU54_SMOKE_SKIP_PINNED=1")
				}
				smokePinnedStart(ctx, t, client, endpoint, profile)
			})
			t.Run("LogsAndReceipts", func(t *testing.T) { smokeLogsAndReceipts(ctx, t, client, profile) })
		})
	}
}

func loadSmokeProfiles(t *testing.T, path string) []Profile {
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	// The same reading as chainviewReaders (cmd/indexer/chainview.go): unknown fields refused, one array only.
	decoder := json.NewDecoder(io.LimitReader(file, 1<<20))
	decoder.DisallowUnknownFields()
	var profiles []Profile
	if err := decoder.Decode(&profiles); err != nil {
		t.Fatalf("profiles do not load: %v", err)
	}
	if len(profiles) == 0 || len(profiles) > 32 || decoder.Decode(new(any)) != io.EOF {
		t.Fatal("expected 1 to 32 deployment profiles")
	}
	return profiles
}

func smokePinnedStart(ctx context.Context, t *testing.T, client *ethclient.Client, endpoint string, profile Profile) {
	header, err := client.HeaderByNumber(ctx, big.NewInt(profile.StartHeight))
	if err != nil {
		t.Fatal(err)
	}
	var reported struct {
		Hash common.Hash `json:"hash"`
	}
	if err := client.Client().CallContext(ctx, &reported, "eth_getBlockByNumber", hexutil.EncodeBig(header.Number), false); err != nil {
		t.Fatal(err)
	}
	if reported.Hash != profile.StartHash {
		t.Errorf("the node calls block %d %s, the profile pins %s", profile.StartHeight, reported.Hash.Hex(), profile.StartHash.Hex())
	}
	if computed := headerhash.Hash(header); computed != reported.Hash {
		t.Errorf("the node's hash of block %d is %s, the chain's hash rule gives %s from its header: the indexer compares "+
			"the computed hash, so it cannot pin this chain", profile.StartHeight, reported.Hash.Hex(), computed.Hex())
	}
	var code hexutil.Bytes
	if err := client.Client().CallContext(ctx, &code, "eth_getCode", profile.Contract, hexutil.EncodeBig(header.Number)); err != nil {
		t.Logf("the node has no state at the deployment block %d (%v): the start is anchored by the creation transaction "+
			"and the code at the finalized block", profile.StartHeight, err)
	}
	source, err := Dial(ctx, endpoint, profile)
	if err != nil {
		t.Fatalf("the indexer would not start this profile: %v", err)
	}
	defer source.Close()
	if _, err := source.VerifyAssetDecimals(ctx); err != nil {
		t.Fatalf("asset decimals at the deployment block: %v", err)
	}
}

func smokeLogsAndReceipts(ctx context.Context, t *testing.T, client *ethclient.Client, profile Profile) {
	decoder, err := NewDecoder(profile)
	if err != nil {
		t.Fatal(err)
	}
	final, err := client.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
	if err != nil || final.Number.Int64() < profile.StartHeight {
		t.Fatalf("finalized head before the deployment block %d: %v", profile.StartHeight, err)
	}
	// The deployment transaction's receipt: the lookup works even on a contract nobody has used yet.
	deployed, err := client.BlockByNumber(ctx, big.NewInt(profile.StartHeight))
	if err != nil {
		t.Fatalf("deployment block %d: %v", profile.StartHeight, err)
	}
	found := false
	for _, tx := range deployed.Transactions() {
		receipt, err := client.TransactionReceipt(ctx, tx.Hash())
		if err != nil {
			t.Fatalf("receipt of %s: %v", tx.Hash().Hex(), err)
		}
		found = found || receipt.ContractAddress == profile.Contract
	}
	if !found {
		t.Errorf("no receipt in block %d created %s", profile.StartHeight, profile.Contract.Hex())
	}
	logs := smokeLogs(ctx, t, client, profile.Contract, profile.StartHeight, final.Number.Int64())
	known := smokeEvents(t, profile.Version)
	matched, decoded := 0, 0
	for _, log := range logs {
		if len(log.Topics) == 0 {
			t.Errorf("log %s#%d has no topic", log.TxHash.Hex(), log.Index)
			continue
		}
		event, ok := known[log.Topics[0]]
		if !ok {
			t.Errorf("log %s#%d has an event the pinned ABI does not know: %s", log.TxHash.Hex(), log.Index, log.Topics[0].Hex())
			continue
		}
		receipt, err := client.TransactionReceipt(ctx, log.TxHash)
		if err != nil || receipt.BlockNumber.Uint64() != log.BlockNumber {
			t.Errorf("receipt of %s: %v", log.TxHash.Hex(), err)
			continue
		}
		if !decoder.matches(log) {
			continue
		}
		matched++
		if _, err := decoder.Decode(log, receipt.Status); err != nil {
			t.Errorf("%s in %s#%d does not decode: %v", event.Name, log.TxHash.Hex(), log.Index, err)
			continue
		}
		decoded++
	}
	t.Logf("version %d, blocks %d..%d: %d logs with receipts, %d payment/order logs, %d decoded",
		profile.Version, profile.StartHeight, final.Number.Int64(), len(logs), matched, decoded)
}

func smokeLogs(ctx context.Context, t *testing.T, client *ethclient.Client, contract common.Address, from, to int64) []types.Log {
	var out []types.Log
	for low := from; low <= to; low += 5000 {
		high := min(low+4999, to)
		logs, err := client.FilterLogs(ctx, ethereum.FilterQuery{FromBlock: big.NewInt(low), ToBlock: big.NewInt(high),
			Addresses: []common.Address{contract}})
		if err != nil {
			t.Fatalf("logs %d..%d: %v", low, high, err)
		}
		out = append(out, logs...)
	}
	return out
}

func smokeEvents(t *testing.T, version uint8) map[common.Hash]abi.Event {
	contract, err := v2.Settlementv2MetaData.GetAbi()
	if version == 3 {
		contract, err = escrow.OrderescrowMetaData.GetAbi()
	}
	if err != nil {
		t.Fatal(err)
	}
	known := map[common.Hash]abi.Event{}
	for _, event := range contract.Events {
		known[event.ID] = event
	}
	return known
}
