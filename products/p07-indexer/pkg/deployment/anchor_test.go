package deployment

import (
	"context"
	"errors"
	"testing"

	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/stablenetfixture"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

func anchor(t *testing.T, node *stablenetfixture.Node, startHash, codeHash common.Hash) (common.Hash, error) {
	t.Helper()
	client, err := ethclient.Dial(node.Serve(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return StateAnchor(context.Background(), client, stablenetfixture.ChainID, stablenetfixture.Contract,
		stablenetfixture.StartHeight, startHash, codeHash)
}

// The public StableNet node: the start block's hash is the node's (WBFT rule), its state is gone, so the creation
// in the start block and the code at the finalized block are checked instead.
func TestStateAnchorOnPrunedStableNetNode(t *testing.T) {
	node := stablenetfixture.New()
	got, err := anchor(t, node, stablenetfixture.StartHash, stablenetfixture.CodeHash)
	if err != nil {
		t.Fatal(err)
	}
	if got != node.FinalHash() {
		t.Fatalf("anchor %s, want the finalized block %s", got.Hex(), node.FinalHash().Hex())
	}
	reads := map[string]bool{}
	for _, call := range node.Calls() {
		reads[call.Method] = true
	}
	for _, method := range []string{"eth_getBlockByHash", "eth_getBlockReceipts"} {
		if !reads[method] {
			t.Errorf("the creation was not checked: no %s", method)
		}
	}
}

// An archive node keeps the start block's state: the code is read there and nothing else is needed.
func TestStateAnchorOnArchiveNode(t *testing.T) {
	node := stablenetfixture.New()
	node.Archive = true
	got, err := anchor(t, node, stablenetfixture.StartHash, stablenetfixture.CodeHash)
	if err != nil || got != stablenetfixture.StartHash {
		t.Fatalf("anchor %s (%v), want the start block", got.Hex(), err)
	}
	for _, call := range node.Calls() {
		if call.Method == "eth_getBlockReceipts" || call.Block == node.FinalHash() {
			t.Errorf("archive node: unexpected %s at %s", call.Method, call.Block.Hex())
		}
	}
}

func TestStateAnchorRefusesContradictions(t *testing.T) {
	other := common.HexToHash("0x01")
	cases := []struct {
		name     string
		change   func(*stablenetfixture.Node)
		start    common.Hash
		code     common.Hash
		identity bool // the error must be ErrIdentity
	}{
		{name: "another pinned start hash", start: other, identity: true},
		{name: "another pinned code hash", code: other, identity: true},
		{name: "another pinned code hash, archive node", code: other, identity: true,
			change: func(n *stablenetfixture.Node) { n.Archive = true }},
		{name: "header with another state root", identity: true,
			change: func(n *stablenetfixture.Node) { n.Start["stateRoot"] = other.Hex() }},
		{name: "header with another committed field in the extra-data", identity: true,
			change: func(n *stablenetfixture.Node) { n.Start["extraData"] = flipLast(n.Start["extraData"].(string)) }},
		{name: "creation transaction failed",
			change: func(n *stablenetfixture.Node) { n.Receipts[0]["status"] = "0x0"; n.Receipts[0]["logs"] = []any{} }},
		{name: "creation transaction replaced",
			change: func(n *stablenetfixture.Node) {
				n.Start["transactions"].([]any)[0].(map[string]any)["nonce"] = "0x5"
			}},
		{name: "no transactions",
			change: func(n *stablenetfixture.Node) { n.Start["transactions"] = []any{}; n.Receipts = nil }},
		{name: "no code at the finalized block", identity: true,
			change: func(n *stablenetfixture.Node) { n.Code = "0x" }},
		{name: "other code at the finalized block", identity: true,
			change: func(n *stablenetfixture.Node) { n.Code = "0x6000" }},
		{name: "finalized block before the start block",
			change: func(n *stablenetfixture.Node) { n.Final["number"] = "0x193d953" }},
		{name: "a node error that is not missing state does not switch to the finalized block",
			change: func(n *stablenetfixture.Node) { n.CodeError = "rate limited" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			node := stablenetfixture.New()
			if c.change != nil {
				c.change(node)
			}
			start, code := stablenetfixture.StartHash, stablenetfixture.CodeHash
			if c.start != (common.Hash{}) {
				start = c.start
			}
			if c.code != (common.Hash{}) {
				code = c.code
			}
			got, err := anchor(t, node, start, code)
			if err == nil {
				t.Fatalf("accepted, anchor %s", got.Hex())
			}
			if c.identity && !errors.Is(err, ErrIdentity) {
				t.Fatalf("error %v, want ErrIdentity", err)
			}
		})
	}
}

func flipLast(hex string) string {
	last := hex[len(hex)-1]
	if last == '0' {
		return hex[:len(hex)-1] + "1"
	}
	return hex[:len(hex)-1] + "0"
}

func TestStateUnavailable(t *testing.T) {
	refusals := []string{
		// The public StableNet node, 2026-12-02.
		"missing trie node 7e0bb4e806a335acb9b2cc17023f717409f5e376f6a686434ac5079700ab2114 (path ) state 0x7e0bb4e806a335acb9b2cc17023f717409f5e376f6a686434ac5079700ab2114 is not available, not found",
		"historical state 0xabc is not available",
		"Missing Trie Node abc",
	}
	for _, text := range refusals {
		if !StateUnavailable(errors.New(text)) {
			t.Errorf("not recognised: %q", text)
		}
	}
	for _, err := range []error{nil, errors.New("rate limited"), errors.New("header not found"), context.DeadlineExceeded} {
		if StateUnavailable(err) {
			t.Errorf("recognised: %v", err)
		}
	}
}
