package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/big"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/chainview"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/ingest"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

// runChargeExchange polls finalized ChargeDeposit / WonPool / WonReturnVault / WonRedeem logs
// from an EVM JSON-RPC endpoint and persists idempotent facts into chainview.exchange_* tables.
//
// Environment:
//
//	P07_CHAINVIEW_DATABASE_URL  PostgreSQL URL with nu54_p07_ingest capability (required)
//	P07_EXCHANGE_RPC            JSON-RPC URL for the target chain (required)
//	P07_EXCHANGE_CHAIN_ID       Numeric chain id (e.g. 11155111 or 8283, required)
//	P07_EXCHANGE_GENERATION_ID  Target chainview.generation UUID (required)
//	P07_EXCHANGE_START_BLOCK    First block height to scan (default 1)
//	P07_CHARGE_DEPOSIT_ADDR     Optional ChargeDeposit address
//	P07_WON_POOL_ADDR           Optional WonPool address
//	P07_WON_RETURN_VAULT_ADDR   Optional WonReturnVault address
//	P07_WON_REDEEM_ADDR         Optional WonRedeem address
//	P07_EXCHANGE_UNIT_SCALE     Optional integer asset unit scale (default 1)
//	P07_POLL                    Poll interval (default 2s)
func runChargeExchange(gate *service.RecoveryGate) error {
	dbURL := os.Getenv("P07_CHAINVIEW_DATABASE_URL")
	rpcURL := os.Getenv("P07_EXCHANGE_RPC")
	genID := os.Getenv("P07_EXCHANGE_GENERATION_ID")
	chainIDStr := os.Getenv("P07_EXCHANGE_CHAIN_ID")
	if dbURL == "" || rpcURL == "" || genID == "" || chainIDStr == "" {
		return errors.New("P07_CHAINVIEW_DATABASE_URL, P07_EXCHANGE_RPC, P07_EXCHANGE_CHAIN_ID and P07_EXCHANGE_GENERATION_ID are required")
	}
	chainID, err := strconv.ParseUint(chainIDStr, 10, 64)
	if err != nil || chainID == 0 {
		return errors.New("invalid P07_EXCHANGE_CHAIN_ID")
	}
	startBlock, err := strconv.ParseUint(env("P07_EXCHANGE_START_BLOCK", "1"), 10, 64)
	if err != nil {
		return errors.New("invalid P07_EXCHANGE_START_BLOCK")
	}
	unitScale, ok := new(big.Int).SetString(env("P07_EXCHANGE_UNIT_SCALE", "1"), 10)
	if !ok || unitScale.Sign() <= 0 {
		return errors.New("invalid P07_EXCHANGE_UNIT_SCALE")
	}
	pollInterval, err := time.ParseDuration(env("P07_POLL", "2s"))
	if err != nil || pollInterval <= 0 {
		return errors.New("invalid P07_POLL")
	}

	contracts := ingest.ChargeContracts{}
	var addresses []common.Address
	for _, item := range []struct {
		envName string
		dest    *common.Address
	}{
		{"P07_CHARGE_DEPOSIT_ADDR", &contracts.ChargeDeposit},
		{"P07_WON_POOL_ADDR", &contracts.WonPool},
		{"P07_WON_RETURN_VAULT_ADDR", &contracts.WonReturnVault},
		{"P07_WON_REDEEM_ADDR", &contracts.WonRedeem},
	} {
		if raw := os.Getenv(item.envName); raw != "" {
			if !common.IsHexAddress(raw) {
				return fmt.Errorf("invalid address in %s", item.envName)
			}
			addr := common.HexToAddress(raw)
			*item.dest = addr
			addresses = append(addresses, addr)
		}
	}
	if len(addresses) == 0 {
		return errors.New("at least one exchange contract address env var is required")
	}

	decoder, err := ingest.NewChargeEventDecoder(chainID, contracts)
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

	client, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		return err
	}
	defer client.Close()

	topics := [][]common.Hash{{
		ingest.TopicChargeDeposited,
		ingest.TopicChargeCompleted,
		ingest.TopicChargeContested,
		ingest.TopicChargeRefunded,
		ingest.TopicChargeSpent,
		ingest.TopicWonPaid,
		ingest.TopicRedeemInitiated,
		ingest.TopicRedeemCompleted,
		ingest.TopicRedeemRefunded,
		ingest.TopicUsdcRedeemed,
	}}

	cursor := startBlock
	tick := time.NewTicker(pollInterval)
	defer tick.Stop()
	for {
		pollCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		err := gate.Run(pollCtx, func(ctx context.Context) error {
			finalHdr, err := client.HeaderByNumber(ctx, big.NewInt(-3)) // rpc.FinalizedBlockNumber
			if err != nil {
				return err
			}
			fin := finalHdr.Number.Uint64()
			if cursor > fin {
				return nil
			}
			to := min(fin, cursor+ingest.MaxRange-1)
			logs, err := client.FilterLogs(ctx, ethereum.FilterQuery{
				FromBlock: new(big.Int).SetUint64(cursor),
				ToBlock:   new(big.Int).SetUint64(to),
				Addresses: addresses,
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
			cursor = to + 1
			return nil
		})
		cancel()
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, service.ErrRecoveryFenced) {
			log.Printf("charge-exchange poll (chain %d): %v", chainID, err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}
