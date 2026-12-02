package main

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/authority"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/exchange"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/settlement"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/jackc/pgx/v5/pgxpool"
)

func loadECDSAKeyFile(envVar string) (*ecdsa.PrivateKey, error) {
	raw, err := keyFile(envVar)
	if err != nil {
		return nil, err
	}
	return crypto.ToECDSA(raw[:])
}

func loadSupportOps(ctx context.Context, fallbackDB string) (*commerce.SupportOps, func(), error) {
	secret := strings.TrimSpace(os.Getenv("P05_SUPPORT_HMAC_SECRET"))
	if secret == "" && os.Getenv("P05_SUPPORT_HMAC_SECRET_FILE") != "" {
		raw, err := os.ReadFile(os.Getenv("P05_SUPPORT_HMAC_SECRET_FILE"))
		if err != nil {
			return nil, func() {}, fmt.Errorf("cannot read P05_SUPPORT_HMAC_SECRET_FILE: %w", err)
		}
		secret = strings.TrimSpace(string(raw))
	}
	dsn := os.Getenv("P05_SUPPORT_DATABASE_URL")
	if dsn == "" {
		dsn = fallbackDB
	}
	if secret == "" && os.Getenv("P05_SUPPORT_DATABASE_URL") == "" {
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
		HMACSecret: []byte(secret),
	}, cleanup, nil
}

func loadExchangeEngine(ctx context.Context, poll context.Context, fallbackDB string) (*exchange.Engine, func(), error) {
	if os.Getenv("P05_EXCHANGE_ENABLED") != "1" {
		return nil, func() {}, nil
	}
	qKey, err := loadECDSAKeyFile("P05_EXCHANGE_QUOTER_KEY_FILE")
	if err != nil {
		return nil, func() {}, err
	}
	wKey, err := loadECDSAKeyFile("P05_EXCHANGE_WITNESS_KEY_FILE")
	if err != nil {
		return nil, func() {}, err
	}
	rKey, err := loadECDSAKeyFile("P05_EXCHANGE_RELAYER_KEY_FILE")
	if err != nil {
		return nil, func() {}, err
	}

	deploy := exchange.DefaultDeploymentConfig()
	if v := os.Getenv("P05_EXCHANGE_RETURN_VAULT"); common.IsHexAddress(v) {
		deploy.ReturnVaultAddr = common.HexToAddress(v)
	}
	if v := os.Getenv("P05_EXCHANGE_WON_REDEEM"); common.IsHexAddress(v) {
		deploy.WonRedeemAddr = common.HexToAddress(v)
	}
	if v := os.Getenv("P05_EXCHANGE_CHARGE_DEPOSIT"); common.IsHexAddress(v) {
		deploy.ChargeDepositAddr = common.HexToAddress(v)
	}
	if v := os.Getenv("P05_EXCHANGE_WON_POOL"); common.IsHexAddress(v) {
		deploy.WonPoolAddr = common.HexToAddress(v)
	}
	if v := os.Getenv("P05_EXCHANGE_RATE_PROVIDER"); common.IsHexAddress(v) {
		deploy.RateProviderAddr = common.HexToAddress(v)
	}

	var closers []func()
	cleanup := func() {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}

	var exStore exchange.Store
	dsn := os.Getenv("P05_EXCHANGE_DATABASE_URL")
	if dsn == "" {
		dsn = fallbackDB
	}
	if dsn != "" {
		pool, err := pgxpool.New(ctx, dsn)
		if err != nil {
			cleanup()
			return nil, func() {}, fmt.Errorf("exchange database open failed: %w", err)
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

	sepRPC := os.Getenv("P05_SEPOLIA_RPC_URL")
	stbRPC := os.Getenv("P05_STABLENET_RPC_URL")
	if sepRPC != "" && stbRPC != "" {
		sepClient, err := ethclient.DialContext(ctx, sepRPC)
		if err != nil {
			cleanup()
			return nil, func() {}, fmt.Errorf("sepolia rpc dial failed: %w", err)
		}
		closers = append(closers, sepClient.Close)
		stbClient, err := ethclient.DialContext(ctx, stbRPC)
		if err != nil {
			cleanup()
			return nil, func() {}, fmt.Errorf("stablenet rpc dial failed: %w", err)
		}
		closers = append(closers, stbClient.Close)
		verifier = &exchange.RPCChainVerifier{Sepolia: sepClient, StableNet: stbClient, Deployment: deploy}
		submitter = &exchange.EVMChainSubmitter{Sepolia: sepClient, StableNet: stbClient, RelayerKey: rKey, Deployment: deploy}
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
		return nil, func() {}, err
	}
	go eng.Reconciler.Run(poll, 5*time.Second)
	return eng, cleanup, nil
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

func installExchangeAndRentalRedeem(
	ctx context.Context,
	poll context.Context,
	database string,
	credentials map[string]service.Principal,
	origin string,
	mux *http.ServeMux,
	customerMux *http.ServeMux,
) (func(), error) {
	eng, closeEx, err := loadExchangeEngine(ctx, poll, database)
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

	var rentalStore settlement.RentalRedeemStore = settlement.NewMemoryRentalRedeemStore(nil)
	var closeRental func()
	if database != "" {
		if pool, pErr := pgxpool.New(ctx, database); pErr == nil {
			rentalStore = &settlement.PostgresRentalRedeemStore{DB: pool}
			closeRental = pool.Close
		}
	}
	orch := &settlement.RentalRedeemOrchestrator{
		Swapper: eng,
		Store:   rentalStore,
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
		if closeRental != nil {
			closeRental()
		}
		closeEx()
	}, nil
}

// errDevModeDisabled guards against accidentally running dev mode without explicit opt-in.
var errDevModeDisabled = errors.New("dev mode disabled")
