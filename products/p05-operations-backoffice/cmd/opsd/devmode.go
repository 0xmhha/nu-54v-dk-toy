package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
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
	devBranchID      = "00000000-0000-4000-8000-000000000001"
	devOperatorID    = "00000000-0000-4000-8000-000000000002"
	devTenantID      = "00000000-0000-4000-8000-000000000003"
	devDeviceID      = "00000000-0000-4000-8000-000000000010"
	devOrderReadyID  = "00000000-0000-4000-8000-000000000101"
	devOrderMakingID = "00000000-0000-4000-8000-000000000102"
)

var (
	devUUIDPattern     = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)
	devShopPattern     = regexp.MustCompile(`^[0-9A-Za-z-]{4,40}$`)
	devCalendarPattern = regexp.MustCompile(`^20[0-9]{2}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$`)
	devWallClock       = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

	devForbiddenProdEnvVars = []string{
		"P05_COMMERCE_DATABASE_URL",
		"P05_EXCHANGE_DATABASE_URL",
		"P05_SUPPORT_DATABASE_URL",
		"P05_RENTAL_REDEEM_DATABASE_URL",
		"P05_RECOVERY_DATABASE_URL",
		"P05_SUBSCRIPTION_WORKER_DATABASE_URL",
		"P05_RENTAL_AUTHORITY_DATABASE_URL",
		"P05_RENTAL_WRITER_DATABASE_URL",
		"P05_RENTAL_AUTHORITY_READ_DATABASE_URL",
		"P05_RENTAL_PROTECTED_CLOSE_DATABASE_URL",
		"P05_RENTAL_WITHDRAWAL_RECONCILER_DATABASE_URL",
		"P05_SETTLEMENT_DATABASE_URL",
		"P05_FINANCE_DATABASE_URL",
		"P05_P07_RECONCILIATION_DATABASE_URL",
		"P05_DISPATCH_DATABASE_URL",
		"P05_RECEIVER_DATABASE_URL",
		"P05_PAYOUT_DATABASE_URL",
		"P05_PRINT_DATABASE_URL",
		"P05_PRINT_STAFF_DATABASE_URL",
		"DATABASE_URL",
		"P05_DATABASE_URL",
		"PGHOST",
		"PGDSN",
	}

	errDevModeUnsafeHost    = errors.New("dev mode refuses non-loopback listen address")
	errDevModeProdEnvActive = errors.New("dev mode refuses startup while production database env var is set")
)

// staticOpenOrdersChecker and staticBoardBalanceReader are dev-mode-only simulation helpers.
type staticOpenOrdersChecker struct {
	counts map[common.Address]int
}

func (c staticOpenOrdersChecker) CountOpenOrders(_ context.Context, board common.Address) (int, error) {
	if c.counts == nil {
		return 0, nil
	}
	return c.counts[board], nil
}

type staticBoardBalanceReader struct {
	balances map[common.Address]*big.Int
}

func (r staticBoardBalanceReader) ResidualWon(_ context.Context, board common.Address) (*big.Int, error) {
	if r.balances != nil {
		if v, ok := r.balances[board]; ok && v != nil {
			return new(big.Int).Set(v), nil
		}
	}
	return new(big.Int), nil
}

func isLoopbackListenAddr(addr string) bool {
	host, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil || port == "" || host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// validateDevModeStartup enforces fail-closed dev startup invariants (Design v3.1 §4.4):
// dev mode MUST only bind loopback addresses AND refuses to start if ANY production DSN env var is set.
func validateDevModeStartup(addr string) error {
	if os.Getenv("P05_DEV_MODE") != "1" {
		return errDevModeDisabled
	}
	if !isLoopbackListenAddr(addr) {
		return fmt.Errorf("%w: %q (use 127.0.0.1:<port> or localhost:<port>)", errDevModeUnsafeHost, addr)
	}
	for _, envName := range devForbiddenProdEnvVars {
		if strings.TrimSpace(os.Getenv(envName)) != "" {
			return fmt.Errorf("%w: %s", errDevModeProdEnvActive, envName)
		}
	}
	return nil
}

type devClosedDayEntry struct {
	Day     string    `json:"day"`
	AddedBy string    `json:"addedBy"`
	AddedAt time.Time `json:"addedAt"`
}

type devSoldOutEntry struct {
	SKU string    `json:"sku"`
	By  string    `json:"by"`
	At  time.Time `json:"at"`
}

type devBranchState struct {
	Mode             string                    `json:"mode"`
	BusyMinutes      *int                      `json:"busyMinutes"`
	ResumeAt         *string                   `json:"resumeAt"`
	ChangedBy        string                    `json:"changedBy"`
	ChangedAt        time.Time                 `json:"changedAt"`
	Today            string                    `json:"today"`
	ClosedDays       []devClosedDayEntry       `json:"closedDays"`
	SoldOut          []devSoldOutEntry         `json:"soldOut"`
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

type devOrderItem struct {
	SKU         string `json:"sku,omitempty"`
	Label       string `json:"label"`
	Option      string `json:"option,omitempty"`
	OptionLabel string `json:"optionLabel,omitempty"`
	Quantity    int    `json:"quantity"`
}

type devOrder struct {
	Sale         string                     `json:"sale"`
	Number       int                        `json:"number"`
	Stage        string                     `json:"stage"`
	Revision     int64                      `json:"revision"`
	Amount       string                     `json:"amount"`
	Asset        string                     `json:"asset"`
	Refund       string                     `json:"refund,omitempty"`
	ByKitchen    bool                       `json:"byKitchen,omitempty"`
	CancelledBy  string                     `json:"cancelledBy,omitempty"`
	RecordedAt   int64                      `json:"recordedAt,omitempty"`
	Items        []devOrderItem             `json:"items"`
	TaxBreakdown *commerce.TaxBreakdownJSON `json:"taxBreakdown,omitempty"`
}

type devCatalogItem struct {
	SKU       string         `json:"sku"`
	Option    string         `json:"option"`
	Label     string         `json:"label"`
	Asset     string         `json:"asset"`
	Price     string         `json:"price"`
	Available int            `json:"available"`
	Tax       string         `json:"tax"`
	TakeAway  bool           `json:"takeAway"`
	TaxRefund bool           `json:"taxRefund"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

type devStorePage struct {
	Name       string    `json:"name"`
	Saved      bool      `json:"saved"`
	Published  bool      `json:"published"`
	Listed     bool      `json:"listed"`
	Kind       string    `json:"kind"`
	Intro      string    `json:"intro"`
	Address    string    `json:"address"`
	Directions string    `json:"directions"`
	Phone      string    `json:"phone"`
	Amenities  string    `json:"amenities"`
	Parking    string    `json:"parking"`
	ClosedNote string    `json:"closedNote"`
	Hours      any       `json:"hours"`
	ChangedBy  string    `json:"changedBy"`
	ChangedAt  time.Time `json:"changedAt"`
}

type devAuditEvent struct {
	Kind      string `json:"kind"`
	At        string `json:"at"`
	Reference string `json:"reference,omitempty"`
	Actor     string `json:"actor,omitempty"`
	Before    string `json:"before"`
	After     string `json:"after"`
}

// DevServer encapsulates the standalone local development / Chrome CDP demo backend.
type DevServer struct {
	Handler          http.Handler
	Exchange         *exchange.Engine
	Support          *commerce.SupportOps
	RentalRedeem     *settlement.RentalRedeemOrchestrator
	SupportSecret    []byte
	DevDevicePubKey  ed25519.PublicKey
	DevDevicePrivKey ed25519.PrivateKey
	DevOpWipePubKey  ed25519.PublicKey
	DevOpWipePrivKey ed25519.PrivateKey
	DevBoardAddr     common.Address

	mu             sync.RWMutex
	branchLabels   map[string]string
	branchState    map[string]*devBranchState
	branchOrders   map[string]map[string]*devOrder
	branchCatalog  map[string][]devCatalogItem
	catalogVersion map[string]int64
	storePages     map[string]*devStorePage
	auditEvents    map[string][]devAuditEvent
	nextOrderNum   int
	wonAssetAddr   string
	receiptScope   string
}

func devDeterministicKey(seed string) *ecdsa.PrivateKey {
	hash := crypto.Keccak256([]byte("nu54-dev-key-v3:" + seed))
	key, err := crypto.ToECDSA(hash)
	if err != nil {
		panic(err)
	}
	return key
}

func devDeterministicEd25519(seed string) (ed25519.PublicKey, ed25519.PrivateKey) {
	sum := sha256.Sum256([]byte("nu54-dev-device-ed25519-v3:" + seed))
	priv := ed25519.NewKeyFromSeed(sum[:])
	pub := priv.Public().(ed25519.PublicKey)
	return pub, priv
}

func devRandomUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// NewDevServer builds a self-contained P05 v3.1 HTTP server with separated exchange keys,
// simulated dual-chain Sepolia/StableNet state, deterministic test Ed25519 hardware key,
// full P05 Web dev parity routes, instant tax-free store state & checkout, support queue,
// and rental redeem-wipe endpoints. Intended ONLY for explicit P05_DEV_MODE=1 / --dev local runs.
func NewDevServer(ctx context.Context, allowedOrigin string) (*DevServer, error) {
	now := time.Now().UTC()
	qKey := devDeterministicKey("quoter")
	wKey := devDeterministicKey("witness")
	rKey := devDeterministicKey("relayer")
	payerKey := devDeterministicKey("demo-payer")
	boardKey := devDeterministicKey("demo-board")
	devPub, devPriv := devDeterministicEd25519(devDeviceID)
	opWipePub, opWipePriv := devDeterministicEd25519("operator-wipe-auth")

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

	secretBytes, err := loadSupportHMACSecret()
	if err != nil {
		return nil, err
	}
	if len(secretBytes) == 0 {
		secretBytes = []byte("dev-nu54-support-hmac-secret-v31-32bytes")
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
		HMACSecret: secretBytes,
		DevMode:    true,
	}

	rentalStore := settlement.NewMemoryRentalRedeemStore(nil)
	rentalOrch := &settlement.RentalRedeemOrchestrator{
		Store:      rentalStore,
		OpenOrders: staticOpenOrdersChecker{counts: map[common.Address]int{}},
		Balances: staticBoardBalanceReader{balances: map[common.Address]*big.Int{
			boardAddr: big.NewInt(1_400_000), // 14,000.00 KRW seeded residual balance
		}},
		Swapper: eng,
		DeviceKeys: func(branch, device string) ed25519.PublicKey {
			if strings.EqualFold(branch, devBranchID) || strings.EqualFold(device, devDeviceID) {
				return append(ed25519.PublicKey(nil), devPub...)
			}
			return nil
		},
		OperatorWipeKey: opWipePriv,
		BoardLookup: func(_ context.Context, branch, device string, _ int64) (common.Address, error) {
			if strings.EqualFold(branch, devBranchID) && strings.EqualFold(device, devDeviceID) {
				return boardAddr, nil
			}
			return common.Address{}, nil
		},
		Now:     time.Now,
		DevMode: true,
	}

	wonAssetHex := strings.ToLower(deploy.WonAssetAddr.Hex())
	receiptScopeSum := sha256.Sum256([]byte("nu54-dev-receipt-scope:" + devBranchID))
	receiptScope := hex.EncodeToString(receiptScopeSum[:])

	ds := &DevServer{
		Exchange:         eng,
		Support:          supOps,
		RentalRedeem:     rentalOrch,
		SupportSecret:    secretBytes,
		DevDevicePubKey:  devPub,
		DevDevicePrivKey: devPriv,
		DevOpWipePubKey:  opWipePub,
		DevOpWipePrivKey: opWipePriv,
		DevBoardAddr:     boardAddr,
		wonAssetAddr:     wonAssetHex,
		receiptScope:     receiptScope,
		nextOrderNum:     103,
		branchLabels:     devBranchLabels(),
		branchState: map[string]*devBranchState{
			devBranchID: {
				Mode:        "open",
				ChangedBy:   devOperatorID,
				ChangedAt:   now,
				Today:       now.Format("2006-01-02"),
				ClosedDays:  []devClosedDayEntry{},
				SoldOut:     []devSoldOutEntry{},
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
		branchOrders: map[string]map[string]*devOrder{
			devBranchID: {
				devOrderReadyID: {
					Sale:      devOrderReadyID,
					Number:    101,
					Stage:     "ready",
					Revision:  2,
					Amount:    "2000000",
					Asset:     wonAssetHex,
					ByKitchen: true,
					Items: []devOrderItem{
						{SKU: "beans", Label: "Single Origin Coffee Beans 250g", Option: "standard", Quantity: 1},
					},
				},
				devOrderMakingID: {
					Sale:      devOrderMakingID,
					Number:    102,
					Stage:     "preparing",
					Revision:  1,
					Amount:    "500000",
					Asset:     wonAssetHex,
					ByKitchen: true,
					Items: []devOrderItem{
						{SKU: "americano", Label: "Iced Americano", Option: "iced", OptionLabel: "아이스", Quantity: 1},
					},
				},
			},
		},
		branchCatalog: map[string][]devCatalogItem{
			devBranchID: {
				{
					SKU: "beans", Option: "standard", Label: "Single Origin Coffee Beans 250g",
					Asset: wonAssetHex, Price: "2200000", Available: 25,
					Tax: "vat10", TakeAway: true, TaxRefund: true,
					Metadata: map[string]any{"tax": "vat10", "takeAway": true, "taxRefund": true},
				},
				{
					SKU: "americano", Option: "iced", Label: "Iced Americano",
					Asset: wonAssetHex, Price: "500000", Available: 80,
					Tax: "vat10", TakeAway: false, TaxRefund: false,
					Metadata: map[string]any{"tax": "vat10", "takeAway": false, "taxRefund": false},
				},
			},
		},
		catalogVersion: map[string]int64{
			devBranchID: 1,
		},
		storePages: map[string]*devStorePage{
			devBranchID: {
				Name:       "NU54 Seoul Flagship Cafe",
				Saved:      true,
				Published:  true,
				Listed:     true,
				Kind:       "카페",
				Intro:      "서울 명동 즉시 면세 지원 스페셜티 카페",
				Address:    "서울특별시 중구 명동길 54",
				Directions: "명동역 6번 출구 도보 3분",
				Phone:      "02-555-0154",
				Amenities:  "무선 인터넷, 외국인 즉시 면세",
				Parking:    "인근 공영주차장 이용",
				ClosedNote: "연중무휴",
				Hours:      nil,
				ChangedBy:  devOperatorID,
				ChangedAt:  now,
			},
		},
		auditEvents: map[string][]devAuditEvent{
			devBranchID: {
				{
					Kind:      "instant_tax_refund_enabled",
					At:        now.Format(time.RFC3339),
					Reference: devBranchID,
					Actor:     devOperatorID,
					Before:    "disabled",
					After:     "enabled (15000..1000000 KRW, 0 bps)",
				},
			},
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})

	// Scopes & dev introspection
	mux.HandleFunc("GET /v2/operations/scopes", ds.handleOperatorScopes)
	mux.HandleFunc("GET /v2/finance/scopes", ds.handleFinanceScopes)
	mux.HandleFunc("GET /v2/operations/dev/info", ds.handleDevInfo)

	// Store State, Orders, Pickup Scan & Tax Preview
	mux.HandleFunc("GET /v2/operations/state/{branch}", ds.handleGetState)
	mux.HandleFunc("GET /v2/operations/state/{branch}/order", ds.handleFindOrder)
	mux.HandleFunc("POST /v2/operations/state/{branch}/{action}", ds.handlePostState)
	mux.HandleFunc("POST /v2/operations/pickup-scan/{branch}/{sale}", ds.handlePickupScan)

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

	// Catalog, Access, Audit, Store Page, Payout, Experience, Legacy, Fleet, Escrow/Finance parity
	mux.HandleFunc("GET /v2/operations/catalog/{branch}", ds.handleGetCatalog)
	mux.HandleFunc("POST /v2/operations/catalog/{branch}/photo", ds.handleCatalogPhotoUpload)
	mux.HandleFunc("GET /v2/operations/catalog/{branch}/photo/{digest}", ds.handleCatalogPhotoGet)
	mux.HandleFunc("POST /v2/operations/catalog/{branch}/{operation}", ds.handlePostCatalog)

	mux.HandleFunc("GET /v2/operations/access/{branch}", ds.handleGetAccess)
	mux.HandleFunc("GET /v2/operations/access/{branch}/handoffs", ds.handleGetAccessHandoffs)
	mux.HandleFunc("POST /v2/operations/access/{branch}/name", ds.handlePostBranchName)
	mux.HandleFunc("POST /v2/operations/access/{branch}/{action}", ds.handlePostAccessAction)
	mux.HandleFunc("GET /v2/operations/audit/{branch}", ds.handleGetAudit)

	mux.HandleFunc("GET /v2/operations/store-page/{branch}", ds.handleGetStorePage)
	mux.HandleFunc("POST /v2/operations/store-page/{branch}", ds.handlePostStorePage)

	mux.HandleFunc("GET /v2/operations/payout/{branch}", ds.handlePayout)
	mux.HandleFunc("POST /v2/operations/payout/{branch}/{operation}", ds.handlePayout)

	mux.HandleFunc("GET /v2/operations/experience/{branch}", ds.handleExperience)
	mux.HandleFunc("POST /v2/operations/experience/{branch}/cancel", ds.handleExperience)

	mux.HandleFunc("GET /v2/operations/legacy/{branch}", ds.handleLegacy)
	mux.HandleFunc("POST /v2/operations/legacy/{branch}/{action}", ds.handleLegacy)

	mux.HandleFunc("GET /v2/operations/rental/{branch}/{device}", ds.handleGetRentalDevice)
	mux.HandleFunc("POST /v2/operations/rental/{branch}/{device}/{action}", ds.handlePostRentalDeviceAction)
	mux.HandleFunc("GET /v2/operations/fota/{branch}/{device}", ds.handleFota)
	mux.HandleFunc("POST /v2/operations/fota/{branch}/{device}/{action}", ds.handleFota)

	mux.HandleFunc("GET /v2/operations/escrow/{branch}", ds.handleGetEscrow)
	mux.HandleFunc("GET /v2/operations/claims/{branch}", ds.handleGetClaims)
	mux.HandleFunc("GET /v2/operations/disputes/{branch}", ds.handleGetDisputes)
	mux.HandleFunc("GET /v2/finance/overview", ds.handleFinanceOverview)
	mux.HandleFunc("POST /v2/finance/{operation}", ds.handleFinancePost)

	// Customer Commerce (instant tax-free reserve) & Public Store/Menu/Travel dev parity
	mux.HandleFunc("POST /v2/customer/commerce", ds.handleCustomerCommerce)
	mux.HandleFunc("GET /v2/customer/stores", ds.handleCustomerStores)
	mux.HandleFunc("GET /v2/customer/stores/{branch}", ds.handleCustomerStore)
	mux.HandleFunc("GET /v2/customer/stores/{branch}/menu/{page}", ds.handleCustomerMenu)
	mux.HandleFunc("GET /v2/customer/travel/{branch}/options", ds.handlePublicTravelOptions)

	// Exchange, Support (including HMAC-authenticated /v2/internal/support/tickets/{id}/messages), Rental Redeem-Wipe
	eng.RegisterPublic(mux)
	eng.RegisterOperations(mux, nil, allowedOrigin)
	supOps.RegisterInternal(mux)
	supOps.RegisterOperator(mux, nil, allowedOrigin)
	rentalOrch.Register(mux, nil, allowedOrigin)

	ds.registerDevAttractions(now)
	ds.Handler = withDevCORS(mux, allowedOrigin)
	return ds, nil
}

func devAllCapabilities() []string {
	return []string{
		"catalog",
		"pickup_manage",
		"rental_manage",
		"exchange_ops",
		"support_ops",
		"reconcile_read",
		"legacy_ledger",
		"report_read",
		"refund_request",
		"refund_approve",
		"refund_submit",
		"escrow_claim",
		"escrow_dispute_request",
		"escrow_dispute_approve",
		"experience_read",
		"payout_propose",
		"payout_approve",
		"payout_notice",
		"firmware_manage",
		"firmware_station",
	}
}

func (ds *DevServer) handleOperatorScopes(w http.ResponseWriter, _ *http.Request) {
	ds.mu.RLock()
	label := ds.branchLabels[devBranchID]
	asset := ds.wonAssetAddr
	ds.mu.RUnlock()
	writeDevJSON(w, http.StatusOK, []map[string]any{
		{
			"branch":       devBranchID,
			"label":        label,
			"role":         "operator",
			"timezone":     "Asia/Seoul",
			"capabilities": devAllCapabilities(),
			"asset": map[string]any{
				"address":  asset,
				"symbol":   "tKRW",
				"decimals": 2,
				"chainId":  8283,
			},
		},
	})
}

func (ds *DevServer) handleFinanceScopes(w http.ResponseWriter, _ *http.Request) {
	ds.mu.RLock()
	label := ds.branchLabels[devBranchID]
	asset := ds.wonAssetAddr
	ds.mu.RUnlock()
	writeDevJSON(w, http.StatusOK, []map[string]any{
		{
			"id":           devBranchID,
			"label":        label,
			"timezone":     "Asia/Seoul",
			"capabilities": devAllCapabilities(),
			"asset":        asset,
			"token": map[string]any{
				"name":     "NU54 Test KRW",
				"symbol":   "tKRW",
				"label":    "tKRW",
				"decimals": 2,
			},
		},
	})
}

func (ds *DevServer) handleDevInfo(w http.ResponseWriter, _ *http.Request) {
	writeDevJSON(w, http.StatusOK, map[string]any{
		"status":                "ok",
		"devMode":               true,
		"branchId":              devBranchID,
		"operatorId":            devOperatorID,
		"deviceId":              devDeviceID,
		"boardAddr":             strings.ToLower(ds.DevBoardAddr.Hex()),
		"devicePubKeyHex":       "0x" + hex.EncodeToString(ds.DevDevicePubKey),
		"operatorWipePubKeyHex": "0x" + hex.EncodeToString(ds.DevOpWipePubKey),
		"roles": map[string]string{
			"quoter":  strings.ToLower(ds.Exchange.Quoter.Address().Hex()),
			"witness": strings.ToLower(ds.Exchange.Witness.Address().Hex()),
			"relayer": strings.ToLower(ds.Exchange.Relayer.Address().Hex()),
		},
	})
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

func (ds *DevServer) handleFindOrder(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	num, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("number")))
	if err != nil || num < 1 || num > 99999 {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}
	ds.mu.RLock()
	defer ds.mu.RUnlock()
	orders, ok := ds.branchOrders[branch]
	if !ok {
		http.NotFound(w, r)
		return
	}
	for _, ord := range orders {
		if ord.Number == num {
			writeDevJSON(w, http.StatusOK, ord)
			return
		}
	}
	http.NotFound(w, r)
}

func (ds *DevServer) handlePickupScan(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	sale := r.PathValue("sale")
	if !devUUIDPattern.MatchString(branch) || !devUUIDPattern.MatchString(sale) {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	if err := dec.Decode(&req); err != nil || strings.TrimSpace(req.Token) == "" {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest), "reason": "expired"})
		return
	}
	ds.mu.Lock()
	defer ds.mu.Unlock()
	orders, ok := ds.branchOrders[branch]
	if !ok {
		http.NotFound(w, r)
		return
	}
	ord, ok := orders[sale]
	if !ok {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.Mismatch), "reason": "other_order"})
		return
	}
	nowUnix := time.Now().UTC().Unix()
	if ord.Stage == "collected" {
		writeDevJSON(w, http.StatusConflict, map[string]any{
			"status":     "error",
			"error":      string(service.CheckoutConflict),
			"reason":     "already_used",
			"recordedAt": ord.RecordedAt,
		})
		return
	}
	if ord.Stage != "ready" {
		writeDevJSON(w, http.StatusConflict, map[string]any{
			"status": "error",
			"error":  string(service.CheckoutConflict),
			"reason": "not_ready",
		})
		return
	}
	ord.Stage = "collected"
	ord.Revision++
	ord.RecordedAt = nowUnix
	writeDevJSON(w, http.StatusOK, map[string]any{
		"saleRef":    ord.Sale,
		"revision":   ord.Revision,
		"pickupNo":   ord.Number,
		"recordedAt": ord.RecordedAt,
		"items":      ord.Items,
	})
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
		var busyMinutes *int
		var resumeAt *string
		change := map[string]any{"mode": mode}
		if mode == "busy" {
			mins := 15
			if raw, exists := body["busyMinutes"]; exists && raw != nil {
				f, ok := raw.(float64)
				if !ok || int(f) < 5 || int(f) > 60 {
					writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
					return
				}
				mins = int(f)
			}
			busyMinutes = &mins
			change["busyMinutes"] = mins
		}
		if mode == "paused" {
			if raw, exists := body["resumeAt"]; exists && raw != nil {
				s, ok := raw.(string)
				if !ok || (s != "" && !devWallClock.MatchString(s)) {
					writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
					return
				}
				if s != "" {
					resumeAt = &s
					change["resumeAt"] = s
				}
			}
		}
		st.Mode = mode
		st.BusyMinutes = busyMinutes
		st.ResumeAt = resumeAt
		st.ChangedBy = devOperatorID
		st.ChangedAt = now
		st.Log = append([]devStateLogEntry{{By: devOperatorID, At: now, Change: change}}, st.Log...)

	case "closed-day":
		day, _ := body["day"].(string)
		closed, hasClosed := body["closed"].(bool)
		if !devCalendarPattern.MatchString(day) || !hasClosed {
			writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
			return
		}
		filtered := make([]devClosedDayEntry, 0, len(st.ClosedDays))
		for _, entry := range st.ClosedDays {
			if entry.Day != day {
				filtered = append(filtered, entry)
			}
		}
		if closed {
			filtered = append(filtered, devClosedDayEntry{Day: day, AddedBy: devOperatorID, AddedAt: now})
		}
		sort.Slice(filtered, func(i, j int) bool { return filtered[i].Day < filtered[j].Day })
		st.ClosedDays = filtered
		st.Log = append([]devStateLogEntry{{
			By: devOperatorID, At: now, Change: map[string]any{"closedDay": day, "closed": closed},
		}}, st.Log...)

	case "sold-out":
		rawProds, ok1 := body["products"].([]any)
		soldOut, ok2 := body["soldOut"].(bool)
		if !ok1 || len(rawProds) == 0 || len(rawProds) > 200 || !ok2 {
			writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
			return
		}
		prods := make([]string, 0, len(rawProds))
		for _, p := range rawProds {
			s, ok := p.(string)
			if !ok || strings.TrimSpace(s) == "" {
				writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
				return
			}
			prods = append(prods, strings.TrimSpace(s))
		}
		existing := make(map[string]devSoldOutEntry, len(st.SoldOut))
		for _, entry := range st.SoldOut {
			existing[entry.SKU] = entry
		}
		for _, sku := range prods {
			if soldOut {
				existing[sku] = devSoldOutEntry{SKU: sku, By: devOperatorID, At: now}
			} else {
				delete(existing, sku)
			}
		}
		nextSold := make([]devSoldOutEntry, 0, len(existing))
		for _, entry := range existing {
			nextSold = append(nextSold, entry)
		}
		sort.Slice(nextSold, func(i, j int) bool { return nextSold[i].SKU < nextSold[j].SKU })
		st.SoldOut = nextSold
		st.Log = append([]devStateLogEntry{{
			By: devOperatorID, At: now, Change: map[string]any{"products": prods, "soldOut": soldOut},
		}}, st.Log...)

	case "cancel":
		sale, _ := body["sale"].(string)
		key, _ := body["key"].(string)
		revFloat, hasRev := body["revision"].(float64)
		if !devUUIDPattern.MatchString(sale) || !devUUIDPattern.MatchString(key) || !hasRev {
			writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
			return
		}
		orders := ds.branchOrders[branch]
		ord, exists := orders[sale]
		if !exists {
			http.NotFound(w, r)
			return
		}
		if ord.Stage == "collected" || ord.Revision != int64(revFloat) {
			writeDevJSON(w, http.StatusConflict, map[string]string{"status": "error", "error": string(service.Conflict)})
			return
		}
		ord.Stage = "unfulfillable"
		ord.Refund = "final"
		ord.CancelledBy = devOperatorID
		ord.Revision++
		writeDevJSON(w, http.StatusOK, map[string]any{"revision": ord.Revision})
		return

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

func (ds *DevServer) catalogSiteLocked(branch string) map[string]any {
	items := ds.branchCatalog[branch]
	rows := make([]map[string]any, 0, len(items))
	breakdown := make([]map[string]any, 0, len(items))
	for _, it := range items {
		rows = append(rows, map[string]any{
			"sku":       it.SKU,
			"option":    it.Option,
			"label":     it.Label,
			"asset":     it.Asset,
			"price":     it.Price,
			"available": it.Available,
		})
		displayPrice := it.Price
		if pBig, ok := new(big.Int).SetString(it.Price, 10); ok {
			displayPrice = new(big.Int).Quo(pBig, big.NewInt(100)).String()
		}
		breakdown = append(breakdown, map[string]any{
			"sku":          it.SKU,
			"option":       it.Option,
			"displayPrice": displayPrice,
			"tax":          "0",
			"discount":     "0",
			"metadata":     it.Metadata,
		})
	}
	return map[string]any{
		"branch":       branch,
		"receiptScope": ds.receiptScope,
		"asset": map[string]any{
			"address":  ds.wonAssetAddr,
			"symbol":   "tKRW",
			"label":    "tKRW",
			"decimals": 2,
			"chainId":  8283,
		},
		"photos": []any{},
		"catalog": map[string]any{
			"version":   ds.catalogVersion[branch],
			"timezone":  "Asia/Seoul",
			"expiresAt": time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339),
			"rows":      rows,
			"breakdown": breakdown,
			"options":   []any{},
		},
	}
}

func (ds *DevServer) handleGetCatalog(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	ds.mu.RLock()
	_, ok := ds.branchState[branch]
	var site map[string]any
	if ok {
		site = ds.catalogSiteLocked(branch)
	}
	ds.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, site)
}

func (ds *DevServer) handlePostCatalog(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	operation := r.PathValue("operation")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	var body map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&body); err != nil {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}
	ds.mu.Lock()
	defer ds.mu.Unlock()
	if _, ok := ds.branchState[branch]; !ok {
		http.NotFound(w, r)
		return
	}
	switch operation {
	case "publish":
		ds.catalogVersion[branch]++
	case "stock", "option-stock":
		sku, _ := body["sku"].(string)
		delta, _ := body["delta"].(float64)
		for i := range ds.branchCatalog[branch] {
			if ds.branchCatalog[branch][i].SKU == sku {
				next := ds.branchCatalog[branch][i].Available + int(delta)
				if next < 0 {
					next = 0
				}
				ds.branchCatalog[branch][i].Available = next
			}
		}
	default:
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, ds.catalogSiteLocked(branch))
}

func (ds *DevServer) handleCatalogPhotoUpload(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	digest := strings.Repeat("a", 64)
	writeDevJSON(w, http.StatusOK, map[string]any{
		"photo":       digest,
		"thumb":       digest,
		"bytes":       0,
		"confirmedAt": time.Now().UTC().Format(time.RFC3339),
	})
}

func (ds *DevServer) handleCatalogPhotoGet(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.WriteHeader(http.StatusOK)
}

func (ds *DevServer) handleGetAccess(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	ds.mu.RLock()
	_, ok := ds.branchState[branch]
	ds.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, []any{})
}

func (ds *DevServer) handleGetAccessHandoffs(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, []any{})
}

func (ds *DevServer) handlePostBranchName(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Name  string `json:"name"`
		Label string `json:"label"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}
	nextName := strings.TrimSpace(req.Name)
	if nextName == "" {
		nextName = strings.TrimSpace(req.Label)
	}
	if nextName == "" || len(nextName) > 80 {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}
	ds.mu.Lock()
	defer ds.mu.Unlock()
	if _, ok := ds.branchState[branch]; !ok {
		http.NotFound(w, r)
		return
	}
	prev := ds.branchLabels[branch]
	ds.branchLabels[branch] = nextName
	if pg, ok := ds.storePages[branch]; ok {
		pg.Name = nextName
	}
	ds.auditEvents[branch] = append([]devAuditEvent{{
		Kind:      "branch_name_updated",
		At:        time.Now().UTC().Format(time.RFC3339),
		Reference: branch,
		Actor:     devOperatorID,
		Before:    prev,
		After:     nextName,
	}}, ds.auditEvents[branch]...)
	writeDevJSON(w, http.StatusOK, map[string]any{"branch": branch, "label": nextName, "name": nextName})
}

func (ds *DevServer) handlePostAccessAction(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	action := r.PathValue("action")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	switch action {
	case "revoke-review":
		writeDevJSON(w, http.StatusOK, map[string]any{
			"reviewKey": devRandomUUIDv4(),
			"orderRefs": []string{},
			"handoffTo": nil,
		})
	default:
		writeDevJSON(w, http.StatusOK, map[string]any{
			"requestKey": devRandomUUIDv4(),
			"target":     devOperatorID,
			"role":       "terminal",
			"operation":  action,
			"openOrders": 0,
			"canApprove": false,
		})
	}
}

func (ds *DevServer) handleGetAudit(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	ds.mu.RLock()
	events, ok := ds.auditEvents[branch]
	ds.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, events)
}

func (ds *DevServer) handleGetStorePage(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	ds.mu.RLock()
	pg, ok := ds.storePages[branch]
	ds.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, pg)
}

func (ds *DevServer) handlePostStorePage(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Published  bool   `json:"published"`
		Listed     bool   `json:"listed"`
		Kind       string `json:"kind"`
		Intro      string `json:"intro"`
		Address    string `json:"address"`
		Directions string `json:"directions"`
		Phone      string `json:"phone"`
		Amenities  string `json:"amenities"`
		Parking    string `json:"parking"`
		ClosedNote string `json:"closedNote"`
		Hours      any    `json:"hours"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}
	if strings.TrimSpace(req.Kind) == "" {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}
	ds.mu.Lock()
	defer ds.mu.Unlock()
	pg, ok := ds.storePages[branch]
	if !ok {
		http.NotFound(w, r)
		return
	}
	pg.Published = req.Published
	pg.Listed = req.Listed
	pg.Kind = strings.TrimSpace(req.Kind)
	pg.Intro = strings.TrimSpace(req.Intro)
	pg.Address = strings.TrimSpace(req.Address)
	pg.Directions = strings.TrimSpace(req.Directions)
	pg.Phone = strings.TrimSpace(req.Phone)
	pg.Amenities = strings.TrimSpace(req.Amenities)
	pg.Parking = strings.TrimSpace(req.Parking)
	pg.ClosedNote = strings.TrimSpace(req.ClosedNote)
	pg.Hours = req.Hours
	pg.Saved = true
	pg.ChangedBy = devOperatorID
	pg.ChangedAt = time.Now().UTC()
	writeDevJSON(w, http.StatusOK, pg)
}

func (ds *DevServer) handlePayout(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, map[string]any{
		"currentAddress":     strings.ToLower(ds.Exchange.Deployment.WonPoolAddr.Hex()),
		"currentVersion":     1,
		"phase":              "active",
		"quoteTracking":      "issuer-profile",
		"oldQuotes":          []any{},
		"oldQuoteCount":      0,
		"reserveWithdrawals": []any{},
	})
}

func (ds *DevServer) handleExperience(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, map[string]any{
		"receiptScope":  ds.receiptScope,
		"bookings":      []any{},
		"subscriptions": []any{},
	})
}

func (ds *DevServer) handleLegacy(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, map[string]any{
		"version":     "v1",
		"canWithdraw": false,
		"canResume":   false,
		"ledger": map[string]any{
			"contract":         strings.ToLower(ds.Exchange.Deployment.WonPoolAddr.Hex()),
			"asset":            ds.wonAssetAddr,
			"merchant":         branch,
			"registeredPayout": strings.ToLower(ds.Exchange.Deployment.WonPoolAddr.Hex()),
			"balance":          "0",
		},
	})
}

func (ds *DevServer) handleGetRentalDevice(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	device := r.PathValue("device")
	if !devUUIDPattern.MatchString(branch) || strings.TrimSpace(device) == "" {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, map[string]any{
		"status":                "ok",
		"branch":                branch,
		"device":                device,
		"generation":            1,
		"mode":                  "RENTAL",
		"boardAddr":             strings.ToLower(ds.DevBoardAddr.Hex()),
		"devicePubKeyHex":       "0x" + hex.EncodeToString(ds.DevDevicePubKey),
		"operatorWipePubKeyHex": "0x" + hex.EncodeToString(ds.DevOpWipePubKey),
		"openOrders":            0,
		"remainingKrwc":         "1400000",
	})
}

func (ds *DevServer) handlePostRentalDeviceAction(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	device := r.PathValue("device")
	action := r.PathValue("action")
	if !devUUIDPattern.MatchString(branch) || strings.TrimSpace(device) == "" {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"branch": branch,
		"device": device,
		"action": action,
	})
}

func (ds *DevServer) handleFota(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	device := r.PathValue("device")
	if !devUUIDPattern.MatchString(branch) || strings.TrimSpace(device) == "" {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"branch":   branch,
		"device":   device,
		"campaign": nil,
		"releases": []any{},
	})
}

func (ds *DevServer) handleGetEscrow(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, ds.devEscrowPage())
}

func (ds *DevServer) handleGetClaims(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"branch":     branch,
		"items":      []any{},
		"batches":    []any{},
		"nextCursor": nil,
		"totals":     map[string]string{"claimable": "0", "waiting": "0", "disputed": "0", "held": "0"},
	})
}

func (ds *DevServer) handleGetDisputes(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	writeDevJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"branch":     branch,
		"items":      []any{},
		"nextCursor": nil,
		"totals":     map[string]string{"claimable": "0", "waiting": "0", "disputed": "0", "held": "0"},
	})
}

func (ds *DevServer) devEscrowPage() map[string]any {
	return map[string]any{
		"receiptScope": ds.receiptScope,
		"items":        []any{},
		"totals":       map[string]string{"claimable": "0", "waiting": "0", "disputed": "0", "held": "0"},
		"nextCursor":   nil,
		"tokenAsset":   ds.wonAssetAddr,
		"token": map[string]any{
			"name":     "NU54 Test KRW",
			"symbol":   "tKRW",
			"label":    "tKRW",
			"decimals": 2,
		},
	}
}

func (ds *DevServer) handleFinanceOverview(w http.ResponseWriter, _ *http.Request) {
	ds.mu.RLock()
	orderCount := len(ds.branchOrders[devBranchID])
	ds.mu.RUnlock()
	writeDevJSON(w, http.StatusOK, map[string]any{
		"status":          "ok",
		"branch":          devBranchID,
		"day":             time.Now().UTC().Format("2006-01-02"),
		"zone":            "Asia/Seoul",
		"asset":           ds.wonAssetAddr,
		"gross":           "2500000",
		"refunds":         "0",
		"net":             "2500000",
		"activeRefunds":   0,
		"openFulfillment": orderCount,
		"receiptScope":    ds.receiptScope,
	})
}

func (ds *DevServer) handleFinancePost(w http.ResponseWriter, r *http.Request) {
	op := r.PathValue("operation")
	today := time.Now().UTC().Format("2006-01-02")
	tokenMeta := map[string]any{"name": "NU54 Test KRW", "symbol": "tKRW", "label": "tKRW", "decimals": 2}
	switch op {
	case "escrow-orders":
		writeDevJSON(w, http.StatusOK, ds.devEscrowPage())
	case "escrow-batches":
		writeDevJSON(w, http.StatusOK, map[string]any{"batches": []any{}, "nextCursor": nil})
	case "escrow-claim":
		writeDevJSON(w, http.StatusOK, map[string]any{
			"batchId": devRandomUUIDv4(), "state": "final", "createdAt": time.Now().UTC().Unix(),
			"orders": 0, "requested": "0", "paid": "0", "skipped": []any{},
		})
	case "report", "report-close":
		writeDevJSON(w, http.StatusOK, map[string]any{
			"receiptScope": ds.receiptScope, "day": today, "zone": "Asia/Seoul",
			"gross": "2500000", "refunds": "0", "net": "2500000",
			"activeRefunds": 0, "openFulfillment": 1, "closeRevision": nil,
			"asset": ds.wonAssetAddr, "tokenAsset": ds.wonAssetAddr, "token": tokenMeta,
		})
	case "reconciliation":
		writeDevJSON(w, http.StatusOK, map[string]any{
			"events": []any{}, "receipts": []any{}, "status": "matched",
			"chainGross": "2500000", "chainRefunds": "0", "height": 1000,
		})
	case "refund-queue":
		writeDevJSON(w, http.StatusOK, map[string]any{"items": []any{}, "nextCursor": nil, "tokenAsset": ds.wonAssetAddr, "token": tokenMeta})
	case "deployment-profile":
		writeDevJSON(w, http.StatusOK, map[string]any{
			"status": "verified", "chain": 8283,
			"contract": strings.ToLower(ds.Exchange.Deployment.WonPoolAddr.Hex()),
			"asset":    ds.wonAssetAddr, "beneficiaryVersion": 1,
		})
	case "payment-evidence":
		writeDevJSON(w, http.StatusOK, map[string]any{
			"status": "verified", "chain": 8283, "asset": ds.wonAssetAddr,
			"tokenAsset": ds.wonAssetAddr, "token": tokenMeta,
		})
	default:
		writeDevJSON(w, http.StatusOK, map[string]any{
			"status": "ok", "operation": op, "receiptScope": ds.receiptScope,
			"tokenAsset": ds.wonAssetAddr, "token": tokenMeta,
		})
	}
}

type devCustomerCommerceRequest struct {
	Operation        string                          `json:"operation,omitempty"`
	Branch           string                          `json:"branch,omitempty"`
	Command          json.RawMessage                 `json:"command,omitempty"`
	Cart             *commerce.Cart                  `json:"cart,omitempty"`
	TouristTaxRefund *commerce.TouristTaxDeclaration `json:"touristTaxRefund,omitempty"`
}

func (ds *DevServer) handleCustomerCommerce(w http.ResponseWriter, r *http.Request) {
	var req devCustomerCommerceRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}
	op := strings.TrimSpace(req.Operation)
	branch := strings.TrimSpace(req.Branch)
	if len(req.Command) > 0 {
		var cmd struct {
			Domain    string `json:"domain"`
			Operation string `json:"operation"`
		}
		if err := json.Unmarshal(req.Command, &cmd); err == nil {
			if op == "" {
				op = cmd.Operation
			}
			if branch == "" {
				branch = cmd.Domain
			}
		}
	}
	if branch == "" {
		branch = devBranchID
	}
	if op == "" && req.Cart != nil {
		op = "reserve"
	}
	if op != "reserve" && op != "order.create" {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}
	if req.Cart == nil || len(req.Cart.Items) == 0 {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}
	if req.TouristTaxRefund != nil {
		if err := commerce.ValidateTouristTaxDeclaration(req.TouristTaxRefund); err != nil {
			writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
			return
		}
	}

	ds.mu.Lock()
	defer ds.mu.Unlock()
	st, ok := ds.branchState[branch]
	if !ok {
		http.NotFound(w, r)
		return
	}
	catalog := ds.branchCatalog[branch]
	catalogByKey := make(map[string]devCatalogItem, len(catalog))
	for _, item := range catalog {
		catalogByKey[item.SKU+"/"+item.Option] = item
		if _, exists := catalogByKey[item.SKU]; !exists {
			catalogByKey[item.SKU] = item
		}
	}
	taxLines := make([]commerce.TaxLineInput, 0, len(req.Cart.Items))
	orderItems := make([]devOrderItem, 0, len(req.Cart.Items))
	for _, line := range req.Cart.Items {
		if line.Qty < 1 {
			writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
			return
		}
		item, found := catalogByKey[line.SKU+"/"+line.Option]
		if !found {
			item, found = catalogByKey[line.SKU]
		}
		if !found {
			writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
			return
		}
		price, ok := new(big.Int).SetString(item.Price, 10)
		if !ok {
			writeDevJSON(w, http.StatusInternalServerError, map[string]string{"status": "error", "error": string(service.Unknown)})
			return
		}
		taxLines = append(taxLines, commerce.TaxLineInput{
			SKU:       item.SKU,
			OptionKey: item.Option,
			UnitPrice: price,
			Quantity:  line.Qty,
			Tax:       item.Tax,
			TakeAway:  item.TakeAway,
			TaxRefund: item.TaxRefund,
		})
		orderItems = append(orderItems, devOrderItem{
			SKU:      item.SKU,
			Label:    item.Label,
			Option:   item.Option,
			Quantity: int(line.Qty),
		})
	}

	shopCode := ""
	if st.TaxFreeShop != nil {
		shopCode = st.TaxFreeShop.Designation
	}
	var policy *commerce.InstantTaxRefundPolicy
	if st.InstantTaxRefund != nil {
		policy = &commerce.InstantTaxRefundPolicy{
			Enabled: st.InstantTaxRefund.Enabled,
			MinWon:  st.InstantTaxRefund.MinWon,
			MaxWon:  st.InstantTaxRefund.MaxWon,
			FeeBps:  st.InstantTaxRefund.FeeBps,
		}
	}
	tkrw := commerce.Token{Name: "NU54 Test KRW", Symbol: "tKRW", Label: "tKRW", Decimals: 2}
	breakdown, err := commerce.CalculateInstantTaxBreakdown(taxLines, tkrw, shopCode, policy, req.TouristTaxRefund)
	if err != nil {
		writeDevJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}
	saleID := devRandomUUIDv4()
	var bdJSON *commerce.TaxBreakdownJSON
	if req.TouristTaxRefund != nil {
		bdJSON = breakdown.ToJSON(shopCode, req.TouristTaxRefund)
		bdJSON.SaleID = saleID
	}
	orderNum := ds.nextOrderNum
	ds.nextOrderNum++
	if ds.branchOrders[branch] == nil {
		ds.branchOrders[branch] = make(map[string]*devOrder)
	}
	ds.branchOrders[branch][saleID] = &devOrder{
		Sale:         saleID,
		Number:       orderNum,
		Stage:        "accepted",
		Revision:     1,
		Amount:       breakdown.NetPayable.String(),
		Asset:        ds.wonAssetAddr,
		Items:        orderItems,
		TaxBreakdown: bdJSON,
	}

	reply := map[string]any{
		"status":    "ok",
		"resultRef": saleID,
		"saleId":    saleID,
		"pickupNo":  orderNum,
		"amount":    breakdown.NetPayable.String(),
	}
	if bdJSON != nil {
		reply["taxBreakdown"] = bdJSON
	}
	writeDevJSON(w, http.StatusOK, reply)
}

func (ds *DevServer) handleCustomerStores(w http.ResponseWriter, _ *http.Request) {
	ds.mu.RLock()
	pg := ds.storePages[devBranchID]
	st := ds.branchState[devBranchID]
	ds.mu.RUnlock()
	store := map[string]any{
		"branch": devBranchID,
		"name":   pg.Name,
		"kind":   pg.Kind,
		"intro":  pg.Intro,
	}
	if st.TaxFreeShop != nil {
		store["taxFreeShop"] = st.TaxFreeShop.Designation
	}
	if st.InstantTaxRefund != nil && st.InstantTaxRefund.Enabled && st.TaxFreeShop != nil {
		store["instantTaxRefund"] = map[string]any{
			"enabled": true,
			"minWon":  st.InstantTaxRefund.MinWon,
			"maxWon":  st.InstantTaxRefund.MaxWon,
			"feeBps":  st.InstantTaxRefund.FeeBps,
		}
	}
	writeDevJSON(w, http.StatusOK, map[string]any{"stores": []any{store}})
}

func (ds *DevServer) handleCustomerStore(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	ds.mu.RLock()
	pg, ok := ds.storePages[branch]
	st := ds.branchState[branch]
	ds.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	resp := map[string]any{
		"branch":  branch,
		"name":    pg.Name,
		"kind":    pg.Kind,
		"intro":   pg.Intro,
		"address": pg.Address,
		"phone":   pg.Phone,
		"mode":    st.Mode,
	}
	if st.TaxFreeShop != nil {
		resp["taxFreeShop"] = st.TaxFreeShop.Designation
	}
	if st.InstantTaxRefund != nil && st.InstantTaxRefund.Enabled && st.TaxFreeShop != nil {
		resp["instantTaxRefund"] = map[string]any{
			"enabled": true,
			"minWon":  st.InstantTaxRefund.MinWon,
			"maxWon":  st.InstantTaxRefund.MaxWon,
			"feeBps":  st.InstantTaxRefund.FeeBps,
		}
	}
	writeDevJSON(w, http.StatusOK, resp)
}

func (ds *DevServer) handleCustomerMenu(w http.ResponseWriter, r *http.Request) {
	branch := r.PathValue("branch")
	ds.mu.RLock()
	defer ds.mu.RUnlock()
	st, ok := ds.branchState[branch]
	if !ok {
		http.NotFound(w, r)
		return
	}
	soldOutSet := make([]string, 0, len(st.SoldOut))
	for _, s := range st.SoldOut {
		soldOutSet = append(soldOutSet, s.SKU)
	}
	items := make([]map[string]any, 0, len(ds.branchCatalog[branch]))
	for _, it := range ds.branchCatalog[branch] {
		avail := it.Available
		if slices.Contains(soldOutSet, it.SKU) {
			avail = 0
		}
		items = append(items, map[string]any{
			"version":      ds.catalogVersion[branch],
			"sku":          it.SKU,
			"optionKey":    it.Option,
			"label":        it.Label,
			"asset":        it.Asset,
			"unitPrice":    it.Price,
			"available":    avail,
			"skuAvailable": avail,
			"metadata":     it.Metadata,
		})
	}
	orderState := map[string]any{
		"mode":        st.Mode,
		"autoKitchen": st.AutoKitchen,
	}
	if st.BusyMinutes != nil {
		orderState["busyMinutes"] = *st.BusyMinutes
	}
	if st.ResumeAt != nil {
		orderState["resumeAt"] = *st.ResumeAt
	}
	if st.TaxFreeShop != nil {
		orderState["taxFreeShop"] = st.TaxFreeShop.Designation
	}
	if st.InstantTaxRefund != nil && st.InstantTaxRefund.Enabled && st.TaxFreeShop != nil {
		orderState["instantTaxRefund"] = map[string]any{
			"enabled": true,
			"minWon":  st.InstantTaxRefund.MinWon,
			"maxWon":  st.InstantTaxRefund.MaxWon,
			"feeBps":  st.InstantTaxRefund.FeeBps,
		}
	}
	writeDevJSON(w, http.StatusOK, map[string]any{
		"branch":         branch,
		"label":          ds.branchLabels[branch],
		"catalogVersion": ds.catalogVersion[branch],
		"catalog":        items,
		"orderState":     orderState,
	})
}

func (ds *DevServer) handlePublicTravelOptions(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	branch := r.PathValue("branch")
	if !devUUIDPattern.MatchString(branch) {
		http.NotFound(w, r)
		return
	}
	ds.mu.RLock()
	_, ok := ds.branchState[branch]
	asset := ds.wonAssetAddr
	ds.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	base := time.Now().UTC().Truncate(time.Hour).Add(2 * time.Hour)
	chainID := int32(8283)
	priceVer := int64(1)
	noShow := "full_deposit_forfeit"
	slots := []commerce.TravelSlot{
		{
			ID:     "00000000-0000-4000-8000-000000000701",
			Starts: base,
			TravelTerms: commerce.TravelTerms{
				Terms:        1,
				Cancellation: "free_until_2h_before",
				Asset:        asset,
				Deposit:      "500000",
				Balance:      "1500000",
				PriceVersion: &priceVer,
				NoShow:       &noShow,
				ChainID:      &chainID,
				Cutoff:       base.Add(-2 * time.Hour),
			},
			Remaining: 6,
		},
		{
			ID:     "00000000-0000-4000-8000-000000000702",
			Starts: base.Add(2 * time.Hour),
			TravelTerms: commerce.TravelTerms{
				Terms:        1,
				Cancellation: "free_until_2h_before",
				Asset:        asset,
				Deposit:      "500000",
				Balance:      "1500000",
				PriceVersion: &priceVer,
				NoShow:       &noShow,
				ChainID:      &chainID,
				Cutoff:       base,
			},
			Remaining: 4,
		},
	}
	if attraction, isAttraction := devAttractionByID(branch); isAttraction {
		slots = devAttractionSlots(attraction, base, asset, chainID, priceVer, noShow)
	}
	pickups := []commerce.TravelPickupWindow{
		{
			ID:       "00000000-0000-4000-8000-000000000801",
			StartsAt: base,
			EndsAt:   base.Add(30 * time.Minute),
			Timezone: "Asia/Seoul",
		},
	}
	// The dev server has no ledger and no escrow profile, so no slot can be paid in the app: every slot keeps
	// PayNow false, which is what the field says when it is always present.
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age=15")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(commerce.PublicTravelOptionsReply{
		BookingWindow: commerce.BuildPublicTravelBookingWindow(slots),
		Slots:         slots,
		PickupWindows: pickups,
	})
}

func isValidatedOriginURL(raw string) (*url.URL, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "*" {
		return nil, false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, false
	}
	if u.Path != "" && u.Path != "/" {
		return nil, false
	}
	if u.Path == "/" {
		return nil, false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, false
	}
	return u, true
}

func isAllowedDevCORSOrigin(origin, allowedOrigin string) bool {
	u, ok := isValidatedOriginURL(origin)
	if !ok {
		return false
	}
	host := u.Hostname()
	if u.Scheme == "http" && (strings.EqualFold(host, "localhost") || host == "127.0.0.1" || host == "::1") {
		return true
	}
	if allowedURL, allowedOK := isValidatedOriginURL(allowedOrigin); allowedOK {
		return strings.EqualFold(u.Scheme, allowedURL.Scheme) && strings.EqualFold(u.Host, allowedURL.Host)
	}
	return false
}

func withDevCORS(next http.Handler, allowedOrigin string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" && isAllowedDevCORSOrigin(origin, allowedOrigin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-NU54-Signature, X-NU54-Timestamp")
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
	if err := validateDevModeStartup(addr); err != nil {
		return err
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
	log.Printf("opsd DEV mode listening on http://%s (branch=%s, device=%s, devicePubKey=0x%s, quoter=%s, witness=%s, relayer=%s)",
		strings.TrimPrefix(addr, "http://"), devBranchID, devDeviceID,
		hex.EncodeToString(ds.DevDevicePubKey),
		ds.Exchange.Quoter.Address().Hex(), ds.Exchange.Witness.Address().Hex(), ds.Exchange.Relayer.Address().Hex())
	err = srv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
