package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/headerhash"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/chainview"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/ingest"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
)

const (
	defaultExchangeStreamID     = "e3a7c828-3111-4551-8111-000000000001"
	defaultExchangeGenerationID = "e3a7c828-3111-4551-8111-000000000002"
)

type exchangeChainTarget struct {
	ChainID    uint64
	RPCTag     string
	RPCURL     string
	StartBlock uint64
	Contracts  ingest.ChargeContracts
	Addresses  []common.Address
	Topics     []common.Hash
}

// contractsAndTopicsForChain delegates to chainview.ContractsAndTopicsForChain.
func contractsAndTopicsForChain(chainID uint64, all ingest.ChargeContracts) (ingest.ChargeContracts, []common.Address, []common.Hash) {
	return chainview.ContractsAndTopicsForChain(chainID, all)
}

func parseExchangeContractsFromEnv() (ingest.ChargeContracts, error) {
	var all ingest.ChargeContracts
	for _, item := range []struct {
		envName string
		dest    *common.Address
	}{
		{"P07_CHARGE_DEPOSIT_ADDR", &all.ChargeDeposit},
		{"P07_WON_POOL_ADDR", &all.WonPool},
		{"P07_WON_RETURN_VAULT_ADDR", &all.WonReturnVault},
		{"P07_WON_REDEEM_ADDR", &all.WonRedeem},
	} {
		if raw := strings.TrimSpace(os.Getenv(item.envName)); raw != "" {
			if !common.IsHexAddress(raw) {
				return ingest.ChargeContracts{}, fmt.Errorf("invalid address in %s", item.envName)
			}
			*item.dest = common.HexToAddress(raw)
		}
	}
	return all, nil
}

func parseStartBlock(envName, fallback string) (uint64, error) {
	raw := strings.TrimSpace(os.Getenv(envName))
	if raw == "" {
		raw = fallback
	}
	v, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s", envName)
	}
	return v, nil
}

func loadExchangeTargets(all ingest.ChargeContracts) ([]exchangeChainTarget, error) {
	defaultStart := env("P07_EXCHANGE_START_BLOCK", "1")
	rpc8283 := strings.TrimSpace(os.Getenv("P07_EXCHANGE_8283_RPC"))
	rpc11155111 := strings.TrimSpace(os.Getenv("P07_EXCHANGE_11155111_RPC"))

	var targets []exchangeChainTarget
	if rpc8283 != "" || rpc11155111 != "" {
		if rpc11155111 != "" {
			start, err := parseStartBlock("P07_EXCHANGE_11155111_START_BLOCK", defaultStart)
			if err != nil {
				return nil, err
			}
			scoped, addrs, topics := contractsAndTopicsForChain(chainview.ChainIDSepolia, all)
			if len(addrs) == 0 {
				return nil, errors.New("P07_EXCHANGE_11155111_RPC requires P07_CHARGE_DEPOSIT_ADDR and/or P07_WON_REDEEM_ADDR")
			}
			targets = append(targets, exchangeChainTarget{
				ChainID:    chainview.ChainIDSepolia,
				RPCTag:     "sepolia-11155111",
				RPCURL:     rpc11155111,
				StartBlock: start,
				Contracts:  scoped,
				Addresses:  addrs,
				Topics:     topics,
			})
		}
		if rpc8283 != "" {
			start, err := parseStartBlock("P07_EXCHANGE_8283_START_BLOCK", defaultStart)
			if err != nil {
				return nil, err
			}
			scoped, addrs, topics := contractsAndTopicsForChain(chainview.ChainIDStableNet, all)
			if len(addrs) == 0 {
				return nil, errors.New("P07_EXCHANGE_8283_RPC requires P07_WON_POOL_ADDR and/or P07_WON_RETURN_VAULT_ADDR")
			}
			targets = append(targets, exchangeChainTarget{
				ChainID:    chainview.ChainIDStableNet,
				RPCTag:     "stablenet-8283",
				RPCURL:     rpc8283,
				StartBlock: start,
				Contracts:  scoped,
				Addresses:  addrs,
				Topics:     topics,
			})
		}
		return targets, nil
	}

	// Backward-compatible single-chain mode.
	rpcURL := strings.TrimSpace(os.Getenv("P07_EXCHANGE_RPC"))
	chainIDStr := strings.TrimSpace(os.Getenv("P07_EXCHANGE_CHAIN_ID"))
	if rpcURL == "" || chainIDStr == "" {
		return nil, errors.New("configure P07_EXCHANGE_8283_RPC / P07_EXCHANGE_11155111_RPC (or legacy P07_EXCHANGE_RPC + P07_EXCHANGE_CHAIN_ID)")
	}
	chainID, err := strconv.ParseUint(chainIDStr, 10, 64)
	if err != nil || chainID == 0 {
		return nil, errors.New("invalid P07_EXCHANGE_CHAIN_ID")
	}
	start, err := parseStartBlock("P07_EXCHANGE_START_BLOCK", "1")
	if err != nil {
		return nil, err
	}
	scoped, addrs, topics := contractsAndTopicsForChain(chainID, all)
	if len(addrs) == 0 {
		return nil, fmt.Errorf("at least one exchange contract address env var is required for chain %d", chainID)
	}
	targets = append(targets, exchangeChainTarget{
		ChainID:    chainID,
		RPCTag:     fmt.Sprintf("chain-%d", chainID),
		RPCURL:     rpcURL,
		StartBlock: start,
		Contracts:  scoped,
		Addresses:  addrs,
		Topics:     topics,
	})
	return targets, nil
}

// runChargeExchange polls finalized ChargeDeposit / WonPool / WonReturnVault / WonRedeem logs
// across one or both EVM chains (11155111 Sepolia & 8283 StableNet), auto-bootstraps the exchange
// stream/generation/read_target when absent, updates per-chain finality watermarks, and persists
// idempotent cross-chain facts into chainview.exchange_* tables.
//
// Environment:
//
//	P07_CHAINVIEW_DATABASE_URL      PostgreSQL URL with nu54_p07_ingest capability (required)
//	P07_EXCHANGE_8283_RPC           StableNet (8283) JSON-RPC URL (dual-chain mode)
//	P07_EXCHANGE_11155111_RPC       Sepolia (11155111) JSON-RPC URL (dual-chain mode)
//	P07_EXCHANGE_RPC                Legacy single-chain JSON-RPC URL
//	P07_EXCHANGE_CHAIN_ID           Legacy single-chain numeric chain id
//	P07_EXCHANGE_STREAM_ID          Optional exchange stream UUID (auto-bootstrapped if omitted)
//	P07_EXCHANGE_GENERATION_ID      Optional target chainview.generation UUID (auto-bootstrapped if omitted)
//	P07_EXCHANGE_START_BLOCK        Default first block height to scan (default 1)
//	P07_EXCHANGE_8283_START_BLOCK   Optional StableNet start block override
//	P07_EXCHANGE_11155111_START_BLOCK Optional Sepolia start block override
//	P07_CHARGE_DEPOSIT_ADDR         Sepolia ChargeDeposit address
//	P07_WON_REDEEM_ADDR             Sepolia WonRedeem address
//	P07_WON_POOL_ADDR               StableNet WonPool address
//	P07_WON_RETURN_VAULT_ADDR       StableNet WonReturnVault address
//	P07_EXCHANGE_UNIT_SCALE         Optional integer asset unit scale (default 1)
//	P07_POLL                        Poll interval (default 2s)
//	P07_PUBLIC_DATABASE_URL         Optional nu54_p07_public URL to also serve GET/OPTIONS /v2/explorer/exchange
//	P07_PUBLIC_HTTP_ADDR            Optional public HTTP listen addr (default 127.0.0.1:8081)
//	P07_CORS_ORIGIN                 Optional comma-separated allowed CORS origins for /v2/explorer/exchange
func runChargeExchange(gate *service.RecoveryGate) error {
	dbURL := strings.TrimSpace(os.Getenv("P07_CHAINVIEW_DATABASE_URL"))
	if dbURL == "" {
		return errors.New("P07_CHAINVIEW_DATABASE_URL is required")
	}
	unitScale, ok := new(big.Int).SetString(env("P07_EXCHANGE_UNIT_SCALE", "1"), 10)
	if !ok || unitScale.Sign() <= 0 {
		return errors.New("invalid P07_EXCHANGE_UNIT_SCALE")
	}
	pollInterval, err := time.ParseDuration(env("P07_POLL", "2s"))
	if err != nil || pollInterval <= 0 {
		return errors.New("invalid P07_POLL")
	}

	allContracts, err := parseExchangeContractsFromEnv()
	if err != nil {
		return err
	}
	targets, err := loadExchangeTargets(allContracts)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var repo *chainview.Repository
	if err := gate.Run(ctx, func(ctx context.Context) error {
		var openErr error
		repo, openErr = chainview.Open(ctx, dbURL)
		return openErr
	}); err != nil {
		return err
	}
	defer repo.Close()

	type chainRunner struct {
		target  exchangeChainTarget
		client  *ethclient.Client
		decoder *ingest.ChargeEventDecoder
	}

	runners := make([]*chainRunner, 0, len(targets))
	defer func() {
		for _, r := range runners {
			r.client.Close()
		}
	}()

	var anchorHash string
	for _, t := range targets {
		decoder, decErr := ingest.NewChargeEventDecoder(t.ChainID, t.Contracts)
		if decErr != nil {
			return decErr
		}
		client, dialErr := ethclient.DialContext(ctx, t.RPCURL)
		if dialErr != nil {
			return fmt.Errorf("dial chain %d (%s): %w", t.ChainID, t.RPCTag, dialErr)
		}
		dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		netID, idErr := client.ChainID(dialCtx)
		var hdrHash string
		if idErr == nil && netID.IsUint64() && netID.Uint64() == t.ChainID {
			if hdr, hErr := client.HeaderByNumber(dialCtx, big.NewInt(0)); hErr == nil && hdr != nil {
				hdrHash = strings.ToLower(headerhash.Hash(hdr).Hex())
			}
		}
		cancel()
		if idErr != nil {
			client.Close()
			return fmt.Errorf("chainId probe failed for %s: %w", t.RPCTag, idErr)
		}
		if !netID.IsUint64() || netID.Uint64() != t.ChainID {
			client.Close()
			return fmt.Errorf("RPC %s reported chainId %s, want %d", t.RPCTag, netID.String(), t.ChainID)
		}
		if anchorHash == "" && hdrHash != "" {
			anchorHash = hdrHash
		}
		runners = append(runners, &chainRunner{target: t, client: client, decoder: decoder})
	}
	if anchorHash == "" {
		anchorHash = "0x0000000000000000000000000000000000000000000000000000000000000001"
	}

	streamID := env("P07_EXCHANGE_STREAM_ID", defaultExchangeStreamID)
	genID := env("P07_EXCHANGE_GENERATION_ID", defaultExchangeGenerationID)
	primaryChainRef := strconv.FormatUint(runners[0].target.ChainID, 10)
	primaryContract := strings.ToLower(runners[0].target.Addresses[0].Hex())

	if err := gate.Run(ctx, func(ctx context.Context) error {
		activeGen, bErr := repo.BootstrapExchangeStream(ctx, streamID, genID, primaryChainRef, primaryContract, 0, anchorHash)
		if bErr != nil {
			return bErr
		}
		genID = activeGen
		return nil
	}); err != nil {
		return fmt.Errorf("bootstrap exchange stream: %w", err)
	}
	log.Printf("p07 charge-exchange bootstrapped (generation=%s, chains=%d)", genID, len(runners))

	// Optionally run the read-only public explorer HTTP endpoint in-process when P07_PUBLIC_DATABASE_URL is configured.
	var pubStore *chainview.PublicStore
	var pubSrv *http.Server
	if pubURL := strings.TrimSpace(os.Getenv("P07_PUBLIC_DATABASE_URL")); pubURL != "" {
		pubStore, err = chainview.OpenPublic(ctx, pubURL)
		if err != nil {
			return fmt.Errorf("public exchange explorer db: %w", err)
		}
		defer pubStore.Close()
		pubSrv = &http.Server{
			Addr:              env("P07_PUBLIC_HTTP_ADDR", "127.0.0.1:8081"),
			Handler:           gate.Handler(pubStore.PublicHandler()),
			ReadHeaderTimeout: 5 * time.Second,
			WriteTimeout:      5 * time.Second,
		}
		go func() {
			log.Printf("p07 public explorer listening on %s", pubSrv.Addr)
			if sErr := pubSrv.ListenAndServe(); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
				log.Printf("p07 public explorer stopped: %v", sErr)
			}
		}()
		defer func() {
			shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = pubSrv.Shutdown(shutCtx)
		}()
	}

	var wg sync.WaitGroup
	for _, r := range runners {
		wg.Add(1)
		go func(runner *chainRunner) {
			defer wg.Done()
			pollExchangeChainLoop(ctx, gate, repo, runner.client, runner.decoder, runner.target, genID, unitScale, pollInterval)
		}(r)
	}
	wg.Wait()
	return nil
}

func pollExchangeChainLoop(
	ctx context.Context,
	gate *service.RecoveryGate,
	repo *chainview.Repository,
	client *ethclient.Client,
	decoder *ingest.ChargeEventDecoder,
	target exchangeChainTarget,
	genID string,
	unitScale *big.Int,
	pollInterval time.Duration,
) {
	cursor := target.StartBlock
	topics := [][]common.Hash{target.Topics}
	tick := time.NewTicker(pollInterval)
	defer tick.Stop()

	for {
		pollCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		err := gate.Run(pollCtx, func(ctx context.Context) error {
			finalHdr, err := client.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
			if err != nil {
				return err
			}
			if finalHdr == nil || finalHdr.Number == nil || !finalHdr.Number.IsUint64() {
				return errors.New("invalid finalized header")
			}
			fin := finalHdr.Number.Uint64()
			finHash := strings.ToLower(headerhash.Hash(finalHdr).Hex())

			if cursor > fin {
				return repo.UpsertChainWatermark(ctx, target.ChainID, target.RPCTag, int64(fin), finHash)
			}

			for cursor <= fin {
				to := min(fin, cursor+ingest.MaxRange-1)
				logs, err := client.FilterLogs(ctx, ethereum.FilterQuery{
					FromBlock: new(big.Int).SetUint64(cursor),
					ToBlock:   new(big.Int).SetUint64(to),
					Addresses: target.Addresses,
					Topics:    topics,
				})
				if err != nil {
					return err
				}
				events := make([]ingest.ChargeExchangeEvent, 0, len(logs))
				for _, l := range logs {
					if l.Removed {
						continue
					}
					ev, err := decoder.Decode(l)
					if err != nil {
						return err
					}
					events = append(events, ev)
				}
				if err := repo.IngestExchangeEvents(ctx, genID, unitScale, events); err != nil {
					return err
				}
				chunkHash := finHash
				if to < fin {
					toHdr, hErr := client.HeaderByNumber(ctx, new(big.Int).SetUint64(to))
					if hErr != nil {
						return hErr
					}
					chunkHash = strings.ToLower(headerhash.Hash(toHdr).Hex())
				}
				if err := repo.UpsertChainWatermark(ctx, target.ChainID, target.RPCTag, int64(to), chunkHash); err != nil {
					return err
				}
				cursor = to + 1
			}
			return nil
		})
		cancel()
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, service.ErrRecoveryFenced) {
			log.Printf("charge-exchange poll (%s chain %d): %v", target.RPCTag, target.ChainID, err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
