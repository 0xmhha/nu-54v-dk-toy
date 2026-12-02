// Package stablenetfixture replays, for tests, what a pinned start reads from the public StableNet testnet:
// the deployment block of OrderEscrow tUSDC (26466644) with its transactions and receipts, a finalized header,
// the contract code and the token units, and the node's refusal of the deployment block's state. The answers were
// captured read-only from https://api.test.stablenet.network/ (Gstable/v1.1.0-stable-71e3f820) on 2026-12-02.
//
// Only tests import it.
package stablenetfixture

import (
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

//go:embed testdata/order-escrow-tusdc-26466644.json
var raw []byte

// The pinned deployment the fixture belongs to
// (products/p06-stablenet-contracts/deployments/consumers/8283-v2/deployment-profiles.json).
var (
	ChainID     = uint64(8283)
	Contract    = common.HexToAddress("0x19470d31730d4e37026b83a699b668abec435acc")
	Asset       = common.HexToAddress("0x31a89de62bcd75b32f8294c71afb657eb574c35d")
	CodeHash    = common.HexToHash("0xf5f6c542518a9fd483bf19c2c08f149cf355f340b5ef1a45584380d239730fad")
	StartHeight = int64(26466644)
	StartHash   = common.HexToHash("0x4eedda7ca2dce5eafe2e6021313c8823c662ee238b2f70d33797481fe030cf21")
)

// Node answers JSON-RPC from the fixture. Tests change its fields to make the node lie or fail.
type Node struct {
	ChainID      string
	Start        map[string]any   // eth_getBlockByNumber/eth_getBlockByHash of the deployment block, full transactions
	Receipts     []map[string]any // eth_getBlockReceipts of the deployment block
	Final        map[string]any   // eth_getBlockByNumber("finalized")
	Code         string           // eth_getCode of the contract at the finalized block
	Decimals     string           // eth_call decimals() of the asset at the finalized block
	StateMissing map[string]any   // the node's error for state reads at the deployment block
	// Archive makes the node answer state reads at the deployment block with Code and Decimals.
	Archive bool
	// CodeError, when set, is the error message of eth_getCode at the deployment block.
	CodeError string

	mu    sync.Mutex
	calls []Call
}

// Call is one request the node answered.
type Call struct {
	Method string
	Block  common.Hash // the blockHash a state read named, if any
}

type fixture struct {
	ChainID      string           `json:"chainId"`
	Start        map[string]any   `json:"start"`
	Receipts     []map[string]any `json:"receipts"`
	Final        map[string]any   `json:"final"`
	Code         string           `json:"code"`
	Decimals     string           `json:"decimals"`
	StateMissing map[string]any   `json:"stateMissing"`
}

// New returns a pruned node with a fresh copy of the fixture.
func New() *Node {
	var f fixture
	if err := json.Unmarshal(raw, &f); err != nil {
		panic(err)
	}
	return &Node{ChainID: f.ChainID, Start: f.Start, Receipts: f.Receipts, Final: f.Final, Code: f.Code,
		Decimals: f.Decimals, StateMissing: f.StateMissing["error"].(map[string]any)}
}

// FinalHash is the hash the node reports for its finalized block.
func (n *Node) FinalHash() common.Hash { return common.HexToHash(n.Final["hash"].(string)) }

// Serve starts the node; the test closes it.
func (n *Node) Serve(t *testing.T) string {
	server := httptest.NewServer(http.HandlerFunc(n.handle))
	t.Cleanup(server.Close)
	return server.URL
}

// Calls returns the requests answered so far.
func (n *Node) Calls() []Call {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]Call(nil), n.calls...)
}

func (n *Node) handle(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var request struct {
		ID     json.RawMessage   `json:"id"`
		Method string            `json:"method"`
		Params []json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	result, failure := n.answer(request.Method, request.Params)
	reply := map[string]any{"jsonrpc": "2.0", "id": request.ID}
	if failure != nil {
		reply["error"] = failure
	} else {
		reply["result"] = result
	}
	w.Header().Set("content-type", "application/json")
	_ = json.NewEncoder(w).Encode(reply)
}

func (n *Node) answer(method string, params []json.RawMessage) (any, map[string]any) {
	block := blockHash(params)
	n.mu.Lock()
	n.calls = append(n.calls, Call{Method: method, Block: block})
	n.mu.Unlock()
	startHash := common.HexToHash(n.Start["hash"].(string))
	finalHash := common.HexToHash(n.Final["hash"].(string))
	stateAt := func(value string) (any, map[string]any) {
		switch {
		case block == finalHash, block == startHash && n.Archive:
			return value, nil
		case block == startHash:
			return nil, n.StateMissing
		}
		return nil, map[string]any{"code": -32000, "message": "header for hash not found"}
	}
	switch method {
	case "eth_chainId":
		return n.ChainID, nil
	case "eth_getBlockByNumber":
		var tag string
		_ = json.Unmarshal(params[0], &tag)
		if tag == "finalized" {
			return n.Final, nil
		}
		if strings.EqualFold(tag, n.Start["number"].(string)) {
			return n.Start, nil
		}
		return nil, nil
	case "eth_getBlockByHash":
		var hash common.Hash
		_ = json.Unmarshal(params[0], &hash)
		if hash == startHash {
			return n.Start, nil
		}
		return nil, nil
	case "eth_getBlockReceipts":
		if block == startHash {
			return n.Receipts, nil
		}
		return nil, nil
	case "eth_getCode":
		if n.CodeError != "" && block == startHash {
			return nil, map[string]any{"code": -32000, "message": n.CodeError}
		}
		return stateAt(n.Code)
	case "eth_call":
		return stateAt(n.Decimals)
	}
	return nil, map[string]any{"code": -32601, "message": "method " + method + " not served by the fixture"}
}

// blockHash finds the block a request names by hash: a block-hash object, or a bare hash as the first parameter.
func blockHash(params []json.RawMessage) common.Hash {
	for _, param := range params {
		var object struct {
			BlockHash *common.Hash `json:"blockHash"`
		}
		if json.Unmarshal(param, &object) == nil && object.BlockHash != nil {
			return *object.BlockHash
		}
		var text string
		if json.Unmarshal(param, &text) == nil && len(text) == 66 {
			return common.HexToHash(text)
		}
	}
	return common.Hash{}
}
