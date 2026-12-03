package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/charge"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/authority"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/exchange"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/settlement"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var boardERC20BalanceABI, _ = abi.JSON(strings.NewReader(`[
	{"inputs":[{"name":"account","type":"address"}],"name":"balanceOf","outputs":[{"name":"","type":"uint256"}],"stateMutability":"view","type":"function"}
]`))

func loadECDSAKeyFile(envVar string) (*ecdsa.PrivateKey, error) {
	raw, err := keyFile(envVar)
	if err != nil {
		return nil, err
	}
	return crypto.ToECDSA(raw[:])
}

// loadSupportHMACSecret resolves the P09 <-> P05 shared secret from env or file,
// supporting both P05_SUPPORT_HMAC_SECRET and its alias P05_INTERNAL_HMAC_KEY (utf8 or base64:).
func loadSupportHMACSecret() ([]byte, error) {
	raw := strings.TrimSpace(os.Getenv("P05_SUPPORT_HMAC_SECRET"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("P05_INTERNAL_HMAC_KEY"))
	}
	if raw == "" {
		for _, fileEnv := range []string{"P05_SUPPORT_HMAC_SECRET_FILE", "P05_INTERNAL_HMAC_KEY_FILE"} {
			if p := strings.TrimSpace(os.Getenv(fileEnv)); p != "" {
				data, err := os.ReadFile(p)
				if err != nil {
					return nil, fmt.Errorf("cannot read %s: %w", fileEnv, err)
				}
				raw = strings.TrimSpace(string(data))
				break
			}
		}
	}
	return commerce.ParseHMACSecret(raw)
}

func loadSupportOps(ctx context.Context, fallbackDB string) (*commerce.SupportOps, func(), error) {
	secret, err := loadSupportHMACSecret()
	if err != nil {
		return nil, func() {}, fmt.Errorf("invalid support HMAC secret: %w", err)
	}
	dsn := strings.TrimSpace(os.Getenv("P05_SUPPORT_DATABASE_URL"))
	if dsn == "" {
		dsn = strings.TrimSpace(fallbackDB)
	}
	// Keep SupportOps enabled whenever a database or HMAC secret is configured so operator queue
	// routes remain available even without an internal HMAC secret (internal intake fails closed with 401).
	if len(secret) == 0 && dsn == "" {
		return nil, func() {}, nil
	}
	var store commerce.SupportStore
	cleanup := func() {}
	if dsn != "" {
		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			return nil, func() {}, fmt.Errorf("support database open failed: %w", err)
		}
		store = &commerce.PostgresSupportStore{DB: pool}
		cleanup = pool.Close
	} else {
		store = commerce.NewMemorySupportStore(nil)
	}
	return &commerce.SupportOps{
		Store:      store,
		HMACSecret: secret,
	}, cleanup, nil
}

// pgOpenOrdersChecker queries live unfinished board orders via migration 132 SECURITY DEFINER SQL.
type pgOpenOrdersChecker struct {
	db *pgxpool.Pool
}

func (c *pgOpenOrdersChecker) CountOpenOrders(ctx context.Context, board common.Address) (int, error) {
	if c == nil || c.db == nil {
		return 0, errors.New("rental redeem: open orders database unavailable")
	}
	var count int
	err := c.db.QueryRow(ctx, `SELECT ledger.rental_board_open_orders($1)`, board.Bytes()).Scan(&count)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "42883" {
		err = c.db.QueryRow(ctx, `SELECT ledger.payer_open_orders($1)`, board.Bytes()).Scan(&count)
	}
	return count, err
}

// rpcBoardBalanceReader reads live KRWC ERC-20 balance on StableNet (8283) scaled to 0.01 won.
type rpcBoardBalanceReader struct {
	client   *ethclient.Client
	asset    common.Address
	decimals uint8
}

func (r *rpcBoardBalanceReader) ResidualWon(ctx context.Context, board common.Address) (*big.Int, error) {
	if r == nil || r.client == nil || r.asset == (common.Address{}) {
		return nil, errors.New("rental redeem: stablenet balance reader unavailable")
	}
	data, err := boardERC20BalanceABI.Pack("balanceOf", board)
	if err != nil {
		return nil, err
	}
	raw, err := r.client.CallContract(ctx, ethereum.CallMsg{To: &r.asset, Data: data}, nil)
	if err != nil {
		return nil, err
	}
	vals, err := boardERC20BalanceABI.Unpack("balanceOf", raw)
	if err != nil || len(vals) != 1 {
		return nil, errors.New("rental redeem: balanceOf unpack failed")
	}
	bal, ok := vals[0].(*big.Int)
	if !ok || bal == nil || bal.Sign() < 0 {
		return nil, errors.New("rental redeem: invalid balanceOf value")
	}
	scale := big.NewInt(1)
	if r.decimals > charge.WonDecimals {
		scale = new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(r.decimals-charge.WonDecimals)), nil)
	}
	return new(big.Int).Quo(bal, scale), nil
}

// loadRentalDeviceKeys loads provisioned 32-byte Ed25519 hardware identity keys from
// P05_RENTAL_DEVICE_KEYS_FILE or P05_RENTAL_DEVICE_KEYS_JSON.
func loadRentalDeviceKeys() (map[string]ed25519.PublicKey, settlement.DeviceKeyLookup, error) {
	keys := make(map[string]ed25519.PublicKey)
	var raw []byte
	if path := strings.TrimSpace(os.Getenv("P05_RENTAL_DEVICE_KEYS_FILE")); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, fmt.Errorf("cannot read P05_RENTAL_DEVICE_KEYS_FILE: %w", err)
		}
		raw = data
	} else if inline := strings.TrimSpace(os.Getenv("P05_RENTAL_DEVICE_KEYS_JSON")); inline != "" {
		raw = []byte(inline)
	}
	if len(raw) > 0 {
		var entries map[string]string
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, nil, fmt.Errorf("invalid rental device keys JSON: %w", err)
		}
		for k, hexPub := range entries {
			clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(hexPub)), "0x")
			pub, err := hex.DecodeString(clean)
			if err != nil || len(pub) != ed25519.PublicKeySize {
				return nil, nil, fmt.Errorf("invalid Ed25519 public key for %q", k)
			}
			keys[strings.ToLower(strings.TrimSpace(k))] = ed25519.PublicKey(pub)
		}
	}
	lookup := func(branch, device string) ed25519.PublicKey {
		b := strings.ToLower(strings.TrimSpace(branch))
		d := strings.ToLower(strings.TrimSpace(device))
		if pub, ok := keys[b+"/"+d]; ok {
			return append(ed25519.PublicKey(nil), pub...)
		}
		if pub, ok := keys[d]; ok {
			return append(ed25519.PublicKey(nil), pub...)
		}
		return nil
	}
	return keys, lookup, nil
}

// loadRentalDeviceKeyLookup loads provisioned 32-byte Ed25519 hardware identity keys from
// P05_RENTAL_DEVICE_KEYS_FILE or P05_RENTAL_DEVICE_KEYS_JSON. Always returns a non-nil lookup;
// unknown devices return nil so RentalRedeemOrchestrator fails closed.
func loadRentalDeviceKeyLookup() (settlement.DeviceKeyLookup, error) {
	_, lookup, err := loadRentalDeviceKeys()
	return lookup, err
}

// loadRentalOperatorSigningKey reads the operator Ed25519 wipe-authorization signing key from
// P05_RENTAL_OPERATOR_SIGNING_KEY_FILE (32-byte hex seed or 64-byte hex Ed25519 private key).
func loadRentalOperatorSigningKey() (ed25519.PrivateKey, error) {
	path := strings.TrimSpace(os.Getenv("P05_RENTAL_OPERATOR_SIGNING_KEY_FILE"))
	if path == "" {
		return nil, errors.New("rental redeem orchestrator requires P05_RENTAL_OPERATOR_SIGNING_KEY_FILE")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read P05_RENTAL_OPERATOR_SIGNING_KEY_FILE: %w", err)
	}
	clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(string(data))), "0x")
	raw, err := hex.DecodeString(clean)
	if err != nil {
		return nil, fmt.Errorf("invalid hex in P05_RENTAL_OPERATOR_SIGNING_KEY_FILE: %w", err)
	}
	switch len(raw) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(raw), nil
	case ed25519.PrivateKeySize:
		return ed25519.PrivateKey(raw), nil
	default:
		return nil, fmt.Errorf("invalid Ed25519 key length in P05_RENTAL_OPERATOR_SIGNING_KEY_FILE: got %d bytes", len(raw))
	}
}

func applyAddrEnvOverride(envKey string, dst *common.Address) error {
	v := strings.TrimSpace(os.Getenv(envKey))
	if v == "" {
		return nil
	}
	if !common.IsHexAddress(v) {
		return fmt.Errorf("invalid %s hex address %q", envKey, v)
	}
	*dst = common.HexToAddress(v)
	return nil
}

func loadExchangeEngine(ctx context.Context, poll context.Context, fallbackDB string) (*exchange.Engine, *ethclient.Client, func(), error) {
	if os.Getenv("P05_EXCHANGE_ENABLED") != "1" {
		return nil, nil, func() {}, nil
	}
	qKey, err := loadECDSAKeyFile("P05_EXCHANGE_QUOTER_KEY_FILE")
	if err != nil {
		return nil, nil, func() {}, err
	}
	wKey, err := loadECDSAKeyFile("P05_EXCHANGE_WITNESS_KEY_FILE")
	if err != nil {
		return nil, nil, func() {}, err
	}
	rKey, err := loadECDSAKeyFile("P05_EXCHANGE_RELAYER_KEY_FILE")
	if err != nil {
		return nil, nil, func() {}, err
	}
	qSigner, err := exchange.SignerFromECDSA(qKey)
	if err != nil {
		return nil, nil, func() {}, err
	}
	wSigner, err := exchange.SignerFromECDSA(wKey)
	if err != nil {
		return nil, nil, func() {}, err
	}
	rSigner, err := exchange.SignerFromECDSA(rKey)
	if err != nil {
		return nil, nil, func() {}, err
	}
	if qSigner.Address() == wSigner.Address() || qSigner.Address() == rSigner.Address() || wSigner.Address() == rSigner.Address() {
		return nil, nil, func() {}, errors.New("exchange role signers (quoter, witness, relayer) must have strictly distinct addresses")
	}

	deploy := exchange.DefaultDeploymentConfig()
	for _, ov := range []struct {
		env string
		dst *common.Address
	}{
		{"P05_EXCHANGE_RETURN_VAULT", &deploy.ReturnVaultAddr},
		{"P05_EXCHANGE_WON_REDEEM", &deploy.WonRedeemAddr},
		{"P05_EXCHANGE_CHARGE_DEPOSIT", &deploy.ChargeDepositAddr},
		{"P05_EXCHANGE_WON_POOL", &deploy.WonPoolAddr},
		{"P05_EXCHANGE_RATE_PROVIDER", &deploy.RateProviderAddr},
	} {
		if err := applyAddrEnvOverride(ov.env, ov.dst); err != nil {
			return nil, nil, func() {}, err
		}
	}
	if err := exchange.ValidateProductionDeploymentConfig(deploy); err != nil {
		return nil, nil, func() {}, err
	}

	// C-04 fail-closed production invariants: refuse to fall back to in-memory stores or simulated chains.
	dsn := strings.TrimSpace(os.Getenv("P05_EXCHANGE_DATABASE_URL"))
	if dsn == "" {
		dsn = strings.TrimSpace(fallbackDB)
	}
	if dsn == "" {
		return nil, nil, func() {}, errors.New("exchange engine requires P05_EXCHANGE_DATABASE_URL (or P05_COMMERCE_DATABASE_URL); in-memory fallback is forbidden in production")
	}
	sepRPC := strings.TrimSpace(os.Getenv("P05_SEPOLIA_RPC_URL"))
	stbRPC := strings.TrimSpace(os.Getenv("P05_STABLENET_RPC_URL"))
	if sepRPC == "" || stbRPC == "" {
		return nil, nil, func() {}, errors.New("exchange engine requires P05_SEPOLIA_RPC_URL and P05_STABLENET_RPC_URL; simulated dual-chain fallback is forbidden in production")
	}

	var closers []func()
	cleanup := func() {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		cleanup()
		return nil, nil, func() {}, fmt.Errorf("exchange database open failed: %w", err)
	}
	closers = append(closers, pool.Close)
	exStore := &exchange.PostgresStore{DB: pool}

	sepClient, err := ethclient.DialContext(ctx, sepRPC)
	if err != nil {
		cleanup()
		return nil, nil, func() {}, fmt.Errorf("sepolia rpc dial failed: %w", err)
	}
	closers = append(closers, sepClient.Close)
	stbClient, err := ethclient.DialContext(ctx, stbRPC)
	if err != nil {
		cleanup()
		return nil, nil, func() {}, fmt.Errorf("stablenet rpc dial failed: %w", err)
	}
	closers = append(closers, stbClient.Close)

	rpcLiquidity := &exchange.RPCLiquidityReader{Sepolia: sepClient, StableNet: stbClient, Deployment: deploy}
	verifier := &exchange.RPCChainVerifier{Sepolia: sepClient, StableNet: stbClient, Deployment: deploy}
	submitter := &exchange.EVMChainSubmitter{
		Sepolia:       sepClient,
		StableNet:     stbClient,
		RelayerKey:    rKey,
		RelayerSigner: rSigner,
		Deployment:    deploy,
		Metadata:      rpcLiquidity,
	}
	primaryRate := &exchange.RPCFixedRateProvider{Client: stbClient, ContractAddr: deploy.RateProviderAddr, Fixed: true}

	eng, err := exchange.NewEngine(exchange.EngineConfig{
		Deployment:    deploy,
		QuoterKey:     qKey,
		WitnessKey:    wKey,
		RelayerKey:    rKey,
		QuoterSigner:  qSigner,
		WitnessSigner: wSigner,
		RelayerSigner: rSigner,
		Store:         exStore,
		PrimaryRate:   primaryRate,
		Liquidity:     rpcLiquidity,
		Verifier:      verifier,
		Submitter:     submitter,
		ChainviewURL:  os.Getenv("P05_CHAINVIEW_URL"),
	})
	if err != nil {
		cleanup()
		return nil, nil, func() {}, err
	}
	go eng.Reconciler.Run(poll, 5*time.Second)
	return eng, stbClient, cleanup, nil
}

func operatorAuthFunc(credentials map[string]service.Principal) func(*http.Request) (service.Principal, bool) {
	return func(r *http.Request) (service.Principal, bool) {
		principal, _, exists := service.CurrentClientPrincipal(r.TLS, credentials, time.Now())
		if !exists || principal.Role != "operator" || principal.ExpiresAt <= time.Now().Unix() {
			return service.Principal{}, false
		}
		return principal, true
	}
}

// exchangeOverviewAuthFunc permits operator or exchange-admin mTLS principals to inspect exchange telemetry.
func exchangeOverviewAuthFunc(credentials map[string]service.Principal) func(*http.Request) (service.Principal, bool) {
	return func(r *http.Request) (service.Principal, bool) {
		principal, _, exists := service.CurrentClientPrincipal(r.TLS, credentials, time.Now())
		if !exists || principal.ExpiresAt <= time.Now().Unix() {
			return service.Principal{}, false
		}
		if principal.Role != "operator" && principal.Role != "exchange-admin" {
			return service.Principal{}, false
		}
		return principal, true
	}
}

// exchangeAdminAuthFunc enforces separate exchange-admin privileges on circuit-breaker control (P05-03).
func exchangeAdminAuthFunc(credentials map[string]service.Principal) func(*http.Request) (service.Principal, bool) {
	return func(r *http.Request) (service.Principal, bool) {
		principal, _, exists := service.CurrentClientPrincipal(r.TLS, credentials, time.Now())
		if !exists || principal.ExpiresAt <= time.Now().Unix() {
			return service.Principal{}, false
		}
		if exchange.IsExchangeAdminPrincipal(principal) {
			return principal, true
		}
		if raw := strings.TrimSpace(os.Getenv("P05_EXCHANGE_ADMIN_SUBJECTS")); raw != "" {
			for _, subj := range strings.Split(raw, ",") {
				if trimmed := strings.TrimSpace(subj); trimmed != "" && strings.EqualFold(trimmed, principal.Subject) {
					return principal, true
				}
			}
		}
		return service.Principal{}, false
	}
}

func buildRentalRedeemOrchestrator(
	ctx context.Context,
	database string,
	eng *exchange.Engine,
	stbClient *ethclient.Client,
) (*settlement.RentalRedeemOrchestrator, func(), error) {
	// C-04 fail-closed production invariants: require live exchange engine, RPC balance reader,
	// PostgreSQL persistence, provisioned device keys, and dedicated operator wipe signing key.
	if eng == nil || stbClient == nil {
		return nil, func() {}, errors.New("rental redeem orchestrator requires live exchange engine and stablenet RPC client")
	}
	rentalDSN := strings.TrimSpace(os.Getenv("P05_RENTAL_REDEEM_DATABASE_URL"))
	if rentalDSN == "" {
		rentalDSN = strings.TrimSpace(database)
	}
	if rentalDSN == "" {
		return nil, func() {}, errors.New("rental redeem orchestrator requires P05_RENTAL_REDEEM_DATABASE_URL (or P05_COMMERCE_DATABASE_URL); in-memory fallback is forbidden in production")
	}
	deviceKeyMap, deviceKeys, err := loadRentalDeviceKeys()
	if err != nil {
		return nil, func() {}, err
	}
	if len(deviceKeyMap) == 0 {
		return nil, func() {}, errors.New("rental redeem orchestrator requires provisioned P05_RENTAL_DEVICE_KEYS_FILE or P05_RENTAL_DEVICE_KEYS_JSON")
	}
	opWipeKey, err := loadRentalOperatorSigningKey()
	if err != nil {
		return nil, func() {}, err
	}
	opPub, ok := opWipeKey.Public().(ed25519.PublicKey)
	if !ok || len(opPub) != ed25519.PublicKeySize {
		return nil, func() {}, errors.New("rental redeem orchestrator: invalid operator Ed25519 public key")
	}
	for devKeyID, devPub := range deviceKeyMap {
		if bytes.Equal(opPub, devPub) {
			return nil, func() {}, fmt.Errorf("operator wipe signing key must not equal provisioned device identity key (%s)", devKeyID)
		}
	}

	pool, pErr := pgxpool.New(ctx, rentalDSN)
	if pErr != nil {
		return nil, func() {}, fmt.Errorf("rental redeem database open failed: %w", pErr)
	}
	orch := &settlement.RentalRedeemOrchestrator{
		Store:      &settlement.PostgresRentalRedeemStore{DB: pool},
		OpenOrders: &pgOpenOrdersChecker{db: pool},
		Balances: &rpcBoardBalanceReader{
			client:   stbClient,
			asset:    eng.Deployment.WonAssetAddr,
			decimals: eng.Deployment.WonAssetDecimals,
		},
		Swapper:         eng,
		DeviceKeys:      deviceKeys,
		OperatorWipeKey: opWipeKey,
		Now:             time.Now,
	}
	return orch, pool.Close, nil
}

func installExchangeAndRentalRedeem(
	ctx context.Context,
	poll context.Context,
	database string,
	credentials map[string]service.Principal,
	origin string,
	mux *http.ServeMux,
	customerMux *http.ServeMux,
) (func(), error) {
	eng, stbClient, closeEx, err := loadExchangeEngine(ctx, poll, database)
	if err != nil {
		return func() {}, err
	}
	if eng == nil {
		return func() {}, nil
	}
	eng.RegisterPublic(mux)
	if customerMux != nil {
		eng.RegisterPublic(customerMux)
	}
	opAuth := operatorAuthFunc(credentials)
	opsMux := http.NewServeMux()
	eng.RegisterOperationsWithAdmin(opsMux, exchangeOverviewAuthFunc(credentials), exchangeAdminAuthFunc(credentials), origin)

	orch, closeRental, err := buildRentalRedeemOrchestrator(ctx, database, eng, stbClient)
	if err != nil {
		closeEx()
		return func() {}, err
	}
	orch.Register(opsMux, opAuth, origin)

	// Mount new operator paths under mTLS protection alongside existing /v2/operations/ routes.
	mux.Handle("GET /v2/operations/exchange/overview", authority.Protect(credentials, opsMux))
	mux.Handle("POST /v2/operations/exchange/circuit-breaker", authority.Protect(credentials, opsMux))
	mux.Handle("POST /v2/operations/rental/{branch}/{device}/wipe-authorization", authority.Protect(credentials, opsMux))
	mux.Handle("POST /v2/operations/rental/{branch}/{device}/redeem-wipe", authority.Protect(credentials, opsMux))
	mux.Handle("GET /v2/operations/rental/{branch}/{device}/redeem-wipe", authority.Protect(credentials, opsMux))
	mux.Handle("GET /v2/operations/rental/redeem-wipes", authority.Protect(credentials, opsMux))

	log.Printf("exchange engine enabled (quoter=%s witness=%s relayer=%s)",
		eng.Quoter.Address().Hex(), eng.Witness.Address().Hex(), eng.Relayer.Address().Hex())
	return func() {
		closeRental()
		closeEx()
	}, nil
}

// opsConsoleSecurityHeaders enforces CSP, HSTS (on HTTPS), X-Frame-Options, nosniff, and Referrer-Policy
// for the statically served /ops/ console (P05-04).
func opsConsoleSecurityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// errDevModeDisabled guards against accidentally running dev mode without explicit opt-in.
var errDevModeDisabled = errors.New("dev mode disabled")
