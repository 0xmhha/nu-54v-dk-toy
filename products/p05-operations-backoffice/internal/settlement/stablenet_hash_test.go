package settlement

import (
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
)

// stablenetHeaders serves eth_getBlockByNumber from headers of the public StableNet testnet (captured read-only,
// packages/protocol/go/headerhash/testdata): 26466720 as the finalized block, 26466644 by its number.
func stablenetHeaders(t *testing.T) (*ethclient.Client, common.Hash) {
	t.Helper()
	read := func(number string) json.RawMessage {
		raw, err := os.ReadFile("../../../../packages/protocol/go/headerhash/testdata/stablenet-8283-" + number + ".json")
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	final, block := read("26466720"), read("26466644")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage   `json:"id"`
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		var tag string
		if len(request.Params) > 0 {
			_ = json.Unmarshal(request.Params[0], &tag)
		}
		result := json.RawMessage("null")
		switch {
		case request.Method == "eth_getBlockByNumber" && tag == "finalized":
			result = final
		case request.Method == "eth_getBlockByNumber" && tag == "0x193d954":
			result = block
		}
		w.Header().Set("content-type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result})
	}))
	t.Cleanup(server.Close)
	client, err := ethclient.Dial(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	var reported struct {
		Hash common.Hash `json:"hash"`
	}
	if err := json.Unmarshal(block, &reported); err != nil {
		t.Fatal(err)
	}
	return client, reported.Hash
}

// A receipt's block hash is the node's hash; on StableNet that is the WBFT hash, not go-ethereum's.
func TestFinalReceiptOnStableNetBlock(t *testing.T) {
	client, nodeHash := stablenetHeaders(t)
	chain := LiveChain{client}
	receipt := &types.Receipt{BlockNumber: big.NewInt(26466644), BlockHash: nodeHash}
	if final, err := chain.finalReceipt(context.Background(), receipt); err != nil || !final {
		t.Fatalf("receipt in block %s not final (%v)", nodeHash.Hex(), err)
	}
	header, err := client.HeaderByNumber(context.Background(), big.NewInt(26466644))
	if err != nil {
		t.Fatal(err)
	}
	receipt.BlockHash = header.Hash() // go-ethereum's rule
	if final, _ := chain.finalReceipt(context.Background(), receipt); final {
		t.Fatal("a receipt naming go-ethereum's hash of the block was accepted")
	}
}
