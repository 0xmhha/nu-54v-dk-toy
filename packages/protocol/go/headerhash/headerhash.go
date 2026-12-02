// Package headerhash computes a block hash the way the chain's own node computes it.
//
// go-ethereum's types.Header.Hash is keccak256(rlp(header)). StableNet (go-stablenet, WBFT consensus) hashes a
// filtered copy instead: when the header's difficulty is 1 (WBFTDefaultDifficulty) and its extra-data decodes as
// a WBFTExtra, the round is set to 0 and the prepared and committed seals are removed before hashing, so the
// hash does not change when validators add their commit signatures after the block is proposed
// (go-stablenet v1.1.0 core/types/block.go Header.Hash and core/types/istanbul.go WBFTFilteredHeaderWithRound).
// Every other header field, the proposer's randao reveal, the previous block's seals, the gas tip and the epoch
// information stay in the hash.
//
// Hash follows the same rule, so a header that a node returns hashes to the hash the node reports, and
// a header that does not follow the rule (Ethereum, Base, Anvil) hashes as go-ethereum does.
package headerhash

import (
	"io"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rlp"
)

// wbftDifficulty marks a header sealed by the WBFT engine (go-stablenet types.WBFTDefaultDifficulty).
var wbftDifficulty = big.NewInt(1)

// Hash returns the hash the chain's node reports for the header.
func Hash(h *types.Header) common.Hash {
	if h != nil && h.Difficulty != nil && h.Difficulty.Cmp(wbftDifficulty) == 0 {
		if extra, ok := filteredExtra(h.Extra); ok {
			filtered := types.CopyHeader(h)
			filtered.Extra = extra
			return filtered.Hash()
		}
	}
	return h.Hash()
}

// IsWBFT reports whether Hash uses the StableNet rule for the header.
func IsWBFT(h *types.Header) bool {
	if h == nil || h.Difficulty == nil || h.Difficulty.Cmp(wbftDifficulty) != 0 {
		return false
	}
	_, ok := filteredExtra(h.Extra)
	return ok
}

// filteredExtra decodes the extra-data as go-stablenet's WBFTExtra and encodes it again with round 0 and
// without the prepared and committed seals. Like go-stablenet it decodes strictly (exactly ten list items,
// canonical integers) and re-encodes the decoded values rather than splicing raw bytes.
func filteredExtra(raw []byte) ([]byte, bool) {
	var extra wbftExtra
	if err := rlp.DecodeBytes(raw, &extra); err != nil {
		return nil, false
	}
	extra.Round, extra.PreparedSeal, extra.CommittedSeal = 0, nil, nil
	out, err := rlp.EncodeToBytes(&extra)
	return out, err == nil
}

// The types below copy go-stablenet's WBFTExtra, WBFTAggregatedSeal, EpochInfo and Candidate field for field and
// in the same order, with the same nil handling, so that decoding and encoding again gives the same bytes.

type aggregatedSeal struct {
	Sealers   []byte
	Signature []byte
}

type candidate struct {
	Addr      common.Address
	Diligence uint64
}

type epochInfo struct {
	Candidates    []*candidate
	Validators    []uint32
	BLSPublicKeys [][]byte
}

type wbftExtra struct {
	VanityData        []byte
	RandaoReveal      []byte
	PrevRound         uint32
	PrevPreparedSeal  *aggregatedSeal
	PrevCommittedSeal *aggregatedSeal
	Round             uint32
	PreparedSeal      *aggregatedSeal
	CommittedSeal     *aggregatedSeal
	GasTip            *big.Int
	EpochInfo         *epochInfo
}

func (e *wbftExtra) EncodeRLP(w io.Writer) error {
	return rlp.Encode(w, []any{e.VanityData, e.RandaoReveal, e.PrevRound, e.PrevPreparedSeal, e.PrevCommittedSeal,
		e.Round, e.PreparedSeal, e.CommittedSeal, e.GasTip, e.EpochInfo})
}

func (e *wbftExtra) DecodeRLP(s *rlp.Stream) error {
	var value struct {
		VanityData        []byte
		RandaoReveal      []byte
		PrevRound         uint32
		PrevPreparedSeal  *aggregatedSeal `rlp:"nil"`
		PrevCommittedSeal *aggregatedSeal `rlp:"nil"`
		Round             uint32
		PreparedSeal      *aggregatedSeal `rlp:"nil"`
		CommittedSeal     *aggregatedSeal `rlp:"nil"`
		GasTip            *big.Int        `rlp:"nil"`
		EpochInfo         *epochInfo      `rlp:"nil"`
	}
	if err := s.Decode(&value); err != nil {
		return err
	}
	*e = wbftExtra(value)
	return nil
}
