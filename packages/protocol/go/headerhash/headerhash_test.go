package headerhash

import (
	"bytes"
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// The fixtures are eth_getBlockByNumber(n, false) answers of the public StableNet testnet (chain 8283, node
// Gstable/v1.1.0-stable-71e3f820), captured read-only on 2026-12-02:
//   - 26466388: an empty block
//   - 26466610, 26466644, 26466649: the deployment blocks of SettlementV2, OrderEscrow tUSDC and OrderEscrow tKRW
//     (products/p06-stablenet-contracts/deployments/consumers/8283-v2/deployment-profiles.json)
//   - 26466720: the last block of an epoch, whose extra-data carries the next epoch's validators
var fixtures = []uint64{26466388, 26466610, 26466644, 26466649, 26466720}

type fixture struct {
	header   *types.Header
	reported common.Hash
}

func load(t *testing.T, number uint64) fixture {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "stablenet-8283-"+new(big.Int).SetUint64(number).String()+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var reported struct {
		Hash common.Hash `json:"hash"`
	}
	header := new(types.Header)
	if err := json.Unmarshal(raw, header); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &reported); err != nil {
		t.Fatal(err)
	}
	if header.Number.Uint64() != number {
		t.Fatalf("fixture %d holds block %d", number, header.Number)
	}
	return fixture{header: header, reported: reported.Hash}
}

func decodeExtra(t *testing.T, h *types.Header) wbftExtra {
	t.Helper()
	var extra wbftExtra
	if err := rlp.DecodeBytes(h.Extra, &extra); err != nil {
		t.Fatal(err)
	}
	return extra
}

func withExtra(t *testing.T, h *types.Header, extra wbftExtra) *types.Header {
	t.Helper()
	raw, err := rlp.EncodeToBytes(&extra)
	if err != nil {
		t.Fatal(err)
	}
	out := types.CopyHeader(h)
	out.Extra = raw
	return out
}

func TestStableNetHeadersHashAsTheNodeReports(t *testing.T) {
	for _, number := range fixtures {
		f := load(t, number)
		if !IsWBFT(f.header) {
			t.Errorf("block %d: not recognised as a WBFT header", number)
		}
		if got := Hash(f.header); got != f.reported {
			t.Errorf("block %d: computed %s, node reports %s", number, got.Hex(), f.reported.Hex())
		}
		// The reason this package exists: go-ethereum's own rule gives another hash for every StableNet block.
		if f.header.Hash() == f.reported {
			t.Errorf("block %d: go-ethereum's hash already matches; the fixture does not show the difference", number)
		}
	}
}

func TestExtraRoundTripsByteForByte(t *testing.T) {
	for _, number := range fixtures {
		f := load(t, number)
		again, err := rlp.EncodeToBytes(ptr(decodeExtra(t, f.header)))
		if err != nil || !bytes.Equal(again, f.header.Extra) {
			t.Errorf("block %d: extra-data does not encode back to the same bytes (%v)", number, err)
		}
	}
	if decodeExtra(t, load(t, 26466720).header).EpochInfo == nil {
		t.Error("the epoch fixture carries no epoch information")
	}
}

func ptr(e wbftExtra) *wbftExtra { return &e }

// Round and the prepared and committed seals are left out of the hash, as go-stablenet leaves them out.
func TestSealsAndRoundDoNotChangeTheHash(t *testing.T) {
	f := load(t, 26466644)
	extra := decodeExtra(t, f.header)
	if extra.CommittedSeal == nil || extra.PreparedSeal == nil {
		t.Fatal("the fixture has no seals to change")
	}
	cases := map[string]func(*wbftExtra){
		"round":             func(e *wbftExtra) { e.Round = 3 },
		"no committed seal": func(e *wbftExtra) { e.CommittedSeal = nil },
		"no prepared seal":  func(e *wbftExtra) { e.PreparedSeal = nil },
		"other committed signature": func(e *wbftExtra) {
			e.CommittedSeal = &aggregatedSeal{Sealers: []byte{0x0f}, Signature: bytes.Repeat([]byte{7}, 96)}
		},
	}
	for name, change := range cases {
		changed := extra
		change(&changed)
		if got := Hash(withExtra(t, f.header, changed)); got != f.reported {
			t.Errorf("%s: hash changed to %s", name, got.Hex())
		}
	}
}

// Everything else the node commits to changes the hash.
func TestCommittedFieldsChangeTheHash(t *testing.T) {
	f := load(t, 26466720)
	extra := decodeExtra(t, f.header)
	flip := func(b []byte) []byte { out := bytes.Clone(b); out[len(out)-1] ^= 1; return out }
	extraCases := map[string]func(*wbftExtra){
		"vanity":         func(e *wbftExtra) { e.VanityData = flip(e.VanityData) },
		"randao reveal":  func(e *wbftExtra) { e.RandaoReveal = flip(e.RandaoReveal) },
		"previous round": func(e *wbftExtra) { e.PrevRound++ },
		"previous committed seal": func(e *wbftExtra) {
			e.PrevCommittedSeal = &aggregatedSeal{Sealers: e.PrevCommittedSeal.Sealers, Signature: flip(e.PrevCommittedSeal.Signature)}
		},
		"previous prepared seal": func(e *wbftExtra) { e.PrevPreparedSeal = nil },
		"gas tip":                func(e *wbftExtra) { e.GasTip = new(big.Int).Add(e.GasTip, big.NewInt(1)) },
		"epoch validators": func(e *wbftExtra) {
			info := *e.EpochInfo
			info.Validators = info.Validators[1:]
			e.EpochInfo = &info
		},
	}
	for name, change := range extraCases {
		changed := extra
		change(&changed)
		if got := Hash(withExtra(t, f.header, changed)); got == f.reported {
			t.Errorf("extra %s: hash did not change", name)
		}
	}
	headerCases := map[string]func(*types.Header){
		"parent":       func(h *types.Header) { h.ParentHash[0] ^= 1 },
		"state root":   func(h *types.Header) { h.Root[0] ^= 1 },
		"transactions": func(h *types.Header) { h.TxHash[0] ^= 1 },
		"receipts":     func(h *types.Header) { h.ReceiptHash[0] ^= 1 },
		"number":       func(h *types.Header) { h.Number = new(big.Int).Add(h.Number, big.NewInt(1)) },
		"time":         func(h *types.Header) { h.Time++ },
		"coinbase":     func(h *types.Header) { h.Coinbase[0] ^= 1 },
		"base fee":     func(h *types.Header) { h.BaseFee = new(big.Int).Add(h.BaseFee, big.NewInt(1)) },
	}
	for name, change := range headerCases {
		changed := types.CopyHeader(f.header)
		change(changed)
		if got := Hash(changed); got == f.reported {
			t.Errorf("header %s: hash did not change", name)
		}
	}
}

// Headers outside the rule hash as go-ethereum hashes them.
func TestOtherHeadersUseGoEthereumHash(t *testing.T) {
	f := load(t, 26466644)
	cases := map[string]func(*types.Header){
		"difficulty 0 (proof of stake, Anvil)": func(h *types.Header) { h.Difficulty = big.NewInt(0) },
		"difficulty 2":                         func(h *types.Header) { h.Difficulty = big.NewInt(2) },
		"extra that is not RLP (Clique)":       func(h *types.Header) { h.Extra = bytes.Repeat([]byte{0xab}, 97) },
		"extra with an eleventh item": func(h *types.Header) {
			var items []rlp.RawValue
			if err := rlp.DecodeBytes(h.Extra, &items); err != nil {
				t.Fatal(err)
			}
			h.Extra, _ = rlp.EncodeToBytes(append(items, rlp.EmptyString))
		},
		"extra with trailing bytes": func(h *types.Header) { h.Extra = append(bytes.Clone(h.Extra), 0x80) },
		"empty extra":               func(h *types.Header) { h.Extra = nil },
	}
	for name, change := range cases {
		changed := types.CopyHeader(f.header)
		change(changed)
		if IsWBFT(changed) {
			t.Errorf("%s: recognised as WBFT", name)
		}
		if Hash(changed) != changed.Hash() {
			t.Errorf("%s: not hashed as go-ethereum hashes it", name)
		}
	}
}
