package chainview

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/stablenetfixture"
	"github.com/ethereum/go-ethereum/common"
)

// The OrderEscrow tUSDC profile as scripts/testnet_consumer_config.py wrote it
// (products/p06-stablenet-contracts/deployments/consumers/8283-v2/deployment-profiles.json).
const stablenetProfile = `{
  "streamId": "6273dba7-16c0-52b3-8acc-33100f160262",
  "generationId": "790361d9-239f-50aa-ba81-3c702938e68e",
  "version": 3,
  "chainId": 8283,
  "contract": "0x19470d31730d4e37026b83a699b668abec435acc",
  "asset": "0x31a89de62bcd75b32f8294c71afb657eb574c35d",
  "assetDecimals": 6,
  "abiSha256": "59373002ebf06dcdaa3ab586f32b818d6025cd9d026871ec476824769b2f144b",
  "manifestSha256": "9bfebfff73d161d85966a1b91f4a6b9d2f3468692822f77065e11936a941d2ae",
  "codeHash": "0xf5f6c542518a9fd483bf19c2c08f149cf355f340b5ef1a45584380d239730fad",
  "startHeight": 26466644,
  "startHash": "0x4eedda7ca2dce5eafe2e6021313c8823c662ee238b2f70d33797481fe030cf21"
}`

func stablenetStart(t *testing.T, node *stablenetfixture.Node, change func(*Profile)) (*RPCSource, error) {
	t.Helper()
	var profile Profile
	if err := json.Unmarshal([]byte(stablenetProfile), &profile); err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(&profile)
	}
	source, err := Dial(context.Background(), node.Serve(t), profile)
	if err == nil {
		t.Cleanup(source.Close)
	}
	return source, err
}

// The pinned start on the public StableNet node: the node's block hash (WBFT rule) matches the pin, and the
// deployment block's state, which the node no longer keeps, is replaced by the creation in that block and the
// code and token units at the finalized block.
func TestPinnedStartOnStableNetNode(t *testing.T) {
	for _, archive := range []bool{false, true} {
		node := stablenetfixture.New()
		node.Archive = archive
		source, err := stablenetStart(t, node, nil)
		if err != nil {
			t.Fatalf("archive %v: %v", archive, err)
		}
		start, err := source.Header(context.Background(), stablenetfixture.StartHeight)
		if err != nil || start.Hash != stablenetfixture.StartHash {
			t.Fatalf("archive %v: start header %s (%v)", archive, start.Hash.Hex(), err)
		}
		// The block is read again by that hash and its receipts are checked against it.
		if _, err := source.Block(context.Background(), start); err != nil {
			t.Fatalf("archive %v: start block: %v", archive, err)
		}
		units, err := source.VerifyAssetDecimals(context.Background())
		if err != nil || units == nil || *units != 6 {
			t.Fatalf("archive %v: asset units %v (%v)", archive, units, err)
		}
		want := node.FinalHash()
		if archive {
			want = stablenetfixture.StartHash
		}
		var read common.Hash
		for _, call := range node.Calls() {
			if call.Method == "eth_call" {
				read = call.Block
			}
		}
		if read != want {
			t.Errorf("archive %v: units read at %s, want %s", archive, read.Hex(), want.Hex())
		}
	}
}

func TestPinnedStartOnStableNetNodeRefusesContradictions(t *testing.T) {
	cases := map[string]struct {
		node    func(*stablenetfixture.Node)
		profile func(*Profile)
	}{
		"another start hash": {profile: func(p *Profile) { p.StartHash = common.HexToHash("0x01") }},
		"another code hash":  {profile: func(p *Profile) { p.CodeHash = common.HexToHash("0x01") }},
		"another contract":   {profile: func(p *Profile) { p.Contract = common.HexToAddress("0x01") }},
		"other code now":     {node: func(n *stablenetfixture.Node) { n.Code = "0x6000" }},
		"another chain":      {node: func(n *stablenetfixture.Node) { n.ChainID = "0x1" }},
	}
	for name, c := range cases {
		node := stablenetfixture.New()
		if c.node != nil {
			c.node(node)
		}
		if _, err := stablenetStart(t, node, c.profile); err == nil {
			t.Errorf("%s: started", name)
		} else if name != "another contract" && !errors.Is(err, ErrDeploymentIdentity) {
			t.Errorf("%s: %v, want ErrDeploymentIdentity", name, err)
		}
	}
}
