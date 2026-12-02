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
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

var (
	ErrQuoteExpired      = errors.New("exchange: quote expired")
	ErrInvalidAuthSig    = errors.New("exchange: invalid EIP-3009 authorization signature")
	ErrChainSubmitFailed = errors.New("exchange: chain submission failed")
)

// ChainSubmitter executes the 5 cross-chain contract calls on Sepolia (11155111) and StableNet (8283).
type ChainSubmitter interface {
	SubmitDepositWithAuthorization(ctx context.Context, q charge.Quote, quoterSig, authSig []byte) (common.Hash, error)
	SubmitWonPoolPay(ctx context.Context, originChainID *big.Int, originDeposit common.Address, q charge.Quote, quoterSig []byte, conf ForwardConfirmation) (common.Hash, error)
	SubmitChargeComplete(ctx context.Context, depositID common.Hash, att PaidAttestation) (common.Hash, error)
	SubmitInitiateRedeem(ctx context.Context, rq charge.RedeemOrderQuote, quoterSig []byte, validAfter, validBefore *big.Int, authNonce common.Hash, authSig []byte) (common.Hash, error)
	SubmitWonRedeem(ctx context.Context, rq charge.RedeemOrderQuote, quoterSig []byte, att ReverseAttestation) (common.Hash, error)
}

// Relayer holds ONLY K_EXCH_RELAYER, serializing per-chain nonce usage and ensuring idempotent retries.
type Relayer struct {
	key        *ecdsa.PrivateKey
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

// NewRelayer constructs an isolated Relayer component.
func NewRelayer(
	relayerKey *ecdsa.PrivateKey,
	deployment DeploymentConfig,
	witness *Witness,
	submitter ChainSubmitter,
	breaker *CircuitBreaker,
	store Store,
	clock func() time.Time,
) (*Relayer, error) {
	if relayerKey == nil || witness == nil || submitter == nil || breaker == nil || store == nil {
		return nil, ErrInvalidExchangeInput
	}
	if clock == nil {
		clock = time.Now
	}
	return &Relayer{
		key:        relayerKey,
		address:    crypto.PubkeyToAddress(relayerKey.PublicKey),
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
		if payErr != nil {
			return order, fmt.Errorf("%w: %v", ErrChainSubmitFailed, payErr)
		}
		order, err = r.store.UpdateForwardState(ctx, order.DepositID, "won_paid", "", tx8283.Hex(), conf.SourceBlockHash.Hex(), "")
		if err != nil {
			return order, err
		}
	}

	// Step 4: Witness attests StableNet WonPool.Paid & Relayer calls ChargeDeposit.complete on Sepolia (11155111).
	if order.State == "won_paid" && order.TxHash8283 != "" {
		txWon := common.HexToHash(order.TxHash8283)
		paidAtt, err := r.witness.AttestForwardPaid(ctx, cq, depositID, txWon, 0)
		if err != nil {
			return order, err
		}
		r.sepoliaMu.Lock()
		_, compErr := r.submitter.SubmitChargeComplete(ctx, depositID, *paidAtt)
		r.sepoliaMu.Unlock()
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

// ReverseSubmitInput carries the board's 0x87 EIP-3009 authorization for WonReturnVault.
type ReverseSubmitInput struct {
	RedeemID    string `json:"redeemId"`
	ValidAfter  uint64 `json:"validAfter"`
	ValidBefore uint64 `json:"validBefore"`
	AuthNonce   string `json:"authNonce"`
	AuthSig     string `json:"authSig"`
}

// SubmitReverse locks KRWC in WonReturnVault (8283), gets independent WitnessAttestation, and redeems USDC via WonRedeem (11155111).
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
		if initErr != nil {
			updated, _ := r.store.UpdateReverseState(ctx, order.RedeemID, "failed", "", "", "", initErr.Error())
			return updated, fmt.Errorf("%w: %v", ErrChainSubmitFailed, initErr)
		}
		order, err = r.store.UpdateReverseState(ctx, order.RedeemID, "won_locked_8283", tx8283.Hex(), "", "", "")
		if err != nil {
			return order, err
		}
	}

	// Steps 2-3: Settle already-locked KRWC on Sepolia even if circuit breaker trips afterward.
	return r.settleInFlightReverse(ctx, order, rq, quoterSig)
}

func (r *Relayer) settleInFlightReverse(ctx context.Context, order RedeemSwapOrder, rq charge.RedeemOrderQuote, quoterSig []byte) (RedeemSwapOrder, error) {
	redeemID := common.HexToHash(order.RedeemID)
	if order.State == "won_locked_8283" || order.State == "witnessed" {
		tx8283 := common.HexToHash(order.TxHash8283)
		att, err := r.witness.AttestReverseRedeem(ctx, rq, redeemID, tx8283)
		if err != nil {
			return order, err
		}
		order, err = r.store.UpdateReverseState(ctx, order.RedeemID, "witnessed", "", "", att.Attestation.SourceBlockHash.Hex(), "")
		if err != nil {
			return order, err
		}
		r.sepoliaMu.Lock()
		tx11155111, redErr := r.submitter.SubmitWonRedeem(ctx, rq, quoterSig, *att)
		r.sepoliaMu.Unlock()
		if redErr != nil {
			return order, fmt.Errorf("%w: %v", ErrChainSubmitFailed, redErr)
		}
		order, err = r.store.UpdateReverseState(ctx, order.RedeemID, "usdc_redeemed_11155111", "", tx11155111.Hex(), att.Attestation.SourceBlockHash.Hex(), "")
		if err != nil {
			return order, err
		}
	}
	return order, nil
}

// ============================================================================
// Live EVM JSON-RPC Submitter (for Anvil / Sepolia / StableNet)
// ============================================================================

var (
	chargeDepositABI, _ = abi.JSON(strings.NewReader(`[
		{"inputs":[{"components":[{"name":"method","type":"uint8"},{"name":"usdc","type":"address"},{"name":"payer","type":"address"},{"name":"usdcAmount","type":"uint256"},{"name":"wonChainId","type":"uint256"},{"name":"pool","type":"address"},{"name":"won","type":"address"},{"name":"board","type":"address"},{"name":"wonAmount","type":"uint256"},{"name":"rate","type":"uint256"},{"name":"feeWon","type":"uint256"},{"name":"expiresAt","type":"uint64"},{"name":"payBy","type":"uint64"},{"name":"number","type":"bytes32"}],"name":"quote","type":"tuple"},{"name":"quoteSignature","type":"bytes"},{"name":"authorization","type":"bytes"}],"name":"depositWithAuthorization","outputs":[{"name":"id","type":"bytes32"}],"stateMutability":"nonpayable","type":"function"},
		{"inputs":[{"name":"id","type":"bytes32"},{"name":"wonBlockHash","type":"bytes32"},{"name":"until","type":"uint256"},{"name":"witnessSignature","type":"bytes"}],"name":"complete","outputs":[],"stateMutability":"nonpayable","type":"function"}
	]`))
	wonPoolABI, _ = abi.JSON(strings.NewReader(`[
		{"inputs":[{"components":[{"name":"chainId","type":"uint256"},{"name":"deposit","type":"address"}],"name":"origin","type":"tuple"},{"components":[{"name":"method","type":"uint8"},{"name":"usdc","type":"address"},{"name":"payer","type":"address"},{"name":"usdcAmount","type":"uint256"},{"name":"wonChainId","type":"uint256"},{"name":"pool","type":"address"},{"name":"won","type":"address"},{"name":"board","type":"address"},{"name":"wonAmount","type":"uint256"},{"name":"rate","type":"uint256"},{"name":"feeWon","type":"uint256"},{"name":"expiresAt","type":"uint64"},{"name":"payBy","type":"uint64"},{"name":"number","type":"bytes32"}],"name":"quote","type":"tuple"},{"name":"quoteSignature","type":"bytes"},{"components":[{"name":"fast","type":"bool"},{"name":"sourceBlockHash","type":"bytes32"},{"name":"until","type":"uint256"}],"name":"confirmation","type":"tuple"},{"name":"witnessSignature","type":"bytes"}],"name":"pay","outputs":[],"stateMutability":"nonpayable","type":"function"}
	]`))
	wonReturnVaultABI, _ = abi.JSON(strings.NewReader(`[
		{"inputs":[{"components":[{"name":"originDepositId","type":"bytes32"},{"name":"board","type":"address"},{"name":"beneficiary","type":"address"},{"name":"wonAmount","type":"uint256"},{"name":"usdcAmount","type":"uint256"},{"name":"rate","type":"uint256"},{"name":"quoteExpiry","type":"uint64"},{"name":"salt","type":"bytes32"}],"name":"quote","type":"tuple"},{"name":"quoterSig","type":"bytes"},{"name":"validAfter","type":"uint256"},{"name":"validBefore","type":"uint256"},{"name":"authNonce","type":"bytes32"},{"name":"v","type":"uint8"},{"name":"r","type":"bytes32"},{"name":"s","type":"bytes32"}],"name":"initiateRedeemWithAuthorization","outputs":[{"name":"redeemId","type":"bytes32"}],"stateMutability":"nonpayable","type":"function"}
	]`))
	wonRedeemABI, _ = abi.JSON(strings.NewReader(`[
		{"inputs":[{"components":[{"name":"originDepositId","type":"bytes32"},{"name":"board","type":"address"},{"name":"beneficiary","type":"address"},{"name":"wonAmount","type":"uint256"},{"name":"usdcAmount","type":"uint256"},{"name":"rate","type":"uint256"},{"name":"quoteExpiry","type":"uint64"},{"name":"salt","type":"bytes32"}],"name":"quote","type":"tuple"},{"name":"quoterSig","type":"bytes"},{"components":[{"name":"redeemId","type":"bytes32"},{"name":"sourceChainId","type":"uint256"},{"name":"vaultContract","type":"address"},{"name":"sourceBlockHash","type":"bytes32"},{"name":"sourceBlockNumber","type":"uint64"},{"name":"validUntil","type":"uint64"}],"name":"att","type":"tuple"},{"name":"witnessSig","type":"bytes"}],"name":"redeem","outputs":[{"name":"redeemId","type":"bytes32"}],"stateMutability":"nonpayable","type":"function"}
	]`))
)

// EVMChainSubmitter packs, signs, and broadcasts real EVM transactions via go-ethereum ethclient.
type EVMChainSubmitter struct {
	Sepolia    *ethclient.Client
	StableNet  *ethclient.Client
	RelayerKey *ecdsa.PrivateKey
	Deployment DeploymentConfig
}

func (e *EVMChainSubmitter) sendTx(ctx context.Context, client *ethclient.Client, chainID uint64, to common.Address, data []byte) (common.Hash, error) {
	if client == nil || e.RelayerKey == nil {
		return common.Hash{}, ErrChainSubmitFailed
	}
	from := crypto.PubkeyToAddress(e.RelayerKey.PublicKey)
	nonce, err := client.PendingNonceAt(ctx, from)
	if err != nil {
		return common.Hash{}, err
	}
	gasPrice, err := client.SuggestGasPrice(ctx)
	if err != nil {
		gasPrice = big.NewInt(1_000_000_000)
	}
	tx := types.NewTransaction(nonce, to, big.NewInt(0), 500_000, gasPrice, data)
	signer := types.LatestSignerForChainID(new(big.Int).SetUint64(chainID))
	signed, err := types.SignTx(tx, signer, e.RelayerKey)
	if err != nil {
		return common.Hash{}, err
	}
	if err := client.SendTransaction(ctx, signed); err != nil {
		return common.Hash{}, err
	}
	return signed.Hash(), nil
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

func (e *EVMChainSubmitter) SubmitDepositWithAuthorization(ctx context.Context, q charge.Quote, quoterSig, authSig []byte) (common.Hash, error) {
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
	var r32, s32 [32]byte
	copy(r32[:], authSig[:32])
	copy(s32[:], authSig[32:64])
	v := authSig[64]
	data, err := wonReturnVaultABI.Pack("initiateRedeemWithAuthorization", toABIRedeemQuote(rq), quoterSig, validAfter, validBefore, [32]byte(authNonce), v, r32, s32)
	if err != nil {
		return common.Hash{}, err
	}
	return e.sendTx(ctx, e.StableNet, e.Deployment.WonChainID, e.Deployment.ReturnVaultAddr, data)
}

func (e *EVMChainSubmitter) SubmitWonRedeem(ctx context.Context, rq charge.RedeemOrderQuote, quoterSig []byte, att ReverseAttestation) (common.Hash, error) {
	attTuple := struct {
		RedeemId          [32]byte
		SourceChainId     *big.Int
		VaultContract     common.Address
		SourceBlockHash   [32]byte
		SourceBlockNumber uint64
		ValidUntil        uint64
	}{
		RedeemId: att.Attestation.RedeemID, SourceChainId: att.Attestation.SourceChainID,
		VaultContract: att.Attestation.VaultContract, SourceBlockHash: att.Attestation.SourceBlockHash,
		SourceBlockNumber: att.Attestation.SourceBlockNumber, ValidUntil: att.Attestation.ValidUntil,
	}
	data, err := wonRedeemABI.Pack("redeem", toABIRedeemQuote(rq), quoterSig, attTuple, att.Signature)
	if err != nil {
		return common.Hash{}, err
	}
	return e.sendTx(ctx, e.Sepolia, e.Deployment.SourceChainID, e.Deployment.WonRedeemAddr, data)
}

// ============================================================================
// Simulated Dual-Chain Verifier + Submitter + LiquidityReader (Local Dev & Tests)
// ============================================================================

// SimulatedDualChain verifies all EIP-712 quoter & witness signatures cryptographically
// using packages/protocol/go/charge and models Sepolia (11155111) + StableNet (8283) state.
type SimulatedDualChain struct {
	mu             sync.RWMutex
	deployment     DeploymentConfig
	quoterAddr     common.Address
	witnessAddr    common.Address
	wonPoolWon     *big.Int // in 0.01 won
	chargeDepUSDC  *big.Int // in 1e-6 USDC
	blockNum       uint64
	deposits       map[common.Hash]FinalizedEvidence
	paid           map[common.Hash]FinalizedEvidence
	completed      map[common.Hash]bool
	redeemLocked   map[common.Hash]FinalizedEvidence
	redeemed       map[common.Hash]bool
	VerifyAuthSig  bool // optional strict EIP-3009 check for test tokens
	SepoliaUSDName string
	WonTokenName   string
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
		deployment:     deployment,
		quoterAddr:     quoterAddr,
		witnessAddr:    witnessAddr,
		wonPoolWon:     new(big.Int).Set(wonPoolWon),
		chargeDepUSDC:  new(big.Int).Set(chargeDepUSDC),
		blockNum:       1000,
		deposits:       make(map[common.Hash]FinalizedEvidence),
		paid:           make(map[common.Hash]FinalizedEvidence),
		completed:      make(map[common.Hash]bool),
		redeemLocked:   make(map[common.Hash]FinalizedEvidence),
		redeemed:       make(map[common.Hash]bool),
		SepoliaUSDName: "NU54 Test USD",
		WonTokenName:   "NU54 Test KRW",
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
		authDigest, err := charge.ReceiveWithAuthorizationDigest(s.SepoliaUSDName, "1", new(big.Int).SetUint64(s.deployment.SourceChainID), q.USDC, q.Payer, s.deployment.ChargeDepositAddr, q.USDCAmount, big.NewInt(0), new(big.Int).SetUint64(q.ExpiresAt), id)
		if err != nil || !charge.VerifySignature(authDigest, authSig, q.Payer) {
			return common.Hash{}, ErrInvalidAuthSig
		}
	}
	txHash, blkHash, blkNum := s.nextBlock("deposit", id)
	s.deposits[id] = FinalizedEvidence{TxHash: txHash, BlockHash: blkHash, BlockNumber: blkNum, Finalized: true, Safe: true}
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
	s.paid[id] = FinalizedEvidence{TxHash: txHash, BlockHash: blkHash, BlockNumber: blkNum, Finalized: true, Safe: true}
	return txHash, nil
}

func (s *SimulatedDualChain) SubmitChargeComplete(_ context.Context, depositID common.Hash, att PaidAttestation) (common.Hash, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sepDomain, _ := charge.Domain(new(big.Int).SetUint64(s.deployment.SourceChainID), s.deployment.ChargeDepositAddr)
	paidDigest, err := charge.PaidDigest(sepDomain, depositID, att.WonBlockHash, att.Round, att.Until)
	if err != nil || !charge.VerifySignature(paidDigest, att.Signature, s.witnessAddr) {
		return common.Hash{}, errors.New("ChargeDeposit: invalid witness paid signature")
	}
	s.completed[depositID] = true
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
		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(s.deployment.WonAssetDecimals-charge.WonDecimals)), nil)
		assetAmt := new(big.Int).Mul(rq.WonAmount, scale)
		authDigest, err := charge.TransferWithAuthorizationDigest(s.WonTokenName, "1", new(big.Int).SetUint64(s.deployment.WonChainID), s.deployment.WonAssetAddr, rq.Board, s.deployment.ReturnVaultAddr, assetAmt, validAfter, validBefore, authNonce)
		if err != nil || !charge.VerifySignature(authDigest, authSig, rq.Board) {
			return common.Hash{}, ErrInvalidAuthSig
		}
	}
	txHash, blkHash, blkNum := s.nextBlock("redeem_init", redeemID)
	s.redeemLocked[redeemID] = FinalizedEvidence{TxHash: txHash, BlockHash: blkHash, BlockNumber: blkNum, Finalized: true, Safe: true}
	s.wonPoolWon.Add(s.wonPoolWon, rq.WonAmount)
	return txHash, nil
}

func (s *SimulatedDualChain) SubmitWonRedeem(_ context.Context, rq charge.RedeemOrderQuote, quoterSig []byte, att ReverseAttestation) (common.Hash, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	if s.redeemed[redeemID] {
		return common.Hash{}, errors.New("WonRedeem: already redeemed")
	}
	if s.chargeDepUSDC.Cmp(rq.USDCAmount) < 0 {
		return common.Hash{}, ErrInsufficientLiquidity
	}
	s.chargeDepUSDC.Sub(s.chargeDepUSDC, rq.USDCAmount)
	s.redeemed[redeemID] = true
	txHash, _, _ := s.nextBlock("won_redeem", redeemID)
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
