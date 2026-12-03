package exchange

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/charge"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
)

var (
	ErrReceiptNotFinal = errors.New("exchange: source receipt not finalized or safe")
	ErrReceiptMismatch = errors.New("exchange: on-chain receipt does not match expected swap")

	// Event topic0 signatures matching ChargeDeposit.sol, WonPool.sol, WonReturnVault.sol, and WonRedeem.sol.
	topicDeposited = crypto.Keccak256Hash([]byte("Deposited(bytes32,address,address,uint256,uint256,uint256,uint8,uint64,uint64,bytes32)"))
	topicPaid      = crypto.Keccak256Hash([]byte("Paid(bytes32,address,address,uint256,uint256,uint256,bool,uint256,address,bytes32)"))
	topicRedeemIn  = crypto.Keccak256Hash([]byte("RedeemInitiated(bytes32,bytes32,address,address,uint256,uint256,uint256,uint64)"))
	topicRedeemed  = crypto.Keccak256Hash([]byte("Redeemed(bytes32,bytes32,address,uint256,uint256,bytes32)"))

	witnessEventsABI, _ = abi.JSON(strings.NewReader(`[
		{"anonymous":false,"inputs":[
			{"indexed":true,"name":"id","type":"bytes32"},
			{"indexed":true,"name":"payer","type":"address"},
			{"indexed":true,"name":"board","type":"address"},
			{"indexed":false,"name":"usdcAmount","type":"uint256"},
			{"indexed":false,"name":"wonAmount","type":"uint256"},
			{"indexed":false,"name":"rate","type":"uint256"},
			{"indexed":false,"name":"method","type":"uint8"},
			{"indexed":false,"name":"expiresAt","type":"uint64"},
			{"indexed":false,"name":"payBy","type":"uint64"},
			{"indexed":false,"name":"number","type":"bytes32"}
		],"name":"Deposited","type":"event"},
		{"anonymous":false,"inputs":[
			{"indexed":true,"name":"id","type":"bytes32"},
			{"indexed":true,"name":"board","type":"address"},
			{"indexed":true,"name":"payer","type":"address"},
			{"indexed":false,"name":"wonAmount","type":"uint256"},
			{"indexed":false,"name":"assetAmount","type":"uint256"},
			{"indexed":false,"name":"rate","type":"uint256"},
			{"indexed":false,"name":"fast","type":"bool"},
			{"indexed":false,"name":"sourceChainId","type":"uint256"},
			{"indexed":false,"name":"sourceDeposit","type":"address"},
			{"indexed":false,"name":"sourceBlockHash","type":"bytes32"}
		],"name":"Paid","type":"event"},
		{"anonymous":false,"inputs":[
			{"indexed":true,"name":"redeemId","type":"bytes32"},
			{"indexed":true,"name":"originDepositId","type":"bytes32"},
			{"indexed":true,"name":"board","type":"address"},
			{"indexed":false,"name":"beneficiary","type":"address"},
			{"indexed":false,"name":"wonAmount","type":"uint256"},
			{"indexed":false,"name":"usdcAmount","type":"uint256"},
			{"indexed":false,"name":"rate","type":"uint256"},
			{"indexed":false,"name":"quoteExpiry","type":"uint64"}
		],"name":"RedeemInitiated","type":"event"},
		{"anonymous":false,"inputs":[
			{"indexed":true,"name":"redeemId","type":"bytes32"},
			{"indexed":true,"name":"originDepositId","type":"bytes32"},
			{"indexed":true,"name":"beneficiary","type":"address"},
			{"indexed":false,"name":"wonAmount","type":"uint256"},
			{"indexed":false,"name":"usdcAmount","type":"uint256"},
			{"indexed":false,"name":"sourceBlockHash","type":"bytes32"}
		],"name":"Redeemed","type":"event"}
	]`))
)

// FinalizedEvidence is independently observed from the source chain before Witness signs.
type FinalizedEvidence struct {
	TxHash      common.Hash
	BlockHash   common.Hash
	BlockNumber uint64
	Finalized   bool
	Safe        bool
	Fast        bool
}

// ChainVerifier independently inspects source/destination chain receipts and finality headers.
type ChainVerifier interface {
	VerifyDepositReceipt(ctx context.Context, depositID, txHash common.Hash, payer, board common.Address, usdcAmt *big.Int, allowSafe bool) (FinalizedEvidence, error)
	VerifyWonPaidReceipt(ctx context.Context, depositID, txHash common.Hash, board common.Address, wonAmt *big.Int) (FinalizedEvidence, error)
	VerifyRedeemInitiatedReceipt(ctx context.Context, redeemID, txHash common.Hash, board, beneficiary common.Address, wonAmt, usdcAmt *big.Int) (FinalizedEvidence, error)
	VerifyWonRedeemedReceipt(ctx context.Context, redeemID, txHash common.Hash, beneficiary common.Address, wonAmt, usdcAmt *big.Int) (FinalizedEvidence, error)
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

// ReverseCompleteAttestation is signed by K_EXCH_WITNESS for WonReturnVault.completeRedeem().
type ReverseCompleteAttestation struct {
	RedeemID         common.Hash
	SepoliaBlockHash common.Hash
	Round            *big.Int
	ValidUntil       *big.Int
	Signature        []byte
}

// Witness holds ONLY K_EXCH_WITNESS (behind DigestSigner) and independently verifies on-chain finality before attesting.
type Witness struct {
	signer         DigestSigner
	address        common.Address
	deployment     DeploymentConfig
	verifier       ChainVerifier
	attestationTTL time.Duration
	clock          func() time.Time
}

// NewWitness constructs an isolated independent Witness signer from an ECDSA private key.
func NewWitness(
	witnessKey *ecdsa.PrivateKey,
	deployment DeploymentConfig,
	verifier ChainVerifier,
	clock func() time.Time,
) (*Witness, error) {
	signer, err := SignerFromECDSA(witnessKey)
	if err != nil {
		return nil, err
	}
	return NewWitnessWithSigner(signer, deployment, verifier, clock)
}

// NewWitnessWithSigner constructs an isolated independent Witness backed by an arbitrary DigestSigner.
func NewWitnessWithSigner(
	witnessSigner DigestSigner,
	deployment DeploymentConfig,
	verifier ChainVerifier,
	clock func() time.Time,
) (*Witness, error) {
	if witnessSigner == nil || witnessSigner.Address() == (common.Address{}) || verifier == nil {
		return nil, ErrInvalidExchangeInput
	}
	if clock == nil {
		clock = time.Now
	}
	return &Witness{
		signer:         witnessSigner,
		address:        witnessSigner.Address(),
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
	sig, err := w.signer.SignDigest(ctx, digest)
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
	sig, err := w.signer.SignDigest(ctx, digest)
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
	sig, err := w.signer.SignDigest(ctx, digest)
	if err != nil {
		return nil, err
	}
	return &ReverseAttestation{
		Attestation: att,
		Signature:   sig,
	}, nil
}

// AttestReverseComplete signs the exact EIP-712 RedeemCompleteDigest (round=0) verified by
// WonReturnVault.completeRedeem(redeemId, sepoliaBlockHash, validUntil, witnessSignature) on StableNet (8283).
func (w *Witness) AttestReverseComplete(ctx context.Context, redeemID, sepoliaBlockHash common.Hash, validUntil *big.Int) ([]byte, error) {
	return w.AttestReverseCompleteWithRound(ctx, redeemID, sepoliaBlockHash, big.NewInt(0), validUntil)
}

// SignRedeemCompleted is an alias for AttestReverseComplete matching Design v3.1 Section 3.1 naming.
func (w *Witness) SignRedeemCompleted(ctx context.Context, redeemID, sepoliaBlockHash common.Hash, validUntil *big.Int) ([]byte, error) {
	return w.AttestReverseComplete(ctx, redeemID, sepoliaBlockHash, validUntil)
}

// AttestReverseCompleteWithRound signs RedeemCompleteDigest for an explicit vault round.
func (w *Witness) AttestReverseCompleteWithRound(ctx context.Context, redeemID, sepoliaBlockHash common.Hash, round, validUntil *big.Int) ([]byte, error) {
	if redeemID == (common.Hash{}) || sepoliaBlockHash == (common.Hash{}) {
		return nil, ErrInvalidExchangeInput
	}
	if round == nil {
		round = big.NewInt(0)
	}
	if validUntil == nil {
		validUntil = big.NewInt(w.clock().UTC().Add(w.attestationTTL).Unix())
	}
	vaultDomain, err := charge.RedeemDomain(new(big.Int).SetUint64(w.deployment.WonChainID), w.deployment.ReturnVaultAddr)
	if err != nil {
		return nil, err
	}
	digest, err := charge.RedeemCompleteDigest(vaultDomain, redeemID, sepoliaBlockHash, round, validUntil)
	if err != nil {
		return nil, err
	}
	return w.signer.SignDigest(ctx, digest)
}

// AttestReverseCompleteVerified independently verifies the finalized Sepolia WonRedeem.Redeemed receipt
// and signs the EIP-712 RedeemCompleteDigest so WonReturnVault.completeRedeem sweeps locked KRWC to WonPool.
func (w *Witness) AttestReverseCompleteVerified(ctx context.Context, rq charge.RedeemOrderQuote, redeemID, txHash11155111 common.Hash, round uint64) (*ReverseCompleteAttestation, error) {
	ev, err := w.verifier.VerifyWonRedeemedReceipt(ctx, redeemID, txHash11155111, rq.Beneficiary, rq.WonAmount, rq.USDCAmount)
	if err != nil {
		return nil, err
	}
	if !ev.Finalized {
		return nil, ErrReceiptNotFinal
	}
	validUntil := big.NewInt(w.clock().UTC().Add(w.attestationTTL).Unix())
	roundBig := new(big.Int).SetUint64(round)
	sig, err := w.AttestReverseCompleteWithRound(ctx, redeemID, ev.BlockHash, roundBig, validUntil)
	if err != nil {
		return nil, err
	}
	return &ReverseCompleteAttestation{
		RedeemID:         redeemID,
		SepoliaBlockHash: ev.BlockHash,
		Round:            roundBig,
		ValidUntil:       validUntil,
		Signature:        sig,
	}, nil
}

// RPCChainVerifier performs real EVM JSON-RPC receipt, log-topic, event-data, and finalized/safe block verification.
type RPCChainVerifier struct {
	Sepolia    *ethclient.Client
	StableNet  *ethclient.Client
	Deployment DeploymentConfig
}

func isNotFoundErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ethereum.NotFound) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not found") || strings.Contains(msg, "unknown transaction")
}

func verifyLogAndFinality(ctx context.Context, client *ethclient.Client, txHash common.Hash, contract common.Address, topic0, topic1 common.Hash, allowSafe bool) (FinalizedEvidence, *types.Log, error) {
	if client == nil {
		return FinalizedEvidence{}, nil, ErrReceiptMismatch
	}
	receipt, err := client.TransactionReceipt(ctx, txHash)
	if err != nil {
		if isNotFoundErr(err) {
			return FinalizedEvidence{}, nil, ErrReceiptNotFinal
		}
		return FinalizedEvidence{}, nil, fmt.Errorf("%w: %v", ErrReceiptNotFinal, err)
	}
	if receipt == nil || receipt.BlockNumber == nil {
		return FinalizedEvidence{}, nil, ErrReceiptNotFinal
	}
	if receipt.Status != types.ReceiptStatusSuccessful {
		return FinalizedEvidence{}, nil, fmt.Errorf("%w: tx receipt reverted", ErrReceiptMismatch)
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

func (v *RPCChainVerifier) VerifyDepositReceipt(ctx context.Context, depositID, txHash common.Hash, payer, board common.Address, usdcAmt *big.Int, allowSafe bool) (FinalizedEvidence, error) {
	ev, lg, err := verifyLogAndFinality(ctx, v.Sepolia, txHash, v.Deployment.ChargeDepositAddr, topicDeposited, depositID, allowSafe)
	if err != nil {
		return FinalizedEvidence{}, err
	}
	if len(lg.Topics) < 4 || common.BytesToAddress(lg.Topics[2].Bytes()) != payer || common.BytesToAddress(lg.Topics[3].Bytes()) != board {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	vals, err := witnessEventsABI.Unpack("Deposited", lg.Data)
	if err != nil || len(vals) < 7 {
		return FinalizedEvidence{}, fmt.Errorf("%w: Deposited event data decode failed", ErrReceiptMismatch)
	}
	loggedUsdc, ok := vals[0].(*big.Int)
	if !ok || loggedUsdc == nil {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	if usdcAmt != nil && usdcAmt.Sign() > 0 && loggedUsdc.Cmp(usdcAmt) != 0 {
		return FinalizedEvidence{}, fmt.Errorf("%w: Deposited usdcAmount mismatch (%s != %s)", ErrReceiptMismatch, loggedUsdc, usdcAmt)
	}
	return ev, nil
}

func (v *RPCChainVerifier) VerifyWonPaidReceipt(ctx context.Context, depositID, txHash common.Hash, board common.Address, wonAmt *big.Int) (FinalizedEvidence, error) {
	ev, lg, err := verifyLogAndFinality(ctx, v.StableNet, txHash, v.Deployment.WonPoolAddr, topicPaid, depositID, false)
	if err != nil {
		return FinalizedEvidence{}, err
	}
	if len(lg.Topics) < 3 || common.BytesToAddress(lg.Topics[2].Bytes()) != board {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	vals, err := witnessEventsABI.Unpack("Paid", lg.Data)
	if err != nil || len(vals) < 7 {
		return FinalizedEvidence{}, fmt.Errorf("%w: Paid event data decode failed", ErrReceiptMismatch)
	}
	loggedWon, okWon := vals[0].(*big.Int)
	fastFlag, okFast := vals[3].(bool)
	sourceDeposit, okDep := vals[5].(common.Address)
	if !okWon || loggedWon == nil || !okFast || !okDep {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	if wonAmt != nil && wonAmt.Sign() > 0 && loggedWon.Cmp(wonAmt) != 0 {
		return FinalizedEvidence{}, fmt.Errorf("%w: Paid wonAmount mismatch (%s != %s)", ErrReceiptMismatch, loggedWon, wonAmt)
	}
	if v.Deployment.ChargeDepositAddr != (common.Address{}) && sourceDeposit != v.Deployment.ChargeDepositAddr {
		return FinalizedEvidence{}, fmt.Errorf("%w: Paid sourceDeposit mismatch", ErrReceiptMismatch)
	}
	ev.Fast = fastFlag
	return ev, nil
}

func (v *RPCChainVerifier) VerifyRedeemInitiatedReceipt(ctx context.Context, redeemID, txHash common.Hash, board, beneficiary common.Address, wonAmt, usdcAmt *big.Int) (FinalizedEvidence, error) {
	ev, lg, err := verifyLogAndFinality(ctx, v.StableNet, txHash, v.Deployment.ReturnVaultAddr, topicRedeemIn, redeemID, false)
	if err != nil {
		return FinalizedEvidence{}, err
	}
	if len(lg.Topics) < 4 || common.BytesToAddress(lg.Topics[3].Bytes()) != board {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	vals, err := witnessEventsABI.Unpack("RedeemInitiated", lg.Data)
	if err != nil || len(vals) < 5 {
		return FinalizedEvidence{}, fmt.Errorf("%w: RedeemInitiated event data decode failed", ErrReceiptMismatch)
	}
	loggedBeneficiary, okBen := vals[0].(common.Address)
	loggedWon, okWon := vals[1].(*big.Int)
	loggedUsdc, okUsdc := vals[2].(*big.Int)
	if !okBen || !okWon || !okUsdc || loggedWon == nil || loggedUsdc == nil {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	if beneficiary != (common.Address{}) && loggedBeneficiary != beneficiary {
		return FinalizedEvidence{}, fmt.Errorf("%w: RedeemInitiated beneficiary mismatch", ErrReceiptMismatch)
	}
	if wonAmt != nil && wonAmt.Sign() > 0 && loggedWon.Cmp(wonAmt) != 0 {
		return FinalizedEvidence{}, fmt.Errorf("%w: RedeemInitiated wonAmount mismatch", ErrReceiptMismatch)
	}
	if usdcAmt != nil && usdcAmt.Sign() > 0 && loggedUsdc.Cmp(usdcAmt) != 0 {
		return FinalizedEvidence{}, fmt.Errorf("%w: RedeemInitiated usdcAmount mismatch", ErrReceiptMismatch)
	}
	return ev, nil
}

func (v *RPCChainVerifier) VerifyWonRedeemedReceipt(ctx context.Context, redeemID, txHash common.Hash, beneficiary common.Address, wonAmt, usdcAmt *big.Int) (FinalizedEvidence, error) {
	ev, lg, err := verifyLogAndFinality(ctx, v.Sepolia, txHash, v.Deployment.WonRedeemAddr, topicRedeemed, redeemID, false)
	if err != nil {
		return FinalizedEvidence{}, err
	}
	if len(lg.Topics) < 4 || (beneficiary != (common.Address{}) && common.BytesToAddress(lg.Topics[3].Bytes()) != beneficiary) {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	vals, err := witnessEventsABI.Unpack("Redeemed", lg.Data)
	if err != nil || len(vals) < 3 {
		return FinalizedEvidence{}, fmt.Errorf("%w: Redeemed event data decode failed", ErrReceiptMismatch)
	}
	loggedWon, okWon := vals[0].(*big.Int)
	loggedUsdc, okUsdc := vals[1].(*big.Int)
	if !okWon || !okUsdc || loggedWon == nil || loggedUsdc == nil {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	if wonAmt != nil && wonAmt.Sign() > 0 && loggedWon.Cmp(wonAmt) != 0 {
		return FinalizedEvidence{}, fmt.Errorf("%w: Redeemed wonAmount mismatch", ErrReceiptMismatch)
	}
	if usdcAmt != nil && usdcAmt.Sign() > 0 && loggedUsdc.Cmp(usdcAmt) != 0 {
		return FinalizedEvidence{}, fmt.Errorf("%w: Redeemed usdcAmount mismatch", ErrReceiptMismatch)
	}
	return ev, nil
}
