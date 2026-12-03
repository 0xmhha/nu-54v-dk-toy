package market

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"math/big"
	"os"
	"strconv"
	"strings"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/headerhash"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/pkg/finality"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// DefaultKeeperMaxGasPriceGwei matches authorizeRelay's 100 gwei gas ceiling.
	DefaultKeeperMaxGasPriceGwei uint64 = 100
	keeperScanPageSize           uint64 = 32
	keeperMaxScanPerTick         uint64 = 4096
)

// ErrGasPriceTooHigh indicates suggested or transaction gas price exceeds Keeper.MaxGasPrice.
var ErrGasPriceTooHigh = errors.New("keeper gas price exceeds maximum ceiling")

var gweiWei = big.NewInt(1_000_000_000)

// ParseMaxGasPriceGwei parses a positive integer gwei ceiling (defaulting to 100 gwei when empty).
func ParseMaxGasPriceGwei(raw string) (*big.Int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return new(big.Int).Mul(new(big.Int).SetUint64(DefaultKeeperMaxGasPriceGwei), gweiWei), nil
	}
	gwei, err := strconv.ParseUint(trimmed, 10, 64)
	if err != nil || gwei == 0 {
		return nil, errors.New("P08_KEEPER_MAX_GAS_PRICE_GWEI must be a positive integer")
	}
	return new(big.Int).Mul(new(big.Int).SetUint64(gwei), gweiWei), nil
}

// KeeperMaxGasPriceFromEnv reads P08_KEEPER_MAX_GAS_PRICE_GWEI with a 100 gwei default.
func KeeperMaxGasPriceFromEnv() (*big.Int, error) {
	return ParseMaxGasPriceGwei(os.Getenv("P08_KEEPER_MAX_GAS_PRICE_GWEI"))
}

type Keeper struct {
	Chain       *Chain
	DB          *pgxpool.Pool
	Key         *ecdsa.PrivateKey
	Signer      DigestSigner
	MaxGasPrice *big.Int
	store       keeperStore
	next        uint64
}

type job struct {
	Position     string
	Kind         string
	Period       string
	Revision     string
	PriceVersion string
}

type attempt struct {
	job
	Hash      []byte
	Raw       []byte
	State     string
	Height    *int64
	BlockHash []byte
}

type keeperStore interface {
	ensureVenue(ctx context.Context, profile Profile) error
	lookupUnresolved(ctx context.Context) (attempt, bool, error)
	listUnresolvedPositions(ctx context.Context) (map[string]struct{}, error)
	listRecentWithHeight(ctx context.Context, limit int) ([]attempt, error)
	insertPrepared(ctx context.Context, item attempt) (bool, error)
	updateState(ctx context.Context, item attempt, state string, height *int64, blockHash []byte) error
}

type pgKeeperStore struct {
	conn  *pgxpool.Conn
	venue []any
}

func (s pgKeeperStore) ensureVenue(ctx context.Context, profile Profile) error {
	_, err := s.conn.Exec(ctx, `INSERT INTO market.venue (genesis,contract_address,deployment_hash,code_hash,chain_id,profile)
		VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`,
		append(append([]any(nil), s.venue...), profile.Venue.CodeHash.Bytes(), ChainID, profile.Environment)...)
	return err
}

func (s pgKeeperStore) lookupUnresolved(ctx context.Context) (attempt, bool, error) {
	item := attempt{}
	err := s.conn.QueryRow(ctx, "SELECT "+attemptFields+" FROM market.keeper_attempt WHERE "+venueFilter+
		" AND state IN ('prepared','submitted','unknown','reorged') LIMIT 1", s.venue...).
		Scan(&item.Position, &item.Kind, &item.Period, &item.Revision, &item.PriceVersion, &item.Hash, &item.Raw, &item.State, &item.Height, &item.BlockHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return attempt{}, false, nil
	}
	return item, err == nil, err
}

func (s pgKeeperStore) listUnresolvedPositions(ctx context.Context) (map[string]struct{}, error) {
	rows, err := s.conn.Query(ctx, "SELECT DISTINCT position::text FROM market.keeper_attempt WHERE "+venueFilter+
		" AND state IN ('prepared','submitted','unknown','reorged')", s.venue...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	blocked := make(map[string]struct{})
	for rows.Next() {
		var pos string
		if err := rows.Scan(&pos); err != nil {
			return nil, err
		}
		blocked[pos] = struct{}{}
	}
	return blocked, rows.Err()
}

func (s pgKeeperStore) listRecentWithHeight(ctx context.Context, limit int) ([]attempt, error) {
	args := append(append([]any(nil), s.venue...), limit)
	rows, err := s.conn.Query(ctx, "SELECT "+attemptFields+" FROM market.keeper_attempt WHERE "+venueFilter+
		" AND block_height IS NOT NULL ORDER BY block_height DESC LIMIT $4", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []attempt
	for rows.Next() {
		var item attempt
		if err := rows.Scan(&item.Position, &item.Kind, &item.Period, &item.Revision, &item.PriceVersion,
			&item.Hash, &item.Raw, &item.State, &item.Height, &item.BlockHash); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s pgKeeperStore) insertPrepared(ctx context.Context, item attempt) (bool, error) {
	key := append(append([]any(nil), s.venue...), item.Position, item.Kind, item.Period)
	tx, err := s.conn.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `INSERT INTO market.keeper_job (genesis,contract_address,deployment_hash,position,kind,period)
		VALUES ($1,$2,$3,$4::text::numeric,$5,$6::text::numeric) ON CONFLICT DO NOTHING`, key...); err != nil {
		return false, err
	}
	command, err := tx.Exec(ctx, `INSERT INTO market.keeper_attempt (genesis,contract_address,deployment_hash,position,kind,period,revision,price_version,tx_hash,raw_tx)
		VALUES ($1,$2,$3,$4::text::numeric,$5,$6::text::numeric,$7::text::numeric,$8::text::numeric,$9,$10)
		ON CONFLICT (genesis,contract_address,deployment_hash,position,kind,period,revision,price_version) DO NOTHING`,
		append(key, item.Revision, item.PriceVersion, item.Hash, item.Raw)...)
	if err != nil || command.RowsAffected() == 0 {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (s pgKeeperStore) updateState(ctx context.Context, item attempt, state string, height *int64, blockHash []byte) error {
	var h any
	if height != nil {
		h = *height
	}
	var bh any
	if len(blockHash) > 0 {
		bh = blockHash
	}
	args := append(append([]any(nil), s.venue...), state, h, bh, item.Hash)
	_, err := s.conn.Exec(ctx, `UPDATE market.keeper_attempt SET state=$4,block_height=$5,block_hash=$6,reviewed_at=now()
		WHERE `+venueFilter+" AND tx_hash=$7", args...)
	return err
}

func (k *Keeper) venueKey() []any {
	p := k.Chain.Profile
	return []any{p.Genesis.Bytes(), p.Venue.Address.Bytes(), p.BlockHash.Bytes()}
}

func (k *Keeper) effectiveSigner() DigestSigner {
	if k.Signer != nil {
		return k.Signer
	}
	return newBorrowECDSASigner(k.Key)
}

func (k *Keeper) maxGasPrice() *big.Int {
	if k.MaxGasPrice != nil && k.MaxGasPrice.Sign() > 0 {
		return new(big.Int).Set(k.MaxGasPrice)
	}
	return new(big.Int).Mul(new(big.Int).SetUint64(DefaultKeeperMaxGasPriceGwei), gweiWei)
}

const venueFilter = "genesis=$1 AND contract_address=$2 AND deployment_hash=$3"
const attemptFields = "position::text, kind, period::text, revision::text, price_version::text, tx_hash, raw_tx, state, block_height, block_hash"

// Tick processes one durable chain action. afterCommit is used by the process-loss integration test.
func (k *Keeper) Tick(ctx context.Context, afterCommit func() error) error {
	signer := k.effectiveSigner()
	if signer == nil {
		return errors.New("valid keeper signer required")
	}
	head, err := k.Chain.Head(ctx)
	if err != nil {
		return err
	}
	from := signer.Address()
	roles, err := k.Chain.Venue(ctx, headerhash.Hash(head), "keeper")
	if err != nil || roles[0].(common.Address) != from {
		return errors.New("signing key does not match isolated keeper role")
	}
	if k.store != nil {
		return k.step(ctx, k.store, signer, head, afterCommit)
	}
	conn, err := k.DB.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	tag := k.Chain.Profile.BlockHash.Hex()
	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1,0))", tag).Scan(&locked); err != nil || !locked {
		return err
	}
	defer func() {
		// Closing the session releases its lock if cancellation prevents an explicit unlock.
		if _, err := conn.Exec(ctx, "SELECT pg_advisory_unlock(hashtextextended($1,0))", tag); err != nil {
			conn.Hijack().Close(context.Background())
		}
	}()
	store := pgKeeperStore{conn: conn, venue: k.venueKey()}
	return k.step(ctx, store, signer, head, afterCommit)
}

func (k *Keeper) step(ctx context.Context, store keeperStore, signer DigestSigner, head *types.Header, afterCommit func() error) error {
	if err := store.ensureVenue(ctx, k.Chain.Profile); err != nil {
		return err
	}
	from := signer.Address()
	pending, found, err := store.lookupUnresolved(ctx)
	if err != nil {
		return err
	}
	if found {
		return k.reconcile(ctx, store, pending, from, k.Chain.headClock(head.Time) == "current")
	}

	// Recheck historical rows per position without letting confirmed-but-unfinalized
	// attempts or transient lookup issues stall independent positions.
	recent, err := store.listRecentWithHeight(ctx, 16)
	if err != nil {
		return err
	}
	for _, last := range recent {
		canonical, known := k.isCanonical(ctx, last)
		if !canonical && known {
			return store.updateState(ctx, last, "reorged", nil, nil)
		}
	}

	if k.Chain.headClock(head.Time) != "current" {
		return nil
	}
	blocked, err := store.listUnresolvedPositions(ctx)
	if err != nil {
		return err
	}
	next, err := k.candidateWithBlocked(ctx, head, blocked)
	if err != nil || next == (job{}) {
		return err
	}
	prepared, err := k.prepare(ctx, store, signer, head, next)
	if err != nil || prepared.State == "" {
		return err
	}
	if afterCommit != nil {
		if err := afterCommit(); err != nil {
			return err
		}
	}
	return k.reconcile(ctx, store, prepared, from, true)
}

func (k *Keeper) isCanonical(ctx context.Context, last attempt) (canonical, known bool) {
	if last.Height == nil {
		return false, false
	}
	header, err := k.Chain.RPC.HeaderByNumber(ctx, big.NewInt(*last.Height))
	if errors.Is(err, ethereum.NotFound) {
		return false, true
	}
	if err != nil || header.Number.Int64() != *last.Height {
		return false, false
	}
	if headerhash.Hash(header) != common.BytesToHash(last.BlockHash) {
		return false, true
	}
	finalized, err := k.Chain.RPC.HeaderByNumber(ctx, big.NewInt(int64(rpc.FinalizedBlockNumber)))
	return true, err == nil && finalized.Number.IsInt64() && finalized.Number.Int64() >= *last.Height
}

func (k *Keeper) candidate(ctx context.Context, head *types.Header) (job, error) {
	return k.candidateWithBlocked(ctx, head, nil)
}

func (k *Keeper) candidateWithBlocked(ctx context.Context, head *types.Header, blocked map[string]struct{}) (job, error) {
	at := headerhash.Hash(head)
	paused, err := k.Chain.Venue(ctx, at, "paused")
	if err != nil || paused[0].(bool) {
		return job{}, err
	}
	valid, err := k.Chain.Venue(ctx, at, "validPrice")
	if err != nil {
		return job{}, nil // Price unavailability produces no risk action.
	}
	last, err := k.Chain.Venue(ctx, at, "nextPosition")
	if err != nil {
		return job{}, err
	}
	end := last[0].(*big.Int)
	if !end.IsUint64() || end.Sign() == 0 {
		return job{}, errors.New("position id exceeds keeper scan range")
	}
	count := end.Uint64()
	if count <= 1 {
		return job{}, nil
	}
	total := count - 1
	scanLimit := min(total, keeperMaxScanPerTick)
	// Paginate in bounded batches across all positions (1..count-1) via k.next cursor.
	for scanned := uint64(0); scanned < scanLimit; {
		page := min(keeperScanPageSize, scanLimit-scanned)
		for p := uint64(0); p < page; p++ {
			if err := ctx.Err(); err != nil {
				return job{}, err
			}
			if k.next == 0 || k.next >= count {
				k.next = 1
			}
			id := new(big.Int).SetUint64(k.next)
			k.next++
			scanned++
			if _, isBlocked := blocked[id.String()]; isBlocked {
				continue
			}
			pos, err := k.Chain.Position(ctx, at, id)
			if err != nil {
				return job{}, err
			}
			if pos.Closed || pos.Owner == (common.Address{}) {
				continue
			}
			item := job{Position: id.String(), Revision: pos.Revision, PriceVersion: valid[0].(*big.Int).String()}
			equity, err := k.Chain.Venue(ctx, at, "equity", id)
			if err != nil {
				return job{}, err
			}
			if equity[0].(*big.Int).Cmp(equity[1].(*big.Int)) <= 0 {
				item.Kind, item.Period = "liquidation", "0"
				return item, nil
			}
			period := new(big.Int).SetUint64(head.Time / FundingInterval).String()
			if pos.NextPeriod == period && head.Time%FundingInterval < 120 {
				item.Kind, item.Period = "funding", period
				return item, nil
			}
		}
	}
	return job{}, nil
}

func jobCalldata(item job) ([]byte, error) {
	position, err := units(item.Position)
	if err != nil {
		return nil, err
	}
	revision, err := units(item.Revision)
	if err != nil {
		return nil, err
	}
	version, err := units(item.PriceVersion)
	if err != nil {
		return nil, err
	}
	if item.Kind == "liquidation" {
		return venueABI.Pack("liquidate", position, revision, version)
	}
	if item.Kind != "funding" {
		return nil, errors.New("invalid keeper work kind")
	}
	period, err := units(item.Period)
	if err != nil {
		return nil, err
	}
	return venueABI.Pack("fund", position, revision, period, version)
}

func (k *Keeper) prepare(ctx context.Context, store keeperStore, signer DigestSigner, head *types.Header, item job) (attempt, error) {
	from := signer.Address()
	input, err := jobCalldata(item)
	if err != nil {
		return attempt{}, err
	}
	to := k.Chain.Profile.Venue.Address
	gas, err := k.Chain.estimate(ctx, from, to, input)
	if err != nil {
		return attempt{}, nil // Latest contract preflight is definitive.
	}
	price, err := k.Chain.RPC.SuggestGasPrice(ctx)
	if err != nil {
		return attempt{}, err
	}
	capPrice := k.maxGasPrice()
	if price.Sign() <= 0 || price.Cmp(capPrice) > 0 {
		return attempt{}, fmt.Errorf("%w: suggested %s exceeds max %s", ErrGasPriceTooHigh, price, capPrice)
	}
	if head != nil && head.BaseFee != nil && head.BaseFee.Cmp(capPrice) > 0 {
		return attempt{}, fmt.Errorf("%w: baseFee %s exceeds max %s", ErrGasPriceTooHigh, head.BaseFee, capPrice)
	}
	nonce, err := k.Chain.RPC.PendingNonceAt(ctx, from)
	if err != nil {
		return attempt{}, err
	}
	chainSigner := types.LatestSignerForChainID(big.NewInt(ChainID))
	transaction := types.NewTx(&types.LegacyTx{Nonce: nonce, GasPrice: price, Gas: gas + gas/5, To: &to, Data: input})
	sig, err := signer.SignHash(chainSigner.Hash(transaction).Bytes())
	if err != nil {
		return attempt{}, err
	}
	signed, err := transaction.WithSignature(chainSigner, sig)
	if err != nil {
		return attempt{}, err
	}
	raw, err := signed.MarshalBinary()
	if err != nil {
		return attempt{}, err
	}
	hash := signed.Hash().Bytes()
	prepared := attempt{job: item, Hash: hash, Raw: raw, State: "prepared"}
	inserted, err := store.insertPrepared(ctx, prepared)
	if err != nil || !inserted {
		return attempt{}, err
	}
	return prepared, nil
}

func (k *Keeper) reconcile(ctx context.Context, store keeperStore, item attempt, from common.Address, canDispatch bool) error {
	hash := common.BytesToHash(item.Hash)
	var transaction types.Transaction
	if err := transaction.UnmarshalBinary(item.Raw); err != nil {
		return err
	}
	signer := types.LatestSignerForChainID(big.NewInt(ChainID))
	sender, err := types.Sender(signer, &transaction)
	want, calldataErr := jobCalldata(item.job)
	if err != nil || calldataErr != nil || transaction.Hash() != hash || sender != from ||
		transaction.ChainId().Cmp(big.NewInt(ChainID)) != 0 || transaction.Value().Sign() != 0 ||
		transaction.To() == nil || *transaction.To() != k.Chain.Profile.Venue.Address || !bytes.Equal(transaction.Data(), want) {
		return errors.New("stored keeper transaction does not match its work key")
	}
	proof, err := finality.CanonicalReceipt(ctx, k.Chain.RPC, hash)
	switch {
	case errors.Is(err, finality.ErrPending):
		return nil
	case errors.Is(err, ethereum.NotFound):
		if !canDispatch {
			return nil
		}
		capPrice := k.maxGasPrice()
		if transaction.GasPrice().Cmp(capPrice) > 0 {
			return fmt.Errorf("%w: transaction gas price %s exceeds max %s", ErrGasPriceTooHigh, transaction.GasPrice(), capPrice)
		}
		sendErr := k.Chain.RPC.SendTransaction(ctx, &transaction)
		if sendErr != nil {
			return store.updateState(ctx, item, "unknown", nil, nil)
		}
		return store.updateState(ctx, item, "submitted", nil, nil)
	case err != nil:
		return err
	}
	receipt := proof.Receipt
	if !receipt.BlockNumber.IsInt64() {
		return errors.New("keeper receipt height out of range")
	}
	state := "rejected"
	if receipt.Status == types.ReceiptStatusSuccessful {
		if err := k.checkEffect(ctx, proof, item); err != nil {
			return err
		}
		state = "confirmed"
	}
	height := receipt.BlockNumber.Int64()
	return store.updateState(ctx, item, state, &height, receipt.BlockHash.Bytes())
}

func (k *Keeper) checkEffect(ctx context.Context, proof finality.Evidence, item attempt) error {
	id, _ := units(item.Position)
	revision, _ := units(item.Revision)
	revision.Add(revision, big.NewInt(1))
	at := headerhash.Hash(proof.Anchor)
	pos, err := k.Chain.Position(ctx, at, id)
	if err != nil {
		return err
	}
	current, err := units(pos.Revision)
	if err != nil || current.Cmp(revision) < 0 {
		return errors.New("finalized position revision does not cover keeper execution")
	}
	event := venueABI.Events["PositionFunded"]
	if item.Kind == "liquidation" {
		event = venueABI.Events["PositionClosed"]
	}
	count := 0
	for _, log := range proof.Receipt.Logs {
		if log.Address != k.Chain.Profile.Venue.Address || len(log.Topics) != 3 || log.Topics[0] != event.ID ||
			log.Topics[1].Big().Cmp(id) != 0 {
			continue
		}
		fields, err := event.Inputs.NonIndexed().Unpack(log.Data)
		if err != nil || fields[0].(*big.Int).Cmp(revision) != 0 || fields[1].(*big.Int).String() != item.PriceVersion {
			return errors.New("keeper event disagrees with expected revision or price")
		}
		if item.Kind == "funding" {
			period, _ := units(item.Period)
			cursor, _ := units(pos.NextPeriod)
			if log.Topics[2].Big().Cmp(period) != 0 || cursor.Cmp(period) <= 0 ||
				(current.Cmp(revision) == 0 && pos.Margin != fields[3].(*big.Int).String()) {
				return errors.New("funding event disagrees with finalized cursor or margin")
			}
		} else if log.Topics[2].Big().Cmp(big.NewInt(1)) != 0 || !pos.Closed || current.Cmp(revision) != 0 {
			return errors.New("liquidation event disagrees with finalized closure")
		}
		count++
	}
	if count != 1 {
		return fmt.Errorf("expected one finalized keeper effect, got %d", count)
	}
	return nil
}
