package chainview

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/ingest"
	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5"
)

const (
	ChainIDStableNet uint64 = 8283
	ChainIDSepolia   uint64 = 11155111
)

// ContractsAndTopicsForChain strictly scopes contract addresses and event topics per chain:
// Sepolia (11155111) only monitors ChargeDeposit & WonRedeem; StableNet (8283) only monitors
// WonPool & WonReturnVault.
func ContractsAndTopicsForChain(chainID uint64, all ingest.ChargeContracts) (ingest.ChargeContracts, []common.Address, []common.Hash) {
	var scoped ingest.ChargeContracts
	switch chainID {
	case ChainIDSepolia:
		scoped.ChargeDeposit = all.ChargeDeposit
		scoped.WonRedeem = all.WonRedeem
	case ChainIDStableNet:
		scoped.WonPool = all.WonPool
		scoped.WonReturnVault = all.WonReturnVault
	default:
		scoped = all
	}

	var addrs []common.Address
	var topics []common.Hash
	if scoped.ChargeDeposit != (common.Address{}) {
		addrs = append(addrs, scoped.ChargeDeposit)
		topics = append(topics,
			ingest.TopicChargeDeposited,
			ingest.TopicChargeCompleted,
			ingest.TopicChargeContested,
			ingest.TopicChargeContestAnswered,
			ingest.TopicChargeCompletionRejected,
			ingest.TopicChargeRefunded,
			ingest.TopicChargeSpent,
		)
	}
	if scoped.WonRedeem != (common.Address{}) {
		addrs = append(addrs, scoped.WonRedeem)
		topics = append(topics, ingest.TopicUsdcRedeemed)
	}
	if scoped.WonPool != (common.Address{}) {
		addrs = append(addrs, scoped.WonPool)
		topics = append(topics, ingest.TopicWonPaid)
	}
	if scoped.WonReturnVault != (common.Address{}) {
		addrs = append(addrs, scoped.WonReturnVault)
		topics = append(topics,
			ingest.TopicRedeemInitiated,
			ingest.TopicRedeemCompleted,
			ingest.TopicRedeemRefunded,
		)
	}
	return scoped, addrs, topics
}

// ExchangeDepositFact is the public/explorer projection of one Sepolia ChargeDeposit + StableNet WonPool record.
type ExchangeDepositFact struct {
	ChainRef            string  `json:"chainRef"`
	ChainID             int64   `json:"chainId"`
	Contract            string  `json:"contract"`
	DepositID           string  `json:"depositId"`
	Payer               string  `json:"payer"`
	Board               string  `json:"board"`
	UsdcAmount          string  `json:"usdcAmount"`
	RemainingUsdc       string  `json:"remainingUsdc"`
	WonAmount           string  `json:"wonAmount"`
	Rate                string  `json:"rate"`
	State               string  `json:"state"`
	ContestUntil        int64   `json:"contestUntil"`
	WonPaid             bool    `json:"wonPaid"`
	WonPaidTxHash       *string `json:"wonPaidTxHash,omitempty"`
	WonBlockHash        *string `json:"wonBlockHash,omitempty"`
	TxHash              string  `json:"txHash"`
	LogIndex            int32   `json:"logIndex"`
	BlockHeight         int64   `json:"blockHeight"`
	BlockHeight8283     *int64  `json:"blockHeight8283,omitempty"`
	BlockHeight11155111 *int64  `json:"blockHeight11155111,omitempty"`
}

// ExchangeRedeemFact is the public/explorer projection of one StableNet WonReturnVault + Sepolia WonRedeem record.
type ExchangeRedeemFact struct {
	ChainRef            string  `json:"chainRef"`
	ChainID             int64   `json:"chainId"`
	Contract            string  `json:"contract"`
	RedeemID            string  `json:"redeemId"`
	OriginDepositID     *string `json:"originDepositId,omitempty"`
	Board               string  `json:"board"`
	Beneficiary         string  `json:"beneficiary"`
	WonAmount           string  `json:"wonAmount"`
	AssetAmount         string  `json:"assetAmount"`
	UsdcAmount          string  `json:"usdcAmount"`
	Rate                string  `json:"rate"`
	QuoteExpiry         int64   `json:"quoteExpiry"`
	State               string  `json:"state"`
	TxHash8283          *string `json:"txHash8283,omitempty"`
	TxHash11155111      *string `json:"txHash11155111,omitempty"`
	SourceBlockHash     *string `json:"sourceBlockHash,omitempty"`
	LogIndex            int32   `json:"logIndex"`
	BlockHeight         int64   `json:"blockHeight"`
	BlockHeight8283     *int64  `json:"blockHeight8283,omitempty"`
	BlockHeight11155111 *int64  `json:"blockHeight11155111,omitempty"`
}

// ExchangeFilter restricts GET /v2/explorer/exchange queries.
type ExchangeFilter struct {
	Board       string
	Payer       string
	Beneficiary string
	DepositID   string
	RedeemID    string
	State       string
}

// ExchangeResponse is the JSON payload returned by GET /v2/explorer/exchange.
type ExchangeResponse struct {
	Deposits []ExchangeDepositFact `json:"deposits"`
	Redeems  []ExchangeRedeemFact  `json:"redeems"`
}

var validExchangeStates = map[string]bool{
	"open":              true,
	"contested":         true,
	"completed":         true,
	"refunded":          true,
	"spent":             true,
	"initiated_8283":    true,
	"attested":          true,
	"redeemed_11155111": true,
	"completed_8283":    true,
	"refunded_8283":     true,
}

var (
	ErrFinalityRegression = errors.New("finalized block height regressed")
	ErrFinalityConflict   = errors.New("finalized block hash conflict at height")
)

// ChainWatermark is one persisted row in chainview.chain_watermark.
type ChainWatermark struct {
	ChainID         uint64
	RPCTag          string
	FinalizedHeight int64
	FinalizedHash   string
}

// ValidateWatermarkTransition verifies that a newly observed finalized checkpoint does not regress
// in height or equivocate (different hash at the same finalized height).
func ValidateWatermarkTransition(prev *ChainWatermark, nextHeight int64, nextHash string) error {
	if prev == nil {
		return nil
	}
	hashLower := strings.ToLower(strings.TrimSpace(nextHash))
	if nextHeight < prev.FinalizedHeight {
		return fmt.Errorf("%w: chain %d height %d < persisted %d",
			ErrFinalityRegression, prev.ChainID, nextHeight, prev.FinalizedHeight)
	}
	if nextHeight == prev.FinalizedHeight && !strings.EqualFold(hashLower, prev.FinalizedHash) {
		return fmt.Errorf("%w: chain %d height %d hash %s != persisted %s",
			ErrFinalityConflict, prev.ChainID, nextHeight, hashLower, prev.FinalizedHash)
	}
	return nil
}

// GetChainWatermark loads the persisted finalized checkpoint for chainID from chainview.chain_watermark.
func (r *Repository) GetChainWatermark(ctx context.Context, chainID uint64) (*ChainWatermark, bool, error) {
	if chainID == 0 {
		return nil, false, errors.New("invalid chain id")
	}
	if r == nil || r.db == nil {
		return nil, false, errors.New("repository database not initialized")
	}
	var (
		cid    int64
		tag    string
		height int64
		hash   string
	)
	err := r.db.QueryRow(ctx,
		`SELECT chain_id, rpc_tag, finalized_height, finalized_hash
		 FROM chainview.chain_watermark
		 WHERE chain_id = $1`,
		int64(chainID),
	).Scan(&cid, &tag, &height, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if cid <= 0 || height < 0 {
		return nil, false, errors.New("corrupt chain watermark row")
	}
	return &ChainWatermark{
		ChainID:         uint64(cid),
		RPCTag:          tag,
		FinalizedHeight: height,
		FinalizedHash:   strings.ToLower(strings.TrimSpace(hash)),
	}, true, nil
}

// UpsertChainWatermark records the latest finalized block height & hash observed for one chain
// via migration 023's SECURITY DEFINER RPC, failing closed on height regression or hash conflict.
func (r *Repository) UpsertChainWatermark(ctx context.Context, chainID uint64, rpcTag string, finalizedHeight int64, finalizedHash string) error {
	rpcTag = strings.TrimSpace(rpcTag)
	hashLower := strings.ToLower(strings.TrimSpace(finalizedHash))
	if chainID == 0 || rpcTag == "" || len(rpcTag) > 64 || finalizedHeight < 0 || !hexKey(hashLower, 64) {
		return errors.New("invalid chain watermark")
	}
	prev, found, err := r.GetChainWatermark(ctx, chainID)
	if err != nil {
		return err
	}
	if found {
		if err := ValidateWatermarkTransition(prev, finalizedHeight, hashLower); err != nil {
			return err
		}
	}
	_, err = r.db.Exec(ctx, `SELECT chainview.upsert_chain_watermark($1,$2,$3,$4)`,
		int64(chainID), rpcTag, finalizedHeight, hashLower)
	return err
}

// BootstrapExchangeStream idempotently ensures a dedicated charge-exchange stream, ready generation,
// and read_target exist (without altering any pre-existing stream) and returns the active generation UUID.
func (r *Repository) BootstrapExchangeStream(
	ctx context.Context,
	streamID, generationID, chainRef, contractRef string,
	anchorHeight int64,
	anchorHash string,
) (string, error) {
	contractLower := strings.ToLower(strings.TrimSpace(contractRef))
	hashLower := strings.ToLower(strings.TrimSpace(anchorHash))
	chainRef = strings.TrimSpace(chainRef)
	if !uuidPattern.MatchString(streamID) || !uuidPattern.MatchString(generationID) ||
		chainRef == "" || !hexKey(contractLower, 40) || anchorHeight < 0 || !hexKey(hashLower, 64) {
		return "", errors.New("invalid exchange stream bootstrap parameters")
	}
	var activeGen string
	err := r.db.QueryRow(ctx,
		`SELECT chainview.bootstrap_exchange_stream($1::uuid,$2::uuid,$3,$4,$5,$6)::text`,
		streamID, generationID, chainRef, contractLower, anchorHeight, hashLower,
	).Scan(&activeGen)
	return activeGen, err
}

// exchangeSubjectLockKeys collects, deduplicates, namespaces, and lexicographically sorts
// every subject identifier in an exchange event batch so concurrent dual-chain transactions
// acquire PostgreSQL advisory locks in a strict global order (zero deadlock, zero write-skew).
func exchangeSubjectLockKeys(events []ingest.ChargeExchangeEvent) ([]string, error) {
	seen := make(map[string]struct{}, len(events))
	keys := make([]string, 0, len(events))
	for _, ev := range events {
		subject := strings.ToLower(strings.TrimSpace(ev.SubjectID()))
		if subject == "" {
			return nil, fmt.Errorf("missing subject id for event %s", ev.Kind)
		}
		lockKey := "p07-exchange:" + subject
		if _, exists := seen[lockKey]; exists {
			continue
		}
		seen[lockKey] = struct{}{}
		keys = append(keys, lockKey)
	}
	slices.Sort(keys)
	return keys, nil
}

// IngestExchangeEvents applies decoded ChargeDeposit, WonPool, WonReturnVault, and WonRedeem events
// idempotently within one database transaction keyed by (chain_id, contract_ref, tx_hash, log_index).
// unitScale converts 0.01 won to asset units (1 for 2-decimal TestKRW3009, 10^16 for 18-decimal WKRC).
func (r *Repository) IngestExchangeEvents(ctx context.Context, generationID string, unitScale *big.Int, events []ingest.ChargeExchangeEvent) error {
	if !uuidPattern.MatchString(generationID) {
		return errors.New("invalid generation id")
	}
	if len(events) == 0 {
		return nil
	}
	if unitScale == nil || unitScale.Sign() <= 0 {
		unitScale = big.NewInt(1)
	}
	lockKeys, err := exchangeSubjectLockKeys(events)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		for _, lockKey := range lockKeys {
			if _, err := tx.Exec(ctx, `SELECT pg_catalog.pg_advisory_xact_lock(pg_catalog.hashtextextended($1, 0))`, lockKey); err != nil {
				return err
			}
		}
		for _, ev := range events {
			if err := applyExchangeEventTx(ctx, tx, generationID, unitScale, ev); err != nil {
				return err
			}
		}
		return nil
	})
}

func applyExchangeEventTx(ctx context.Context, tx pgx.Tx, generationID string, unitScale *big.Int, ev ingest.ChargeExchangeEvent) error {
	subject := ev.SubjectID()
	if subject == "" {
		return fmt.Errorf("missing subject id for event %s", ev.Kind)
	}
	// Deduplicate by (chain_id, contract_ref, tx_hash, log_index) before applying state deltas.
	tag, err := tx.Exec(ctx, `INSERT INTO chainview.exchange_event_log(
		chain_id, contract_ref, tx_hash, log_index, generation_id, event_kind, subject_id, block_height, block_hash)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (chain_id, contract_ref, tx_hash, log_index) DO NOTHING`,
		int64(ev.ChainID), ev.Contract, ev.TxHash, ev.LogIndex, generationID, ev.Kind, subject, ev.BlockHeight, ev.BlockHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil // already ingested
	}

	switch ev.Kind {
	case ingest.KindChargeDeposited:
		_, err = tx.Exec(ctx, `INSERT INTO chainview.exchange_deposit_fact(
			generation_id, deposit_id, chain_id, contract_ref, payer_addr, board_addr,
			usdc_amount, remaining_usdc, won_amount, rate, state, contest_until,
			won_paid, won_paid_tx_hash, block_height_8283,
			tx_hash, log_index, block_height, block_height_11155111)
			SELECT
				$1, $2, $3::bigint, $4, $5, $6,
				$7::numeric, $7::numeric, $8::numeric, $9::numeric, 'open', 0,
				(wp.tx_hash IS NOT NULL), wp.tx_hash,
				CASE WHEN wp.chain_id = 8283::bigint THEN wp.block_height ELSE NULL::bigint END,
				$10, $11, $12::bigint, CASE WHEN $3::bigint = 11155111::bigint THEN $12::bigint ELSE NULL::bigint END
			FROM (SELECT 1) AS _
			LEFT JOIN LATERAL (
				SELECT l.chain_id, l.tx_hash, l.block_height
				FROM chainview.exchange_event_log l
				WHERE l.event_kind = 'won_paid' AND l.subject_id = $2
				ORDER BY l.block_height DESC, l.log_index DESC
				LIMIT 1
			) wp ON true
			ON CONFLICT (generation_id, deposit_id) DO NOTHING`,
			generationID, ev.DepositID, int64(ev.ChainID), ev.Contract, ev.Payer, ev.Board,
			ev.UsdcAmount, ev.WonAmount, ev.Rate, ev.TxHash, ev.LogIndex, ev.BlockHeight)
		return err

	case ingest.KindWonPaid:
		res, err := tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact
			SET won_paid = true,
			    won_paid_tx_hash = $3,
			    block_height_8283 = CASE WHEN $4::bigint = 8283::bigint THEN GREATEST(COALESCE(block_height_8283, 0::bigint), $5::bigint) ELSE block_height_8283 END,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND deposit_id = $2`,
			generationID, ev.DepositID, ev.TxHash, int64(ev.ChainID), ev.BlockHeight)
		if err != nil || res.RowsAffected() > 0 {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact d
			SET won_paid = true,
			    won_paid_tx_hash = $2,
			    block_height_8283 = CASE WHEN $3::bigint = 8283::bigint THEN GREATEST(COALESCE(d.block_height_8283, 0::bigint), $4::bigint) ELSE d.block_height_8283 END,
			    updated_at = statement_timestamp()
			WHERE d.deposit_id = $1
			  AND EXISTS (SELECT 1 FROM chainview.read_target t WHERE t.generation_id = d.generation_id)`,
			ev.DepositID, ev.TxHash, int64(ev.ChainID), ev.BlockHeight)
		return err

	case ingest.KindChargeCompleted:
		res, err := tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact
			SET state = CASE WHEN state = 'spent' THEN 'spent' ELSE 'completed' END,
			    contest_until = 0,
			    won_block_hash = COALESCE(NULLIF($3, ''), won_block_hash),
			    block_height_11155111 = CASE WHEN $4::bigint = 11155111::bigint THEN GREATEST(COALESCE(block_height_11155111, 0::bigint), $5::bigint) ELSE block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND deposit_id = $2`,
			generationID, ev.DepositID, ev.WonBlockHash, int64(ev.ChainID), ev.BlockHeight)
		if err != nil || res.RowsAffected() > 0 {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact d
			SET state = CASE WHEN d.state = 'spent' THEN 'spent' ELSE 'completed' END,
			    contest_until = 0,
			    won_block_hash = COALESCE(NULLIF($2, ''), d.won_block_hash),
			    block_height_11155111 = CASE WHEN $3::bigint = 11155111::bigint THEN GREATEST(COALESCE(d.block_height_11155111, 0::bigint), $4::bigint) ELSE d.block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE d.deposit_id = $1
			  AND EXISTS (SELECT 1 FROM chainview.read_target t WHERE t.generation_id = d.generation_id)`,
			ev.DepositID, ev.WonBlockHash, int64(ev.ChainID), ev.BlockHeight)
		return err

	case ingest.KindChargeContested:
		res, err := tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact
			SET state = 'contested',
			    contest_until = $3,
			    block_height_11155111 = CASE WHEN $4::bigint = 11155111::bigint THEN GREATEST(COALESCE(block_height_11155111, 0::bigint), $5::bigint) ELSE block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND deposit_id = $2`,
			generationID, ev.DepositID, ev.AnswerBy, int64(ev.ChainID), ev.BlockHeight)
		if err != nil || res.RowsAffected() > 0 {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact d
			SET state = 'contested',
			    contest_until = $2,
			    block_height_11155111 = CASE WHEN $3::bigint = 11155111::bigint THEN GREATEST(COALESCE(d.block_height_11155111, 0::bigint), $4::bigint) ELSE d.block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE d.deposit_id = $1
			  AND EXISTS (SELECT 1 FROM chainview.read_target t WHERE t.generation_id = d.generation_id)`,
			ev.DepositID, ev.AnswerBy, int64(ev.ChainID), ev.BlockHeight)
		return err

	case ingest.KindChargeContestAnswered:
		res, err := tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact
			SET state = CASE WHEN state IN ('spent', 'refunded') THEN state ELSE 'completed' END,
			    contest_until = 0,
			    block_height_11155111 = CASE WHEN $3::bigint = 11155111::bigint THEN GREATEST(COALESCE(block_height_11155111, 0::bigint), $4::bigint) ELSE block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND deposit_id = $2`,
			generationID, ev.DepositID, int64(ev.ChainID), ev.BlockHeight)
		if err != nil || res.RowsAffected() > 0 {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact d
			SET state = CASE WHEN d.state IN ('spent', 'refunded') THEN d.state ELSE 'completed' END,
			    contest_until = 0,
			    block_height_11155111 = CASE WHEN $2::bigint = 11155111::bigint THEN GREATEST(COALESCE(d.block_height_11155111, 0::bigint), $3::bigint) ELSE d.block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE d.deposit_id = $1
			  AND EXISTS (SELECT 1 FROM chainview.read_target t WHERE t.generation_id = d.generation_id)`,
			ev.DepositID, int64(ev.ChainID), ev.BlockHeight)
		return err

	case ingest.KindChargeCompletionRejected:
		res, err := tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact
			SET state = CASE WHEN state IN ('spent', 'refunded') THEN state ELSE 'open' END,
			    contest_until = 0,
			    won_block_hash = NULL,
			    block_height_11155111 = CASE WHEN $3::bigint = 11155111::bigint THEN GREATEST(COALESCE(block_height_11155111, 0::bigint), $4::bigint) ELSE block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND deposit_id = $2`,
			generationID, ev.DepositID, int64(ev.ChainID), ev.BlockHeight)
		if err != nil || res.RowsAffected() > 0 {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact d
			SET state = CASE WHEN d.state IN ('spent', 'refunded') THEN d.state ELSE 'open' END,
			    contest_until = 0,
			    won_block_hash = NULL,
			    block_height_11155111 = CASE WHEN $2::bigint = 11155111::bigint THEN GREATEST(COALESCE(d.block_height_11155111, 0::bigint), $3::bigint) ELSE d.block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE d.deposit_id = $1
			  AND EXISTS (SELECT 1 FROM chainview.read_target t WHERE t.generation_id = d.generation_id)`,
			ev.DepositID, int64(ev.ChainID), ev.BlockHeight)
		return err

	case ingest.KindChargeRefunded:
		res, err := tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact
			SET state = 'refunded',
			    remaining_usdc = 0,
			    contest_until = 0,
			    won_block_hash = COALESCE(NULLIF($3, ''), won_block_hash),
			    block_height_11155111 = CASE WHEN $4::bigint = 11155111::bigint THEN GREATEST(COALESCE(block_height_11155111, 0::bigint), $5::bigint) ELSE block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND deposit_id = $2`,
			generationID, ev.DepositID, ev.WonBlockHash, int64(ev.ChainID), ev.BlockHeight)
		if err != nil || res.RowsAffected() > 0 {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact d
			SET state = 'refunded',
			    remaining_usdc = 0,
			    contest_until = 0,
			    won_block_hash = COALESCE(NULLIF($2, ''), d.won_block_hash),
			    block_height_11155111 = CASE WHEN $3::bigint = 11155111::bigint THEN GREATEST(COALESCE(d.block_height_11155111, 0::bigint), $4::bigint) ELSE d.block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE d.deposit_id = $1
			  AND EXISTS (SELECT 1 FROM chainview.read_target t WHERE t.generation_id = d.generation_id)`,
			ev.DepositID, ev.WonBlockHash, int64(ev.ChainID), ev.BlockHeight)
		return err

	case ingest.KindChargeSpent:
		res, err := tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact
			SET remaining_usdc = GREATEST(remaining_usdc - $3::numeric, 0),
			    state = CASE WHEN remaining_usdc - $3::numeric <= 0 THEN 'spent' ELSE state END,
			    block_height_11155111 = CASE WHEN $4::bigint = 11155111::bigint THEN GREATEST(COALESCE(block_height_11155111, 0::bigint), $5::bigint) ELSE block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND deposit_id = $2`,
			generationID, ev.DepositID, ev.UsdcAmount, int64(ev.ChainID), ev.BlockHeight)
		if err != nil || res.RowsAffected() > 0 {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact d
			SET remaining_usdc = GREATEST(d.remaining_usdc - $2::numeric, 0),
			    state = CASE WHEN d.remaining_usdc - $2::numeric <= 0 THEN 'spent' ELSE d.state END,
			    block_height_11155111 = CASE WHEN $3::bigint = 11155111::bigint THEN GREATEST(COALESCE(d.block_height_11155111, 0::bigint), $4::bigint) ELSE d.block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE d.deposit_id = $1
			  AND EXISTS (SELECT 1 FROM chainview.read_target t WHERE t.generation_id = d.generation_id)`,
			ev.DepositID, ev.UsdcAmount, int64(ev.ChainID), ev.BlockHeight)
		return err

	case ingest.KindRedeemInitiated:
		assetAmount, err := scaleWonAmount(ev.WonAmount, unitScale)
		if err != nil {
			return err
		}
		// If an active redeem row already exists (e.g. out-of-order UsdcRedeemed on another generation), enrich it cleanly.
		res, err := tx.Exec(ctx, `UPDATE chainview.exchange_redeem_fact r
			SET origin_deposit_id = COALESCE(NULLIF($2, ''), r.origin_deposit_id),
			    board_addr = $3,
			    asset_amount = $4::numeric,
			    rate = $5::numeric,
			    tx_hash_8283 = $6,
			    quote_expiry = GREATEST(r.quote_expiry, $7::bigint),
			    block_height_8283 = CASE WHEN $8::bigint = 8283::bigint THEN GREATEST(COALESCE(r.block_height_8283, 0::bigint), $9::bigint) ELSE r.block_height_8283 END,
			    updated_at = statement_timestamp()
			WHERE r.redeem_id = $1
			  AND (r.generation_id = $10::uuid OR EXISTS (SELECT 1 FROM chainview.read_target t WHERE t.generation_id = r.generation_id))`,
			ev.RedeemID, ev.OriginDepositID, ev.Board, assetAmount, ev.Rate, ev.TxHash,
			ev.QuoteExpiry, int64(ev.ChainID), ev.BlockHeight, generationID)
		if err != nil || res.RowsAffected() > 0 {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO chainview.exchange_redeem_fact(
			generation_id, redeem_id, chain_id, contract_ref, origin_deposit_id,
			board_addr, beneficiary_addr, won_amount, asset_amount, usdc_amount, rate,
			quote_expiry, state, tx_hash, log_index, tx_hash_8283, block_height, block_height_8283)
			VALUES($1,$2,$3::bigint,$4,NULLIF($5,''),$6,$7,$8::numeric,$9::numeric,$10::numeric,$11::numeric,$12::bigint,
				'initiated_8283',$13,$14,$13,$15::bigint,CASE WHEN $3::bigint = 8283::bigint THEN $15::bigint ELSE NULL::bigint END)
			ON CONFLICT (generation_id, redeem_id) DO UPDATE SET
				origin_deposit_id = COALESCE(EXCLUDED.origin_deposit_id, chainview.exchange_redeem_fact.origin_deposit_id),
				board_addr = EXCLUDED.board_addr,
				asset_amount = EXCLUDED.asset_amount,
				rate = EXCLUDED.rate,
				tx_hash_8283 = EXCLUDED.tx_hash_8283,
				quote_expiry = GREATEST(chainview.exchange_redeem_fact.quote_expiry, EXCLUDED.quote_expiry),
				block_height_8283 = COALESCE(EXCLUDED.block_height_8283, chainview.exchange_redeem_fact.block_height_8283),
				updated_at = statement_timestamp()`,
			generationID, ev.RedeemID, int64(ev.ChainID), ev.Contract, ev.OriginDepositID,
			ev.Board, ev.Beneficiary, ev.WonAmount, assetAmount, ev.UsdcAmount, ev.Rate,
			ev.QuoteExpiry, ev.TxHash, ev.LogIndex, ev.BlockHeight)
		return err

	case ingest.KindUsdcRedeemed:
		assetAmount, err := scaleWonAmount(ev.WonAmount, unitScale)
		if err != nil {
			return err
		}
		// Enrich existing redeem row across chains/generations first without duplicating.
		res, err := tx.Exec(ctx, `UPDATE chainview.exchange_redeem_fact r
			SET state = CASE WHEN r.state = 'completed_8283' THEN 'completed_8283' ELSE 'redeemed_11155111' END,
			    tx_hash_11155111 = $2,
			    source_block_hash = $3,
			    origin_deposit_id = COALESCE(NULLIF($4, ''), r.origin_deposit_id),
			    block_height_11155111 = CASE WHEN $5::bigint = 11155111::bigint THEN GREATEST(COALESCE(r.block_height_11155111, 0::bigint), $6::bigint) ELSE r.block_height_11155111 END,
			    updated_at = statement_timestamp()
			WHERE r.redeem_id = $1
			  AND (r.generation_id = $7::uuid OR EXISTS (SELECT 1 FROM chainview.read_target t WHERE t.generation_id = r.generation_id))`,
			ev.RedeemID, ev.TxHash, ev.SourceBlockHash, ev.OriginDepositID, int64(ev.ChainID), ev.BlockHeight, generationID)
		if err != nil || res.RowsAffected() > 0 {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO chainview.exchange_redeem_fact(
			generation_id, redeem_id, chain_id, contract_ref, origin_deposit_id,
			board_addr, beneficiary_addr, won_amount, asset_amount, usdc_amount, rate,
			quote_expiry, state, tx_hash, log_index, tx_hash_11155111, source_block_hash, block_height, block_height_11155111)
			VALUES($1,$2,$3::bigint,$4,NULLIF($5,''),
				COALESCE((SELECT board_addr FROM chainview.exchange_redeem_fact WHERE redeem_id=$2 LIMIT 1), '0x0000000000000000000000000000000000000000'),
				$6,$7::numeric,$8::numeric,$9::numeric,
				COALESCE((SELECT rate FROM chainview.exchange_redeem_fact WHERE redeem_id=$2 LIMIT 1), GREATEST(1, trunc(($7::numeric * 1000000) / $9::numeric))),
				0,'redeemed_11155111',$10,$11,$10,$12,$13::bigint,CASE WHEN $3::bigint = 11155111::bigint THEN $13::bigint ELSE NULL::bigint END)
			ON CONFLICT (generation_id, redeem_id) DO UPDATE SET
				state = CASE WHEN chainview.exchange_redeem_fact.state = 'completed_8283' THEN 'completed_8283' ELSE 'redeemed_11155111' END,
				tx_hash_11155111 = EXCLUDED.tx_hash_11155111,
				source_block_hash = EXCLUDED.source_block_hash,
				origin_deposit_id = COALESCE(EXCLUDED.origin_deposit_id, chainview.exchange_redeem_fact.origin_deposit_id),
				block_height_11155111 = COALESCE(EXCLUDED.block_height_11155111, chainview.exchange_redeem_fact.block_height_11155111),
				updated_at = statement_timestamp()`,
			generationID, ev.RedeemID, int64(ev.ChainID), ev.Contract, ev.OriginDepositID,
			ev.Beneficiary, ev.WonAmount, assetAmount, ev.UsdcAmount, ev.TxHash, ev.LogIndex, ev.SourceBlockHash, ev.BlockHeight)
		return err

	case ingest.KindRedeemCompleted:
		res, err := tx.Exec(ctx, `UPDATE chainview.exchange_redeem_fact
			SET state = 'completed_8283',
			    asset_amount = $3::numeric,
			    block_height_8283 = CASE WHEN $4::bigint = 8283::bigint THEN GREATEST(COALESCE(block_height_8283, 0::bigint), $5::bigint) ELSE block_height_8283 END,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND redeem_id = $2`,
			generationID, ev.RedeemID, ev.AssetAmount, int64(ev.ChainID), ev.BlockHeight)
		if err != nil || res.RowsAffected() > 0 {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_redeem_fact r
			SET state = 'completed_8283',
			    asset_amount = $2::numeric,
			    block_height_8283 = CASE WHEN $3::bigint = 8283::bigint THEN GREATEST(COALESCE(r.block_height_8283, 0::bigint), $4::bigint) ELSE r.block_height_8283 END,
			    updated_at = statement_timestamp()
			WHERE r.redeem_id = $1
			  AND EXISTS (SELECT 1 FROM chainview.read_target t WHERE t.generation_id = r.generation_id)`,
			ev.RedeemID, ev.AssetAmount, int64(ev.ChainID), ev.BlockHeight)
		return err

	case ingest.KindRedeemRefunded:
		res, err := tx.Exec(ctx, `UPDATE chainview.exchange_redeem_fact
			SET state = 'refunded_8283',
			    asset_amount = $3::numeric,
			    block_height_8283 = CASE WHEN $4::bigint = 8283::bigint THEN GREATEST(COALESCE(block_height_8283, 0::bigint), $5::bigint) ELSE block_height_8283 END,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND redeem_id = $2`,
			generationID, ev.RedeemID, ev.AssetAmount, int64(ev.ChainID), ev.BlockHeight)
		if err != nil || res.RowsAffected() > 0 {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_redeem_fact r
			SET state = 'refunded_8283',
			    asset_amount = $2::numeric,
			    block_height_8283 = CASE WHEN $3::bigint = 8283::bigint THEN GREATEST(COALESCE(r.block_height_8283, 0::bigint), $4::bigint) ELSE r.block_height_8283 END,
			    updated_at = statement_timestamp()
			WHERE r.redeem_id = $1
			  AND EXISTS (SELECT 1 FROM chainview.read_target t WHERE t.generation_id = r.generation_id)`,
			ev.RedeemID, ev.AssetAmount, int64(ev.ChainID), ev.BlockHeight)
		return err

	default:
		return fmt.Errorf("unsupported exchange event kind: %s", ev.Kind)
	}
}

func scaleWonAmount(wonAmount string, unitScale *big.Int) (string, error) {
	v, ok := new(big.Int).SetString(wonAmount, 10)
	if !ok || v.Sign() <= 0 {
		return "", fmt.Errorf("invalid wonAmount %q", wonAmount)
	}
	return new(big.Int).Mul(v, unitScale).String(), nil
}

type pendingWonPaidInfo struct {
	txHash      string
	blockHeight int64
}

// ExchangeProjector is a deterministic in-memory projection implementing ExchangeQueryStore,
// mirroring the exact dual-chain state-machine and per-chain watermark finality semantics of
// chainview.exchange_deposit_fact, exchange_redeem_fact, and chainview.chain_watermark.
type ExchangeProjector struct {
	mu             sync.RWMutex
	unitScale      *big.Int
	seen           map[string]bool
	deposits       map[string]*ExchangeDepositFact
	redeems        map[string]*ExchangeRedeemFact
	pendingWonPaid map[string]pendingWonPaidInfo
	watermarks     map[uint64]int64
}

func NewExchangeProjector(unitScale *big.Int) *ExchangeProjector {
	if unitScale == nil || unitScale.Sign() <= 0 {
		unitScale = big.NewInt(1)
	}
	return &ExchangeProjector{
		unitScale:      new(big.Int).Set(unitScale),
		seen:           make(map[string]bool),
		deposits:       make(map[string]*ExchangeDepositFact),
		redeems:        make(map[string]*ExchangeRedeemFact),
		pendingWonPaid: make(map[string]pendingWonPaidInfo),
		watermarks:     make(map[uint64]int64),
	}
}

// SetWatermark sets the finalized height watermark for a chain (monotonic non-decreasing).
// When watermarks are configured, QueryExchange surfaces facts only when finalized on their chain(s).
func (p *ExchangeProjector) SetWatermark(chainID uint64, finalizedHeight int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if prev, ok := p.watermarks[chainID]; ok && finalizedHeight < prev {
		return
	}
	p.watermarks[chainID] = finalizedHeight
}

func int64Ptr(v int64) *int64 { return &v }

func maxHeightPtr(cur *int64, next int64) *int64 {
	if cur != nil && *cur > next {
		return int64Ptr(*cur)
	}
	return int64Ptr(next)
}

// Apply ingests one decoded event idempotently by (chainId, contract, txHash, logIndex).
// Returns true if the event was newly applied, false if it was a duplicate.
func (p *ExchangeProjector) Apply(ev ingest.ChargeExchangeEvent) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	key := fmt.Sprintf("%d|%s|%s|%d", ev.ChainID, ev.Contract, ev.TxHash, ev.LogIndex)
	if p.seen[key] {
		return false, nil
	}
	p.seen[key] = true

	chainRef := strconv.FormatUint(ev.ChainID, 10)
	switch ev.Kind {
	case ingest.KindChargeDeposited:
		if _, exists := p.deposits[ev.DepositID]; !exists {
			fact := &ExchangeDepositFact{
				ChainRef:      chainRef,
				ChainID:       int64(ev.ChainID),
				Contract:      ev.Contract,
				DepositID:     ev.DepositID,
				Payer:         ev.Payer,
				Board:         ev.Board,
				UsdcAmount:    ev.UsdcAmount,
				RemainingUsdc: ev.UsdcAmount,
				WonAmount:     ev.WonAmount,
				Rate:          ev.Rate,
				State:         "open",
				TxHash:        ev.TxHash,
				LogIndex:      ev.LogIndex,
				BlockHeight:   ev.BlockHeight,
			}
			if ev.ChainID == ChainIDSepolia {
				fact.BlockHeight11155111 = int64Ptr(ev.BlockHeight)
			} else if ev.ChainID == ChainIDStableNet {
				fact.BlockHeight8283 = int64Ptr(ev.BlockHeight)
			}
			if pending, ok := p.pendingWonPaid[ev.DepositID]; ok {
				fact.WonPaid = true
				txh := pending.txHash
				fact.WonPaidTxHash = &txh
				fact.BlockHeight8283 = int64Ptr(pending.blockHeight)
				delete(p.pendingWonPaid, ev.DepositID)
			}
			p.deposits[ev.DepositID] = fact
		}
	case ingest.KindWonPaid:
		if d, ok := p.deposits[ev.DepositID]; ok {
			d.WonPaid = true
			txh := ev.TxHash
			d.WonPaidTxHash = &txh
			if ev.ChainID == ChainIDStableNet {
				d.BlockHeight8283 = maxHeightPtr(d.BlockHeight8283, ev.BlockHeight)
			}
		} else {
			p.pendingWonPaid[ev.DepositID] = pendingWonPaidInfo{txHash: ev.TxHash, blockHeight: ev.BlockHeight}
		}
	case ingest.KindChargeCompleted:
		if d, ok := p.deposits[ev.DepositID]; ok {
			if d.State != "spent" {
				d.State = "completed"
			}
			d.ContestUntil = 0
			if ev.WonBlockHash != "" {
				wbh := ev.WonBlockHash
				d.WonBlockHash = &wbh
			}
			if ev.ChainID == ChainIDSepolia {
				d.BlockHeight11155111 = maxHeightPtr(d.BlockHeight11155111, ev.BlockHeight)
			}
		}
	case ingest.KindChargeContested:
		if d, ok := p.deposits[ev.DepositID]; ok {
			d.State = "contested"
			d.ContestUntil = ev.AnswerBy
			if ev.ChainID == ChainIDSepolia {
				d.BlockHeight11155111 = maxHeightPtr(d.BlockHeight11155111, ev.BlockHeight)
			}
		}
	case ingest.KindChargeContestAnswered:
		if d, ok := p.deposits[ev.DepositID]; ok {
			if d.State != "spent" && d.State != "refunded" {
				d.State = "completed"
			}
			d.ContestUntil = 0
			if ev.ChainID == ChainIDSepolia {
				d.BlockHeight11155111 = maxHeightPtr(d.BlockHeight11155111, ev.BlockHeight)
			}
		}
	case ingest.KindChargeCompletionRejected:
		if d, ok := p.deposits[ev.DepositID]; ok {
			if d.State != "spent" && d.State != "refunded" {
				d.State = "open"
			}
			d.ContestUntil = 0
			d.WonBlockHash = nil
			if ev.ChainID == ChainIDSepolia {
				d.BlockHeight11155111 = maxHeightPtr(d.BlockHeight11155111, ev.BlockHeight)
			}
		}
	case ingest.KindChargeRefunded:
		if d, ok := p.deposits[ev.DepositID]; ok {
			d.State = "refunded"
			d.RemainingUsdc = "0"
			d.ContestUntil = 0
			if ev.WonBlockHash != "" {
				wbh := ev.WonBlockHash
				d.WonBlockHash = &wbh
			}
			if ev.ChainID == ChainIDSepolia {
				d.BlockHeight11155111 = maxHeightPtr(d.BlockHeight11155111, ev.BlockHeight)
			}
		}
	case ingest.KindChargeSpent:
		if d, ok := p.deposits[ev.DepositID]; ok {
			rem, _ := new(big.Int).SetString(d.RemainingUsdc, 10)
			spent, _ := new(big.Int).SetString(ev.UsdcAmount, 10)
			if rem != nil && spent != nil {
				rem.Sub(rem, spent)
				if rem.Sign() <= 0 {
					rem.SetInt64(0)
					d.State = "spent"
				}
				d.RemainingUsdc = rem.String()
			}
			if ev.ChainID == ChainIDSepolia {
				d.BlockHeight11155111 = maxHeightPtr(d.BlockHeight11155111, ev.BlockHeight)
			}
		}
	case ingest.KindRedeemInitiated:
		assetAmt, err := scaleWonAmount(ev.WonAmount, p.unitScale)
		if err != nil {
			return false, err
		}
		var origin *string
		if ev.OriginDepositID != "" {
			v := ev.OriginDepositID
			origin = &v
		}
		txh := ev.TxHash
		if existing, ok := p.redeems[ev.RedeemID]; ok {
			existing.Board = ev.Board
			existing.AssetAmount = assetAmt
			existing.Rate = ev.Rate
			existing.QuoteExpiry = ev.QuoteExpiry
			existing.TxHash8283 = &txh
			if existing.OriginDepositID == nil && origin != nil {
				existing.OriginDepositID = origin
			}
			if ev.ChainID == ChainIDStableNet {
				existing.BlockHeight8283 = maxHeightPtr(existing.BlockHeight8283, ev.BlockHeight)
			}
		} else {
			fact := &ExchangeRedeemFact{
				ChainRef:        chainRef,
				ChainID:         int64(ev.ChainID),
				Contract:        ev.Contract,
				RedeemID:        ev.RedeemID,
				OriginDepositID: origin,
				Board:           ev.Board,
				Beneficiary:     ev.Beneficiary,
				WonAmount:       ev.WonAmount,
				AssetAmount:     assetAmt,
				UsdcAmount:      ev.UsdcAmount,
				Rate:            ev.Rate,
				QuoteExpiry:     ev.QuoteExpiry,
				State:           "initiated_8283",
				TxHash8283:      &txh,
				LogIndex:        ev.LogIndex,
				BlockHeight:     ev.BlockHeight,
			}
			if ev.ChainID == ChainIDStableNet {
				fact.BlockHeight8283 = int64Ptr(ev.BlockHeight)
			}
			p.redeems[ev.RedeemID] = fact
		}
	case ingest.KindUsdcRedeemed:
		txh := ev.TxHash
		sbh := ev.SourceBlockHash
		var origin *string
		if ev.OriginDepositID != "" {
			v := ev.OriginDepositID
			origin = &v
		}
		if r, ok := p.redeems[ev.RedeemID]; ok {
			if r.State != "completed_8283" {
				r.State = "redeemed_11155111"
			}
			r.TxHash11155111 = &txh
			r.SourceBlockHash = &sbh
			if r.OriginDepositID == nil && origin != nil {
				r.OriginDepositID = origin
			}
			if ev.ChainID == ChainIDSepolia {
				r.BlockHeight11155111 = maxHeightPtr(r.BlockHeight11155111, ev.BlockHeight)
			}
		} else {
			assetAmt, err := scaleWonAmount(ev.WonAmount, p.unitScale)
			if err != nil {
				return false, err
			}
			fact := &ExchangeRedeemFact{
				ChainRef:        chainRef,
				ChainID:         int64(ev.ChainID),
				Contract:        ev.Contract,
				RedeemID:        ev.RedeemID,
				OriginDepositID: origin,
				Beneficiary:     ev.Beneficiary,
				WonAmount:       ev.WonAmount,
				AssetAmount:     assetAmt,
				UsdcAmount:      ev.UsdcAmount,
				State:           "redeemed_11155111",
				TxHash11155111:  &txh,
				SourceBlockHash: &sbh,
				LogIndex:        ev.LogIndex,
				BlockHeight:     ev.BlockHeight,
			}
			if ev.ChainID == ChainIDSepolia {
				fact.BlockHeight11155111 = int64Ptr(ev.BlockHeight)
			}
			p.redeems[ev.RedeemID] = fact
		}
	case ingest.KindRedeemCompleted:
		if r, ok := p.redeems[ev.RedeemID]; ok {
			r.State = "completed_8283"
			r.AssetAmount = ev.AssetAmount
			if ev.ChainID == ChainIDStableNet {
				r.BlockHeight8283 = maxHeightPtr(r.BlockHeight8283, ev.BlockHeight)
			}
		}
	case ingest.KindRedeemRefunded:
		if r, ok := p.redeems[ev.RedeemID]; ok {
			r.State = "refunded_8283"
			r.AssetAmount = ev.AssetAmount
			if ev.ChainID == ChainIDStableNet {
				r.BlockHeight8283 = maxHeightPtr(r.BlockHeight8283, ev.BlockHeight)
			}
		}
	default:
		return false, fmt.Errorf("unsupported exchange event kind: %s", ev.Kind)
	}
	return true, nil
}

func (p *ExchangeProjector) depositFinalized(d *ExchangeDepositFact) (ExchangeDepositFact, bool) {
	cp := *d
	if len(p.watermarks) == 0 {
		return cp, true
	}
	wm, hasPrimary := p.watermarks[uint64(d.ChainID)]
	if !hasPrimary || d.BlockHeight > wm {
		return ExchangeDepositFact{}, false
	}
	if d.BlockHeight11155111 != nil {
		if wSep, ok := p.watermarks[ChainIDSepolia]; !ok || *d.BlockHeight11155111 > wSep {
			return ExchangeDepositFact{}, false
		}
	}
	if d.BlockHeight8283 != nil {
		if wStb, ok := p.watermarks[ChainIDStableNet]; !ok || *d.BlockHeight8283 > wStb {
			cp.WonPaid = false
			cp.WonPaidTxHash = nil
		}
	}
	return cp, true
}

func (p *ExchangeProjector) redeemFinalized(r *ExchangeRedeemFact) bool {
	if len(p.watermarks) == 0 {
		return true
	}
	wm, hasPrimary := p.watermarks[uint64(r.ChainID)]
	if !hasPrimary || r.BlockHeight > wm {
		return false
	}
	if r.BlockHeight8283 != nil {
		wStb, ok := p.watermarks[ChainIDStableNet]
		if !ok || *r.BlockHeight8283 > wStb {
			return false
		}
	}
	if r.BlockHeight11155111 != nil {
		wSep, ok := p.watermarks[ChainIDSepolia]
		if !ok || *r.BlockHeight11155111 > wSep {
			return false
		}
	}
	return true
}

// QueryExchange filters projected deposits and redeems matching ExchangeFilter.
func (p *ExchangeProjector) QueryExchange(_ context.Context, f ExchangeFilter) (ExchangeResponse, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	deposits := make([]ExchangeDepositFact, 0)
	if f.RedeemID == "" && (f.Beneficiary == "" || f.Payer != "") {
		for _, d := range p.deposits {
			fact, visible := p.depositFinalized(d)
			if !visible {
				continue
			}
			if f.Board != "" && !strings.EqualFold(fact.Board, f.Board) {
				continue
			}
			if f.Payer != "" && !strings.EqualFold(fact.Payer, f.Payer) {
				continue
			}
			if f.DepositID != "" && !strings.EqualFold(fact.DepositID, f.DepositID) {
				continue
			}
			if f.State != "" && fact.State != f.State {
				continue
			}
			deposits = append(deposits, fact)
		}
	}
	slices.SortFunc(deposits, func(a, b ExchangeDepositFact) int {
		if a.BlockHeight != b.BlockHeight {
			if a.BlockHeight > b.BlockHeight {
				return -1
			}
			return 1
		}
		return strings.Compare(a.DepositID, b.DepositID)
	})

	redeems := make([]ExchangeRedeemFact, 0)
	if f.Payer == "" || f.Beneficiary != "" || f.RedeemID != "" {
		for _, r := range p.redeems {
			if !p.redeemFinalized(r) {
				continue
			}
			if f.Board != "" && !strings.EqualFold(r.Board, f.Board) {
				continue
			}
			if f.Beneficiary != "" && !strings.EqualFold(r.Beneficiary, f.Beneficiary) {
				continue
			}
			if f.DepositID != "" && (r.OriginDepositID == nil || !strings.EqualFold(*r.OriginDepositID, f.DepositID)) {
				continue
			}
			if f.RedeemID != "" && !strings.EqualFold(r.RedeemID, f.RedeemID) {
				continue
			}
			if f.State != "" && r.State != f.State {
				continue
			}
			redeems = append(redeems, *r)
		}
	}
	slices.SortFunc(redeems, func(a, b ExchangeRedeemFact) int {
		if a.BlockHeight != b.BlockHeight {
			if a.BlockHeight > b.BlockHeight {
				return -1
			}
			return 1
		}
		return strings.Compare(a.RedeemID, b.RedeemID)
	})

	return ExchangeResponse{Deposits: deposits, Redeems: redeems}, nil
}
