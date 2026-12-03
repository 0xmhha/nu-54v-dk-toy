package main

import (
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

type staticOpenOrdersChecker struct {
	counts map[common.Address]int
}

func (c staticOpenOrdersChecker) CountOpenOrders(_ context.Context, board common.Address) (int, error) {
	if c.counts == nil {
		return 0, nil
	}
	return c.counts[board], nil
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

// loadRentalDeviceKeyLookup loads provisioned 32-byte Ed25519 hardware identity keys from
// P05_RENTAL_DEVICE_KEYS_FILE or P05_RENTAL_DEVICE_KEYS_JSON. Always returns a non-nil lookup;
// unknown devices return nil so RentalRedeemOrchestrator fails closed.
func loadRentalDeviceKeyLookup() (settlement.DeviceKeyLookup, error) {
	keys := make(map[string]ed25519.PublicKey)
	var raw []byte
	if path := strings.TrimSpace(os.Getenv("P05_RENTAL_DEVICE_KEYS_FILE")); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("cannot read P05_RENTAL_DEVICE_KEYS_FILE: %w", err)
		}
		raw = data
	} else if inline := strings.TrimSpace(os.Getenv("P05_RENTAL_DEVICE_KEYS_JSON")); inline != "" {
		raw = []byte(inline)
	}
	if len(raw) > 0 {
		var entries map[string]string
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, fmt.Errorf("invalid rental device keys JSON: %w", err)
		}
		for k, hexPub := range entries {
			clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(hexPub)), "0x")
			pub, err := hex.DecodeString(clean)
			if err != nil || len(pub) != ed25519.PublicKeySize {
				return nil, fmt.Errorf("invalid Ed25519 public key for %q", k)
			}
			keys[strings.ToLower(strings.TrimSpace(k))] = ed25519.PublicKey(pub)
		}
	}
	return func(branch, device string) ed25519.PublicKey {
		b := strings.ToLower(strings.TrimSpace(branch))
		d := strings.ToLower(strings.TrimSpace(device))
		if pub, ok := keys[b+"/"+d]; ok {
			return append(ed25519.PublicKey(nil), pub...)
		}
		if pub, ok := keys[d]; ok {
			return append(ed25519.PublicKey(nil), pub...)
		}
		return nil
	}, nil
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

	var closers []func()
	cleanup := func() {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}

	var exStore exchange.Store
	dsn := strings.TrimSpace(os.Getenv("P05_EXCHANGE_DATABASE_URL"))
	if dsn == "" {
		dsn = strings.TrimSpace(fallbackDB)
	}
	if dsn != "" {
		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			cleanup()
			return nil, nil, func() {}, fmt.Errorf("exchange database open failed: %w", err)
		}
		closers = append(closers, pool.Close)
		exStore = &exchange.PostgresStore{DB: pool}
	} else {
		exStore = exchange.NewMemoryStore(nil)
	}

	var verifier exchange.ChainVerifier
	var submitter exchange.ChainSubmitter
	var liquidity exchange.LiquidityReader
	var primaryRate exchange.RateProvider
	var stbClient *ethclient.Client

	sepRPC := strings.TrimSpace(os.Getenv("P05_SEPOLIA_RPC_URL"))
	stbRPC := strings.TrimSpace(os.Getenv("P05_STABLENET_RPC_URL"))
	if sepRPC != "" && stbRPC != "" {
		sepClient, err := ethclient.DialContext(ctx, sepRPC)
		if err != nil {
			cleanup()
			return nil, nil, func() {}, fmt.Errorf("sepolia rpc dial failed: %w", err)
		}
		closers = append(closers, sepClient.Close)
		stbClient, err = ethclient.DialContext(ctx, stbRPC)
		if err != nil {
			cleanup()
			return nil, nil, func() {}, fmt.Errorf("stablenet rpc dial failed: %w", err)
		}
		closers = append(closers, stbClient.Close)
		verifier = &exchange.RPCChainVerifier{Sepolia: sepClient, StableNet: stbClient, Deployment: deploy}
		submitter = &exchange.EVMChainSubmitter{Sepolia: sepClient, StableNet: stbClient, RelayerKey: rKey, Deployment: deploy}
		liquidity = &exchange.RPCLiquidityReader{Sepolia: sepClient, StableNet: stbClient, Deployment: deploy}
		primaryRate = &exchange.RPCFixedRateProvider{Client: stbClient, ContractAddr: deploy.RateProviderAddr, Fixed: true}
	} else {
		sim := exchange.NewSimulatedDualChain(
			deploy,
			crypto.PubkeyToAddress(qKey.PublicKey),
			crypto.PubkeyToAddress(wKey.PublicKey),
			nil, nil,
		)
		verifier, submitter, liquidity = sim, sim, sim
	}

	eng, err := exchange.NewEngine(exchange.EngineConfig{
		Deployment:   deploy,
		QuoterKey:    qKey,
		WitnessKey:   wKey,
		RelayerKey:   rKey,
		Store:        exStore,
		PrimaryRate:  primaryRate,
		Liquidity:    liquidity,
		Verifier:     verifier,
		Submitter:    submitter,
		ChainviewURL: os.Getenv("P05_CHAINVIEW_URL"),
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

func buildRentalRedeemOrchestrator(
	ctx context.Context,
	database string,
	eng *exchange.Engine,
	stbClient *ethclient.Client,
) (*settlement.RentalRedeemOrchestrator, func(), error) {
	deviceKeys, err := loadRentalDeviceKeyLookup()
	if err != nil {
		return nil, func() {}, err
	}
	var rentalStore settlement.RentalRedeemStore = settlement.NewMemoryRentalRedeemStore(nil)
	var openOrders settlement.OpenOrdersChecker = staticOpenOrdersChecker{}
	var closeRental func()
	rentalDSN := strings.TrimSpace(os.Getenv("P05_RENTAL_REDEEM_DATABASE_URL"))
	if rentalDSN == "" {
		rentalDSN = strings.TrimSpace(database)
	}
	if rentalDSN != "" {
		pool, pErr := pgxpool.New(ctx, rentalDSN)
		if pErr != nil {
			return nil, func() {}, fmt.Errorf("rental redeem database open failed: %w", pErr)
		}
		rentalStore = &settlement.PostgresRentalRedeemStore{DB: pool}
		openOrders = &pgOpenOrdersChecker{db: pool}
		closeRental = pool.Close
	}
	var balances settlement.BoardBalanceReader = staticBoardBalanceReader{}
	if stbClient != nil && eng != nil {
		balances = &rpcBoardBalanceReader{
			client:   stbClient,
			asset:    eng.Deployment.WonAssetAddr,
			decimals: eng.Deployment.WonAssetDecimals,
		}
	}
	orch := &settlement.RentalRedeemOrchestrator{
		Store:      rentalStore,
		OpenOrders: openOrders,
		Balances:   balances,
		Swapper:    eng,
		DeviceKeys: deviceKeys,
		Now:        time.Now,
	}
	cleanup := func() {
		if closeRental != nil {
			closeRental()
		}
	}
	return orch, cleanup, nil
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
	eng.RegisterOperations(opsMux, opAuth, origin)

	orch, closeRental, err := buildRentalRedeemOrchestrator(ctx, database, eng, stbClient)
	if err != nil {
		closeEx()
		return func() {}, err
	}
	orch.Register(opsMux, opAuth, origin)

	// Mount new operator paths under mTLS protection alongside existing /v2/operations/ routes.
	mux.Handle("GET /v2/operations/exchange/overview", authority.Protect(credentials, opsMux))
	mux.Handle("POST /v2/operations/exchange/circuit-breaker", authority.Protect(credentials, opsMux))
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

// errDevModeDisabled guards against accidentally running dev mode without explicit opt-in.
var errDevModeDisabled = errors.New("dev mode disabled")
