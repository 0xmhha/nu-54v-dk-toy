package exchange

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/ethereum/go-ethereum/common"
)

// Engine wires the separated Quoter, Witness, Relayer, CircuitBreaker, and Reconciler.
type Engine struct {
	Deployment DeploymentConfig
	Limits     LimitsConfig
	Store      Store
	Primary    RateProvider
	Secondary  RateProvider
	Liquidity  LiquidityReader
	Breaker    *CircuitBreaker
	Quoter     *Quoter
	Witness    *Witness
	Relayer    *Relayer
	Reconciler *Reconciler
	// DevMode relaxes mTLS/Origin checks on operator routes ONLY when explicitly configured.
	DevMode bool

	quoteIPLimiter    *tokenBucketLimiter
	quoteBoardLimiter *tokenBucketLimiter
	submitIPLimiter   *tokenBucketLimiter
	statusIPLimiter   *tokenBucketLimiter
	ipActiveQuotes    *ipActiveQuoteTracker
}

// EngineConfig configures all separated keys/signers and dependencies for Engine.
type EngineConfig struct {
	Deployment    DeploymentConfig
	Limits        LimitsConfig
	RateLimits    RateLimitConfig
	BreakerConfig CircuitBreakerConfig
	QuoterKey     *ecdsa.PrivateKey
	WitnessKey    *ecdsa.PrivateKey
	RelayerKey    *ecdsa.PrivateKey
	QuoterSigner  DigestSigner
	WitnessSigner DigestSigner
	RelayerSigner DigestSigner
	Store         Store
	PrimaryRate   RateProvider
	SecondaryRate RateProvider
	Liquidity     LiquidityReader
	Verifier      ChainVerifier
	Submitter     ChainSubmitter
	ChainviewURL  string
	Clock         func() time.Time
	DevMode       bool
}

// NewEngine enforces strict key isolation (Quoter != Witness != Relayer) before constructing components.
func NewEngine(cfg EngineConfig) (*Engine, error) {
	qSigner, err := resolveRoleSigner(cfg.QuoterSigner, cfg.QuoterKey)
	if err != nil {
		return nil, ErrInvalidExchangeInput
	}
	wSigner, err := resolveRoleSigner(cfg.WitnessSigner, cfg.WitnessKey)
	if err != nil {
		return nil, ErrInvalidExchangeInput
	}
	rSigner, err := resolveRoleSigner(cfg.RelayerSigner, cfg.RelayerKey)
	if err != nil {
		return nil, ErrInvalidExchangeInput
	}
	qAddr := qSigner.Address()
	wAddr := wSigner.Address()
	rAddr := rSigner.Address()
	if qAddr == wAddr || qAddr == rAddr || wAddr == rAddr {
		return nil, ErrSharedRoleKeys
	}
	if cfg.Store == nil {
		cfg.Store = NewMemoryStore(cfg.Clock)
	}
	if cfg.PrimaryRate == nil {
		cfg.PrimaryRate = NewStaticRateProvider(cfg.Deployment.RateProviderAddr, big.NewInt(DefaultFixedRate), "FixedRateProvider", true, cfg.Clock)
	}
	if cfg.BreakerConfig.ProviderAddr == (common.Address{}) {
		cfg.BreakerConfig.ProviderAddr = cfg.Deployment.RateProviderAddr
	}
	breaker := NewCircuitBreaker(cfg.BreakerConfig, cfg.Store, cfg.Clock)
	quoter, err := NewQuoterWithSigner(qSigner, cfg.Deployment, cfg.Limits, cfg.PrimaryRate, cfg.SecondaryRate, breaker, cfg.Liquidity, cfg.Store, cfg.Clock)
	if err != nil {
		return nil, err
	}
	witness, err := NewWitnessWithSigner(wSigner, cfg.Deployment, cfg.Verifier, cfg.Clock)
	if err != nil {
		return nil, err
	}
	relayer, err := NewRelayerWithSigner(rSigner, cfg.Deployment, witness, cfg.Submitter, breaker, cfg.Store, cfg.Clock)
	if err != nil {
		return nil, err
	}
	reconciler := NewReconciler(cfg.Store, relayer, breaker, cfg.BreakerConfig.MaxCompletionLag, cfg.ChainviewURL, cfg.Clock)
	rl := cfg.RateLimits.withDefaults()
	return &Engine{
		Deployment:        cfg.Deployment,
		Limits:            cfg.Limits.withDefaults(),
		Store:             cfg.Store,
		Primary:           cfg.PrimaryRate,
		Secondary:         cfg.SecondaryRate,
		Liquidity:         cfg.Liquidity,
		Breaker:           breaker,
		Quoter:            quoter,
		Witness:           witness,
		Relayer:           relayer,
		Reconciler:        reconciler,
		DevMode:           cfg.DevMode,
		quoteIPLimiter:    newTokenBucketLimiter(rl.QuoteIPBurst, rl.QuoteIPPerMinute, cfg.Clock),
		quoteBoardLimiter: newTokenBucketLimiter(rl.QuoteBoardBurst, rl.QuoteBoardPerMinute, cfg.Clock),
		submitIPLimiter:   newTokenBucketLimiter(rl.SubmitIPBurst, rl.SubmitIPPerMinute, cfg.Clock),
		statusIPLimiter:   newTokenBucketLimiter(rl.StatusIPBurst, rl.StatusIPPerMinute, cfg.Clock),
		ipActiveQuotes:    newIPActiveQuoteTracker(rl.MaxActiveQuotesIP, cfg.Clock),
	}, nil
}

// RegisterPublic registers customer/app-facing exchange quote, submit, and status routes.
func (e *Engine) RegisterPublic(mux *http.ServeMux) {
	mux.HandleFunc("POST /v2/exchange/forward/quote", e.HandleForwardQuote)
	mux.HandleFunc("POST /v2/exchange/forward/submit", e.HandleForwardSubmit)
	mux.HandleFunc("GET /v2/exchange/status/{depositId}", e.HandleStatus)
	mux.HandleFunc("POST /v2/exchange/reverse/quote", e.HandleReverseQuote)
	mux.HandleFunc("POST /v2/exchange/reverse/submit", e.HandleReverseSubmit)
}

// IsExchangeAdminPrincipal returns true if the authenticated principal holds the dedicated
// exchange-admin role or an explicit exchange:circuit-breaker grant operation (P05-03).
func IsExchangeAdminPrincipal(p service.Principal) bool {
	if p.Role == "exchange-admin" {
		return true
	}
	for _, g := range p.Grants {
		if slices.Contains(g.Operations, "exchange:circuit-breaker") {
			return true
		}
	}
	return false
}

// RegisterOperations registers operator-only exchange overview & exchange-admin circuit breaker routes.
// Regular "operator" principals may inspect overview but cannot trip/reset the circuit breaker unless
// they hold role "exchange-admin" or an explicit "exchange:circuit-breaker" grant.
func (e *Engine) RegisterOperations(mux *http.ServeMux, auth func(*http.Request) (service.Principal, bool), origin string) {
	e.RegisterOperationsWithAdmin(mux, auth, nil, origin)
}

// RegisterOperationsWithAdmin registers operator overview and exchange-admin circuit-breaker control routes
// using distinct authorization checks.
func (e *Engine) RegisterOperationsWithAdmin(
	mux *http.ServeMux,
	operatorAuth func(*http.Request) (service.Principal, bool),
	adminAuth func(*http.Request) (service.Principal, bool),
	origin string,
) {
	mux.HandleFunc("GET /v2/operations/exchange/overview", func(w http.ResponseWriter, r *http.Request) {
		if !e.DevMode {
			if operatorAuth == nil {
				http.NotFound(w, r)
				return
			}
			p, ok := operatorAuth(r)
			if !ok || (p.Role != "operator" && p.Role != "exchange-admin") {
				http.NotFound(w, r)
				return
			}
		}
		e.HandleOverview(w, r)
	})
	mux.HandleFunc("POST /v2/operations/exchange/circuit-breaker", func(w http.ResponseWriter, r *http.Request) {
		if !e.DevMode {
			if origin == "" || r.Header.Get("Origin") != origin ||
				!strings.HasPrefix(strings.TrimSpace(r.Header.Get("Content-Type")), "application/json") {
				http.NotFound(w, r)
				return
			}
			if adminAuth != nil {
				if _, ok := adminAuth(r); !ok {
					http.NotFound(w, r)
					return
				}
			} else {
				if operatorAuth == nil {
					http.NotFound(w, r)
					return
				}
				p, ok := operatorAuth(r)
				if !ok || !IsExchangeAdminPrincipal(p) {
					http.NotFound(w, r)
					return
				}
			}
		}
		e.HandleCircuitBreaker(w, r)
	})
}

func writeExchangeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeExchangeRateLimited(w http.ResponseWriter, wait time.Duration) {
	secs := int((wait + time.Second - 1) / time.Second)
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	writeExchangeJSON(w, http.StatusTooManyRequests, map[string]string{
		"status": "error",
		"error":  "RATE_LIMITED",
		"detail": "rate limit exceeded",
	})
}

// sanitizePublicErrorReason strips internal RPC/node details from persisted order error strings
// before returning them on unauthenticated public /v2/exchange/* endpoints (H-05).
func sanitizePublicErrorReason(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "http://") || strings.Contains(lower, "https://") ||
		strings.Contains(lower, "ws://") || strings.Contains(lower, "wss://") ||
		strings.Contains(lower, "dial tcp") || strings.Contains(lower, "connection refused") ||
		strings.Contains(lower, "eof") || strings.Contains(lower, "postgres") ||
		strings.Contains(lower, "sqlstate") || strings.Contains(lower, "json-rpc") {
		return "internal settlement error"
	}
	if strings.Contains(lower, "revert") {
		return "on-chain execution reverted"
	}
	if strings.Contains(lower, "invalid") && strings.Contains(lower, "signature") {
		return "invalid authorization signature"
	}
	return "settlement processing failed"
}

func writeExchangeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code := "INTERNAL_ERROR"
	detail := "internal settlement error"
	switch {
	case errors.Is(err, ErrRateLimited), errors.Is(err, ErrTooManyActiveQuotes):
		status = http.StatusTooManyRequests
		code = "RATE_LIMITED"
		detail = "rate limit exceeded"
	case errors.Is(err, ErrCircuitBreakerTripped), errors.Is(err, ErrRateStale),
		errors.Is(err, ErrRateSpreadExceeded), errors.Is(err, ErrRateJumpExceeded),
		errors.Is(err, ErrRateUnavailable):
		status = http.StatusServiceUnavailable
		code = "CIRCUIT_BREAKER_TRIPPED"
		detail = "exchange rate circuit breaker active"
	case errors.Is(err, ErrInsufficientLiquidity):
		status = http.StatusConflict
		code = "INSUFFICIENT_LIQUIDITY"
		detail = "insufficient pool liquidity"
	case errors.Is(err, ErrFirstPairCapExceeded):
		status = http.StatusConflict
		code = "FIRST_PAIR_CAP_EXCEEDED"
		detail = "first-pair top-up exceeds limit"
	case errors.Is(err, ErrLimitExceeded):
		status = http.StatusConflict
		code = "LIMIT_EXCEEDED"
		detail = "swap amount exceeds configured limit"
	case errors.Is(err, ErrQuoteExpired):
		status = http.StatusConflict
		code = string(service.Expired)
		detail = "quote expired"
	case errors.Is(err, ErrInvalidAuthSig):
		status = http.StatusBadRequest
		code = "INVALID_AUTHORIZATION_SIG"
		detail = "invalid EIP-3009 authorization signature"
	case errors.Is(err, ErrInvalidExchangeInput):
		status = http.StatusBadRequest
		code = "INVALID_QUOTE"
		detail = "invalid exchange request"
	case errors.Is(err, ErrOrderNotFound):
		status = http.StatusNotFound
		code = "NOT_FOUND"
		detail = "order not found"
	case errors.Is(err, ErrReceiptNotFinal):
		status = http.StatusAccepted
		code = "AWAITING_FINALITY"
		detail = "awaiting block finality"
	case errors.Is(err, ErrChainSubmitFailed):
		status = http.StatusBadGateway
		code = "RELAY_FAILED"
		detail = "internal settlement error"
	}
	writeExchangeJSON(w, status, map[string]string{
		"status": "error",
		"error":  code,
		"detail": detail,
	})
}

func decodeExchangeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	return dec.Decode(dst) == nil
}

// HandleForwardQuote serves POST /v2/exchange/forward/quote.
func (e *Engine) HandleForwardQuote(w http.ResponseWriter, r *http.Request) {
	ip := exchangeClientIP(r)
	if allowed, wait := e.quoteIPLimiter.allow(ip); !allowed {
		writeExchangeRateLimited(w, wait)
		return
	}
	var req ForwardQuoteRequest
	if !decodeExchangeBody(w, r, &req) {
		writeExchangeError(w, ErrInvalidExchangeInput)
		return
	}
	boardKey := strings.ToLower(strings.TrimSpace(req.Board))
	if boardKey != "" {
		if allowed, wait := e.quoteBoardLimiter.allow(boardKey); !allowed {
			writeExchangeRateLimited(w, wait)
			return
		}
	}
	if !e.ipActiveQuotes.canOpen(ip) {
		writeExchangeRateLimited(w, time.Second)
		return
	}
	resp, err := e.Quoter.QuoteForward(r.Context(), req)
	if err != nil {
		writeExchangeError(w, err)
		return
	}
	e.ipActiveQuotes.record(ip, time.Unix(int64(resp.ExpiresAt), 0).UTC())
	writeExchangeJSON(w, http.StatusOK, resp)
}

type forwardSubmitRequest struct {
	DepositID     string `json:"depositId"`
	Authorization string `json:"authorization"`
	Fast          bool   `json:"fast,omitempty"`
}

// HandleForwardSubmit serves POST /v2/exchange/forward/submit.
func (e *Engine) HandleForwardSubmit(w http.ResponseWriter, r *http.Request) {
	ip := exchangeClientIP(r)
	if allowed, wait := e.submitIPLimiter.allow(ip); !allowed {
		writeExchangeRateLimited(w, wait)
		return
	}
	var req forwardSubmitRequest
	if !decodeExchangeBody(w, r, &req) {
		writeExchangeError(w, ErrInvalidExchangeInput)
		return
	}
	order, err := e.Relayer.SubmitForward(r.Context(), req.DepositID, req.Authorization, req.Fast)
	if err != nil {
		writeExchangeError(w, err)
		return
	}
	writeExchangeJSON(w, http.StatusOK, map[string]any{
		"depositId":      order.DepositID,
		"state":          order.State,
		"usdcAmount":     order.USDCAmount,
		"wonAmount":      order.WonAmount,
		"rate":           order.Rate,
		"txHash11155111": order.TxHash11155111,
		"txHash8283":     order.TxHash8283,
		"errorReason":    sanitizePublicErrorReason(order.ErrorReason),
	})
}

// HandleStatus serves GET /v2/exchange/status/{depositId} for both forward deposits and reverse redeems.
func (e *Engine) HandleStatus(w http.ResponseWriter, r *http.Request) {
	ip := exchangeClientIP(r)
	if allowed, wait := e.statusIPLimiter.allow(ip); !allowed {
		writeExchangeRateLimited(w, wait)
		return
	}
	id := r.PathValue("depositId")
	if !isHex32(id) {
		writeExchangeError(w, ErrInvalidExchangeInput)
		return
	}
	if fwd, err := e.Store.GetForwardOrder(r.Context(), id); err == nil {
		writeExchangeJSON(w, http.StatusOK, map[string]any{
			"state":          fwd.State,
			"depositId":      fwd.DepositID,
			"boardAddr":      fwd.BoardAddr,
			"payerAddr":      fwd.PayerAddr,
			"usdcAmount":     fwd.USDCAmount,
			"wonAmount":      fwd.WonAmount,
			"rate":           fwd.Rate,
			"txHash11155111": fwd.TxHash11155111,
			"txHash8283":     fwd.TxHash8283,
			"errorReason":    sanitizePublicErrorReason(fwd.ErrorReason),
		})
		return
	}
	if rev, err := e.Store.GetReverseOrder(r.Context(), id); err == nil {
		writeExchangeJSON(w, http.StatusOK, map[string]any{
			"state":          rev.State,
			"depositId":      rev.OriginDepositID,
			"redeemId":       rev.RedeemID,
			"boardAddr":      rev.BoardAddr,
			"beneficiary":    rev.BeneficiaryAddr,
			"usdcAmount":     rev.USDCAmount,
			"wonAmount":      rev.WonAmount,
			"rate":           rev.Rate,
			"txHash8283":     rev.TxHash8283,
			"txHash11155111": rev.TxHash11155111,
			"errorReason":    sanitizePublicErrorReason(rev.ErrorReason),
		})
		return
	}
	writeExchangeError(w, ErrOrderNotFound)
}

// HandleReverseQuote serves POST /v2/exchange/reverse/quote.
func (e *Engine) HandleReverseQuote(w http.ResponseWriter, r *http.Request) {
	ip := exchangeClientIP(r)
	if allowed, wait := e.quoteIPLimiter.allow(ip); !allowed {
		writeExchangeRateLimited(w, wait)
		return
	}
	var req ReverseQuoteRequest
	if !decodeExchangeBody(w, r, &req) {
		writeExchangeError(w, ErrInvalidExchangeInput)
		return
	}
	boardKey := strings.ToLower(strings.TrimSpace(req.Board))
	if boardKey != "" {
		if allowed, wait := e.quoteBoardLimiter.allow(boardKey); !allowed {
			writeExchangeRateLimited(w, wait)
			return
		}
	}
	if !e.ipActiveQuotes.canOpen(ip) {
		writeExchangeRateLimited(w, time.Second)
		return
	}
	resp, err := e.Quoter.QuoteReverse(r.Context(), req)
	if err != nil {
		writeExchangeError(w, err)
		return
	}
	e.ipActiveQuotes.record(ip, time.Unix(int64(resp.ExpiresAt), 0).UTC())
	writeExchangeJSON(w, http.StatusOK, resp)
}

// HandleReverseSubmit serves POST /v2/exchange/reverse/submit.
func (e *Engine) HandleReverseSubmit(w http.ResponseWriter, r *http.Request) {
	ip := exchangeClientIP(r)
	if allowed, wait := e.submitIPLimiter.allow(ip); !allowed {
		writeExchangeRateLimited(w, wait)
		return
	}
	var req ReverseSubmitInput
	if !decodeExchangeBody(w, r, &req) {
		writeExchangeError(w, ErrInvalidExchangeInput)
		return
	}
	order, err := e.Relayer.SubmitReverse(r.Context(), req)
	if err != nil {
		writeExchangeError(w, err)
		return
	}
	resp := map[string]any{
		"redeemId":       order.RedeemID,
		"txHash8283":     order.TxHash8283,
		"txHash11155111": order.TxHash11155111,
		"state":          order.State,
		"usdcAmount":     order.USDCAmount,
		"wonAmount":      order.WonAmount,
		"errorReason":    sanitizePublicErrorReason(order.ErrorReason),
	}
	if order.CompleteTxHash8283 != "" {
		resp["completeTxHash8283"] = order.CompleteTxHash8283
	}
	writeExchangeJSON(w, http.StatusOK, resp)
}

// HandleOverview serves GET /v2/operations/exchange/overview.
func (e *Engine) HandleOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	forwards, _ := e.Store.ListForwardOrders(ctx, 50)
	reverses, _ := e.Store.ListReverseOrders(ctx, 50)
	if forwards == nil {
		forwards = []ChargeSwapOrder{}
	}
	if reverses == nil {
		reverses = []RedeemSwapOrder{}
	}
	rateSnap, _ := e.Primary.LatestRate(ctx)
	var wonPoolAvail, depAvail string
	if e.Liquidity != nil {
		if wv, err := e.Liquidity.WonPoolAvailableWon(ctx); err == nil && wv != nil {
			wonPoolAvail = wv.String()
		}
		if uv, err := e.Liquidity.ChargeDepositAvailableUSDC(ctx); err == nil && uv != nil {
			depAvail = uv.String()
		}
	}
	rateStr := ""
	if rateSnap.Rate != nil {
		rateStr = rateSnap.Rate.String()
	}
	report := e.Reconciler.LastReport()
	if report.Discrepancies == nil {
		report.Discrepancies = []Discrepancy{}
	}
	writeExchangeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"rate":           rateStr,
		"rateSource":     rateSnap.Source,
		"rateUpdatedAt":  rateSnap.UpdatedAt,
		"circuitBreaker": e.Breaker.State(),
		"roles": map[string]string{
			"quoter":  strings.ToLower(e.Quoter.Address().Hex()),
			"witness": strings.ToLower(e.Witness.Address().Hex()),
			"relayer": strings.ToLower(e.Relayer.Address().Hex()),
		},
		"contracts": map[string]string{
			"chargeDeposit": strings.ToLower(e.Deployment.ChargeDepositAddr.Hex()),
			"sepoliaUsdc":   strings.ToLower(e.Deployment.SepoliaUSDCAddr.Hex()),
			"wonPool":       strings.ToLower(e.Deployment.WonPoolAddr.Hex()),
			"wonAsset":      strings.ToLower(e.Deployment.WonAssetAddr.Hex()),
			"returnVault":   strings.ToLower(e.Deployment.ReturnVaultAddr.Hex()),
			"wonRedeem":     strings.ToLower(e.Deployment.WonRedeemAddr.Hex()),
			"rateProvider":  strings.ToLower(e.Deployment.RateProviderAddr.Hex()),
		},
		"liquidity": map[string]string{
			"wonPoolWon":        wonPoolAvail,
			"chargeDepositUsdc": depAvail,
		},
		"limits": map[string]string{
			"minWon":          e.Limits.MinWon.String(),
			"maxWon":          e.Limits.MaxWon.String(),
			"firstPairMaxWon": e.Limits.FirstPairMaxWon.String(),
			"accountDailyWon": e.Limits.AccountDailyWon.String(),
			"totalDailyWon":   e.Limits.TotalDailyWon.String(),
		},
		"forwardOrders": forwards,
		"reverseOrders": reverses,
		"discrepancies": report.Discrepancies,
	})
}

type circuitBreakerActionRequest struct {
	Action       string `json:"action"` // "trip" | "reset"
	Reason       string `json:"reason,omitempty"`
	BaselineRate string `json:"baselineRate,omitempty"`
}

// HandleCircuitBreaker serves POST /v2/operations/exchange/circuit-breaker.
func (e *Engine) HandleCircuitBreaker(w http.ResponseWriter, r *http.Request) {
	var req circuitBreakerActionRequest
	if !decodeExchangeBody(w, r, &req) {
		writeExchangeError(w, ErrInvalidExchangeInput)
		return
	}
	var state CircuitBreakerState
	switch req.Action {
	case "trip":
		reason := strings.TrimSpace(req.Reason)
		if reason == "" {
			reason = "manual operator trip"
		}
		state = e.Breaker.Trip(r.Context(), reason)
	case "reset":
		var baseline *big.Int
		if req.BaselineRate != "" {
			val, ok := new(big.Int).SetString(req.BaselineRate, 10)
			if !ok || val.Sign() <= 0 {
				writeExchangeError(w, ErrInvalidExchangeInput)
				return
			}
			baseline = val
		}
		state = e.Breaker.Reset(r.Context(), baseline)
	default:
		writeExchangeError(w, ErrInvalidExchangeInput)
		return
	}
	writeExchangeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"circuitBreaker": state,
	})
}

// QuoteAndSubmitReverse is a helper used by internal/settlement/rental_redeem.go to reverse-swap
// residual KRWC on device return cleanly within the same process.
func (e *Engine) QuoteAndSubmitReverse(ctx context.Context, req ReverseQuoteRequest, validAfter, validBefore uint64, authNonce, authSig string) (RedeemSwapOrder, error) {
	qResp, err := e.Quoter.QuoteReverse(ctx, req)
	if err != nil {
		return RedeemSwapOrder{}, err
	}
	return e.Relayer.SubmitReverse(ctx, ReverseSubmitInput{
		RedeemID:    qResp.RedeemID,
		ValidAfter:  validAfter,
		ValidBefore: validBefore,
		AuthNonce:   authNonce,
		AuthSig:     authSig,
	})
}
