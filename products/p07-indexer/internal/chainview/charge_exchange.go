package chainview

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/ingest"
	"github.com/jackc/pgx/v5"
)

// ExchangeDepositFact is the public/explorer projection of one Sepolia ChargeDeposit + StableNet WonPool record.
type ExchangeDepositFact struct {
	ChainRef      string  `json:"chainRef"`
	ChainID       int64   `json:"chainId"`
	Contract      string  `json:"contract"`
	DepositID     string  `json:"depositId"`
	Payer         string  `json:"payer"`
	Board         string  `json:"board"`
	UsdcAmount    string  `json:"usdcAmount"`
	RemainingUsdc string  `json:"remainingUsdc"`
	WonAmount     string  `json:"wonAmount"`
	Rate          string  `json:"rate"`
	State         string  `json:"state"`
	ContestUntil  int64   `json:"contestUntil"`
	WonPaid       bool    `json:"wonPaid"`
	WonPaidTxHash *string `json:"wonPaidTxHash,omitempty"`
	WonBlockHash  *string `json:"wonBlockHash,omitempty"`
	TxHash        string  `json:"txHash"`
	LogIndex      int32   `json:"logIndex"`
	BlockHeight   int64   `json:"blockHeight"`
}

// ExchangeRedeemFact is the public/explorer projection of one StableNet WonReturnVault + Sepolia WonRedeem record.
type ExchangeRedeemFact struct {
	ChainRef        string  `json:"chainRef"`
	ChainID         int64   `json:"chainId"`
	Contract        string  `json:"contract"`
	RedeemID        string  `json:"redeemId"`
	OriginDepositID *string `json:"originDepositId,omitempty"`
	Board           string  `json:"board"`
	Beneficiary     string  `json:"beneficiary"`
	WonAmount       string  `json:"wonAmount"`
	AssetAmount     string  `json:"assetAmount"`
	UsdcAmount      string  `json:"usdcAmount"`
	Rate            string  `json:"rate"`
	QuoteExpiry     int64   `json:"quoteExpiry"`
	State           string  `json:"state"`
	TxHash8283      *string `json:"txHash8283,omitempty"`
	TxHash11155111  *string `json:"txHash11155111,omitempty"`
	SourceBlockHash *string `json:"sourceBlockHash,omitempty"`
	LogIndex        int32   `json:"logIndex"`
	BlockHeight     int64   `json:"blockHeight"`
}

// ExchangeFilter restricts GET /v2/explorer/exchange queries.
type ExchangeFilter struct {
	Board     string
	Payer     string
	DepositID string
	RedeemID  string
	State     string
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
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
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
			usdc_amount, remaining_usdc, won_amount, rate, state, contest_until, tx_hash, log_index, block_height)
			VALUES($1,$2,$3,$4,$5,$6,$7::numeric,$7::numeric,$8::numeric,$9::numeric,'open',0,$10,$11,$12)
			ON CONFLICT (generation_id, deposit_id) DO NOTHING`,
			generationID, ev.DepositID, int64(ev.ChainID), ev.Contract, ev.Payer, ev.Board,
			ev.UsdcAmount, ev.WonAmount, ev.Rate, ev.TxHash, ev.LogIndex, ev.BlockHeight)
		return err

	case ingest.KindWonPaid:
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact
			SET won_paid = true,
			    won_paid_tx_hash = $3,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND deposit_id = $2`,
			generationID, ev.DepositID, ev.TxHash)
		return err

	case ingest.KindChargeCompleted:
		// Contest window is 7 days (604800 seconds) from completion block; exact timestamp may be refined by caller.
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact
			SET state = CASE WHEN state = 'spent' THEN 'spent' ELSE 'completed' END,
			    won_block_hash = COALESCE(NULLIF($3, ''), won_block_hash),
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND deposit_id = $2`,
			generationID, ev.DepositID, ev.WonBlockHash)
		return err

	case ingest.KindChargeContested:
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact
			SET state = 'contested',
			    contest_until = $3,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND deposit_id = $2`,
			generationID, ev.DepositID, ev.AnswerBy)
		return err

	case ingest.KindChargeRefunded:
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact
			SET state = 'refunded',
			    remaining_usdc = 0,
			    won_block_hash = COALESCE(NULLIF($3, ''), won_block_hash),
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND deposit_id = $2`,
			generationID, ev.DepositID, ev.WonBlockHash)
		return err

	case ingest.KindChargeSpent:
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_deposit_fact
			SET remaining_usdc = GREATEST(remaining_usdc - $3::numeric, 0),
			    state = CASE WHEN remaining_usdc - $3::numeric <= 0 THEN 'spent' ELSE state END,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND deposit_id = $2`,
			generationID, ev.DepositID, ev.UsdcAmount)
		return err

	case ingest.KindRedeemInitiated:
		assetAmount, err := scaleWonAmount(ev.WonAmount, unitScale)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO chainview.exchange_redeem_fact(
			generation_id, redeem_id, chain_id, contract_ref, origin_deposit_id,
			board_addr, beneficiary_addr, won_amount, asset_amount, usdc_amount, rate,
			quote_expiry, state, tx_hash, log_index, tx_hash_8283, block_height)
			VALUES($1,$2,$3,$4,NULLIF($5,''),$6,$7,$8::numeric,$9::numeric,$10::numeric,$11::numeric,$12,
				'initiated_8283',$13,$14,$13,$15)
			ON CONFLICT (generation_id, redeem_id) DO UPDATE SET
				origin_deposit_id = COALESCE(EXCLUDED.origin_deposit_id, chainview.exchange_redeem_fact.origin_deposit_id),
				board_addr = EXCLUDED.board_addr,
				asset_amount = EXCLUDED.asset_amount,
				rate = EXCLUDED.rate,
				tx_hash_8283 = EXCLUDED.tx_hash_8283,
				quote_expiry = GREATEST(chainview.exchange_redeem_fact.quote_expiry, EXCLUDED.quote_expiry),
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
		_, err = tx.Exec(ctx, `INSERT INTO chainview.exchange_redeem_fact(
			generation_id, redeem_id, chain_id, contract_ref, origin_deposit_id,
			board_addr, beneficiary_addr, won_amount, asset_amount, usdc_amount, rate,
			quote_expiry, state, tx_hash, log_index, tx_hash_11155111, source_block_hash, block_height)
			VALUES($1,$2,$3,$4,NULLIF($5,''),
				COALESCE((SELECT board_addr FROM chainview.exchange_redeem_fact WHERE redeem_id=$2 LIMIT 1), '0x0000000000000000000000000000000000000000'),
				$6,$7::numeric,$8::numeric,$9::numeric,
				COALESCE((SELECT rate FROM chainview.exchange_redeem_fact WHERE redeem_id=$2 LIMIT 1), GREATEST(1, trunc(($7::numeric * 1000000) / $9::numeric))),
				0,'redeemed_11155111',$10,$11,$10,$12,$13)
			ON CONFLICT (generation_id, redeem_id) DO UPDATE SET
				state = CASE WHEN chainview.exchange_redeem_fact.state = 'completed_8283' THEN 'completed_8283' ELSE 'redeemed_11155111' END,
				tx_hash_11155111 = EXCLUDED.tx_hash_11155111,
				source_block_hash = EXCLUDED.source_block_hash,
				origin_deposit_id = COALESCE(EXCLUDED.origin_deposit_id, chainview.exchange_redeem_fact.origin_deposit_id),
				updated_at = statement_timestamp()`,
			generationID, ev.RedeemID, int64(ev.ChainID), ev.Contract, ev.OriginDepositID,
			ev.Beneficiary, ev.WonAmount, assetAmount, ev.UsdcAmount, ev.TxHash, ev.LogIndex, ev.SourceBlockHash, ev.BlockHeight)
		return err

	case ingest.KindRedeemCompleted:
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_redeem_fact
			SET state = 'completed_8283',
			    asset_amount = $3::numeric,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND redeem_id = $2`,
			generationID, ev.RedeemID, ev.AssetAmount)
		return err

	case ingest.KindRedeemRefunded:
		_, err = tx.Exec(ctx, `UPDATE chainview.exchange_redeem_fact
			SET state = 'refunded_8283',
			    asset_amount = $3::numeric,
			    updated_at = statement_timestamp()
			WHERE generation_id = $1 AND redeem_id = $2`,
			generationID, ev.RedeemID, ev.AssetAmount)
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

// ExchangeProjector is a deterministic in-memory projection implementing ExchangeQueryStore,
// mirroring the exact state-machine semantics of chainview.exchange_deposit_fact and exchange_redeem_fact.
type ExchangeProjector struct {
	unitScale *big.Int
	seen      map[string]bool
	deposits  map[string]*ExchangeDepositFact
	redeems   map[string]*ExchangeRedeemFact
}

func NewExchangeProjector(unitScale *big.Int) *ExchangeProjector {
	if unitScale == nil || unitScale.Sign() <= 0 {
		unitScale = big.NewInt(1)
	}
	return &ExchangeProjector{
		unitScale: new(big.Int).Set(unitScale),
		seen:      make(map[string]bool),
		deposits:  make(map[string]*ExchangeDepositFact),
		redeems:   make(map[string]*ExchangeRedeemFact),
	}
}

// Apply ingests one decoded event idempotently by (chainId, contract, txHash, logIndex).
// Returns true if the event was newly applied, false if it was a duplicate.
func (p *ExchangeProjector) Apply(ev ingest.ChargeExchangeEvent) (bool, error) {
	key := fmt.Sprintf("%d|%s|%s|%d", ev.ChainID, ev.Contract, ev.TxHash, ev.LogIndex)
	if p.seen[key] {
		return false, nil
	}
	p.seen[key] = true

	chainRef := strconv.FormatUint(ev.ChainID, 10)
	switch ev.Kind {
	case ingest.KindChargeDeposited:
		if _, exists := p.deposits[ev.DepositID]; !exists {
			p.deposits[ev.DepositID] = &ExchangeDepositFact{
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
		}
	case ingest.KindWonPaid:
		if d, ok := p.deposits[ev.DepositID]; ok {
			d.WonPaid = true
			txh := ev.TxHash
			d.WonPaidTxHash = &txh
		}
	case ingest.KindChargeCompleted:
		if d, ok := p.deposits[ev.DepositID]; ok {
			if d.State != "spent" {
				d.State = "completed"
			}
			if ev.WonBlockHash != "" {
				wbh := ev.WonBlockHash
				d.WonBlockHash = &wbh
			}
		}
	case ingest.KindChargeContested:
		if d, ok := p.deposits[ev.DepositID]; ok {
			d.State = "contested"
			d.ContestUntil = ev.AnswerBy
		}
	case ingest.KindChargeRefunded:
		if d, ok := p.deposits[ev.DepositID]; ok {
			d.State = "refunded"
			d.RemainingUsdc = "0"
			if ev.WonBlockHash != "" {
				wbh := ev.WonBlockHash
				d.WonBlockHash = &wbh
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
		} else {
			p.redeems[ev.RedeemID] = &ExchangeRedeemFact{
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
		} else {
			assetAmt, err := scaleWonAmount(ev.WonAmount, p.unitScale)
			if err != nil {
				return false, err
			}
			p.redeems[ev.RedeemID] = &ExchangeRedeemFact{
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
		}
	case ingest.KindRedeemCompleted:
		if r, ok := p.redeems[ev.RedeemID]; ok {
			r.State = "completed_8283"
			r.AssetAmount = ev.AssetAmount
		}
	case ingest.KindRedeemRefunded:
		if r, ok := p.redeems[ev.RedeemID]; ok {
			r.State = "refunded_8283"
			r.AssetAmount = ev.AssetAmount
		}
	default:
		return false, fmt.Errorf("unsupported exchange event kind: %s", ev.Kind)
	}
	return true, nil
}

// QueryExchange filters projected deposits and redeems matching ExchangeFilter.
func (p *ExchangeProjector) QueryExchange(_ context.Context, f ExchangeFilter) (ExchangeResponse, error) {
	deposits := make([]ExchangeDepositFact, 0)
	if f.RedeemID == "" {
		for _, d := range p.deposits {
			if f.Board != "" && !strings.EqualFold(d.Board, f.Board) {
				continue
			}
			if f.Payer != "" && !strings.EqualFold(d.Payer, f.Payer) {
				continue
			}
			if f.DepositID != "" && !strings.EqualFold(d.DepositID, f.DepositID) {
				continue
			}
			if f.State != "" && d.State != f.State {
				continue
			}
			deposits = append(deposits, *d)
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
	for _, r := range p.redeems {
		if f.Board != "" && !strings.EqualFold(r.Board, f.Board) {
			continue
		}
		if f.Payer != "" && !strings.EqualFold(r.Beneficiary, f.Payer) {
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
