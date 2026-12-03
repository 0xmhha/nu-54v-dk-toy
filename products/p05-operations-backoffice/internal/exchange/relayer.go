package exchange

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/charge"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

const (
	defaultReceiptTimeout = 15 * time.Second
	defaultPollInterval   = 250 * time.Millisecond
	minGasLimit           = uint64(100_000)
	maxGasLimit           = uint64(2_000_000)
	fallbackGasLimit      = uint64(350_000)
	maxSplitDeposits      = 16
)

var (
	ErrQuoteExpired      = errors.New("exchange: quote expired")
	ErrInvalidAuthSig    = errors.New("exchange: invalid EIP-3009 authorization signature")
	ErrChainSubmitFailed = errors.New("exchange: chain submission failed")
)

// ChainSubmitter executes cross-chain contract calls on Sepolia (11155111) and StableNet (8283).
type ChainSubmitter interface {
	SubmitDepositWithAuthorization(ctx context.Context, q charge.Quote, quoterSig, authSig []byte) (common.Hash, error)
	SubmitWonPoolPay(ctx context.Context, originChainID *big.Int, originDeposit common.Address, q charge.Quote, quoterSig []byte, conf ForwardConfirmation) (common.Hash, error)
	SubmitChargeComplete(ctx context.Context, depositID common.Hash, att PaidAttestation) (common.Hash, error)
	SubmitInitiateRedeem(ctx context.Context, rq charge.RedeemOrderQuote, quoterSig []byte, validAfter, validBefore *big.Int, authNonce common.Hash, authSig []byte) (common.Hash, error)
	SubmitWonRedeem(ctx context.Context, rq charge.RedeemOrderQuote, quoterSig []byte, att ReverseAttestation) (common.Hash, error)
	SubmitWonRedeemFromMultipleDeposits(ctx context.Context, depositIDs []common.Hash, amounts []*big.Int, rq charge.RedeemOrderQuote, quoterSig []byte, att ReverseAttestation) (common.Hash, error)
	SubmitCompleteRedeem(ctx context.Context, redeemID, sepoliaBlockHash common.Hash, validUntil *big.Int, witnessSig []byte) (common.Hash, error)
}

// DepositRoundReader reads the live ChargeDeposit.depositOf(id).round value on Sepolia (11155111).
type DepositRoundReader interface {
	ReadDepositRound(ctx context.Context, depositID common.Hash) (uint64, error)
}

// DepositLeftReader reads the remaining unspent USDC balance of a finalized ChargeDeposit record.
type DepositLeftReader interface {
	ReadDepositLeft(ctx context.Context, depositID common.Hash) (*big.Int, error)
}

// RedeemRoundReader reads the live WonReturnVault.redeemOf(redeemId).round value on StableNet (8283).
type RedeemRoundReader interface {
	ReadRedeemRound(ctx context.Context, redeemID common.Hash) (uint64, error)
}

// Relayer holds ONLY K_EXCH_RELAYER (behind DigestSigner), serializing per-chain nonce usage and ensuring idempotent retries.
type Relayer struct {
	signer     DigestSigner
	address    common.Address
	deployment DeploymentConfig
	witness    *Witness
	submitter  ChainSubmitter
	breaker    *CircuitBreaker
	store      Store
	clock      func() time.Time

	sepoliaMu   sync.Mutex
	stablenetMu sync.Mutex
	inFlightMu  sync.Mutex
	inFlight    map[string]bool
}

// NewRelayer constructs an isolated Relayer component from an ECDSA private key.
func NewRelayer(
	relayerKey *ecdsa.PrivateKey,
	deployment DeploymentConfig,
	witness *Witness,
	submitter ChainSubmitter,
	breaker *CircuitBreaker,
	store Store,
	clock func() time.Time,
) (*Relayer, error) {
	signer, err := SignerFromECDSA(relayerKey)
	if err != nil {
		return nil, err
	}
	return NewRelayerWithSigner(signer, deployment, witness, submitter, breaker, store, clock)
}

// NewRelayerWithSigner constructs an isolated Relayer component backed by an arbitrary DigestSigner.
func NewRelayerWithSigner(
	relayerSigner DigestSigner,
	deployment DeploymentConfig,
	witness *Witness,
	submitter ChainSubmitter,
	breaker *CircuitBreaker,
	store Store,
	clock func() time.Time,
) (*Relayer, error) {
	if relayerSigner == nil || relayerSigner.Address() == (common.Address{}) || witness == nil || submitter == nil || breaker == nil || store == nil {
		return nil, ErrInvalidExchangeInput
	}
	if clock == nil {
		clock = time.Now
	}
	return &Relayer{
		signer:     relayerSigner,
		address:    relayerSigner.Address(),
		deployment: deployment,
		witness:    witness,
		submitter:  submitter,
		breaker:    breaker,
		store:      store,
		clock:      clock,
		inFlight:   make(map[string]bool),
	}, nil
}

// Address returns the relayer gas-payer address.
func (r *Relayer) Address() common.Address { return r.address }

func (r *Relayer) lockOrder(id string) func() {
	r.inFlightMu.Lock()
	for r.inFlight[id] {
		r.inFlightMu.Unlock()
		time.Sleep(5 * time.Millisecond)
		r.inFlightMu.Lock()
	}
	r.inFlight[id] = true
	r.inFlightMu.Unlock()
	return func() {
		r.inFlightMu.Lock()
		delete(r.inFlight, id)
		r.inFlightMu.Unlock()
	}
}

func decodeHexBytes(s string) ([]byte, error) {
	clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "0x")
	return hex.DecodeString(clean)
}

// SubmitForward submits the traveler's EIP-3009 authorization to ChargeDeposit (11155111),
// obtains an independent Witness Confirmation, pays KRWC via WonPool (8283), and completes the deposit.
// New deposits are refused if the circuit breaker is tripped; already-deposited orders still settle.
func (r *Relayer) SubmitForward(ctx context.Context, depositIDHex, authSigHex string, fast bool) (ChargeSwapOrder, error) {
	if !isHex32(depositIDHex) {
		return ChargeSwapOrder{}, ErrInvalidExchangeInput
	}
	depositIDHex = "0x" + strings.TrimPrefix(strings.ToLower(depositIDHex), "0x")
	unlock := r.lockOrder("fwd:" + depositIDHex)
	defer unlock()

	order, err := r.store.GetForwardOrder(ctx, depositIDHex)
	if err != nil {
		return ChargeSwapOrder{}, err
	}
	if order.State == "completed" {
		return order, nil
	}

	var wire ForwardQuoteWire
	if err := json.Unmarshal(order.QuotePayload, &wire); err != nil {
		return ChargeSwapOrder{}, ErrInvalidExchangeInput
	}
	cq, err := wireToForwardQuote(wire)
	if err != nil {
		return ChargeSwapOrder{}, err
	}
	quoterSig, err := decodeHexBytes(order.QuoterSig)
	if err != nil || len(quoterSig) != 65 {
		return ChargeSwapOrder{}, ErrInvalidExchangeInput
	}

	// Step 1: Submit depositWithAuthorization on Sepolia (11155111) if not yet deposited.
	if order.State == "quoted" {
		if r.breaker.IsTripped() {
			return order, ErrCircuitBreakerTripped
		}
		if r.clock().UTC().Unix() >= int64(cq.ExpiresAt) {
			return order, ErrQuoteExpired
		}
		authSig, err := decodeHexBytes(authSigHex)
		if err != nil || len(authSig) != 65 {
			return order, ErrInvalidAuthSig
		}
		r.sepoliaMu.Lock()
		tx11155111, subErr := r.submitter.SubmitDepositWithAuthorization(ctx, cq, quoterSig, authSig)
		r.sepoliaMu.Unlock()
		if errors.Is(subErr, ErrInvalidAuthSig) {
			return order, ErrInvalidAuthSig
		}
		if errors.Is(subErr, ErrReceiptNotFinal) {
			if tx11155111 != (common.Hash{}) {
				order, _ = r.store.UpdateForwardState(ctx, order.DepositID, "deposited", tx11155111.Hex(), "", "", "")
			}
			return order, ErrReceiptNotFinal
		}
		if subErr != nil {
			updated, _ := r.store.UpdateForwardState(ctx, order.DepositID, "failed", "", "", "", subErr.Error())
			return updated, fmt.Errorf("%w: %v", ErrChainSubmitFailed, subErr)
		}
		order, err = r.store.UpdateForwardState(ctx, order.DepositID, "deposited", tx11155111.Hex(), "", "", "")
		if err != nil {
			return order, err
		}
	}

	// Steps 2-4: Settle in-flight deposited orders even if circuit breaker trips afterward.
	return r.settleInFlightForward(ctx, order, cq, quoterSig, fast)
}

// ReconcileForward acquires the per-order lock, reloads fresh state, and drives settlement forward.
func (r *Relayer) ReconcileForward(ctx context.Context, depositIDHex string) (ChargeSwapOrder, error) {
	id := "0x" + strings.TrimPrefix(strings.ToLower(depositIDHex), "0x")
	unlock := r.lockOrder("fwd:" + id)
	defer unlock()

	order, err := r.store.GetForwardOrder(ctx, id)
	if err != nil {
		return ChargeSwapOrder{}, err
	}
	if order.State != "deposited" && order.State != "witnessed" && order.State != "won_paid" {
		return order, nil
	}
	var wire ForwardQuoteWire
	if err := json.Unmarshal(order.QuotePayload, &wire); err != nil {
		return order, ErrInvalidExchangeInput
	}
	cq, err := wireToForwardQuote(wire)
	if err != nil {
		return order, err
	}
	qSig, err := decodeHexBytes(order.QuoterSig)
	if err != nil || len(qSig) != 65 {
		return order, ErrInvalidExchangeInput
	}
	return r.settleInFlightForward(ctx, order, cq, qSig, false)
}

func (r *Relayer) settleInFlightForward(ctx context.Context, order ChargeSwapOrder, cq charge.Quote, quoterSig []byte, fast bool) (ChargeSwapOrder, error) {
	depositID := common.HexToHash(order.DepositID)

	// Step 2: Independent Witness verifies Sepolia deposit & signs Confirmation.
	if order.State == "deposited" || order.State == "witnessed" {
		txSep := common.HexToHash(order.TxHash11155111)
		conf, err := r.witness.AttestForwardDeposit(ctx, cq, depositID, txSep, fast)
		if err != nil {
			return order, err
		}
		order, err = r.store.UpdateForwardState(ctx, order.DepositID, "witnessed", "", "", conf.SourceBlockHash.Hex(), "")
		if err != nil {
			return order, err
		}
		// Step 3: Relayer calls WonPool.pay on StableNet (8283).
		r.stablenetMu.Lock()
		tx8283, payErr := r.submitter.SubmitWonPoolPay(ctx, new(big.Int).SetUint64(r.deployment.SourceChainID), r.deployment.ChargeDepositAddr, cq, quoterSig, *conf)
		r.stablenetMu.Unlock()
		if errors.Is(payErr, ErrReceiptNotFinal) {
			if tx8283 != (common.Hash{}) {
				order, _ = r.store.UpdateForwardState(ctx, order.DepositID, "won_paid", "", tx8283.Hex(), conf.SourceBlockHash.Hex(), "")
			}
			return order, ErrReceiptNotFinal
		}
		if payErr != nil {
			return order, fmt.Errorf("%w: %v", ErrChainSubmitFailed, payErr)
		}
		order, err = r.store.UpdateForwardState(ctx, order.DepositID, "won_paid", "", tx8283.Hex(), conf.SourceBlockHash.Hex(), "")
		if err != nil {
			return order, err
		}
	}

	// Step 4: Witness attests StableNet WonPool.Paid (using dynamic ChargeDeposit.depositOf(id).round)
	// & Relayer calls ChargeDeposit.complete on Sepolia (11155111).
	if order.State == "won_paid" && order.TxHash8283 != "" {
		txWon := common.HexToHash(order.TxHash8283)
		var round uint64
		if rr, ok := r.submitter.(DepositRoundReader); ok {
			dynRound, rErr := rr.ReadDepositRound(ctx, depositID)
			if rErr != nil {
				return order, fmt.Errorf("%w: failed reading ChargeDeposit round: %v", ErrChainSubmitFailed, rErr)
			}
			round = dynRound
		}
		paidAtt, err := r.witness.AttestForwardPaid(ctx, cq, depositID, txWon, round)
		if err != nil {
			return order, err
		}
		r.sepoliaMu.Lock()
		_, compErr := r.submitter.SubmitChargeComplete(ctx, depositID, *paidAtt)
		r.sepoliaMu.Unlock()
		if errors.Is(compErr, ErrReceiptNotFinal) {
			return order, ErrReceiptNotFinal
		}
		if compErr != nil {
			return order, fmt.Errorf("%w: %v", ErrChainSubmitFailed, compErr)
		}
		order, err = r.store.UpdateForwardState(ctx, order.DepositID, "completed", "", "", "", "")
		if err != nil {
			return order, err
		}
	}
	return order, nil
}

// DepositSplitWire identifies one ChargeDeposit record and USDC allocation for multi-deposit redemptions.
type DepositSplitWire struct {
	DepositID string `json:"depositId"`
	Amount    string `json:"amount"`
}

// ReverseSubmitInput carries the board's 0x87 EIP-3009 authorization for WonReturnVault.
type ReverseSubmitInput struct {
	RedeemID      string             `json:"redeemId"`
	ValidAfter    uint64             `json:"validAfter"`
	ValidBefore   uint64             `json:"validBefore"`
	AuthNonce     string             `json:"authNonce"`
	AuthSig       string             `json:"authSig"`
	SplitDeposits []DepositSplitWire `json:"splitDeposits,omitempty"`
}

// SubmitReverse locks KRWC in WonReturnVault (8283), gets independent WitnessAttestation,
// redeems USDC via WonRedeem (11155111), and completes the vault sweep via WonReturnVault.completeRedeem (8283).
func (r *Relayer) SubmitReverse(ctx context.Context, in ReverseSubmitInput) (RedeemSwapOrder, error) {
	if !isHex32(in.RedeemID) {
		return RedeemSwapOrder{}, ErrInvalidExchangeInput
	}
	redeemIDHex := "0x" + strings.TrimPrefix(strings.ToLower(in.RedeemID), "0x")
	unlock := r.lockOrder("rev:" + redeemIDHex)
	defer unlock()

	order, err := r.store.GetReverseOrder(ctx, redeemIDHex)
	if err != nil {
		return RedeemSwapOrder{}, err
	}
	if order.State == "usdc_redeemed_11155111" {
		return order, nil
	}

	var wire ReverseQuoteWire
	if err := json.Unmarshal(order.QuotePayload, &wire); err != nil {
		return RedeemSwapOrder{}, ErrInvalidExchangeInput
	}
	rq, err := wireToReverseQuote(wire)
	if err != nil {
		return RedeemSwapOrder{}, err
	}
	quoterSig, err := decodeHexBytes(order.QuoterSig)
	if err != nil || len(quoterSig) != 65 {
		return RedeemSwapOrder{}, ErrInvalidExchangeInput
	}

	// Step 1: Lock KRWC in WonReturnVault (8283).
	if order.State == "quoted" {
		if r.breaker.IsTripped() {
			return order, ErrCircuitBreakerTripped
		}
		if r.clock().UTC().Unix() > int64(rq.QuoteExpiry) {
			return order, ErrQuoteExpired
		}
		if !isHex32(in.AuthNonce) {
			return order, ErrInvalidAuthSig
		}
		authSig, err := decodeHexBytes(in.AuthSig)
		if err != nil || len(authSig) != 65 {
			return order, ErrInvalidAuthSig
		}
		r.stablenetMu.Lock()
		tx8283, initErr := r.submitter.SubmitInitiateRedeem(
			ctx, rq, quoterSig,
			new(big.Int).SetUint64(in.ValidAfter),
			new(big.Int).SetUint64(in.ValidBefore),
			common.HexToHash(in.AuthNonce),
			authSig,
		)
		r.stablenetMu.Unlock()
		if errors.Is(initErr, ErrInvalidAuthSig) {
			return order, ErrInvalidAuthSig
		}
		if errors.Is(initErr, ErrReceiptNotFinal) {
			if tx8283 != (common.Hash{}) {
				order, _ = r.store.UpdateReverseState(ctx, order.RedeemID, "won_locked_8283", tx8283.Hex(), "", "", "")
			}
			return order, ErrReceiptNotFinal
		}
		if initErr != nil {
			updated, _ := r.store.UpdateReverseState(ctx, order.RedeemID, "failed", "", "", "", initErr.Error())
			return updated, fmt.Errorf("%w: %v", ErrChainSubmitFailed, initErr)
		}
		order, err = r.store.UpdateReverseState(ctx, order.RedeemID, "won_locked_8283", tx8283.Hex(), "", "", "")
		if err != nil {
			return order, err
		}
	}

	// Steps 2-3: Settle already-locked KRWC on Sepolia and sweep WonReturnVault back to WonPool
	// even if circuit breaker trips afterward.
	return r.settleInFlightReverse(ctx, order, rq, quoterSig, in.SplitDeposits)
}

// ReconcileReverse acquires the per-order lock, reloads fresh state, and drives reverse settlement forward.
func (r *Relayer) ReconcileReverse(ctx context.Context, redeemIDHex string) (RedeemSwapOrder, error) {
	id := "0x" + strings.TrimPrefix(strings.ToLower(redeemIDHex), "0x")
	unlock := r.lockOrder("rev:" + id)
	defer unlock()

	order, err := r.store.GetReverseOrder(ctx, id)
	if err != nil {
		return RedeemSwapOrder{}, err
	}
	if order.State != "won_locked_8283" && order.State != "witnessed" {
		return order, nil
	}
	var wire ReverseQuoteWire
	if err := json.Unmarshal(order.QuotePayload, &wire); err != nil {
		return order, ErrInvalidExchangeInput
	}
	rq, err := wireToReverseQuote(wire)
	if err != nil {
		return order, err
	}
	qSig, err := decodeHexBytes(order.QuoterSig)
	if err != nil || len(qSig) != 65 {
		return order, ErrInvalidExchangeInput
	}
	return r.settleInFlightReverse(ctx, order, rq, qSig, nil)
}

func (r *Relayer) resolveSplitDeposits(ctx context.Context, rq charge.RedeemOrderQuote, explicit []DepositSplitWire) ([]common.Hash, []*big.Int, bool, error) {
	if len(explicit) > 0 {
		if len(explicit) > maxSplitDeposits {
			return nil, nil, false, ErrInvalidExchangeInput
		}
		ids := make([]common.Hash, 0, len(explicit))
		amts := make([]*big.Int, 0, len(explicit))
		seen := make(map[common.Hash]bool, len(explicit))
		sum := new(big.Int)
		for _, item := range explicit {
			if !isHex32(item.DepositID) {
				return nil, nil, false, ErrInvalidExchangeInput
			}
			id := common.HexToHash(item.DepositID)
			if id == (common.Hash{}) || seen[id] {
				return nil, nil, false, ErrInvalidExchangeInput
			}
			amt, ok := new(big.Int).SetString(item.Amount, 10)
			if !ok || amt.Sign() <= 0 {
				return nil, nil, false, ErrInvalidExchangeInput
			}
			seen[id] = true
			ids = append(ids, id)
			amts = append(amts, amt)
			sum.Add(sum, amt)
		}
		if rq.OriginDepositID != (common.Hash{}) && ids[0] != rq.OriginDepositID {
			return nil, nil, false, ErrInvalidExchangeInput
		}
		if sum.Cmp(rq.USDCAmount) != 0 {
			return nil, nil, false, ErrInvalidExchangeInput
		}
		return ids, amts, true, nil
	}

	leftReader, hasLeftReader := r.submitter.(DepositLeftReader)
	if rq.OriginDepositID != (common.Hash{}) {
		if !hasLeftReader {
			return nil, nil, false, nil
		}
		left, err := leftReader.ReadDepositLeft(ctx, rq.OriginDepositID)
		if err != nil || left == nil {
			return nil, nil, false, nil
		}
		if left.Cmp(rq.USDCAmount) >= 0 {
			return nil, nil, false, nil
		}
		// Origin deposit lacks full USDC capacity; assemble split starting with originDepositId.
		return r.assembleSplitFromCompletedDeposits(ctx, rq, leftReader)
	}

	// OriginDepositID is zero -> must use redeemFromMultipleDeposits across finalized deposits.
	return r.assembleSplitFromCompletedDeposits(ctx, rq, leftReader)
}

func (r *Relayer) assembleSplitFromCompletedDeposits(ctx context.Context, rq charge.RedeemOrderQuote, leftReader DepositLeftReader) ([]common.Hash, []*big.Int, bool, error) {
	remaining := new(big.Int).Set(rq.USDCAmount)
	var ids []common.Hash
	var amts []*big.Int
	seen := make(map[common.Hash]bool)

	addCandidate := func(id common.Hash, avail *big.Int) {
		if id == (common.Hash{}) || seen[id] || avail == nil || avail.Sign() <= 0 || remaining.Sign() <= 0 || len(ids) >= maxSplitDeposits {
			return
		}
		take := avail
		if take.Cmp(remaining) > 0 {
			take = new(big.Int).Set(remaining)
		} else {
			take = new(big.Int).Set(take)
		}
		seen[id] = true
		ids = append(ids, id)
		amts = append(amts, take)
		remaining.Sub(remaining, take)
	}

	if rq.OriginDepositID != (common.Hash{}) && leftReader != nil {
		if left, err := leftReader.ReadDepositLeft(ctx, rq.OriginDepositID); err == nil && left != nil && left.Sign() > 0 {
			addCandidate(rq.OriginDepositID, left)
		} else {
			// WonRedeem.redeemFromMultipleDeposits requires depositIds[0] == originDepositId with amount > 0.
			return nil, nil, false, ErrInsufficientLiquidity
		}
	}

	forwards, err := r.store.ListForwardOrders(ctx, 200)
	if err != nil {
		return nil, nil, false, err
	}
	for _, f := range forwards {
		if remaining.Sign() <= 0 || len(ids) >= maxSplitDeposits {
			break
		}
		if f.State != "completed" {
			continue
		}
		id := common.HexToHash(f.DepositID)
		if id == (common.Hash{}) || seen[id] {
			continue
		}
		var avail *big.Int
		if leftReader != nil {
			if left, lErr := leftReader.ReadDepositLeft(ctx, id); lErr == nil && left != nil {
				avail = left
			}
		} else if parsed, ok := new(big.Int).SetString(f.USDCAmount, 10); ok {
			avail = parsed
		}
		addCandidate(id, avail)
	}

	if remaining.Sign() > 0 || len(ids) == 0 {
		return nil, nil, false, ErrInsufficientLiquidity
	}
	return ids, amts, true, nil
}

func (r *Relayer) settleInFlightReverse(ctx context.Context, order RedeemSwapOrder, rq charge.RedeemOrderQuote, quoterSig []byte, explicitSplits []DepositSplitWire) (RedeemSwapOrder, error) {
	redeemID := common.HexToHash(order.RedeemID)

	// Step 2: Independent Witness verifies StableNet RedeemInitiated receipt and Relayer invokes
	// WonRedeem.redeem (or redeemFromMultipleDeposits) on Sepolia (11155111).
	if order.State == "won_locked_8283" || (order.State == "witnessed" && order.TxHash11155111 == "") {
		tx8283 := common.HexToHash(order.TxHash8283)
		att, err := r.witness.AttestReverseRedeem(ctx, rq, redeemID, tx8283)
		if err != nil {
			return order, err
		}
		order, err = r.store.UpdateReverseState(ctx, order.RedeemID, "witnessed", "", "", att.Attestation.SourceBlockHash.Hex(), "")
		if err != nil {
			return order, err
		}

		splitIDs, splitAmts, useMulti, splitErr := r.resolveSplitDeposits(ctx, rq, explicitSplits)
		if splitErr != nil {
			return order, splitErr
		}

		r.sepoliaMu.Lock()
		var tx11155111 common.Hash
		var redErr error
		if useMulti {
			tx11155111, redErr = r.submitter.SubmitWonRedeemFromMultipleDeposits(ctx, splitIDs, splitAmts, rq, quoterSig, *att)
		} else {
			tx11155111, redErr = r.submitter.SubmitWonRedeem(ctx, rq, quoterSig, *att)
		}
		r.sepoliaMu.Unlock()
		if errors.Is(redErr, ErrReceiptNotFinal) {
			if tx11155111 != (common.Hash{}) {
				order, _ = r.store.UpdateReverseState(ctx, order.RedeemID, "witnessed", "", tx11155111.Hex(), att.Attestation.SourceBlockHash.Hex(), "")
			}
			return order, ErrReceiptNotFinal
		}
		if redErr != nil {
			return order, fmt.Errorf("%w: %v", ErrChainSubmitFailed, redErr)
		}
		// Keep state="witnessed" with txHash11155111 recorded until WonReturnVault.completeRedeem confirms on 8283.
		order, err = r.store.UpdateReverseState(ctx, order.RedeemID, "witnessed", "", tx11155111.Hex(), att.Attestation.SourceBlockHash.Hex(), "")
		if err != nil {
			return order, err
		}
	}

	// Step 3: Verify Sepolia WonRedeem.Redeemed finality, sign RedeemCompleteDigest,
	// and call WonReturnVault.completeRedeem on StableNet (8283) so locked KRWC sweeps back to WonPool.
	if order.State == "witnessed" && order.TxHash11155111 != "" {
		var vaultRound uint64
		if rr, ok := r.submitter.(RedeemRoundReader); ok {
			if dynRound, rErr := rr.ReadRedeemRound(ctx, redeemID); rErr == nil {
				vaultRound = dynRound
			}
		}
		compAtt, err := r.witness.AttestReverseCompleteVerified(ctx, rq, redeemID, common.HexToHash(order.TxHash11155111), vaultRound)
		if err != nil {
			return order, err
		}
		r.stablenetMu.Lock()
		completeTx, compErr := r.submitter.SubmitCompleteRedeem(ctx, redeemID, compAtt.SepoliaBlockHash, compAtt.ValidUntil, compAtt.Signature)
		r.stablenetMu.Unlock()
		if errors.Is(compErr, ErrReceiptNotFinal) {
			return order, ErrReceiptNotFinal
		}
		if compErr != nil {
			return order, fmt.Errorf("%w: %v", ErrChainSubmitFailed, compErr)
		}
		order, err = r.store.UpdateReverseState(ctx, order.RedeemID, "usdc_redeemed_11155111", "", order.TxHash11155111, compAtt.SepoliaBlockHash.Hex(), "")
		if err != nil {
			return order, err
		}
		order.CompleteTxHash8283 = strings.ToLower(completeTx.Hex())
	}
	return order, nil
}

// ============================================================================
// Live EVM JSON-RPC Submitter (for Anvil / Sepolia / StableNet)
// ============================================================================

var (
	chargeDepositABI, _ = abi.JSON(strings.NewReader(`[
		{"inputs":[{"components":[{"name":"method","type":"uint8"},{"name":"usdc","type":"address"},{"name":"payer","type":"address"},{"name":"usdcAmount","type":"uint256"},{"name":"wonChainId","type":"uint256"},{"name":"pool","type":"address"},{"name":"won","type":"address"},{"name":"board","type":"address"},{"name":"wonAmount","type":"uint256"},{"name":"rate","type":"uint256"},{"name":"feeWon","type":"uint256"},{"name":"expiresAt","type":"uint64"},{"name":"payBy","type":"uint64"},{"name":"number","type":"bytes32"}],"name":"quote","type":"tuple"},{"name":"quoteSignature","type":"bytes"},{"name":"authorization","type":"bytes"}],"name":"depositWithAuthorization","outputs":[{"name":"id","type":"bytes32"}],"stateMutability":"nonpayable","type":"function"},
		{"inputs":[{"name":"id","type":"bytes32"},{"name":"wonBlockHash","type":"bytes32"},{"name":"until","type":"uint256"},{"name":"witnessSignature","type":"bytes"}],"name":"complete","outputs":[],"stateMutability":"nonpayable","type":"function"},
		{"inputs":[{"name":"id","type":"bytes32"}],"name":"depositOf","outputs":[{"components":[{"name":"payer","type":"address"},{"name":"board","type":"address"},{"name":"usdcAmount","type":"uint256"},{"name":"left","type":"uint256"},{"name":"wonAmount","type":"uint256"},{"name":"rate","type":"uint256"},{"name":"depositedAt","type":"uint64"},{"name":"payBy","type":"uint64"},{"name":"completedAt","type":"uint64"},{"name":"rejectedAt","type":"uint64"},{"name":"contestedAt","type":"uint64"},{"name":"round","type":"uint32"},{"name":"rejected","type":"bool"},{"name":"settled","type":"bool"},{"name":"state","type":"uint8"}],"name":"","type":"tuple"}],"stateMutability":"view","type":"function"}
	]`))
	wonPoolABI, _ = abi.JSON(strings.NewReader(`[
		{"inputs":[{"components":[{"name":"chainId","type":"uint256"},{"name":"deposit","type":"address"}],"name":"origin","type":"tuple"},{"components":[{"name":"method","type":"uint8"},{"name":"usdc","type":"address"},{"name":"payer","type":"address"},{"name":"usdcAmount","type":"uint256"},{"name":"wonChainId","type":"uint256"},{"name":"pool","type":"address"},{"name":"won","type":"address"},{"name":"board","type":"address"},{"name":"wonAmount","type":"uint256"},{"name":"rate","type":"uint256"},{"name":"feeWon","type":"uint256"},{"name":"expiresAt","type":"uint64"},{"name":"payBy","type":"uint64"},{"name":"number","type":"bytes32"}],"name":"quote","type":"tuple"},{"name":"quoteSignature","type":"bytes"},{"components":[{"name":"fast","type":"bool"},{"name":"sourceBlockHash","type":"bytes32"},{"name":"until","type":"uint256"}],"name":"confirmation","type":"tuple"},{"name":"witnessSignature","type":"bytes"}],"name":"pay","outputs":[],"stateMutability":"nonpayable","type":"function"}
	]`))
	wonReturnVaultABI, _ = abi.JSON(strings.NewReader(`[
		{"inputs":[{"components":[{"name":"originDepositId","type":"bytes32"},{"name":"board","type":"address"},{"name":"beneficiary","type":"address"},{"name":"wonAmount","type":"uint256"},{"name":"usdcAmount","type":"uint256"},{"name":"rate","type":"uint256"},{"name":"quoteExpiry","type":"uint64"},{"name":"salt","type":"bytes32"}],"name":"quote","type":"tuple"},{"name":"quoterSig","type":"bytes"},{"name":"validAfter","type":"uint256"},{"name":"validBefore","type":"uint256"},{"name":"authNonce","type":"bytes32"},{"name":"v","type":"uint8"},{"name":"r","type":"bytes32"},{"name":"s","type":"bytes32"}],"name":"initiateRedeemWithReceiveAuthorization","outputs":[{"name":"redeemId","type":"bytes32"}],"stateMutability":"nonpayable","type":"function"},
		{"inputs":[{"name":"redeemId","type":"bytes32"},{"name":"sepoliaBlockHash","type":"bytes32"},{"name":"until","type":"uint256"},{"name":"witnessSignature","type":"bytes"}],"name":"completeRedeem","outputs":[],"stateMutability":"nonpayable","type":"function"},
		{"inputs":[{"name":"redeemId","type":"bytes32"}],"name":"redeemOf","outputs":[{"components":[{"name":"originDepositId","type":"bytes32"},{"name":"board","type":"address"},{"name":"beneficiary","type":"address"},{"name":"wonAmount","type":"uint256"},{"name":"assetAmount","type":"uint256"},{"name":"usdcAmount","type":"uint256"},{"name":"rate","type":"uint256"},{"name":"quoteExpiry","type":"uint64"},{"name":"initiatedAt","type":"uint64"},{"name":"round","type":"uint32"},{"name":"state","type":"uint8"}],"name":"","type":"tuple"}],"stateMutability":"view","type":"function"}
	]`))
	wonRedeemABI, _ = abi.JSON(strings.NewReader(`[
		{"inputs":[{"components":[{"name":"originDepositId","type":"bytes32"},{"name":"board","type":"address"},{"name":"beneficiary","type":"address"},{"name":"wonAmount","type":"uint256"},{"name":"usdcAmount","type":"uint256"},{"name":"rate","type":"uint256"},{"name":"quoteExpiry","type":"uint64"},{"name":"salt","type":"bytes32"}],"name":"quote","type":"tuple"},{"name":"quoterSig","type":"bytes"},{"components":[{"name":"redeemId","type":"bytes32"},{"name":"sourceChainId","type":"uint256"},{"name":"vaultContract","type":"address"},{"name":"sourceBlockHash","type":"bytes32"},{"name":"sourceBlockNumber","type":"uint64"},{"name":"validUntil","type":"uint64"}],"name":"att","type":"tuple"},{"name":"witnessSig","type":"bytes"}],"name":"redeem","outputs":[{"name":"redeemId","type":"bytes32"}],"stateMutability":"nonpayable","type":"function"},
		{"inputs":[{"name":"depositIds","type":"bytes32[]"},{"name":"amounts","type":"uint256[]"},{"components":[{"name":"originDepositId","type":"bytes32"},{"name":"board","type":"address"},{"name":"beneficiary","type":"address"},{"name":"wonAmount","type":"uint256"},{"name":"usdcAmount","type":"uint256"},{"name":"rate","type":"uint256"},{"name":"quoteExpiry","type":"uint64"},{"name":"salt","type":"bytes32"}],"name":"quote","type":"tuple"},{"name":"quoterSig","type":"bytes"},{"components":[{"name":"redeemId","type":"bytes32"},{"name":"sourceChainId","type":"uint256"},{"name":"vaultContract","type":"address"},{"name":"sourceBlockHash","type":"bytes32"},{"name":"sourceBlockNumber","type":"uint64"},{"name":"validUntil","type":"uint64"}],"name":"att","type":"tuple"},{"name":"witnessSig","type":"bytes"}],"name":"redeemFromMultipleDeposits","outputs":[{"name":"redeemId","type":"bytes32"}],"stateMutability":"nonpayable","type":"function"}
	]`))
)

// EVMChainSubmitter packs, estimates gas, signs, broadcasts, and polls receipts via go-ethereum ethclient.
type EVMChainSubmitter struct {
	Sepolia        *ethclient.Client
	StableNet      *ethclient.Client
	RelayerKey     *ecdsa.PrivateKey
	RelayerSigner  DigestSigner
	Metadata       TokenMetadataReader
	Deployment     DeploymentConfig
	ReceiptTimeout time.Duration
	PollInterval   time.Duration
}

func (e *EVMChainSubmitter) resolveMetadata(ctx context.Context) TokenMetadata {
	if e.Metadata != nil {
		return e.Metadata.ReadTokenMetadata(ctx)
	}
	base := defaultTokenMetadata(e.Deployment)
	meta := base
	meta.USDCName = ReadTokenName(ctx, e.Sepolia, e.Deployment.SepoliaUSDCAddr, base.USDCName)
	meta.USDCVersion = ReadTokenVersion(ctx, e.Sepolia, e.Deployment.SepoliaUSDCAddr, base.USDCVersion)
	meta.USDCDecimals = ReadTokenDecimals(ctx, e.Sepolia, e.Deployment.SepoliaUSDCAddr, base.USDCDecimals)
	meta.KRWCName = ReadTokenName(ctx, e.StableNet, e.Deployment.WonAssetAddr, base.KRWCName)
	meta.KRWCVersion = ReadTokenVersion(ctx, e.StableNet, e.Deployment.WonAssetAddr, base.KRWCVersion)
	meta.KRWCDecimals = ReadTokenDecimals(ctx, e.StableNet, e.Deployment.WonAssetAddr, base.KRWCDecimals)
	if e.StableNet != nil && e.Deployment.WonPoolAddr != (common.Address{}) {
		if scale, err := callUint256(ctx, e.StableNet, e.Deployment.WonPoolAddr, wonPoolReadABI, "unitScale"); err == nil && scale != nil && scale.Sign() > 0 {
			meta.KRWCUnitScale = scale
		} else {
			meta.KRWCUnitScale = fallbackUnitScale(meta.KRWCDecimals)
		}
	} else {
		meta.KRWCUnitScale = fallbackUnitScale(meta.KRWCDecimals)
	}
	return meta
}

func (e *EVMChainSubmitter) relayerFrom() (common.Address, error) {
	if e.RelayerSigner != nil {
		addr := e.RelayerSigner.Address()
		if addr == (common.Address{}) {
			return common.Address{}, ErrChainSubmitFailed
		}
		return addr, nil
	}
	if e.RelayerKey != nil {
		return crypto.PubkeyToAddress(e.RelayerKey.PublicKey), nil
	}
	return common.Address{}, ErrChainSubmitFailed
}

func (e *EVMChainSubmitter) signTransaction(ctx context.Context, tx *types.Transaction, txSigner types.Signer) (*types.Transaction, error) {
	if e.RelayerSigner != nil {
		sig, err := e.RelayerSigner.SignDigest(ctx, txSigner.Hash(tx))
		if err != nil || len(sig) != 65 {
			return nil, ErrChainSubmitFailed
		}
		norm := make([]byte, 65)
		copy(norm, sig)
		if norm[64] >= 27 {
			norm[64] -= 27
		}
		return tx.WithSignature(txSigner, norm)
	}
	if e.RelayerKey == nil {
		return nil, ErrChainSubmitFailed
	}
	return types.SignTx(tx, txSigner, e.RelayerKey)
}

func (e *EVMChainSubmitter) receiptTimeout() time.Duration {
	if e.ReceiptTimeout > 0 {
		return e.ReceiptTimeout
	}
	return defaultReceiptTimeout
}

func (e *EVMChainSubmitter) pollInterval() time.Duration {
	if e.PollInterval > 0 {
		return e.PollInterval
	}
	return defaultPollInterval
}

func clampGasLimit(estimated uint64) uint64 {
	// Add 20% headroom to dynamic gas estimate while clamping to safe [minGasLimit, maxGasLimit].
	padded := estimated + estimated/5
	if padded < minGasLimit {
		return minGasLimit
	}
	if padded > maxGasLimit {
		return maxGasLimit
	}
	return padded
}

func (e *EVMChainSubmitter) sendTx(ctx context.Context, client *ethclient.Client, chainID uint64, to common.Address, data []byte) (common.Hash, error) {
	if client == nil {
		return common.Hash{}, ErrChainSubmitFailed
	}
	from, err := e.relayerFrom()
	if err != nil {
		return common.Hash{}, err
	}
	nonce, err := client.PendingNonceAt(ctx, from)
	if err != nil {
		return common.Hash{}, err
	}
	gasPrice, err := client.SuggestGasPrice(ctx)
	if err != nil {
		gasPrice = big.NewInt(1_000_000_000)
	}

	gasLimit := fallbackGasLimit
	est, estErr := client.EstimateGas(ctx, ethereum.CallMsg{
		From:  from,
		To:    &to,
		Value: big.NewInt(0),
		Data:  data,
	})
	if estErr == nil && est > 0 {
		gasLimit = clampGasLimit(est)
	} else if estErr != nil {
		lower := strings.ToLower(estErr.Error())
		if strings.Contains(lower, "revert") || strings.Contains(lower, "execution") {
			return common.Hash{}, fmt.Errorf("%w: gas estimation reverted: %v", ErrChainSubmitFailed, estErr)
		}
	}

	tx := types.NewTransaction(nonce, to, big.NewInt(0), gasLimit, gasPrice, data)
	signer := types.LatestSignerForChainID(new(big.Int).SetUint64(chainID))
	signed, err := e.signTransaction(ctx, tx, signer)
	if err != nil {
		return common.Hash{}, err
	}
	if err := client.SendTransaction(ctx, signed); err != nil {
		return common.Hash{}, err
	}
	txHash := signed.Hash()

	// Poll for mined receipt with bounded timeout; never treat broadcast alone as finality.
	waitCtx, cancel := context.WithTimeout(ctx, e.receiptTimeout())
	defer cancel()
	ticker := time.NewTicker(e.pollInterval())
	defer ticker.Stop()

	for {
		receipt, rErr := client.TransactionReceipt(waitCtx, txHash)
		if rErr == nil && receipt != nil {
			if receipt.Status != types.ReceiptStatusSuccessful {
				return txHash, fmt.Errorf("%w: transaction %s reverted on-chain", ErrChainSubmitFailed, txHash.Hex())
			}
			return txHash, nil
		}
		if rErr != nil && !isNotFoundErr(rErr) && errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
			return txHash, ErrReceiptNotFinal
		}
		select {
		case <-waitCtx.Done():
			return txHash, ErrReceiptNotFinal
		case <-ticker.C:
		}
	}
}

type abiDepositRecord struct {
	Payer       common.Address
	Board       common.Address
	UsdcAmount  *big.Int
	Left        *big.Int
	WonAmount   *big.Int
	Rate        *big.Int
	DepositedAt uint64
	PayBy       uint64
	CompletedAt uint64
	RejectedAt  uint64
	ContestedAt uint64
	Round       uint32
	Rejected    bool
	Settled     bool
	State       uint8
}

func (e *EVMChainSubmitter) readDepositRecord(ctx context.Context, depositID common.Hash) (abiDepositRecord, error) {
	if e == nil || e.Sepolia == nil || e.Deployment.ChargeDepositAddr == (common.Address{}) {
		return abiDepositRecord{}, ErrChainSubmitFailed
	}
	calldata, err := chargeDepositABI.Pack("depositOf", [32]byte(depositID))
	if err != nil {
		return abiDepositRecord{}, err
	}
	raw, err := e.Sepolia.CallContract(ctx, ethereum.CallMsg{To: &e.Deployment.ChargeDepositAddr, Data: calldata}, nil)
	if err != nil {
		return abiDepositRecord{}, err
	}
	var rec abiDepositRecord
	if err := chargeDepositABI.UnpackIntoInterface(&rec, "depositOf", raw); err != nil {
		return abiDepositRecord{}, err
	}
	return rec, nil
}

// ReadDepositRound queries live ChargeDeposit.depositOf(id).round on Sepolia (11155111).
func (e *EVMChainSubmitter) ReadDepositRound(ctx context.Context, depositID common.Hash) (uint64, error) {
	rec, err := e.readDepositRecord(ctx, depositID)
	if err != nil {
		return 0, err
	}
	return uint64(rec.Round), nil
}

// ReadDepositLeft queries live ChargeDeposit.depositOf(id).left on Sepolia (11155111).
func (e *EVMChainSubmitter) ReadDepositLeft(ctx context.Context, depositID common.Hash) (*big.Int, error) {
	rec, err := e.readDepositRecord(ctx, depositID)
	if err != nil {
		return nil, err
	}
	if rec.Left == nil {
		return new(big.Int), nil
	}
	return new(big.Int).Set(rec.Left), nil
}

type abiRedeemRecord struct {
	OriginDepositId [32]byte
	Board           common.Address
	Beneficiary     common.Address
	WonAmount       *big.Int
	AssetAmount     *big.Int
	UsdcAmount      *big.Int
	Rate            *big.Int
	QuoteExpiry     uint64
	InitiatedAt     uint64
	Round           uint32
	State           uint8
}

// ReadRedeemRound queries live WonReturnVault.redeemOf(redeemId).round on StableNet (8283).
func (e *EVMChainSubmitter) ReadRedeemRound(ctx context.Context, redeemID common.Hash) (uint64, error) {
	if e == nil || e.StableNet == nil || e.Deployment.ReturnVaultAddr == (common.Address{}) {
		return 0, ErrChainSubmitFailed
	}
	calldata, err := wonReturnVaultABI.Pack("redeemOf", [32]byte(redeemID))
	if err != nil {
		return 0, err
	}
	raw, err := e.StableNet.CallContract(ctx, ethereum.CallMsg{To: &e.Deployment.ReturnVaultAddr, Data: calldata}, nil)
	if err != nil {
		return 0, err
	}
	var rec abiRedeemRecord
	if err := wonReturnVaultABI.UnpackIntoInterface(&rec, "redeemOf", raw); err != nil {
		return 0, err
	}
	return uint64(rec.Round), nil
}

// ReadUSDCVersion reads Sepolia USDC ERC-20 version() dynamically, falling back to "1".
func (e *EVMChainSubmitter) ReadUSDCVersion(ctx context.Context) string {
	return ReadTokenVersion(ctx, e.Sepolia, e.Deployment.SepoliaUSDCAddr, "1")
}

// ReadWonTokenVersion reads StableNet KRWC ERC-20 version() dynamically, falling back to "1".
func (e *EVMChainSubmitter) ReadWonTokenVersion(ctx context.Context) string {
	return ReadTokenVersion(ctx, e.StableNet, e.Deployment.WonAssetAddr, "1")
}

type abiQuote struct {
	Method     uint8
	Usdc       common.Address
	Payer      common.Address
	UsdcAmount *big.Int
	WonChainId *big.Int
	Pool       common.Address
	Won        common.Address
	Board      common.Address
	WonAmount  *big.Int
	Rate       *big.Int
	FeeWon     *big.Int
	ExpiresAt  uint64
	PayBy      uint64
	Number     [32]byte
}

func toABIQuote(q charge.Quote) abiQuote {
	return abiQuote{
		Method: q.Method, Usdc: q.USDC, Payer: q.Payer, UsdcAmount: q.USDCAmount,
		WonChainId: q.WonChainID, Pool: q.Pool, Won: q.Won, Board: q.Board,
		WonAmount: q.WonAmount, Rate: q.Rate, FeeWon: q.FeeWon,
		ExpiresAt: q.ExpiresAt, PayBy: q.PayBy, Number: q.Number,
	}
}

type abiRedeemQuote struct {
	OriginDepositId [32]byte
	Board           common.Address
	Beneficiary     common.Address
	WonAmount       *big.Int
	UsdcAmount      *big.Int
	Rate            *big.Int
	QuoteExpiry     uint64
	Salt            [32]byte
}

func toABIRedeemQuote(q charge.RedeemOrderQuote) abiRedeemQuote {
	return abiRedeemQuote{
		OriginDepositId: q.OriginDepositID, Board: q.Board, Beneficiary: q.Beneficiary,
		WonAmount: q.WonAmount, UsdcAmount: q.USDCAmount, Rate: q.Rate,
		QuoteExpiry: q.QuoteExpiry, Salt: q.Salt,
	}
}

type abiWitnessAttestation struct {
	RedeemId          [32]byte
	SourceChainId     *big.Int
	VaultContract     common.Address
	SourceBlockHash   [32]byte
	SourceBlockNumber uint64
	ValidUntil        uint64
}

func toABIAttestation(att ReverseAttestation) abiWitnessAttestation {
	return abiWitnessAttestation{
		RedeemId: att.Attestation.RedeemID, SourceChainId: att.Attestation.SourceChainID,
		VaultContract: att.Attestation.VaultContract, SourceBlockHash: att.Attestation.SourceBlockHash,
		SourceBlockNumber: att.Attestation.SourceBlockNumber, ValidUntil: att.Attestation.ValidUntil,
	}
}

func (e *EVMChainSubmitter) SubmitDepositWithAuthorization(ctx context.Context, q charge.Quote, quoterSig, authSig []byte) (common.Hash, error) {
	if len(authSig) != 65 {
		return common.Hash{}, ErrInvalidAuthSig
	}
	sepDomain, err := charge.Domain(new(big.Int).SetUint64(e.Deployment.SourceChainID), e.Deployment.ChargeDepositAddr)
	if err != nil {
		return common.Hash{}, ErrInvalidAuthSig
	}
	depositID, err := charge.QuoteDigest(sepDomain, q)
	if err != nil {
		return common.Hash{}, ErrInvalidAuthSig
	}
	meta := e.resolveMetadata(ctx)
	authDigest, err := charge.ReceiveWithAuthorizationDigest(
		meta.USDCName, meta.USDCVersion,
		new(big.Int).SetUint64(e.Deployment.SourceChainID),
		q.USDC, q.Payer, e.Deployment.ChargeDepositAddr,
		q.USDCAmount, big.NewInt(0), new(big.Int).SetUint64(q.ExpiresAt), depositID,
	)
	if err != nil || !charge.VerifySignature(authDigest, authSig, q.Payer) {
		return common.Hash{}, ErrInvalidAuthSig
	}
	data, err := chargeDepositABI.Pack("depositWithAuthorization", toABIQuote(q), quoterSig, authSig)
	if err != nil {
		return common.Hash{}, err
	}
	return e.sendTx(ctx, e.Sepolia, e.Deployment.SourceChainID, e.Deployment.ChargeDepositAddr, data)
}

func (e *EVMChainSubmitter) SubmitWonPoolPay(ctx context.Context, originChainID *big.Int, originDeposit common.Address, q charge.Quote, quoterSig []byte, conf ForwardConfirmation) (common.Hash, error) {
	origin := struct {
		ChainId *big.Int
		Deposit common.Address
	}{ChainId: originChainID, Deposit: originDeposit}
	confTuple := struct {
		Fast            bool
		SourceBlockHash [32]byte
		Until           *big.Int
	}{Fast: conf.Fast, SourceBlockHash: conf.SourceBlockHash, Until: conf.Until}
	data, err := wonPoolABI.Pack("pay", origin, toABIQuote(q), quoterSig, confTuple, conf.Signature)
	if err != nil {
		return common.Hash{}, err
	}
	return e.sendTx(ctx, e.StableNet, e.Deployment.WonChainID, e.Deployment.WonPoolAddr, data)
}

func (e *EVMChainSubmitter) SubmitChargeComplete(ctx context.Context, depositID common.Hash, att PaidAttestation) (common.Hash, error) {
	data, err := chargeDepositABI.Pack("complete", [32]byte(depositID), [32]byte(att.WonBlockHash), att.Until, att.Signature)
	if err != nil {
		return common.Hash{}, err
	}
	return e.sendTx(ctx, e.Sepolia, e.Deployment.SourceChainID, e.Deployment.ChargeDepositAddr, data)
}

func (e *EVMChainSubmitter) SubmitInitiateRedeem(ctx context.Context, rq charge.RedeemOrderQuote, quoterSig []byte, validAfter, validBefore *big.Int, authNonce common.Hash, authSig []byte) (common.Hash, error) {
	if len(authSig) != 65 {
		return common.Hash{}, ErrInvalidAuthSig
	}
	meta := e.resolveMetadata(ctx)
	scale := meta.KRWCUnitScale
	if scale == nil || scale.Sign() <= 0 {
		scale = fallbackUnitScale(meta.KRWCDecimals)
	}
	assetAmt := new(big.Int).Mul(rq.WonAmount, scale)
	authDigest, err := charge.ReceiveWithAuthorizationDigest(
		meta.KRWCName, meta.KRWCVersion,
		new(big.Int).SetUint64(e.Deployment.WonChainID),
		e.Deployment.WonAssetAddr, rq.Board, e.Deployment.ReturnVaultAddr,
		assetAmt, validAfter, validBefore, authNonce,
	)
	if err != nil || !charge.VerifySignature(authDigest, authSig, rq.Board) {
		return common.Hash{}, ErrInvalidAuthSig
	}
	var r32, s32 [32]byte
	copy(r32[:], authSig[:32])
	copy(s32[:], authSig[32:64])
	v := authSig[64]
	data, err := wonReturnVaultABI.Pack("initiateRedeemWithReceiveAuthorization", toABIRedeemQuote(rq), quoterSig, validAfter, validBefore, [32]byte(authNonce), v, r32, s32)
	if err != nil {
		return common.Hash{}, err
	}
	return e.sendTx(ctx, e.StableNet, e.Deployment.WonChainID, e.Deployment.ReturnVaultAddr, data)
}

func (e *EVMChainSubmitter) SubmitWonRedeem(ctx context.Context, rq charge.RedeemOrderQuote, quoterSig []byte, att ReverseAttestation) (common.Hash, error) {
	data, err := wonRedeemABI.Pack("redeem", toABIRedeemQuote(rq), quoterSig, toABIAttestation(att), att.Signature)
	if err != nil {
		return common.Hash{}, err
	}
	return e.sendTx(ctx, e.Sepolia, e.Deployment.SourceChainID, e.Deployment.WonRedeemAddr, data)
}

func (e *EVMChainSubmitter) SubmitWonRedeemFromMultipleDeposits(ctx context.Context, depositIDs []common.Hash, amounts []*big.Int, rq charge.RedeemOrderQuote, quoterSig []byte, att ReverseAttestation) (common.Hash, error) {
	rawIDs := make([][32]byte, len(depositIDs))
	for i, id := range depositIDs {
		rawIDs[i] = [32]byte(id)
	}
	data, err := wonRedeemABI.Pack("redeemFromMultipleDeposits", rawIDs, amounts, toABIRedeemQuote(rq), quoterSig, toABIAttestation(att), att.Signature)
	if err != nil {
		return common.Hash{}, err
	}
	return e.sendTx(ctx, e.Sepolia, e.Deployment.SourceChainID, e.Deployment.WonRedeemAddr, data)
}

// SubmitCompleteRedeem calls WonReturnVault.completeRedeem(redeemId, sepoliaBlockHash, validUntil, witnessSig)
// on StableNet (8283) so locked KRWC sweeps from the vault back to WonPool (reserveSink).
func (e *EVMChainSubmitter) SubmitCompleteRedeem(ctx context.Context, redeemID, sepoliaBlockHash common.Hash, validUntil *big.Int, witnessSig []byte) (common.Hash, error) {
	data, err := wonReturnVaultABI.Pack("completeRedeem", [32]byte(redeemID), [32]byte(sepoliaBlockHash), validUntil, witnessSig)
	if err != nil {
		return common.Hash{}, err
	}
	return e.sendTx(ctx, e.StableNet, e.Deployment.WonChainID, e.Deployment.ReturnVaultAddr, data)
}

// ============================================================================
// Simulated Dual-Chain Verifier + Submitter + LiquidityReader (Local Dev & Tests)
// ============================================================================

// SimulatedDualChain verifies all EIP-712 quoter & witness signatures cryptographically
// using packages/protocol/go/charge and models Sepolia (11155111) + StableNet (8283) state.
type SimulatedDualChain struct {
	mu                sync.RWMutex
	deployment        DeploymentConfig
	quoterAddr        common.Address
	witnessAddr       common.Address
	wonPoolWon        *big.Int // in 0.01 won
	vaultLockedWon    *big.Int // in 0.01 won locked in WonReturnVault awaiting completeRedeem
	chargeDepUSDC     *big.Int // in 1e-6 USDC
	blockNum          uint64
	deposits          map[common.Hash]FinalizedEvidence
	depositLeft       map[common.Hash]*big.Int
	depositRounds     map[common.Hash]uint64
	paid              map[common.Hash]FinalizedEvidence
	completed         map[common.Hash]bool
	redeemLocked      map[common.Hash]FinalizedEvidence
	redeemLockedWon   map[common.Hash]*big.Int
	redeemRounds      map[common.Hash]uint64
	redeemed          map[common.Hash]FinalizedEvidence
	redeemCompleted   map[common.Hash]bool
	MultiRedeemCalls  int
	VerifyAuthSig     bool // optional strict EIP-3009 check for test tokens
	SepoliaUSDName    string
	SepoliaUSDVersion string
	WonTokenName      string
	WonTokenVersion   string
}

// NewSimulatedDualChain creates a deterministic dual-chain simulator with initial liquidity.
func NewSimulatedDualChain(deployment DeploymentConfig, quoterAddr, witnessAddr common.Address, wonPoolWon, chargeDepUSDC *big.Int) *SimulatedDualChain {
	if wonPoolWon == nil {
		wonPoolWon = big.NewInt(500_000_000) // 5,000,000 KRW
	}
	if chargeDepUSDC == nil {
		chargeDepUSDC = big.NewInt(50_000_000_000) // 50,000 USDC
	}
	return &SimulatedDualChain{
		deployment:        deployment,
		quoterAddr:        quoterAddr,
		witnessAddr:       witnessAddr,
		wonPoolWon:        new(big.Int).Set(wonPoolWon),
		vaultLockedWon:    new(big.Int),
		chargeDepUSDC:     new(big.Int).Set(chargeDepUSDC),
		blockNum:          1000,
		deposits:          make(map[common.Hash]FinalizedEvidence),
		depositLeft:       make(map[common.Hash]*big.Int),
		depositRounds:     make(map[common.Hash]uint64),
		paid:              make(map[common.Hash]FinalizedEvidence),
		completed:         make(map[common.Hash]bool),
		redeemLocked:      make(map[common.Hash]FinalizedEvidence),
		redeemLockedWon:   make(map[common.Hash]*big.Int),
		redeemRounds:      make(map[common.Hash]uint64),
		redeemed:          make(map[common.Hash]FinalizedEvidence),
		redeemCompleted:   make(map[common.Hash]bool),
		SepoliaUSDName:    "NU54 Test USD",
		SepoliaUSDVersion: "1",
		WonTokenName:      "NU54 Test KRW",
		WonTokenVersion:   "1",
	}
}

func (s *SimulatedDualChain) nextBlock(tag string, id common.Hash) (common.Hash, common.Hash, uint64) {
	s.blockNum++
	txHash := crypto.Keccak256Hash([]byte(tag), id[:], new(big.Int).SetUint64(s.blockNum).Bytes())
	blockHash := crypto.Keccak256Hash([]byte("block:"+tag), txHash[:])
	return txHash, blockHash, s.blockNum
}

func (s *SimulatedDualChain) WonPoolAvailableWon(_ context.Context) (*big.Int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return new(big.Int).Set(s.wonPoolWon), nil
}

func (s *SimulatedDualChain) ChargeDepositAvailableUSDC(_ context.Context) (*big.Int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return new(big.Int).Set(s.chargeDepUSDC), nil
}

// ReadTokenMetadata returns the simulated Sepolia USDC and StableNet KRWC EIP-712 domain metadata (Contract B).
func (s *SimulatedDualChain) ReadTokenMetadata(_ context.Context) TokenMetadata {
	s.mu.RLock()
	defer s.mu.RUnlock()
	base := defaultTokenMetadata(s.deployment)
	if isSafeDomainMetaString(s.SepoliaUSDName) {
		base.USDCName = s.SepoliaUSDName
	}
	if isSafeDomainMetaString(s.SepoliaUSDVersion) {
		base.USDCVersion = s.SepoliaUSDVersion
	}
	if isSafeDomainMetaString(s.WonTokenName) {
		base.KRWCName = s.WonTokenName
	}
	if isSafeDomainMetaString(s.WonTokenVersion) {
		base.KRWCVersion = s.WonTokenVersion
	}
	base.KRWCUnitScale = fallbackUnitScale(base.KRWCDecimals)
	return base
}

// VaultLockedWon returns the KRWC (in 0.01 won) currently locked inside WonReturnVault.
func (s *SimulatedDualChain) VaultLockedWon() *big.Int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return new(big.Int).Set(s.vaultLockedWon)
}

// IsRedeemCompleted reports whether WonReturnVault.completeRedeem confirmed for redeemID.
func (s *SimulatedDualChain) IsRedeemCompleted(redeemID common.Hash) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.redeemCompleted[redeemID]
}

// SetDepositRound overrides a deposit's on-chain round (for testing non-zero dynamic rounds).
func (s *SimulatedDualChain) SetDepositRound(depositID common.Hash, round uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.depositRounds[depositID] = round
}

// SetDepositLeft overrides a deposit's remaining unspent USDC (for testing split redemptions).
func (s *SimulatedDualChain) SetDepositLeft(depositID common.Hash, left *big.Int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.depositLeft[depositID] = new(big.Int).Set(left)
}

func (s *SimulatedDualChain) ReadDepositRound(_ context.Context, depositID common.Hash) (uint64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.depositRounds[depositID], nil
}

func (s *SimulatedDualChain) ReadDepositLeft(_ context.Context, depositID common.Hash) (*big.Int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if left, ok := s.depositLeft[depositID]; ok {
		return new(big.Int).Set(left), nil
	}
	return new(big.Int), nil
}

func (s *SimulatedDualChain) ReadRedeemRound(_ context.Context, redeemID common.Hash) (uint64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.redeemRounds[redeemID], nil
}

func (s *SimulatedDualChain) SubmitDepositWithAuthorization(_ context.Context, q charge.Quote, quoterSig, authSig []byte) (common.Hash, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sepDomain, err := charge.Domain(new(big.Int).SetUint64(s.deployment.SourceChainID), s.deployment.ChargeDepositAddr)
	if err != nil {
		return common.Hash{}, err
	}
	id, err := charge.QuoteDigest(sepDomain, q)
	if err != nil {
		return common.Hash{}, err
	}
	if !charge.VerifySignature(id, quoterSig, s.quoterAddr) {
		return common.Hash{}, errors.New("ChargeDeposit: invalid quoter signature")
	}
	if _, dup := s.deposits[id]; dup {
		return common.Hash{}, errors.New("ChargeDeposit: already deposited")
	}
	if s.VerifyAuthSig {
		ver := s.SepoliaUSDVersion
		if ver == "" {
			ver = "1"
		}
		authDigest, err := charge.ReceiveWithAuthorizationDigest(s.SepoliaUSDName, ver, new(big.Int).SetUint64(s.deployment.SourceChainID), q.USDC, q.Payer, s.deployment.ChargeDepositAddr, q.USDCAmount, big.NewInt(0), new(big.Int).SetUint64(q.ExpiresAt), id)
		if err != nil || !charge.VerifySignature(authDigest, authSig, q.Payer) {
			return common.Hash{}, ErrInvalidAuthSig
		}
	}
	txHash, blkHash, blkNum := s.nextBlock("deposit", id)
	s.deposits[id] = FinalizedEvidence{TxHash: txHash, BlockHash: blkHash, BlockNumber: blkNum, Finalized: true, Safe: true}
	s.depositLeft[id] = new(big.Int).Set(q.USDCAmount)
	s.chargeDepUSDC.Add(s.chargeDepUSDC, q.USDCAmount)
	return txHash, nil
}

func (s *SimulatedDualChain) SubmitWonPoolPay(_ context.Context, originChainID *big.Int, originDeposit common.Address, q charge.Quote, quoterSig []byte, conf ForwardConfirmation) (common.Hash, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sepDomain, _ := charge.Domain(originChainID, originDeposit)
	id, err := charge.QuoteDigest(sepDomain, q)
	if err != nil {
		return common.Hash{}, err
	}
	if !charge.VerifySignature(id, quoterSig, s.quoterAddr) {
		return common.Hash{}, errors.New("WonPool: invalid quoter signature")
	}
	poolDomain, _ := charge.Domain(new(big.Int).SetUint64(s.deployment.WonChainID), s.deployment.WonPoolAddr)
	confDigest, err := charge.ConfirmationDigest(poolDomain, id, conf.SourceBlockHash, conf.Fast, conf.Until)
	if err != nil || !charge.VerifySignature(confDigest, conf.Signature, s.witnessAddr) {
		return common.Hash{}, errors.New("WonPool: invalid witness signature")
	}
	if _, dup := s.paid[id]; dup {
		return common.Hash{}, errors.New("WonPool: already paid")
	}
	if s.wonPoolWon.Cmp(q.WonAmount) < 0 {
		return common.Hash{}, ErrInsufficientLiquidity
	}
	s.wonPoolWon.Sub(s.wonPoolWon, q.WonAmount)
	txHash, blkHash, blkNum := s.nextBlock("won_pay", id)
	s.paid[id] = FinalizedEvidence{TxHash: txHash, BlockHash: blkHash, BlockNumber: blkNum, Finalized: true, Safe: true, Fast: conf.Fast}
	return txHash, nil
}

func (s *SimulatedDualChain) SubmitChargeComplete(_ context.Context, depositID common.Hash, att PaidAttestation) (common.Hash, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	expectedRound := new(big.Int).SetUint64(s.depositRounds[depositID])
	if att.Round == nil || att.Round.Cmp(expectedRound) != 0 {
		return common.Hash{}, fmt.Errorf("ChargeDeposit: round mismatch (got %v want %v)", att.Round, expectedRound)
	}
	sepDomain, _ := charge.Domain(new(big.Int).SetUint64(s.deployment.SourceChainID), s.deployment.ChargeDepositAddr)
	paidDigest, err := charge.PaidDigest(sepDomain, depositID, att.WonBlockHash, expectedRound, att.Until)
	if err != nil || !charge.VerifySignature(paidDigest, att.Signature, s.witnessAddr) {
		return common.Hash{}, errors.New("ChargeDeposit: invalid witness paid signature")
	}
	s.completed[depositID] = true
	s.depositRounds[depositID]++
	txHash, _, _ := s.nextBlock("complete", depositID)
	return txHash, nil
}

func (s *SimulatedDualChain) SubmitInitiateRedeem(_ context.Context, rq charge.RedeemOrderQuote, quoterSig []byte, validAfter, validBefore *big.Int, authNonce common.Hash, authSig []byte) (common.Hash, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	vaultDomain, err := charge.RedeemDomain(new(big.Int).SetUint64(s.deployment.WonChainID), s.deployment.ReturnVaultAddr)
	if err != nil {
		return common.Hash{}, err
	}
	redeemID, err := charge.RedeemQuoteDigest(vaultDomain, rq)
	if err != nil {
		return common.Hash{}, err
	}
	if !charge.VerifySignature(redeemID, quoterSig, s.quoterAddr) {
		return common.Hash{}, errors.New("WonReturnVault: invalid quoter signature")
	}
	maxUsdc, err := charge.RedeemUsdcFor(rq.WonAmount, rq.Rate)
	if err != nil || rq.USDCAmount.Cmp(maxUsdc) > 0 {
		return common.Hash{}, errors.New("WonReturnVault: usdcAmount exceeds floor conversion")
	}
	if _, dup := s.redeemLocked[redeemID]; dup {
		return common.Hash{}, errors.New("WonReturnVault: already initiated")
	}
	if s.VerifyAuthSig {
		ver := s.WonTokenVersion
		if ver == "" {
			ver = "1"
		}
		scale := fallbackUnitScale(s.deployment.WonAssetDecimals)
		assetAmt := new(big.Int).Mul(rq.WonAmount, scale)
		authDigest, err := charge.ReceiveWithAuthorizationDigest(s.WonTokenName, ver, new(big.Int).SetUint64(s.deployment.WonChainID), s.deployment.WonAssetAddr, rq.Board, s.deployment.ReturnVaultAddr, assetAmt, validAfter, validBefore, authNonce)
		if err != nil || !charge.VerifySignature(authDigest, authSig, rq.Board) {
			return common.Hash{}, ErrInvalidAuthSig
		}
	}
	txHash, blkHash, blkNum := s.nextBlock("redeem_init", redeemID)
	s.redeemLocked[redeemID] = FinalizedEvidence{TxHash: txHash, BlockHash: blkHash, BlockNumber: blkNum, Finalized: true, Safe: true}
	s.redeemLockedWon[redeemID] = new(big.Int).Set(rq.WonAmount)
	s.redeemRounds[redeemID] = 0
	s.vaultLockedWon.Add(s.vaultLockedWon, rq.WonAmount)
	return txHash, nil
}

func (s *SimulatedDualChain) verifyWonRedeemLocked(rq charge.RedeemOrderQuote, quoterSig []byte, att ReverseAttestation) (common.Hash, error) {
	vaultDomain, _ := charge.RedeemDomain(new(big.Int).SetUint64(s.deployment.WonChainID), s.deployment.ReturnVaultAddr)
	redeemID, err := charge.RedeemQuoteDigest(vaultDomain, rq)
	if err != nil {
		return common.Hash{}, err
	}
	if att.Attestation.RedeemID != redeemID {
		return common.Hash{}, errors.New("WonRedeem: redeemId mismatch")
	}
	if !charge.VerifySignature(redeemID, quoterSig, s.quoterAddr) {
		return common.Hash{}, errors.New("WonRedeem: invalid quoter signature")
	}
	redeemDomain, _ := charge.RedeemDomain(new(big.Int).SetUint64(s.deployment.SourceChainID), s.deployment.WonRedeemAddr)
	wDigest, err := charge.WitnessDigest(redeemDomain, att.Attestation)
	if err != nil || !charge.VerifySignature(wDigest, att.Signature, s.witnessAddr) {
		return common.Hash{}, errors.New("WonRedeem: invalid witness signature")
	}
	if _, already := s.redeemed[redeemID]; already {
		return common.Hash{}, errors.New("WonRedeem: already redeemed")
	}
	if s.chargeDepUSDC.Cmp(rq.USDCAmount) < 0 {
		return common.Hash{}, ErrInsufficientLiquidity
	}
	return redeemID, nil
}

func (s *SimulatedDualChain) SubmitWonRedeem(_ context.Context, rq charge.RedeemOrderQuote, quoterSig []byte, att ReverseAttestation) (common.Hash, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if rq.OriginDepositID == (common.Hash{}) {
		return common.Hash{}, errors.New("WonRedeem: originDepositId required for single redeem")
	}
	redeemID, err := s.verifyWonRedeemLocked(rq, quoterSig, att)
	if err != nil {
		return common.Hash{}, err
	}
	if left, ok := s.depositLeft[rq.OriginDepositID]; ok {
		if left.Cmp(rq.USDCAmount) < 0 {
			return common.Hash{}, ErrInsufficientLiquidity
		}
		left.Sub(left, rq.USDCAmount)
	}
	s.chargeDepUSDC.Sub(s.chargeDepUSDC, rq.USDCAmount)
	txHash, blkHash, blkNum := s.nextBlock("won_redeem", redeemID)
	s.redeemed[redeemID] = FinalizedEvidence{TxHash: txHash, BlockHash: blkHash, BlockNumber: blkNum, Finalized: true, Safe: true}
	return txHash, nil
}

func (s *SimulatedDualChain) SubmitWonRedeemFromMultipleDeposits(_ context.Context, depositIDs []common.Hash, amounts []*big.Int, rq charge.RedeemOrderQuote, quoterSig []byte, att ReverseAttestation) (common.Hash, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(depositIDs) == 0 || len(depositIDs) != len(amounts) || len(depositIDs) > maxSplitDeposits {
		return common.Hash{}, errors.New("WonRedeem: invalid split")
	}
	if rq.OriginDepositID != (common.Hash{}) && depositIDs[0] != rq.OriginDepositID {
		return common.Hash{}, errors.New("WonRedeem: originDepositId must be first split entry")
	}
	seen := make(map[common.Hash]bool, len(depositIDs))
	sum := new(big.Int)
	for i, id := range depositIDs {
		if id == (common.Hash{}) || amounts[i] == nil || amounts[i].Sign() <= 0 || seen[id] {
			return common.Hash{}, errors.New("WonRedeem: invalid split entry")
		}
		seen[id] = true
		if left, ok := s.depositLeft[id]; ok {
			if left.Cmp(amounts[i]) < 0 {
				return common.Hash{}, ErrInsufficientLiquidity
			}
		}
		sum.Add(sum, amounts[i])
	}
	if sum.Cmp(rq.USDCAmount) != 0 {
		return common.Hash{}, errors.New("WonRedeem: split sum mismatch")
	}
	redeemID, err := s.verifyWonRedeemLocked(rq, quoterSig, att)
	if err != nil {
		return common.Hash{}, err
	}
	for i, id := range depositIDs {
		if left, ok := s.depositLeft[id]; ok {
			left.Sub(left, amounts[i])
		}
	}
	s.chargeDepUSDC.Sub(s.chargeDepUSDC, rq.USDCAmount)
	s.MultiRedeemCalls++
	txHash, blkHash, blkNum := s.nextBlock("won_redeem_multi", redeemID)
	s.redeemed[redeemID] = FinalizedEvidence{TxHash: txHash, BlockHash: blkHash, BlockNumber: blkNum, Finalized: true, Safe: true}
	return txHash, nil
}

// SubmitCompleteRedeem models WonReturnVault.completeRedeem(redeemId, sepoliaBlockHash, validUntil, witnessSig)
// on StableNet (8283), verifying RedeemCompleteDigest and sweeping locked KRWC back to WonPool.
func (s *SimulatedDualChain) SubmitCompleteRedeem(_ context.Context, redeemID, sepoliaBlockHash common.Hash, validUntil *big.Int, witnessSig []byte) (common.Hash, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if redeemID == (common.Hash{}) || sepoliaBlockHash == (common.Hash{}) {
		return common.Hash{}, errors.New("WonReturnVault: invalid completeRedeem parameters")
	}
	lockedAmt, locked := s.redeemLockedWon[redeemID]
	if !locked || s.redeemCompleted[redeemID] {
		return common.Hash{}, errors.New("WonReturnVault: redeem not locked")
	}
	vaultDomain, err := charge.RedeemDomain(new(big.Int).SetUint64(s.deployment.WonChainID), s.deployment.ReturnVaultAddr)
	if err != nil {
		return common.Hash{}, err
	}
	round := new(big.Int).SetUint64(s.redeemRounds[redeemID])
	digest, err := charge.RedeemCompleteDigest(vaultDomain, redeemID, sepoliaBlockHash, round, validUntil)
	if err != nil || !charge.VerifySignature(digest, witnessSig, s.witnessAddr) {
		return common.Hash{}, errors.New("WonReturnVault: invalid witness completeRedeem signature")
	}
	s.redeemCompleted[redeemID] = true
	s.redeemRounds[redeemID]++
	s.vaultLockedWon.Sub(s.vaultLockedWon, lockedAmt)
	s.wonPoolWon.Add(s.wonPoolWon, lockedAmt)
	txHash, _, _ := s.nextBlock("redeem_complete", redeemID)
	return txHash, nil
}

func (s *SimulatedDualChain) VerifyDepositReceipt(_ context.Context, depositID, txHash common.Hash, _, _ common.Address, _ *big.Int, _ bool) (FinalizedEvidence, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ev, ok := s.deposits[depositID]
	if !ok || (txHash != (common.Hash{}) && ev.TxHash != txHash) {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	return ev, nil
}

func (s *SimulatedDualChain) VerifyWonPaidReceipt(_ context.Context, depositID, txHash common.Hash, _ common.Address, _ *big.Int) (FinalizedEvidence, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ev, ok := s.paid[depositID]
	if !ok || (txHash != (common.Hash{}) && ev.TxHash != txHash) {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	return ev, nil
}

func (s *SimulatedDualChain) VerifyRedeemInitiatedReceipt(_ context.Context, redeemID, txHash common.Hash, _, _ common.Address, _, _ *big.Int) (FinalizedEvidence, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ev, ok := s.redeemLocked[redeemID]
	if !ok || (txHash != (common.Hash{}) && ev.TxHash != txHash) {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	return ev, nil
}

func (s *SimulatedDualChain) VerifyWonRedeemedReceipt(_ context.Context, redeemID, txHash common.Hash, _ common.Address, _, _ *big.Int) (FinalizedEvidence, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ev, ok := s.redeemed[redeemID]
	if !ok || (txHash != (common.Hash{}) && ev.TxHash != txHash) {
		return FinalizedEvidence{}, ErrReceiptMismatch
	}
	return ev, nil
}
