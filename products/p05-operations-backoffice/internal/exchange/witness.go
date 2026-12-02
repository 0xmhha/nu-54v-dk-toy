package exchange

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/charge"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
)

var (
	ErrReceiptNotFinal = errors.New("exchange: source receipt not finalized or safe")
	ErrReceiptMismatch = errors.New("exchange: on-chain receipt does not match expected swap")

	// Event topic0 signatures matching ChargeDeposit.sol, WonPool.sol, and WonReturnVault.sol.
	topicDeposited = crypto.Keccak256Hash([]byte("Deposited(bytes32,address,address,uint256,uint256,uint256,uint8,uint64,uint64,bytes32)"))
	topicPaid      = crypto.Keccak256Hash([]byte("Paid(bytes32,address,address,uint256,uint256,uint256,bool,uint256,address,bytes32)"))
	topicRedeemIn  = crypto.Keccak256Hash([]byte("RedeemInitiated(bytes32,bytes32,address,address,uint256,uint256,uint256,uint64)"))
)

// FinalizedEvidence is independently observed from the source chain before Witness signs.
type FinalizedEvidence struct {
	TxHash      common.Hash
	BlockHash   common.Hash
	BlockNumber uint64
	Finalized   bool
	Safe        bool
}

// ChainVerifier independently inspects source/destination chain receipts and finality headers.
type ChainVerifier interface {
	VerifyDepositReceipt(ctx context.Context, depositID, txHash common.Hash, payer, board common.Address, usdcAmt *big.Int, allowSafe bool) (FinalizedEvidence, error)
	VerifyWonPaidReceipt(ctx context.Context, depositID, txHash common.Hash, board common.Address, wonAmt *big.Int) (FinalizedEvidence, error)
	VerifyRedeemInitiatedReceipt(ctx context.Context, redeemID, txHash common.Hash, board, beneficiary common.Address, wonAmt, usdcAmt *big.Int) (FinalizedEvidence, error)
}

// ForwardConfirmation is signed by K_EXCH_WITNESS for WonPool.pay().
type ForwardConfirmation struct {
	Fast            bool
	SourceBlockHash common.Hash
	Until           *big.Int
	Signature       []byte
}

// PaidAttestation is signed by K_EXCH_WITNESS for ChargeDeposit.complete().
type PaidAttestation struct {
	WonBlockHash common.Hash
	Round        *big.Int
	Until        *big.Int
	Signature    []byte
}

// ReverseAttestation is signed by K_EXCH_WITNESS for WonRedeem.redeem().
type ReverseAttestation struct {
	Attestation charge.WitnessAttestation
	Signature   []byte
}

// Witness holds ONLY K_EXCH_WITNESS and independently verifies on-chain finality before attesting.
type Witness struct {
	key            *ecdsa.PrivateKey
	address        common.Address
	deployment     DeploymentConfig
	verifier       ChainVerifier
	attestationTTL time.Duration
	clock          func() time.Time
}

// NewWitness constructs an isolated independent Witness signer.
func NewWitness(
	witnessKey *ecdsa.PrivateKey,
	deployment DeploymentConfig,
	verifier ChainVerifier,
	clock func() time.Time,
) (*Witness, error) {
	if witnessKey == nil || verifier == nil {
		return nil, ErrInvalidExchangeInput
	}
	if clock == nil {
		clock = time.Now
	}
	return &Witness{
		key:            witnessKey,
		address:        crypto.PubkeyToAddress(witnessKey.PublicKey),
		deployment:     deployment,
		verifier:       verifier,
		attestationTTL: 30 * time.Minute,
		clock:          clock,
	}, nil
}

// Address returns the witness signer address.
func (w *Witness) Address() common.Address { return w.address }

// AttestForwardDeposit verifies the Sepolia ChargeDeposit Deposited receipt and signs ConfirmationDigest.
func (w *Witness) AttestForwardDeposit(ctx context.Context, q charge.Quote, depositID, txHash common.Hash, fast bool) (*ForwardConfirmation, error) {
	ev, err := w.verifier.VerifyDepositReceipt(ctx, depositID, txHash, q.Payer, q.Board, q.USDCAmount, fast)
	if err != nil {
		return nil, err
	}
	if fast && !ev.Safe && !ev.Finalized {
		return nil, ErrReceiptNotFinal
	}
	if !fast && !ev.Finalized {
		return nil, ErrReceiptNotFinal
	}
	until := big.NewInt(w.clock().UTC().Add(w.attestationTTL).Unix())
	poolDomain, err := charge.Domain(new(big.Int).SetUint64(w.deployment.WonChainID), w.deployment.WonPoolAddr)
	if err != nil {
		return nil, err
	}
	digest, err := charge.ConfirmationDigest(poolDomain, depositID, ev.BlockHash, fast, until)
	if err != nil {
		return nil, err
	}
	sig, err := charge.SignDigest(w.key, digest)
	if err != nil {
		return nil, err
	}
	return &ForwardConfirmation{
		Fast:            fast,
		SourceBlockHash: ev.BlockHash,
		Until:           until,
		Signature:       sig,
	}, nil
}

// AttestForwardPaid verifies the StableNet WonPool Paid receipt and signs PaidDigest for ChargeDeposit.complete.
func (w *Witness) AttestForwardPaid(ctx context.Context, q charge.Quote, depositID, wonTxHash common.Hash, round uint64) (*PaidAttestation, error) {
	ev, err := w.verifier.VerifyWonPaidReceipt(ctx, depositID, wonTxHash, q.Board, q.WonAmount)
	if err != nil {
		return nil, err
	}
	if !ev.Finalized {
		return nil, ErrReceiptNotFinal
	}
	until := big.NewInt(w.clock().UTC().Add(w.attestationTTL).Unix())
	sepDomain, err := charge.Domain(new(big.Int).SetUint64(w.deployment.SourceChainID), w.deployment.ChargeDepositAddr)
	if err != nil {
		return nil, err
	}
	roundBig := new(big.Int).SetUint64(round)
	digest, err := charge.PaidDigest(sepDomain, depositID, ev.BlockHash, roundBig, until)
	if err != nil {
		return nil, err
	}
	sig, err := charge.SignDigest(w.key, digest)
	if err != nil {
		return nil, err
	}
	return &PaidAttestation{
		WonBlockHash: ev.BlockHash,
		Round:        roundBig,
		Until:        until,
		Signature:    sig,
	}, nil
}

// AttestReverseRedeem verifies the finalized StableNet WonReturnVault RedeemInitiated receipt and signs WitnessAttestation.
func (w *Witness) AttestReverseRedeem(ctx context.Context, rq charge.RedeemOrderQuote, redeemID, txHash8283 common.Hash) (*ReverseAttestation, error) {
	ev, err := w.verifier.VerifyRedeemInitiatedReceipt(ctx, redeemID, txHash8283, rq.Board, rq.Beneficiary, rq.WonAmount, rq.USDCAmount)
	if err != nil {
		return nil, err
	}
	if !ev.Finalized || ev.BlockNumber == 0 {
		return nil, ErrReceiptNotFinal
	}
	att := charge.WitnessAttestation{
		RedeemID:          redeemID,
		SourceChainID:     new(big.Int).SetUint64(w.deployment.WonChainID),
		VaultContract:     w.deployment.ReturnVaultAddr,
		SourceBlockHash:   ev.BlockHash,
		SourceBlockNumber: ev.BlockNumber,
		ValidUntil:        uint64(w.clock().UTC().Add(w.attestationTTL).Unix()),
	}
	redeemDomain, err := charge.RedeemDomain(new(big.Int).SetUint64(w.deployment.SourceChainID), w.deployment.WonRedeemAddr)
	if err != nil {
		return nil, err
	}
	digest, err := charge.WitnessDigest(redeemDomain, att)
	if err != nil {
		return nil, err
	}
	sig, err := charge.SignDigest(w.key, digest)
	if err != nil {
		return nil, err
	}
	return &ReverseAttestation{
		Attestation: att,
		Signature:   sig,
	}, nil
}

// RPCChainVerifier performs real EVM JSON-RPC receipt, log-topic, and finalized/safe block verification.
type RPCChainVerifier struct {
	Sepolia    *ethclient.Client
	StableNet  *ethclient.Client
	Deployment DeploymentConfig
}

func verifyLogAndFinality(ctx context.Context, client *ethclient.Client, txHash common.Hash, contract common.Address, topic0, topic1 common.Hash, allowSafe bool) (FinalizedEvidence, *types.Log, error) {
	if client == nil {
		return FinalizedEvidence{}, nil, ErrReceiptMismatch
	}
	receipt, err := client.TransactionReceipt(ctx, txHash)
	if err != nil || receipt == nil || receipt.Status != types.ReceiptStatusSuccessful || receipt.BlockNumber == nil {
		return FinalizedEvidence{}, nil, fmt.Errorf("%w: tx receipt invalid or reverted", ErrReceiptMismatch)
	}
	var matched *types.Log
	for _, lg := range receipt.Logs {
		if lg.Address == contract && len(lg.Topics) >= 2 && lg.Topics[0] == topic0 && lg.Topics[1] == topic1 {
			matched = lg
			break
		}
	}
	if matched == nil {
		return FinalizedEvidence{}, nil, fmt.Errorf("%w: expected event log not found", ErrReceiptMismatch)
	}
	finalizedHead, fErr := client.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
	finalized := fErr == nil && finalizedHead != nil && finalizedHead.Number.Cmp(receipt.BlockNumber) >= 0
	safe := finalized
	if !safe && allowSafe {
		safeHead, sErr := client.HeaderByNumber(ctx, big.NewInt(int64(rpc.SafeBlockNumber)))
		safe = sErr == nil && safeHead != nil && safeHead.Number.Cmp(receipt.BlockNumber) >= 0
	}
	if !finalized && !(allowSafe && safe) {
		return FinalizedEvidence{}, nil, ErrReceiptNotFinal
	}
	// Verify canonical block hash at receipt height matches receipt.BlockHash (guards against reorgs).
	canonHeader, err := client.HeaderByNumber(ctx, receipt.BlockNumber)
	if err != nil || canonHeader == nil || canonHeader.Hash() != receipt.BlockHash {
		return FinalizedEvidence{}, nil, ErrReceiptNotFinal
	}
	return FinalizedEvidence{
		TxHash:      txHash,
		BlockHash:   receipt.BlockHash,
		BlockNumber: receipt.BlockNumber.Uint64(),
		Finalized:   finalized,
		Safe:        safe,
	}, matched, nil
}

func (v *RPCChainVerifier) VerifyDepositReceipt(ctx context.Context, depositID, txHash common.Hash, payer, board common.Address, _ *big.Int, allowSafe bool) (FinalizedEvidence, error) {
	ev, lg, err := verifyLogAndFinality(ctx, v.Sepolia, txHash, v.Deployment.ChargeDepositAddr, topicDeposited, depositID, allowSafe)
	if err != nil {
		return FinalizedEvidence{}, err
	}
	if len(lg.Topics) < 4 || common.BytesToAddress(lg.Topics[2].Bytes()) != payer || common.BytesToAddress(lg.Topics[3].Bytes()) != board {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	return ev, nil
}

func (v *RPCChainVerifier) VerifyWonPaidReceipt(ctx context.Context, depositID, txHash common.Hash, board common.Address, _ *big.Int) (FinalizedEvidence, error) {
	ev, lg, err := verifyLogAndFinality(ctx, v.StableNet, txHash, v.Deployment.WonPoolAddr, topicPaid, depositID, false)
	if err != nil {
		return FinalizedEvidence{}, err
	}
	if len(lg.Topics) < 3 || common.BytesToAddress(lg.Topics[2].Bytes()) != board {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	return ev, nil
}

func (v *RPCChainVerifier) VerifyRedeemInitiatedReceipt(ctx context.Context, redeemID, txHash common.Hash, board, _ common.Address, _, _ *big.Int) (FinalizedEvidence, error) {
	ev, lg, err := verifyLogAndFinality(ctx, v.StableNet, txHash, v.Deployment.ReturnVaultAddr, topicRedeemIn, redeemID, false)
	if err != nil {
		return FinalizedEvidence{}, err
	}
	if len(lg.Topics) < 4 || common.BytesToAddress(lg.Topics[3].Bytes()) != board {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	return ev, nil
}
