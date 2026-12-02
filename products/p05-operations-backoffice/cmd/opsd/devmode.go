package main

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"math/big"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/charge"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/exchange"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/settlement"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const (
	devBranchID   = "00000000-0000-4000-8000-000000000001"
	devOperatorID = "00000000-0000-4000-8000-000000000002"
	devTenantID   = "00000000-0000-4000-8000-000000000003"
	devDeviceID   = "00000000-0000-4000-8000-000000000010"
)

var (
	devUUIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	devShopPattern = regexp.MustCompile(`^[0-9A-Za-z-]{4,40}$`)
)

type devBranchState struct {
	Mode             string                    `json:"mode"`
	BusyMinutes      *int                      `json:"busyMinutes"`
	ResumeAt         *string                   `json:"resumeAt"`
	ChangedBy        string                    `json:"changedBy"`
	ChangedAt        time.Time                 `json:"changedAt"`
	Today            string                    `json:"today"`
	ClosedDays       []any                     `json:"closedDays"`
	SoldOut          []any                     `json:"soldOut"`
	AutoKitchen      bool                      `json:"autoKitchen"`
	TaxFreeShop      *devTaxFreeShop           `json:"taxFreeShop"`
	InstantTaxRefund *devInstantTaxRefundState `json:"instantTaxRefund"`
	Log              []devStateLogEntry        `json:"log"`
	Me               string                    `json:"me"`
}

type devTaxFreeShop struct {
	Designation    string    `json:"designation"`
	DesignatedOn   string    `json:"designatedOn"`
	RefundOperator string    `json:"refundOperator"`
	By             string    `json:"by"`
	At             time.Time `json:"at"`
}

type devInstantTaxRefundState struct {
	Enabled bool      `json:"enabled"`
	MinWon  string    `json:"minWon"`
	MaxWon  string    `json:"maxWon"`
	FeeBps  int       `json:"feeBps"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
}

type devStateLogEntry struct {
	By     string         `json:"by"`
	At     time.Time      `json:"at"`
	Change map[string]any `json:"change"`
}

// DevServer encapsulates the standalone local development / Chrome CDP demo backend.
type DevServer struct {
	Handler       http.Handler
	Exchange      *exchange.Engine
	Support       *commerce.SupportOps
	RentalRedeem  *settlement.RentalRedeemOrchestrator
	SupportSecret []byte

	mu          sync.RWMutex
	branchState map[string]*devBranchState
}

func devDeterministicKey(seed string) *ecdsa.PrivateKey {
	hash := crypto.Keccak256([]byte("nu54-dev-key-v3:" + seed))
	key, err := crypto.ToECDSA(hash)
	if err != nil {
		panic(err)
	}
	return key
}

// NewDevServer builds a self-contained P05 v3 HTTP server with separated exchange keys,
// simulated dual-chain Sepolia/StableNet state, instant tax-free store state, support queue,
// and rental redeem-wipe endpoints. Intended ONLY for explicit P05_DEV_MODE=1 / --dev local runs.
func NewDevServer(ctx context.Context, allowedOrigin string) (*DevServer, error) {
	now := time.Now().UTC()
	qKey := devDeterministicKey("quoter")
	wKey := devDeterministicKey("witness")
	rKey := devDeterministicKey("relayer")
	payerKey := devDeterministicKey("demo-payer")
	boardKey := devDeterministicKey("demo-board")

	deploy := exchange.DefaultDeploymentConfig()
	sim := exchange.NewSimulatedDualChain(
		deploy,
		crypto.PubkeyToAddress(qKey.PublicKey),
		crypto.PubkeyToAddress(wKey.PublicKey),
		big.NewInt(500_000_000),    // 5,000,000 KRW
		big.NewInt(50_000_000_000), // 50,000 USDC
	)
	sim.VerifyAuthSig = true

	eng, err := exchange.NewEngine(exchange.EngineConfig{
		Deployment: deploy,
		QuoterKey:  qKey,
		WitnessKey: wKey,
		RelayerKey: rKey,
		Store:      exchange.NewMemoryStore(nil),
		Liquidity:  sim,
		Verifier:   sim,
		Submitter:  sim,
		DevMode:    true,
	})
	if err != nil {
		return nil, err
	}

	// Seed one completed forward swap so ExchangeOps renders live swap activity immediately.
	payerAddr := crypto.PubkeyToAddress(payerKey.PublicKey)
	boardAddr := crypto.PubkeyToAddress(boardKey.PublicKey)
	if fq, err := eng.Quoter.QuoteForward(ctx, exchange.ForwardQuoteRequest{
		Board:      boardAddr.Hex(),
		Payer:      payerAddr.Hex(),
		USDCAmount: "20000000", // 20 USDC -> 28,000 KRW
	}); err == nil {
		depID := common.HexToHash(fq.DepositID)
		if digest, dErr := charge.ReceiveWithAuthorizationDigest(
			sim.SepoliaUSDName, "1", big.NewInt(int64(deploy.SourceChainID)),
			deploy.SepoliaUSDCAddr, payerAddr, deploy.ChargeDepositAddr,
			big.NewInt(20_000_000), big.NewInt(0), new(big.Int).SetUint64(fq.ExpiresAt), depID,
		); dErr == nil {
			if sig, sErr := charge.SignDigest(payerKey, digest); sErr == nil {
				_, _ = eng.Relayer.SubmitForward(ctx, fq.DepositID, "0x"+hex.EncodeToString(sig), false)
			}
		}
	}

	secret := strings.TrimSpace(os.Getenv("P05_SUPPORT_HMAC_SECRET"))
	if secret == "" {
		secret = "dev-nu54-support-hmac-secret"
	}
	supStore := commerce.NewMemorySupportStore(nil)
	_, _, _ = supStore.Escalate(ctx, commerce.EscalateSupportRequest{
		EscalationRef: "99999999-9999-4999-8999-999999999991",
		SourceProduct: "p09",
		BranchID:      devBranchID,
		BoardAddr:     strings.ToLower(boardAddr.Hex()),
		SubjectAlias:  "traveler-seoul-01",
		Category:      "tax_refund",
		Severity:      "medium",
		Message:       "Traveler requested instant tax-free deduction confirmation on take-away coffee beans.",
	})
	supOps := &commerce.SupportOps{
		Store:      supStore,
		HMACSecret: []byte(secret),
		DevMode:    true,
	}

	rentalStore := settlement.NewMemoryRentalRedeemStore(nil)
	rentalOrch := &settlement.RentalRedeemOrchestrator{
		Swapper: eng,
		Store:   rentalStore,
		DevMode: true,
	}

	ds := &DevServer{
		Exchange:      eng,
		Support:       supOps,
		RentalRedeem:  rentalOrch,
		SupportSecret: []byte(secret),
		branchState: map[string]*devBranchState{
			devBranchID: {
				Mode:        "open",
				ChangedBy:   devOperatorID,
				ChangedAt:   now,
				Today:       now.Format("2006-01-02"),
				ClosedDays:  []any{},
				SoldOut:     []any{},
				AutoKitchen: true,
				TaxFreeShop: &devTaxFreeShop{
					Designation:    "123-45-67890-001",
					DesignatedOn:   "2026-11-20",
					RefundOperator: "NU54 Instant Tax Free",
					By:             devOperatorID,
					At:             now,
				},
				InstantTaxRefund: &devInstantTaxRefundState{
					Enabled: true,
					MinWon:  commerce.DefaultInstantRefundMinWon,
					MaxWon:  commerce.DefaultInstantRefundMaxWon,
					FeeBps:  0,
					By:      devOperatorID,
					At:      now,
				},
				Log: []devStateLogEntry{},
				Me:  devOperatorID,
			},
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /v2/operations/scopes", func(w http.ResponseWriter, _ *http.Request) {
		writeDevJSON(w, http.StatusOK, []map[string]any{
			{
				"branch": devBranchID,
				"label":  "NU54 Seoul Flagship Cafe",
				"role":   "operator",
				"asset": map[string]any{
					"address":  strings.ToLower(deploy.WonAssetAddr.Hex()),
					"symbol":   "tKRW",
					"decimals": 2,
					"chainId":  8283,
				},
			},
		})
	})
	mux.HandleFunc("GET /v2/operations/state/{branch}", ds.handleGetState)
	mux.HandleFunc("POST /v2/operations/state/{branch}/{action}", ds.handlePostState)

	commerceHTTP := commerce.HTTP{
		Profiles: map[string]commerce.Profile{
			devBranchID: {
				Chain: 8283,
				Asset: deploy.WonAssetAddr,
				Token: commerce.Token{Name: "NU54 Test KRW", Symbol: "tKRW", Label: "tKRW", Decimals: 2},
			},
		},
	}
	mux.HandleFunc("POST /v2/operations/state/{branch}/tax-preview", commerceHTTP.HandleTaxPreview)
	mux.HandleFunc("POST /v2/customer/stores/{branch}/tax-preview", commerceHTTP.HandleTaxPreview)

	eng.RegisterPublic(mux)
	eng.RegisterOperations(mux, nil, allowedOrigin)
	supOps.RegisterInternal(mux)
	supOps.RegisterOperator(mux, nil, allowedOrigin)
	rentalOrch.Register(mux, nil, allowedOrigin)

	ds.Handler = withDevCORS(mux, allowedOrigin)
	return ds, nil
}

func (ds *DevServer) handleGetState(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	ds.mu.RLock()
	st, ok := ds.branchState[branch]
	ds.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, st)
}

func (ds *DevServer) handlePostState(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	action := r.PathValue("action")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	var body map[string]any
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	if err := dec.Decode(&body); err != nil {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}

	ds.mu.Lock()
	defer ds.mu.Unlock()
	st, ok := ds.branchState[branch]
	if !ok {
		http.NotFound(w, r)
		return
	}
	now := time.Now().UTC()

	switch action {
	case "mode":
		mode, _ := body["mode"].(string)
		if mode != "open" && mode != "busy" && mode != "paused" {
			writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
			return
		}
		st.Mode = mode
		st.ChangedAt = now
		st.Log = append([]devStateLogEntry{{By: devOperatorID, At: now, Change: map[string]any{"mode": mode}}}, st.Log...)
	case "tax-free":
		desig, _ := body["designation"].(string)
		if desig == "" {
			st.TaxFreeShop = nil
			if st.InstantTaxRefund != nil {
				st.InstantTaxRefund.Enabled = false
			}
		} else {
			if !devShopPattern.MatchString(desig) {
				writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
				return
			}
			on, _ := body["designatedOn"].(string)
			op, _ := body["refundOperator"].(string)
			st.TaxFreeShop = &devTaxFreeShop{Designation: desig, DesignatedOn: on, RefundOperator: op, By: devOperatorID, At: now}
		}
		st.Log = append([]devStateLogEntry{{By: devOperatorID, At: now, Change: map[string]any{"taxFreeShop": desig}}}, st.Log...)
	case "instant-tax-refund":
		enabled, hasEnabled := body["enabled"].(bool)
		if !hasEnabled {
			writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
			return
		}
		if enabled && st.TaxFreeShop == nil {
			writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
			return
		}
		minWon := commerce.DefaultInstantRefundMinWon
		if s, ok := body["minWon"].(string); ok && s != "" {
			minWon = s
		}
		maxWon := commerce.DefaultInstantRefundMaxWon
		if s, ok := body["maxWon"].(string); ok && s != "" {
			maxWon = s
		}
		feeBps := 0
		if f, ok := body["feeBps"].(float64); ok {
			feeBps = int(f)
		}
		minBig, ok1 := new(big.Int).SetString(minWon, 10)
		maxBig, ok2 := new(big.Int).SetString(maxWon, 10)
		if !ok1 || !ok2 || minBig.Sign() <= 0 || maxBig.Cmp(minBig) < 0 || feeBps < 0 || feeBps > commerce.MaxInstantRefundFeeBps {
			writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
			return
		}
		st.InstantTaxRefund = &devInstantTaxRefundState{
			Enabled: enabled,
			MinWon:  minWon,
			MaxWon:  maxWon,
			FeeBps:  feeBps,
			By:      devOperatorID,
			At:      now,
		}
		st.Log = append([]devStateLogEntry{{
			By: devOperatorID,
			At: now,
			Change: map[string]any{
				"instantTaxRefund": map[string]any{"enabled": enabled, "minWon": minWon, "maxWon": maxWon, "feeBps": feeBps},
			},
		}}, st.Log...)
	default:
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, st)
}

func withDevCORS(next http.Handler, allowedOrigin string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if allowedOrigin == "" || origin == allowedOrigin ||
				strings.HasPrefix(origin, "http://localhost:") || strings.HasPrefix(origin, "http://127.0.0.1:") {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-NU54-Signature, X-NU54-Timestamp")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeDevJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func serveDevMode(ctx context.Context, addr string) error {
	if os.Getenv("P05_DEV_MODE") != "1" {
		return errDevModeDisabled
	}
	ds, err := NewDevServer(ctx, os.Getenv("P05_OPERATOR_ORIGIN"))
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           ds.Handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()
	log.Printf("opsd DEV mode listening on http://%s (branch=%s, quoter=%s, witness=%s, relayer=%s)",
		strings.TrimPrefix(addr, "http://"), devBranchID,
		ds.Exchange.Quoter.Address().Hex(), ds.Exchange.Witness.Address().Hex(), ds.Exchange.Relayer.Address().Hex())
	err = srv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
