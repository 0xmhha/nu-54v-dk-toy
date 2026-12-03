package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/headerhash"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/chainview"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/ingest"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/pkg/finality"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
)

const (
	defaultExchangeStreamID     = "e3a7c828-3111-4551-8111-000000000001"
	defaultExchangeGenerationID = "e3a7c828-3111-4551-8111-000000000002"
)

type exchangeChainTarget struct {
	ChainID       uint64
	RPCTag        string
	RPCURL        string
	StartBlock    uint64
	Confirmations uint64
	Contracts     ingest.ChargeContracts
	Addresses     []common.Address
	Topics        []common.Hash
}

type exchangeStore interface {
	GetChainWatermark(ctx context.Context, chainID uint64) (*chainview.ChainWatermark, bool, error)
	UpsertChainWatermark(ctx context.Context, chainID uint64, rpcTag string, finalizedHeight int64, finalizedHash string) error
	IngestExchangeEvents(ctx context.Context, generationID string, unitScale *big.Int, events []ingest.ChargeExchangeEvent) error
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

func parseConfirmations(primaryEnv, fallbackEnv string) (uint64, error) {
	raw := strings.TrimSpace(os.Getenv(primaryEnv))
	envName := primaryEnv
	if raw == "" && fallbackEnv != "" {
		raw = strings.TrimSpace(os.Getenv(fallbackEnv))
		envName = fallbackEnv
	}
	if raw == "" {
		return 0, nil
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
			confirmations, err := parseConfirmations("P07_EXCHANGE_11155111_CONFIRMATIONS", "P07_EXCHANGE_CONFIRMATIONS")
			if err != nil {
				return nil, err
			}
			scoped, addrs, topics := contractsAndTopicsForChain(chainview.ChainIDSepolia, all)
			if len(addrs) == 0 {
				return nil, errors.New("P07_EXCHANGE_11155111_RPC requires P07_CHARGE_DEPOSIT_ADDR and/or P07_WON_REDEEM_ADDR")
			}
			targets = append(targets, exchangeChainTarget{
				ChainID:       chainview.ChainIDSepolia,
				RPCTag:        "sepolia-11155111",
				RPCURL:        rpc11155111,
				StartBlock:    start,
				Confirmations: confirmations,
				Contracts:     scoped,
				Addresses:     addrs,
				Topics:        topics,
			})
		}
		if rpc8283 != "" {
			start, err := parseStartBlock("P07_EXCHANGE_8283_START_BLOCK", defaultStart)
			if err != nil {
				return nil, err
			}
			confirmations, err := parseConfirmations("P07_EXCHANGE_8283_CONFIRMATIONS", "P07_EXCHANGE_CONFIRMATIONS")
			if err != nil {
				return nil, err
			}
			scoped, addrs, topics := contractsAndTopicsForChain(chainview.ChainIDStableNet, all)
			if len(addrs) == 0 {
				return nil, errors.New("P07_EXCHANGE_8283_RPC requires P07_WON_POOL_ADDR and/or P07_WON_RETURN_VAULT_ADDR")
			}
			targets = append(targets, exchangeChainTarget{
				ChainID:       chainview.ChainIDStableNet,
				RPCTag:        "stablenet-8283",
				RPCURL:        rpc8283,
				StartBlock:    start,
				Confirmations: confirmations,
				Contracts:     scoped,
				Addresses:     addrs,
				Topics:        topics,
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
	confirmations, err := parseConfirmations(fmt.Sprintf("P07_EXCHANGE_%d_CONFIRMATIONS", chainID), "P07_EXCHANGE_CONFIRMATIONS")
	if err != nil {
		return nil, err
	}
	scoped, addrs, topics := contractsAndTopicsForChain(chainID, all)
	if len(addrs) == 0 {
		return nil, fmt.Errorf("at least one exchange contract address env var is required for chain %d", chainID)
	}
	targets = append(targets, exchangeChainTarget{
		ChainID:       chainID,
		RPCTag:        fmt.Sprintf("chain-%d", chainID),
		RPCURL:        rpcURL,
		StartBlock:    start,
		Confirmations: confirmations,
		Contracts:     scoped,
		Addresses:     addrs,
		Topics:        topics,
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
//	P07_EXCHANGE_8283_CONFIRMATIONS Optional safe-depth fallback confirmations if "finalized" tag is unsupported
//	P07_EXCHANGE_11155111_CONFIRMATIONS Optional safe-depth fallback confirmations if "finalized" tag is unsupported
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
		poller  *exchangeChainPoller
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
	for _, r := range runners {
		r.poller = newExchangeChainPoller(repo, r.client, r.decoder, r.target, genID, unitScale)
		if err := gate.Run(ctx, r.poller.initFromWatermark); err != nil {
			return fmt.Errorf("resume chain %d watermark: %w", r.target.ChainID, err)
		}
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

	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	var fatalMu sync.Mutex
	var fatalErr error

	var wg sync.WaitGroup
	for _, r := range runners {
		wg.Add(1)
		go func(runner *chainRunner) {
			defer wg.Done()
			if err := pollExchangeChainLoop(runCtx, gate, runner.poller, pollInterval); err != nil {
				fatalMu.Lock()
				if fatalErr == nil {
					fatalErr = err
				}
				fatalMu.Unlock()
				cancelRun()
			}
		}(r)
	}
	wg.Wait()
	return fatalErr
}

type exchangeChainPoller struct {
	repo       exchangeStore
	client     *ethclient.Client
	decoder    *ingest.ChargeEventDecoder
	target     exchangeChainTarget
	genID      string
	unitScale  *big.Int
	topics     [][]common.Hash
	cursor     uint64
	hasLast    bool
	lastHeight uint64
	lastHash   string
}

func newExchangeChainPoller(
	repo exchangeStore,
	client *ethclient.Client,
	decoder *ingest.ChargeEventDecoder,
	target exchangeChainTarget,
	genID string,
	unitScale *big.Int,
) *exchangeChainPoller {
	return &exchangeChainPoller{
		repo:      repo,
		client:    client,
		decoder:   decoder,
		target:    target,
		genID:     genID,
		unitScale: unitScale,
		topics:    [][]common.Hash{target.Topics},
		cursor:    target.StartBlock,
	}
}

func (p *exchangeChainPoller) initFromWatermark(ctx context.Context) error {
	wm, found, err := p.repo.GetChainWatermark(ctx, p.target.ChainID)
	if err != nil {
		return err
	}
	if found && wm != nil && wm.FinalizedHeight >= 0 {
		p.hasLast = true
		p.lastHeight = uint64(wm.FinalizedHeight)
		p.lastHash = strings.ToLower(wm.FinalizedHash)
		p.cursor = max(p.target.StartBlock, p.lastHeight+1)
	} else {
		p.cursor = p.target.StartBlock
	}
	return nil
}

func isFinalityFatalError(err error) bool {
	return errors.Is(err, chainview.ErrFinalityRegression) || errors.Is(err, chainview.ErrFinalityConflict)
}

func isFinalizedTagUnsupported(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	text := strings.ToLower(err.Error())
	for _, transient := range []string{"connection refused", "dial tcp", "eof", "timeout", "network", "502", "503", "504"} {
		if strings.Contains(text, transient) {
			return false
		}
	}
	var rpcErr rpc.Error
	if errors.As(err, &rpcErr) && (rpcErr.ErrorCode() == -32601 || rpcErr.ErrorCode() == -32602) {
		return true
	}
	for _, marker := range []string{
		"finalized",
		"unsupported",
		"not supported",
		"invalid block",
		"unknown block",
		"invalid params",
		"invalid argument",
		"method not found",
		"does not exist",
		"block tag",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func (p *exchangeChainPoller) resolveFinalizedHeader(ctx context.Context) (*types.Header, bool, error) {
	finalHdr, err := p.client.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
	if err == nil {
		if finalHdr == nil || finalHdr.Number == nil || !finalHdr.Number.IsUint64() {
			return nil, false, errors.New("invalid finalized header")
		}
		return finalHdr, true, nil
	}
	if p.target.Confirmations == 0 || !isFinalizedTagUnsupported(err) {
		return nil, false, err
	}

	latestHdr, latestErr := p.client.HeaderByNumber(ctx, nil)
	if latestErr != nil {
		return nil, false, latestErr
	}
	if latestHdr == nil || latestHdr.Number == nil || !latestHdr.Number.IsUint64() {
		return nil, false, errors.New("invalid latest header")
	}
	latestNum := latestHdr.Number.Uint64()
	if latestNum < p.target.Confirmations {
		return nil, false, nil
	}
	safeHeight := latestNum - p.target.Confirmations
	safeHdr, safeErr := p.client.HeaderByNumber(ctx, new(big.Int).SetUint64(safeHeight))
	if safeErr != nil {
		return nil, false, safeErr
	}
	if safeHdr == nil || safeHdr.Number == nil || !safeHdr.Number.IsUint64() || safeHdr.Number.Uint64() != safeHeight {
		return nil, false, errors.New("invalid safe-depth header")
	}
	return safeHdr, true, nil
}

type receiptLogKey struct {
	txHash common.Hash
	index  uint
}

func (p *exchangeChainPoller) verifyLogsAndReceipts(
	ctx context.Context,
	logs []types.Log,
	fromBlock uint64,
	toBlock uint64,
	finHeight uint64,
	finHash string,
	chunkHash string,
) ([]types.Log, error) {
	filtered := make([]types.Log, 0, len(logs))
	logsByBlock := make(map[uint64][]types.Log)
	blockHashes := make(map[uint64]common.Hash)
	var blockOrder []uint64

	for _, l := range logs {
		if l.Removed {
			continue
		}
		if l.BlockHash == (common.Hash{}) {
			return nil, errors.New("exchange log missing blockHash")
		}
		if l.BlockNumber < fromBlock || l.BlockNumber > toBlock {
			return nil, fmt.Errorf("exchange log block %d outside queried range [%d, %d]", l.BlockNumber, fromBlock, toBlock)
		}
		if prevHash, ok := blockHashes[l.BlockNumber]; ok {
			if prevHash != l.BlockHash {
				return nil, fmt.Errorf("%w: conflicting log blockHash in block %d", chainview.ErrFinalityConflict, l.BlockNumber)
			}
		} else {
			blockHashes[l.BlockNumber] = l.BlockHash
			blockOrder = append(blockOrder, l.BlockNumber)
		}
		logsByBlock[l.BlockNumber] = append(logsByBlock[l.BlockNumber], l)
		filtered = append(filtered, l)
	}

	slices.Sort(blockOrder)
	for _, blockNum := range blockOrder {
		expectedHash := blockHashes[blockNum]
		blk, err := p.client.BlockByNumber(ctx, new(big.Int).SetUint64(blockNum))
		if err != nil {
			return nil, fmt.Errorf("fetch block %d for receipt verification: %w", blockNum, err)
		}
		if blk == nil || blk.Number() == nil || !blk.Number().IsUint64() || blk.Number().Uint64() != blockNum {
			return nil, fmt.Errorf("RPC returned mismatched block for height %d", blockNum)
		}
		canonicalHash := headerhash.Hash(blk.Header())
		if canonicalHash != expectedHash {
			return nil, fmt.Errorf("%w: block %d canonical hash %s != log blockHash %s",
				chainview.ErrFinalityConflict, blockNum, strings.ToLower(canonicalHash.Hex()), strings.ToLower(expectedHash.Hex()))
		}
		if blockNum == toBlock && !strings.EqualFold(canonicalHash.Hex(), chunkHash) {
			return nil, fmt.Errorf("%w: block %d canonical hash %s != chunk hash %s",
				chainview.ErrFinalityConflict, blockNum, strings.ToLower(canonicalHash.Hex()), chunkHash)
		}
		if blockNum == finHeight && !strings.EqualFold(canonicalHash.Hex(), finHash) {
			return nil, fmt.Errorf("%w: block %d canonical hash %s != finalized hash %s",
				chainview.ErrFinalityConflict, blockNum, strings.ToLower(canonicalHash.Hex()), finHash)
		}

		receipts, err := finality.BlockReceipts(ctx, p.client, blk)
		if err != nil {
			return nil, fmt.Errorf("verify block %d receipts: %w", blockNum, err)
		}
		provedLogs := make(map[receiptLogKey]*types.Log)
		for _, r := range receipts {
			for _, rl := range r.Logs {
				provedLogs[receiptLogKey{txHash: rl.TxHash, index: rl.Index}] = rl
			}
		}
		for _, l := range logsByBlock[blockNum] {
			pl, ok := provedLogs[receiptLogKey{txHash: l.TxHash, index: l.Index}]
			if !ok {
				return nil, fmt.Errorf("log (tx=%s index=%d) in block %d missing from verified block receipts", l.TxHash.Hex(), l.Index, blockNum)
			}
			if pl.Address != l.Address || !bytes.Equal(pl.Data, l.Data) || !slices.Equal(pl.Topics, l.Topics) ||
				pl.BlockHash != canonicalHash || pl.BlockNumber != blockNum {
				return nil, fmt.Errorf("log (tx=%s index=%d) in block %d contradicts canonical receipt", l.TxHash.Hex(), l.Index, blockNum)
			}
		}
	}
	return filtered, nil
}

func (p *exchangeChainPoller) pollOnce(ctx context.Context) error {
	finalHdr, hasFinal, err := p.resolveFinalizedHeader(ctx)
	if err != nil {
		return err
	}
	if !hasFinal {
		return nil
	}
	fin := finalHdr.Number.Uint64()
	finHash := strings.ToLower(headerhash.Hash(finalHdr).Hex())

	if p.hasLast {
		if fin < p.lastHeight {
			return fmt.Errorf("%w: chain %d (%s) finalized height %d < persisted %d",
				chainview.ErrFinalityRegression, p.target.ChainID, p.target.RPCTag, fin, p.lastHeight)
		}
		if fin == p.lastHeight && !strings.EqualFold(finHash, p.lastHash) {
			return fmt.Errorf("%w: chain %d (%s) finalized hash %s != persisted %s at height %d",
				chainview.ErrFinalityConflict, p.target.ChainID, p.target.RPCTag, finHash, p.lastHash, fin)
		}
		if fin == p.lastHeight+1 && !strings.EqualFold(finalHdr.ParentHash.Hex(), p.lastHash) {
			return fmt.Errorf("%w: chain %d (%s) finalized block %d parentHash %s != persisted %s",
				chainview.ErrFinalityConflict, p.target.ChainID, p.target.RPCTag, fin, strings.ToLower(finalHdr.ParentHash.Hex()), p.lastHash)
		}
	}

	if p.cursor > fin {
		if !p.hasLast || fin > p.lastHeight {
			if err := p.repo.UpsertChainWatermark(ctx, p.target.ChainID, p.target.RPCTag, int64(fin), finHash); err != nil {
				return err
			}
			p.hasLast = true
			p.lastHeight = fin
			p.lastHash = finHash
		}
		return nil
	}

	for p.cursor <= fin {
		to := min(fin, p.cursor+ingest.MaxRange-1)
		if p.hasLast && p.cursor == p.lastHeight+1 {
			fromHdr := finalHdr
			if p.cursor < fin {
				var hErr error
				fromHdr, hErr = p.client.HeaderByNumber(ctx, new(big.Int).SetUint64(p.cursor))
				if hErr != nil {
					return hErr
				}
				if fromHdr == nil || fromHdr.Number == nil || !fromHdr.Number.IsUint64() || fromHdr.Number.Uint64() != p.cursor {
					return fmt.Errorf("invalid header for block %d", p.cursor)
				}
			}
			if !strings.EqualFold(fromHdr.ParentHash.Hex(), p.lastHash) {
				return fmt.Errorf("%w: chain %d (%s) block %d parentHash %s != persisted %s",
					chainview.ErrFinalityConflict, p.target.ChainID, p.target.RPCTag, p.cursor, strings.ToLower(fromHdr.ParentHash.Hex()), p.lastHash)
			}
		}

		chunkHash := finHash
		if to < fin {
			toHdr, hErr := p.client.HeaderByNumber(ctx, new(big.Int).SetUint64(to))
			if hErr != nil {
				return hErr
			}
			if toHdr == nil || toHdr.Number == nil || !toHdr.Number.IsUint64() || toHdr.Number.Uint64() != to {
				return fmt.Errorf("invalid header for chunk end block %d", to)
			}
			chunkHash = strings.ToLower(headerhash.Hash(toHdr).Hex())
		}

		logs, err := p.client.FilterLogs(ctx, ethereum.FilterQuery{
			FromBlock: new(big.Int).SetUint64(p.cursor),
			ToBlock:   new(big.Int).SetUint64(to),
			Addresses: p.target.Addresses,
			Topics:    p.topics,
		})
		if err != nil {
			return err
		}

		verifiedLogs, err := p.verifyLogsAndReceipts(ctx, logs, p.cursor, to, fin, finHash, chunkHash)
		if err != nil {
			return err
		}

		events := make([]ingest.ChargeExchangeEvent, 0, len(verifiedLogs))
		for _, l := range verifiedLogs {
			ev, decErr := p.decoder.Decode(l)
			if decErr != nil {
				return decErr
			}
			events = append(events, ev)
		}
		if err := p.repo.IngestExchangeEvents(ctx, p.genID, p.unitScale, events); err != nil {
			return err
		}
		if err := p.repo.UpsertChainWatermark(ctx, p.target.ChainID, p.target.RPCTag, int64(to), chunkHash); err != nil {
			return err
		}
		p.hasLast = true
		p.lastHeight = to
		p.lastHash = chunkHash
		p.cursor = to + 1
	}
	return nil
}

func pollExchangeChainLoop(
	ctx context.Context,
	gate *service.RecoveryGate,
	poller *exchangeChainPoller,
	pollInterval time.Duration,
) error {
	tick := time.NewTicker(pollInterval)
	defer tick.Stop()

	for {
		pollCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		err := gate.Run(pollCtx, poller.pollOnce)
		cancel()
		if err != nil {
			if isFinalityFatalError(err) {
				log.Printf("CRITICAL finality conflict (%s chain %d): %v; halting ingestion",
					poller.target.RPCTag, poller.target.ChainID, err)
				return err
			}
			if !errors.Is(err, context.Canceled) && !errors.Is(err, service.ErrRecoveryFenced) {
				log.Printf("charge-exchange poll (%s chain %d): %v", poller.target.RPCTag, poller.target.ChainID, err)
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}
