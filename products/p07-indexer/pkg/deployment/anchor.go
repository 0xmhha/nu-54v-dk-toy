package deployment

import (
	"context"
	"errors"
	"math/big"
	"strings"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/headerhash"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/pkg/finality"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
)

// ErrIdentity is returned when the chain contradicts the pinned deployment.
var ErrIdentity = errors.New("chain contradicts the pinned deployment")

// StateUnavailable reports whether a node refused a state read because it no longer keeps the state of that
// block (a pruned, non-archive node). go-ethereum answers "missing trie node …" (hash scheme) or
// "historical state … is not available" (path scheme); the public StableNet node answers both in one message.
func StateUnavailable(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "missing trie node") || strings.Contains(text, "historical state") ||
		strings.Contains(text, "state not available") || strings.Contains(text, "is not available")
}

// PinnedHeader reads the header at height and checks that its hash, computed by the chain's own rule
// (headerhash), is the pinned hash.
func PinnedHeader(ctx context.Context, client *ethclient.Client, height int64, hash common.Hash) (*types.Header, error) {
	header, err := client.HeaderByNumber(ctx, big.NewInt(height))
	if err != nil {
		return nil, err
	}
	if header == nil || header.Number == nil || header.Number.Cmp(big.NewInt(height)) != 0 || headerhash.Hash(header) != hash {
		return nil, ErrIdentity
	}
	return header, nil
}

// StateAnchor returns the block hash at which a deployment's state (code, token units, constructor arguments)
// is read, after checking that the pinned start block is canonical and the contract has the pinned code there.
//
// With a node that keeps the start block's state (an archive node) the anchor is the start block itself: its
// code is read there, as before.
//
// A pruned node refuses that read (StateUnavailable). Then the start block is kept as the anchor of the
// deployment by proving that a successful contract-creation transaction in it created the contract (sender and
// nonce give the address; the block's transaction and receipt roots bind the transaction and its status), and
// the state is read at the current finalized block instead, whose code must have the pinned hash. Runtime code
// set by a creation cannot change afterwards unless the contract self-destructs and is created again at the same
// address, which EIP-6780 rules out (StableNet applies it: go-stablenet v1.1.0 core/vm/jump_table.go,
// newAnzeonInstructionSet), so the code at the finalized block is the code the creation set. State that the
// contract or token can change later is read at the finalized block too, not at the start block.
func StateAnchor(ctx context.Context, client *ethclient.Client, chainID uint64, contract common.Address,
	startHeight int64, startHash, codeHash common.Hash) (common.Hash, error) {
	start, err := PinnedHeader(ctx, client, startHeight, startHash)
	if err != nil {
		return common.Hash{}, err
	}
	code, err := client.CodeAtHash(ctx, contract, startHash)
	if err == nil {
		if len(code) == 0 || crypto.Keccak256Hash(code) != codeHash {
			return common.Hash{}, ErrIdentity
		}
		return startHash, nil
	}
	if !StateUnavailable(err) {
		return common.Hash{}, err
	}
	if err := CreatedIn(ctx, client, chainID, start, contract); err != nil {
		return common.Hash{}, err
	}
	final, err := FinalizedHeader(ctx, client)
	if err != nil {
		return common.Hash{}, err
	}
	if final.Number.Cmp(start.Number) < 0 {
		return common.Hash{}, errors.New("finalized block is before the pinned start block")
	}
	anchor := headerhash.Hash(final)
	code, err = client.CodeAtHash(ctx, contract, anchor)
	if err != nil {
		return common.Hash{}, err
	}
	if len(code) == 0 || crypto.Keccak256Hash(code) != codeHash {
		return common.Hash{}, ErrIdentity
	}
	return anchor, nil
}

// FinalizedHeader reads the finalized header.
func FinalizedHeader(ctx context.Context, client *ethclient.Client) (*types.Header, error) {
	final, err := client.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
	if err != nil {
		return nil, err
	}
	if final == nil || final.Number == nil || final.Number.Sign() < 0 {
		return nil, errors.New("invalid finalized header")
	}
	return final, nil
}

// CreatedIn checks that a successful transaction of the block with the given header created contract directly
// (a creation transaction whose sender and nonce give the address). A contract created by another contract
// (a factory) is not recognised and fails closed.
func CreatedIn(ctx context.Context, client *ethclient.Client, chainID uint64, header *types.Header, contract common.Address) error {
	hash := headerhash.Hash(header)
	block, err := client.BlockByHash(ctx, hash)
	if err != nil {
		return err
	}
	if headerhash.Hash(block.Header()) != hash {
		return ErrIdentity
	}
	// Checks the transaction and receipt roots against the header, so status and order are the block's own.
	receipts, err := finality.BlockReceipts(ctx, client, block)
	if err != nil {
		return err
	}
	signer := types.LatestSignerForChainID(new(big.Int).SetUint64(chainID))
	for index, tx := range block.Transactions() {
		if tx.To() != nil || receipts[index].Status != types.ReceiptStatusSuccessful {
			continue
		}
		sender, err := types.Sender(signer, tx)
		if err == nil && crypto.CreateAddress(sender, tx.Nonce()) == contract {
			return nil
		}
	}
	return errors.New("no transaction of the pinned start block created the contract")
}
