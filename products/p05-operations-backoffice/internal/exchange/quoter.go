package exchange

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/charge"
	"github.com/ethereum/go-ethereum/common"
)

const (
	// DefaultSourceChainID is Ethereum Sepolia.
	DefaultSourceChainID uint64 = 11155111
	// DefaultWonChainID is StableNet testnet.
	DefaultWonChainID uint64 = 8283

	// FirstPairCapWon is 50,000.00 KRW (in 0.01 won units) for an unseen (payer, board) pair.
	FirstPairCapWon int64 = 5_000_000
	// DefaultMinWon is 1,000.00 KRW (in 0.01 won units).
	DefaultMinWon int64 = 100_000
	// DefaultMaxWon is 1,000,000.00 KRW (in 0.01 won units).
	DefaultMaxWon int64 = 100_000_000
	// DefaultAccountDailyWon is 2,000,000.00 KRW per board/payer rolling 24h.
	DefaultAccountDailyWon int64 = 200_000_000
	// DefaultTotalDailyWon is 20,000,000.00 KRW global rolling 24h.
	DefaultTotalDailyWon int64 = 2_000_000_000
	// DefaultRedeemPerTxMaxUSDC is 2,000.000000 USDC.
	DefaultRedeemPerTxMaxUSDC int64 = 2_000_000_000
	// DefaultQuoteTTL is 5 minutes (strictly <= ChargeDeposit.MAX_QUOTE_LIFE of 10m).
	DefaultQuoteTTL = 5 * time.Minute
)

var (
	ErrSharedRoleKeys          = errors.New("exchange: quoter, witness, and relayer keys must be distinct")
	ErrInvalidExchangeInput    = errors.New("exchange: invalid quote request")
	ErrInvalidDeploymentConfig = errors.New("exchange: invalid or placeholder production contract address")
	ErrFirstPairCapExceeded    = errors.New("exchange: first-pair top-up exceeds 50,000 KRW limit")
	ErrLimitExceeded           = errors.New("exchange: swap amount exceeds configured limit")
	ErrInsufficientLiquidity   = errors.New("exchange: insufficient pool liquidity")
)

// LiquidityReader reports available liquidity in WonPool (in 0.01 won) and ChargeDeposit (in 1e-6 USDC).
type LiquidityReader interface {
	WonPoolAvailableWon(ctx context.Context) (*big.Int, error)
	ChargeDepositAvailableUSDC(ctx context.Context) (*big.Int, error)
}

// DeploymentConfig identifies the paired Sepolia (11155111) and StableNet (8283) contracts.
type DeploymentConfig struct {
	SourceChainID           uint64
	WonChainID              uint64
	ChargeDepositAddr       common.Address
	SepoliaUSDCAddr         common.Address
	SepoliaUSDCTokenName    string
	SepoliaUSDCTokenVersion string
	SepoliaUSDCDecimals     uint8
	WonPoolAddr             common.Address
	WonAssetAddr            common.Address
	WonAssetTokenName       string
	WonAssetTokenVersion    string
	WonAssetDecimals        uint8
	ReturnVaultAddr         common.Address
	WonRedeemAddr           common.Address
	RateProviderAddr        common.Address
}

// DefaultDeploymentConfig returns the deployed Sepolia + StableNet addresses from redeem-8283-v2.json.
func DefaultDeploymentConfig() DeploymentConfig {
	return DeploymentConfig{
		SourceChainID:           DefaultSourceChainID,
		WonChainID:              DefaultWonChainID,
		ChargeDepositAddr:       common.HexToAddress("0x5987011531B99084b1ff099Be55fC53833bF704b"),
		SepoliaUSDCAddr:         common.HexToAddress("0x406c5df7d2470ff148e457fabeb083bc401ec7c0"),
		SepoliaUSDCTokenName:    defaultUSDCTokenName,
		SepoliaUSDCTokenVersion: defaultUSDCTokenVersion,
		SepoliaUSDCDecimals:     defaultUSDCDecimals,
		WonPoolAddr:             common.HexToAddress("0xfEe0cc1e688F06707810915FC7F946375F5bB0F9"),
		WonAssetAddr:            common.HexToAddress("0x6cc9a40694b62D37708C498F4f767F13807765eA"),
		WonAssetTokenName:       defaultKRWCTokenName,
		WonAssetTokenVersion:    defaultKRWCTokenVersion,
		WonAssetDecimals:        2,
		ReturnVaultAddr:         common.HexToAddress("0x105d94e2690E5d672Fbff63C2fc11117527885Ba"),
		WonRedeemAddr:           common.HexToAddress("0x8270890C8F2B84785F42a41cCdD695aaC3fb1053"),
		RateProviderAddr:        common.HexToAddress("0x6930b628b2dff1181c74b8378038627a9c44d866"),
	}
}

// ValidateProductionDeploymentConfig rejects zero or known placeholder contract addresses
// before production exchange startup.
func ValidateProductionDeploymentConfig(cfg DeploymentConfig) error {
	placeholderVault := common.BigToAddress(big.NewInt(0x8283))
	placeholderRedeem := common.BigToAddress(big.NewInt(0x11155))
	checks := []struct {
		name string
		addr common.Address
	}{
		{"ChargeDepositAddr", cfg.ChargeDepositAddr},
		{"SepoliaUSDCAddr", cfg.SepoliaUSDCAddr},
		{"WonPoolAddr", cfg.WonPoolAddr},
		{"WonAssetAddr", cfg.WonAssetAddr},
		{"ReturnVaultAddr", cfg.ReturnVaultAddr},
		{"WonRedeemAddr", cfg.WonRedeemAddr},
		{"RateProviderAddr", cfg.RateProviderAddr},
	}
	for _, c := range checks {
		if c.addr == (common.Address{}) || c.addr == placeholderVault || c.addr == placeholderRedeem {
			return fmt.Errorf("%w: %s (%s)", ErrInvalidDeploymentConfig, c.name, c.addr.Hex())
		}
	}
	return nil
}

// LimitsConfig defines forward and reverse risk limits.
type LimitsConfig struct {
	MinWon                  *big.Int // in 0.01 won
	MaxWon                  *big.Int // in 0.01 won
	FirstPairMaxWon         *big.Int // 50,000 KRW = 5,000,000 (0.01 won)
	AccountDailyWon         *big.Int
	TotalDailyWon           *big.Int
	RedeemPerTxMaxUSD       *big.Int // in 1e-6 USDC
	QuoteTTL                time.Duration
	MaxActiveQuotesPerBoard int
}

func (l LimitsConfig) withDefaults() LimitsConfig {
	if l.MinWon == nil || l.MinWon.Sign() <= 0 {
		l.MinWon = big.NewInt(DefaultMinWon)
	}
	if l.MaxWon == nil || l.MaxWon.Sign() <= 0 {
		l.MaxWon = big.NewInt(DefaultMaxWon)
	}
	if l.FirstPairMaxWon == nil || l.FirstPairMaxWon.Sign() <= 0 {
		l.FirstPairMaxWon = big.NewInt(FirstPairCapWon)
	}
	if l.AccountDailyWon == nil || l.AccountDailyWon.Sign() <= 0 {
		l.AccountDailyWon = big.NewInt(DefaultAccountDailyWon)
	}
	if l.TotalDailyWon == nil || l.TotalDailyWon.Sign() <= 0 {
		l.TotalDailyWon = big.NewInt(DefaultTotalDailyWon)
	}
	if l.RedeemPerTxMaxUSD == nil || l.RedeemPerTxMaxUSD.Sign() <= 0 {
		l.RedeemPerTxMaxUSD = big.NewInt(DefaultRedeemPerTxMaxUSDC)
	}
	if l.QuoteTTL <= 0 || l.QuoteTTL > 9*time.Minute {
		l.QuoteTTL = DefaultQuoteTTL
	}
	if l.MaxActiveQuotesPerBoard <= 0 {
		l.MaxActiveQuotesPerBoard = defaultMaxQuotesPerBoard
	}
	return l
}

// Quoter holds ONLY K_EXCH_QUOTER (behind DigestSigner) and signs forward & reverse EIP-712 quotes.
type Quoter struct {
	signer     DigestSigner
	address    common.Address
	deployment DeploymentConfig
	limits     LimitsConfig
	primary    RateProvider
	secondary  RateProvider
	breaker    *CircuitBreaker
	liquidity  LiquidityReader
	store      Store
	clock      func() time.Time
}

// NewQuoter constructs an isolated Quoter component from an ECDSA private key.
func NewQuoter(
	quoterKey *ecdsa.PrivateKey,
	deployment DeploymentConfig,
	limits LimitsConfig,
	primary RateProvider,
	secondary RateProvider,
	breaker *CircuitBreaker,
	liquidity LiquidityReader,
	store Store,
	clock func() time.Time,
) (*Quoter, error) {
	signer, err := SignerFromECDSA(quoterKey)
	if err != nil {
		return nil, err
	}
	return NewQuoterWithSigner(signer, deployment, limits, primary, secondary, breaker, liquidity, store, clock)
}

// NewQuoterWithSigner constructs an isolated Quoter component backed by an arbitrary DigestSigner.
func NewQuoterWithSigner(
	quoterSigner DigestSigner,
	deployment DeploymentConfig,
	limits LimitsConfig,
	primary RateProvider,
	secondary RateProvider,
	breaker *CircuitBreaker,
	liquidity LiquidityReader,
	store Store,
	clock func() time.Time,
) (*Quoter, error) {
	if quoterSigner == nil || quoterSigner.Address() == (common.Address{}) || primary == nil || breaker == nil || store == nil {
		return nil, ErrInvalidExchangeInput
	}
	if clock == nil {
		clock = time.Now
	}
	return &Quoter{
		signer:     quoterSigner,
		address:    quoterSigner.Address(),
		deployment: deployment,
		limits:     limits.withDefaults(),
		primary:    primary,
		secondary:  secondary,
		breaker:    breaker,
		liquidity:  liquidity,
		store:      store,
		clock:      clock,
	}, nil
}

func (q *Quoter) resolveTokenMetadata(ctx context.Context) TokenMetadata {
	meta := defaultTokenMetadata(q.deployment)
	if reader, ok := q.liquidity.(TokenMetadataReader); ok {
		got := reader.ReadTokenMetadata(ctx)
		if isSafeDomainMetaString(got.USDCName) {
			meta.USDCName = got.USDCName
		}
		if isSafeDomainMetaString(got.USDCVersion) {
			meta.USDCVersion = got.USDCVersion
		}
		if got.USDCDecimals <= 18 && got.USDCDecimals > 0 {
			meta.USDCDecimals = got.USDCDecimals
		}
		if isSafeDomainMetaString(got.KRWCName) {
			meta.KRWCName = got.KRWCName
		}
		if isSafeDomainMetaString(got.KRWCVersion) {
			meta.KRWCVersion = got.KRWCVersion
		}
		if got.KRWCDecimals <= 18 && got.KRWCDecimals > 0 {
			meta.KRWCDecimals = got.KRWCDecimals
		}
		if got.KRWCUnitScale != nil && got.KRWCUnitScale.Sign() > 0 {
			meta.KRWCUnitScale = new(big.Int).Set(got.KRWCUnitScale)
		} else {
			meta.KRWCUnitScale = fallbackUnitScale(meta.KRWCDecimals)
		}
	}
	if meta.KRWCUnitScale == nil || meta.KRWCUnitScale.Sign() <= 0 {
		meta.KRWCUnitScale = big.NewInt(1)
	}
	return meta
}

// Address returns the quoter signer address.
func (q *Quoter) Address() common.Address { return q.address }

// ForwardQuoteRequest requests a signed forward quote (Sepolia USDC -> StableNet KRWC).
type ForwardQuoteRequest struct {
	Board      string `json:"board"`
	Payer      string `json:"payer"`
	USDCAmount string `json:"usdcAmount,omitempty"` // 1e-6 USDC
	WonAmount  string `json:"wonAmount,omitempty"`  // optional alternative: 0.01 won
}

// ForwardQuoteWire is the JSON-friendly ChargeTypes.Quote representation.
type ForwardQuoteWire struct {
	Method     uint8  `json:"method"`
	USDC       string `json:"usdc"`
	Payer      string `json:"payer"`
	USDCAmount string `json:"usdcAmount"`
	WonChainID uint64 `json:"wonChainId"`
	Pool       string `json:"pool"`
	Won        string `json:"won"`
	Board      string `json:"board"`
	WonAmount  string `json:"wonAmount"`
	Rate       string `json:"rate"`
	FeeWon     string `json:"feeWon"`
	ExpiresAt  uint64 `json:"expiresAt"`
	PayBy      uint64 `json:"payBy"`
	Number     string `json:"number"`
}

func forwardQuoteToWire(q charge.Quote) ForwardQuoteWire {
	return ForwardQuoteWire{
		Method:     q.Method,
		USDC:       strings.ToLower(q.USDC.Hex()),
		Payer:      strings.ToLower(q.Payer.Hex()),
		USDCAmount: q.USDCAmount.String(),
		WonChainID: q.WonChainID.Uint64(),
		Pool:       strings.ToLower(q.Pool.Hex()),
		Won:        strings.ToLower(q.Won.Hex()),
		Board:      strings.ToLower(q.Board.Hex()),
		WonAmount:  q.WonAmount.String(),
		Rate:       q.Rate.String(),
		FeeWon:     q.FeeWon.String(),
		ExpiresAt:  q.ExpiresAt,
		PayBy:      q.PayBy,
		Number:     strings.ToLower(q.Number.Hex()),
	}
}

func wireToForwardQuote(w ForwardQuoteWire) (charge.Quote, error) {
	usdcAmt, ok1 := new(big.Int).SetString(w.USDCAmount, 10)
	wonAmt, ok2 := new(big.Int).SetString(w.WonAmount, 10)
	rate, ok3 := new(big.Int).SetString(w.Rate, 10)
	fee, ok4 := new(big.Int).SetString(w.FeeWon, 10)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return charge.Quote{}, ErrInvalidExchangeInput
	}
	return charge.Quote{
		Method:     w.Method,
		USDC:       common.HexToAddress(w.USDC),
		Payer:      common.HexToAddress(w.Payer),
		USDCAmount: usdcAmt,
		WonChainID: new(big.Int).SetUint64(w.WonChainID),
		Pool:       common.HexToAddress(w.Pool),
		Won:        common.HexToAddress(w.Won),
		Board:      common.HexToAddress(w.Board),
		WonAmount:  wonAmt,
		Rate:       rate,
		FeeWon:     fee,
		ExpiresAt:  w.ExpiresAt,
		PayBy:      w.PayBy,
		Number:     common.HexToHash(w.Number),
	}, nil
}

// ForwardQuoteResponse matches Design v3 Section 9.2 and Phase 1 Contract B (H-06).
type ForwardQuoteResponse struct {
	DepositID         string           `json:"depositId"`
	Quote             ForwardQuoteWire `json:"quote"`
	QuoterSig         string           `json:"quoterSig"`
	ChargeDepositAddr string           `json:"chargeDepositAddr"`
	WonPoolAddr       string           `json:"wonPoolAddr"`
	USDCAddr          string           `json:"usdcAddr"`
	Rate              string           `json:"rate"`
	ExpiresAt         uint64           `json:"expiresAt"`
	USDCTokenName     string           `json:"usdcTokenName"`
	USDCTokenVersion  string           `json:"usdcTokenVersion"`
	USDCDecimals      uint8            `json:"usdcDecimals"`
}

func randomHash32() common.Hash {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return common.BytesToHash(b[:])
}

func (q *Quoter) evaluateRate(ctx context.Context) (RateSnapshot, error) {
	primary, err := q.primary.LatestRate(ctx)
	if err != nil {
		q.breaker.Trip(ctx, "primary rate provider read failed")
		return RateSnapshot{}, ErrRateUnavailable
	}
	var secPtr *RateSnapshot
	if q.secondary != nil {
		sec, secErr := q.secondary.LatestRate(ctx)
		if secErr != nil {
			q.breaker.Trip(ctx, "secondary rate provider read failed")
			return RateSnapshot{}, ErrRateUnavailable
		}
		secPtr = &sec
	}
	return q.breaker.Evaluate(ctx, primary, secPtr)
}

// QuoteForward evaluates rates, enforces pool liquidity / daily / first-pair limits, signs, and stores a forward quote.
func (q *Quoter) QuoteForward(ctx context.Context, req ForwardQuoteRequest) (*ForwardQuoteResponse, error) {
	if !common.IsHexAddress(req.Board) || !common.IsHexAddress(req.Payer) {
		return nil, ErrInvalidExchangeInput
	}
	board := common.HexToAddress(req.Board)
	payer := common.HexToAddress(req.Payer)
	if board == (common.Address{}) || payer == (common.Address{}) ||
		board == q.deployment.WonPoolAddr || board == q.deployment.WonAssetAddr ||
		payer == q.deployment.ChargeDepositAddr {
		return nil, ErrInvalidExchangeInput
	}

	snap, err := q.evaluateRate(ctx)
	if err != nil {
		return nil, err
	}

	var usdcAmt, wonAmt *big.Int
	switch {
	case req.USDCAmount != "":
		var ok bool
		usdcAmt, ok = new(big.Int).SetString(req.USDCAmount, 10)
		if !ok || usdcAmt.Sign() <= 0 {
			return nil, ErrInvalidExchangeInput
		}
		wonAmt, err = charge.WonFor(usdcAmt, snap.Rate)
		if err != nil {
			return nil, err
		}
	case req.WonAmount != "":
		var ok bool
		desiredWon, ok := new(big.Int).SetString(req.WonAmount, 10)
		if !ok || desiredWon.Sign() <= 0 {
			return nil, ErrInvalidExchangeInput
		}
		usdcAmt, err = charge.UsdcFor(desiredWon, snap.Rate)
		if err != nil {
			return nil, err
		}
		wonAmt, err = charge.WonFor(usdcAmt, snap.Rate)
		if err != nil {
			return nil, err
		}
	default:
		return nil, ErrInvalidExchangeInput
	}

	if wonAmt.Cmp(q.limits.MinWon) < 0 || wonAmt.Cmp(q.limits.MaxWon) > 0 {
		return nil, fmt.Errorf("%w: wonAmount %s outside [%s, %s]", ErrLimitExceeded, wonAmt, q.limits.MinWon, q.limits.MaxWon)
	}

	// First-pair cap: 50,000 KRW (5,000,000 in 0.01 won) until (payer, board) completes a swap.
	completedBefore, err := q.store.HasCompletedPair(ctx, payer, board)
	if err != nil {
		return nil, err
	}
	if !completedBefore && wonAmt.Cmp(q.limits.FirstPairMaxWon) > 0 {
		return nil, ErrFirstPairCapExceeded
	}

	now := q.clock().UTC()
	if counter, ok := q.store.(ActiveQuoteCounter); ok && q.limits.MaxActiveQuotesPerBoard > 0 {
		active, cErr := counter.CountActiveQuotesForBoard(ctx, board, now)
		if cErr != nil {
			return nil, cErr
		}
		if active >= q.limits.MaxActiveQuotesPerBoard {
			return nil, ErrTooManyActiveQuotes
		}
	}
	usage, err := q.store.DailyForwardUsage(ctx, board, payer, now)
	if err != nil {
		return nil, err
	}
	if new(big.Int).Add(usage.BoardWon, wonAmt).Cmp(q.limits.AccountDailyWon) > 0 ||
		new(big.Int).Add(usage.PayerWon, wonAmt).Cmp(q.limits.AccountDailyWon) > 0 ||
		new(big.Int).Add(usage.TotalWon, wonAmt).Cmp(q.limits.TotalDailyWon) > 0 {
		return nil, fmt.Errorf("%w: rolling 24h cap reached", ErrLimitExceeded)
	}

	if q.liquidity != nil {
		avail, err := q.liquidity.WonPoolAvailableWon(ctx)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInsufficientLiquidity, err)
		}
		if avail.Cmp(wonAmt) < 0 {
			return nil, ErrInsufficientLiquidity
		}
	}

	expiresAt := uint64(now.Add(q.limits.QuoteTTL).Unix())
	cq := charge.Quote{
		Method:     charge.MethodAuthorization,
		USDC:       q.deployment.SepoliaUSDCAddr,
		Payer:      payer,
		USDCAmount: usdcAmt,
		WonChainID: new(big.Int).SetUint64(q.deployment.WonChainID),
		Pool:       q.deployment.WonPoolAddr,
		Won:        q.deployment.WonAssetAddr,
		Board:      board,
		WonAmount:  wonAmt,
		Rate:       new(big.Int).Set(snap.Rate),
		FeeWon:     big.NewInt(0),
		ExpiresAt:  expiresAt,
		PayBy:      expiresAt + charge.PayWindow,
		Number:     randomHash32(),
	}
	sepDomain, err := charge.Domain(new(big.Int).SetUint64(q.deployment.SourceChainID), q.deployment.ChargeDepositAddr)
	if err != nil {
		return nil, err
	}
	depositID, err := charge.QuoteDigest(sepDomain, cq)
	if err != nil {
		return nil, err
	}
	sig, err := q.signer.SignDigest(ctx, depositID)
	if err != nil {
		return nil, err
	}

	wire := forwardQuoteToWire(cq)
	payloadJSON, _ := json.Marshal(wire)
	sigHex := "0x" + hex.EncodeToString(sig)
	order := ChargeSwapOrder{
		DepositID:    strings.ToLower(depositID.Hex()),
		BoardAddr:    strings.ToLower(board.Hex()),
		PayerAddr:    strings.ToLower(payer.Hex()),
		USDCAmount:   usdcAmt.String(),
		WonAmount:    wonAmt.String(),
		Rate:         snap.Rate.String(),
		QuoteExpiry:  time.Unix(int64(expiresAt), 0).UTC(),
		QuoterSig:    sigHex,
		QuotePayload: payloadJSON,
		State:        "quoted",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := q.store.SaveForwardOrder(ctx, order); err != nil {
		return nil, err
	}

	meta := q.resolveTokenMetadata(ctx)
	return &ForwardQuoteResponse{
		DepositID:         order.DepositID,
		Quote:             wire,
		QuoterSig:         sigHex,
		ChargeDepositAddr: strings.ToLower(q.deployment.ChargeDepositAddr.Hex()),
		WonPoolAddr:       strings.ToLower(q.deployment.WonPoolAddr.Hex()),
		USDCAddr:          strings.ToLower(q.deployment.SepoliaUSDCAddr.Hex()),
		Rate:              snap.Rate.String(),
		ExpiresAt:         expiresAt,
		USDCTokenName:     meta.USDCName,
		USDCTokenVersion:  meta.USDCVersion,
		USDCDecimals:      meta.USDCDecimals,
	}, nil
}

// ReverseQuoteRequest requests a signed reverse quote (StableNet KRWC -> Sepolia USDC).
type ReverseQuoteRequest struct {
	OriginDepositID string `json:"originDepositId,omitempty"`
	Board           string `json:"board"`
	Beneficiary     string `json:"beneficiary"`
	WonAmount       string `json:"wonAmount"` // in 0.01 won
}

// ReverseQuoteWire is the JSON-friendly RedeemTypes.RedeemOrderQuote representation.
type ReverseQuoteWire struct {
	OriginDepositID string `json:"originDepositId"`
	Board           string `json:"board"`
	Beneficiary     string `json:"beneficiary"`
	WonAmount       string `json:"wonAmount"`
	USDCAmount      string `json:"usdcAmount"`
	Rate            string `json:"rate"`
	QuoteExpiry     uint64 `json:"quoteExpiry"`
	Salt            string `json:"salt"`
}

func reverseQuoteToWire(q charge.RedeemOrderQuote) ReverseQuoteWire {
	return ReverseQuoteWire{
		OriginDepositID: strings.ToLower(q.OriginDepositID.Hex()),
		Board:           strings.ToLower(q.Board.Hex()),
		Beneficiary:     strings.ToLower(q.Beneficiary.Hex()),
		WonAmount:       q.WonAmount.String(),
		USDCAmount:      q.USDCAmount.String(),
		Rate:            q.Rate.String(),
		QuoteExpiry:     q.QuoteExpiry,
		Salt:            strings.ToLower(q.Salt.Hex()),
	}
}

func wireToReverseQuote(w ReverseQuoteWire) (charge.RedeemOrderQuote, error) {
	wonAmt, ok1 := new(big.Int).SetString(w.WonAmount, 10)
	usdcAmt, ok2 := new(big.Int).SetString(w.USDCAmount, 10)
	rate, ok3 := new(big.Int).SetString(w.Rate, 10)
	if !ok1 || !ok2 || !ok3 {
		return charge.RedeemOrderQuote{}, ErrInvalidExchangeInput
	}
	return charge.RedeemOrderQuote{
		OriginDepositID: common.HexToHash(w.OriginDepositID),
		Board:           common.HexToAddress(w.Board),
		Beneficiary:     common.HexToAddress(w.Beneficiary),
		WonAmount:       wonAmt,
		USDCAmount:      usdcAmt,
		Rate:            rate,
		QuoteExpiry:     w.QuoteExpiry,
		Salt:            common.HexToHash(w.Salt),
	}, nil
}

// ReverseQuoteResponse matches Design v3 Section 9.2 and Phase 1 Contract B (H-06).
type ReverseQuoteResponse struct {
	RedeemID          string           `json:"redeemId"`
	Quote             ReverseQuoteWire `json:"quote"`
	QuoterSig         string           `json:"quoterSig"`
	ReturnVaultAddr   string           `json:"returnVaultAddr"`
	KRWCAddr          string           `json:"krwcAddr"`
	ChargeDepositAddr string           `json:"chargeDepositAddr"`
	WonRedeemAddr     string           `json:"wonRedeemAddr"`
	Rate              string           `json:"rate"`
	ExpiresAt         uint64           `json:"expiresAt"`
	KRWCTokenName     string           `json:"krwcTokenName"`
	KRWCTokenVersion  string           `json:"krwcTokenVersion"`
	KRWCDecimals      uint8            `json:"krwcDecimals"`
	KRWCUnitScale     string           `json:"krwcUnitScale"`
}

// QuoteReverse signs a RedeemOrderQuote under the StableNet WonReturnVault ("NU54 Redeem") domain.
func (q *Quoter) QuoteReverse(ctx context.Context, req ReverseQuoteRequest) (*ReverseQuoteResponse, error) {
	if !common.IsHexAddress(req.Board) || !common.IsHexAddress(req.Beneficiary) {
		return nil, ErrInvalidExchangeInput
	}
	board := common.HexToAddress(req.Board)
	beneficiary := common.HexToAddress(req.Beneficiary)
	if board == (common.Address{}) || beneficiary == (common.Address{}) ||
		beneficiary == q.deployment.ChargeDepositAddr || beneficiary == q.deployment.WonRedeemAddr {
		return nil, ErrInvalidExchangeInput
	}
	wonAmt, ok := new(big.Int).SetString(req.WonAmount, 10)
	if !ok || wonAmt.Sign() <= 0 {
		return nil, ErrInvalidExchangeInput
	}
	if wonAmt.Cmp(q.limits.MinWon) < 0 || wonAmt.Cmp(q.limits.MaxWon) > 0 {
		return nil, fmt.Errorf("%w: wonAmount %s outside [%s, %s]", ErrLimitExceeded, wonAmt, q.limits.MinWon, q.limits.MaxWon)
	}

	var originID common.Hash
	if req.OriginDepositID != "" {
		if !isHex32(req.OriginDepositID) {
			return nil, ErrInvalidExchangeInput
		}
		originID = common.HexToHash(req.OriginDepositID)
	}

	snap, err := q.evaluateRate(ctx)
	if err != nil {
		return nil, err
	}
	// Conservative floor rounding: usdcAmount = floor(wonAmount * 1e6 / rate).
	usdcAmt, err := charge.RedeemUsdcFor(wonAmt, snap.Rate)
	if err != nil || usdcAmt.Sign() <= 0 {
		return nil, ErrInvalidExchangeInput
	}
	if usdcAmt.Cmp(q.limits.RedeemPerTxMaxUSD) > 0 {
		return nil, fmt.Errorf("%w: redeem USDC %s > per-tx cap %s", ErrLimitExceeded, usdcAmt, q.limits.RedeemPerTxMaxUSD)
	}
	if q.liquidity != nil {
		avail, err := q.liquidity.ChargeDepositAvailableUSDC(ctx)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInsufficientLiquidity, err)
		}
		if avail.Cmp(usdcAmt) < 0 {
			return nil, ErrInsufficientLiquidity
		}
	}

	now := q.clock().UTC()
	if counter, ok := q.store.(ActiveQuoteCounter); ok && q.limits.MaxActiveQuotesPerBoard > 0 {
		active, cErr := counter.CountActiveQuotesForBoard(ctx, board, now)
		if cErr != nil {
			return nil, cErr
		}
		if active >= q.limits.MaxActiveQuotesPerBoard {
			return nil, ErrTooManyActiveQuotes
		}
	}
	expiry := uint64(now.Add(q.limits.QuoteTTL).Unix())
	rq := charge.RedeemOrderQuote{
		OriginDepositID: originID,
		Board:           board,
		Beneficiary:     beneficiary,
		WonAmount:       wonAmt,
		USDCAmount:      usdcAmt,
		Rate:            new(big.Int).Set(snap.Rate),
		QuoteExpiry:     expiry,
		Salt:            randomHash32(),
	}
	vaultDomain, err := charge.RedeemDomain(new(big.Int).SetUint64(q.deployment.WonChainID), q.deployment.ReturnVaultAddr)
	if err != nil {
		return nil, err
	}
	redeemID, err := charge.RedeemQuoteDigest(vaultDomain, rq)
	if err != nil {
		return nil, err
	}
	sig, err := q.signer.SignDigest(ctx, redeemID)
	if err != nil {
		return nil, err
	}

	wire := reverseQuoteToWire(rq)
	payloadJSON, _ := json.Marshal(wire)
	sigHex := "0x" + hex.EncodeToString(sig)
	originStr := ""
	if originID != (common.Hash{}) {
		originStr = strings.ToLower(originID.Hex())
	}
	order := RedeemSwapOrder{
		RedeemID:        strings.ToLower(redeemID.Hex()),
		OriginDepositID: originStr,
		BoardAddr:       strings.ToLower(board.Hex()),
		BeneficiaryAddr: strings.ToLower(beneficiary.Hex()),
		WonAmount:       wonAmt.String(),
		USDCAmount:      usdcAmt.String(),
		Rate:            snap.Rate.String(),
		QuoteExpiry:     time.Unix(int64(expiry), 0).UTC(),
		QuoterSig:       sigHex,
		QuotePayload:    payloadJSON,
		State:           "quoted",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := q.store.SaveReverseOrder(ctx, order); err != nil {
		return nil, err
	}

	meta := q.resolveTokenMetadata(ctx)
	return &ReverseQuoteResponse{
		RedeemID:          order.RedeemID,
		Quote:             wire,
		QuoterSig:         sigHex,
		ReturnVaultAddr:   strings.ToLower(q.deployment.ReturnVaultAddr.Hex()),
		KRWCAddr:          strings.ToLower(q.deployment.WonAssetAddr.Hex()),
		ChargeDepositAddr: strings.ToLower(q.deployment.ChargeDepositAddr.Hex()),
		WonRedeemAddr:     strings.ToLower(q.deployment.WonRedeemAddr.Hex()),
		Rate:              snap.Rate.String(),
		ExpiresAt:         expiry,
		KRWCTokenName:     meta.KRWCName,
		KRWCTokenVersion:  meta.KRWCVersion,
		KRWCDecimals:      meta.KRWCDecimals,
		KRWCUnitScale:     meta.KRWCUnitScale.String(),
	}, nil
}

func isHex32(s string) bool {
	s = strings.ToLower(strings.TrimPrefix(s, "0x"))
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
