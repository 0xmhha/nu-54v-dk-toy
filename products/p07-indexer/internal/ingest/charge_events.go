package ingest

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"

	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/chargedeposit"
	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/wonpool"
	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/wonredeem"
	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/wonreturnvault"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

// Event kinds persisted in chainview.exchange_event_log and observed_event.
const (
	KindChargeDeposited          = "charge_deposited"
	KindChargeCompleted          = "charge_completed"
	KindChargeContested          = "charge_contested"
	KindChargeContestAnswered    = "charge_contest_answered"
	KindChargeCompletionRejected = "charge_completion_rejected"
	KindChargeRefunded           = "charge_refunded"
	KindChargeSpent              = "charge_spent"
	KindWonPaid                  = "won_paid"
	KindRedeemInitiated          = "redeem_initiated"
	KindRedeemCompleted          = "redeem_completed"
	KindRedeemRefunded           = "redeem_refunded"
	KindUsdcRedeemed             = "usdc_redeemed"
)

// Exact keccak256 topic0 hashes matching the Solidity event signatures in products/p06-stablenet-contracts/src/charge.
var (
	TopicChargeDeposited          = crypto.Keccak256Hash([]byte("Deposited(bytes32,address,address,uint256,uint256,uint256,uint8,uint64,uint64,bytes32)"))
	TopicChargeCompleted          = crypto.Keccak256Hash([]byte("Completed(bytes32,bytes32,bool)"))
	TopicChargeContested          = crypto.Keccak256Hash([]byte("Contested(bytes32,uint64)"))
	TopicChargeContestAnswered    = crypto.Keccak256Hash([]byte("ContestAnswered(bytes32)"))
	TopicChargeCompletionRejected = crypto.Keccak256Hash([]byte("CompletionRejected(bytes32)"))
	TopicChargeRefunded           = crypto.Keccak256Hash([]byte("Refunded(bytes32,address,uint256,uint8,bytes32)"))
	TopicChargeSpent              = crypto.Keccak256Hash([]byte("Spent(bytes32,address,uint256)"))
	TopicWonPaid                  = crypto.Keccak256Hash([]byte("Paid(bytes32,address,address,uint256,uint256,uint256,bool,uint256,address,bytes32)"))
	TopicRedeemInitiated          = crypto.Keccak256Hash([]byte("RedeemInitiated(bytes32,bytes32,address,address,uint256,uint256,uint256,uint64)"))
	TopicRedeemCompleted          = crypto.Keccak256Hash([]byte("RedeemCompleted(bytes32,address,uint256,uint256,bytes32)"))
	TopicRedeemRefunded           = crypto.Keccak256Hash([]byte("RedeemRefunded(bytes32,address,uint256,uint256)"))
	TopicUsdcRedeemed             = crypto.Keccak256Hash([]byte("Redeemed(bytes32,bytes32,address,uint256,uint256,bytes32)"))
)

var (
	errInvalidExchangeLog = errors.New("invalid charge/exchange event log")
	errUnknownExchangeLog = errors.New("unknown charge/exchange event topic")
)

// ChargeExchangeEvent is a canonical decoded event emitted by ChargeDeposit, WonPool,
// WonReturnVault, or WonRedeem. All addresses and hashes are lowercase 0x-prefixed hex;
// all amounts are exact decimal integers.
type ChargeExchangeEvent struct {
	Kind             string
	ChainID          uint64
	Contract         string
	TxHash           string
	LogIndex         int32
	BlockHeight      int64
	BlockHash        string
	DepositID        string
	RedeemID         string
	OriginDepositID  string
	Payer            string
	Board            string
	Beneficiary      string
	ReserveSink      string
	SourceDeposit    string
	UsdcAmount       string
	WonAmount        string
	AssetAmount      string
	Rate             string
	Method           uint8
	Reason           uint8
	BySigners        bool
	Fast             bool
	ExpiresAt        int64
	PayBy            int64
	AnswerBy         int64
	QuoteExpiry      int64
	SourceChainID    uint64
	SourceBlockHash  string
	WonBlockHash     string
	SepoliaBlockHash string
	QuoteNumber      string
}

// SubjectID returns the primary identifier (depositId or redeemId) for deduplication indexing.
func (e ChargeExchangeEvent) SubjectID() string {
	if e.RedeemID != "" {
		return e.RedeemID
	}
	return e.DepositID
}

// ChargeContracts pins the contract addresses on one or both chains that a ChargeEventDecoder accepts.
// Zero addresses mean that contract is not enabled on this decoder instance.
type ChargeContracts struct {
	ChargeDeposit  common.Address
	WonPool        common.Address
	WonReturnVault common.Address
	WonRedeem      common.Address
}

// ChargeEventDecoder strictly decodes logs from ChargeDeposit, WonPool, WonReturnVault, and WonRedeem
// using the generated go-ethereum bindings and canonical ABI re-encoding checks.
type ChargeEventDecoder struct {
	chainID   uint64
	contracts ChargeContracts

	cdFilter *chargedeposit.ChargedepositFilterer
	wpFilter *wonpool.WonpoolFilterer
	vrFilter *wonreturnvault.WonreturnvaultFilterer
	wrFilter *wonredeem.WonredeemFilterer

	cdABI *abi.ABI
	wpABI *abi.ABI
	vrABI *abi.ABI
	wrABI *abi.ABI
}

func NewChargeEventDecoder(chainID uint64, contracts ChargeContracts) (*ChargeEventDecoder, error) {
	if chainID == 0 {
		return nil, errors.New("chainID must be positive")
	}
	cdABI, err := chargedeposit.ChargedepositMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	wpABI, err := wonpool.WonpoolMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	vrABI, err := wonreturnvault.WonreturnvaultMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	wrABI, err := wonredeem.WonredeemMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	cdFilter, err := chargedeposit.NewChargedepositFilterer(contracts.ChargeDeposit, nil)
	if err != nil {
		return nil, err
	}
	wpFilter, err := wonpool.NewWonpoolFilterer(contracts.WonPool, nil)
	if err != nil {
		return nil, err
	}
	vrFilter, err := wonreturnvault.NewWonreturnvaultFilterer(contracts.WonReturnVault, nil)
	if err != nil {
		return nil, err
	}
	wrFilter, err := wonredeem.NewWonredeemFilterer(contracts.WonRedeem, nil)
	if err != nil {
		return nil, err
	}
	return &ChargeEventDecoder{
		chainID:   chainID,
		contracts: contracts,
		cdFilter:  cdFilter,
		wpFilter:  wpFilter,
		vrFilter:  vrFilter,
		wrFilter:  wrFilter,
		cdABI:     cdABI,
		wpABI:     wpABI,
		vrABI:     vrABI,
		wrABI:     wrABI,
	}, nil
}

// Decode validates and decodes a single log from one of the configured exchange contracts.
func (d *ChargeEventDecoder) Decode(l types.Log) (ChargeExchangeEvent, error) {
	if l.Removed || len(l.Topics) == 0 || l.TxHash == (common.Hash{}) || l.BlockHash == (common.Hash{}) ||
		l.Index > math.MaxInt32 || l.BlockNumber > math.MaxInt64 {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	base := ChargeExchangeEvent{
		ChainID:     d.chainID,
		Contract:    lowerAddr(l.Address),
		TxHash:      lowerHash(l.TxHash),
		LogIndex:    int32(l.Index),
		BlockHeight: int64(l.BlockNumber),
		BlockHash:   lowerHash(l.BlockHash),
	}

	switch l.Topics[0] {
	case TopicChargeDeposited:
		return d.decodeChargeDeposited(base, l)
	case TopicChargeCompleted:
		return d.decodeChargeCompleted(base, l)
	case TopicChargeContested:
		return d.decodeChargeContested(base, l)
	case TopicChargeContestAnswered:
		return d.decodeChargeContestAnswered(base, l)
	case TopicChargeCompletionRejected:
		return d.decodeChargeCompletionRejected(base, l)
	case TopicChargeRefunded:
		return d.decodeChargeRefunded(base, l)
	case TopicChargeSpent:
		return d.decodeChargeSpent(base, l)
	case TopicWonPaid:
		return d.decodeWonPaid(base, l)
	case TopicRedeemInitiated:
		return d.decodeRedeemInitiated(base, l)
	case TopicRedeemCompleted:
		return d.decodeRedeemCompleted(base, l)
	case TopicRedeemRefunded:
		return d.decodeRedeemRefunded(base, l)
	case TopicUsdcRedeemed:
		return d.decodeUsdcRedeemed(base, l)
	default:
		return ChargeExchangeEvent{}, errUnknownExchangeLog
	}
}

func (d *ChargeEventDecoder) checkContract(actual, expected common.Address) error {
	if expected != (common.Address{}) && actual != expected {
		return fmt.Errorf("%w: unexpected contract %s", errInvalidExchangeLog, actual.Hex())
	}
	return nil
}

func verifyCanonicalData(ev abi.Event, data []byte) error {
	fields := ev.Inputs.NonIndexed()
	values, err := fields.Unpack(data)
	if err != nil {
		return err
	}
	packed, err := fields.PackValues(values)
	if err != nil || !bytes.Equal(packed, data) {
		return errors.New("noncanonical ABI encoding")
	}
	return nil
}

func (d *ChargeEventDecoder) decodeChargeDeposited(out ChargeExchangeEvent, l types.Log) (ChargeExchangeEvent, error) {
	if err := d.checkContract(l.Address, d.contracts.ChargeDeposit); err != nil {
		return ChargeExchangeEvent{}, err
	}
	if len(l.Topics) != 4 || !isTopicAddress(l.Topics[2]) || !isTopicAddress(l.Topics[3]) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	if err := verifyCanonicalData(d.cdABI.Events["Deposited"], l.Data); err != nil {
		return ChargeExchangeEvent{}, err
	}
	ev, err := d.cdFilter.ParseDeposited(l)
	if err != nil {
		return ChargeExchangeEvent{}, err
	}
	if ev.Id == ([32]byte{}) || ev.Payer == (common.Address{}) || ev.Board == (common.Address{}) ||
		!isPositiveUint256(ev.UsdcAmount) || !isPositiveUint256(ev.WonAmount) || !isPositiveUint256(ev.Rate) ||
		ev.ExpiresAt > math.MaxInt64 || ev.PayBy > math.MaxInt64 {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	out.Kind = KindChargeDeposited
	out.DepositID = lowerHash(common.Hash(ev.Id))
	out.Payer = lowerAddr(ev.Payer)
	out.Board = lowerAddr(ev.Board)
	out.UsdcAmount = ev.UsdcAmount.String()
	out.WonAmount = ev.WonAmount.String()
	out.Rate = ev.Rate.String()
	out.Method = ev.Method
	out.ExpiresAt = int64(ev.ExpiresAt)
	out.PayBy = int64(ev.PayBy)
	out.QuoteNumber = lowerHash(common.Hash(ev.Number))
	return out, nil
}

func (d *ChargeEventDecoder) decodeChargeCompleted(out ChargeExchangeEvent, l types.Log) (ChargeExchangeEvent, error) {
	if err := d.checkContract(l.Address, d.contracts.ChargeDeposit); err != nil {
		return ChargeExchangeEvent{}, err
	}
	if len(l.Topics) != 2 {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	if err := verifyCanonicalData(d.cdABI.Events["Completed"], l.Data); err != nil {
		return ChargeExchangeEvent{}, err
	}
	ev, err := d.cdFilter.ParseCompleted(l)
	if err != nil || ev.Id == ([32]byte{}) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	out.Kind = KindChargeCompleted
	out.DepositID = lowerHash(common.Hash(ev.Id))
	if ev.WonBlockHash != ([32]byte{}) {
		out.WonBlockHash = lowerHash(common.Hash(ev.WonBlockHash))
	}
	out.BySigners = ev.BySigners
	return out, nil
}

func (d *ChargeEventDecoder) decodeChargeContested(out ChargeExchangeEvent, l types.Log) (ChargeExchangeEvent, error) {
	if err := d.checkContract(l.Address, d.contracts.ChargeDeposit); err != nil {
		return ChargeExchangeEvent{}, err
	}
	if len(l.Topics) != 2 {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	if err := verifyCanonicalData(d.cdABI.Events["Contested"], l.Data); err != nil {
		return ChargeExchangeEvent{}, err
	}
	ev, err := d.cdFilter.ParseContested(l)
	if err != nil || ev.Id == ([32]byte{}) || ev.AnswerBy == 0 || ev.AnswerBy > math.MaxInt64 {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	out.Kind = KindChargeContested
	out.DepositID = lowerHash(common.Hash(ev.Id))
	out.AnswerBy = int64(ev.AnswerBy)
	return out, nil
}

func (d *ChargeEventDecoder) decodeChargeContestAnswered(out ChargeExchangeEvent, l types.Log) (ChargeExchangeEvent, error) {
	if err := d.checkContract(l.Address, d.contracts.ChargeDeposit); err != nil {
		return ChargeExchangeEvent{}, err
	}
	if len(l.Topics) != 2 || len(l.Data) != 0 {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	ev, err := d.cdFilter.ParseContestAnswered(l)
	if err != nil || ev.Id == ([32]byte{}) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	out.Kind = KindChargeContestAnswered
	out.DepositID = lowerHash(common.Hash(ev.Id))
	out.BySigners = true
	return out, nil
}

func (d *ChargeEventDecoder) decodeChargeCompletionRejected(out ChargeExchangeEvent, l types.Log) (ChargeExchangeEvent, error) {
	if err := d.checkContract(l.Address, d.contracts.ChargeDeposit); err != nil {
		return ChargeExchangeEvent{}, err
	}
	if len(l.Topics) != 2 || len(l.Data) != 0 {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	ev, err := d.cdFilter.ParseCompletionRejected(l)
	if err != nil || ev.Id == ([32]byte{}) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	out.Kind = KindChargeCompletionRejected
	out.DepositID = lowerHash(common.Hash(ev.Id))
	out.BySigners = true
	return out, nil
}

func (d *ChargeEventDecoder) decodeChargeRefunded(out ChargeExchangeEvent, l types.Log) (ChargeExchangeEvent, error) {
	if err := d.checkContract(l.Address, d.contracts.ChargeDeposit); err != nil {
		return ChargeExchangeEvent{}, err
	}
	if len(l.Topics) != 3 || !isTopicAddress(l.Topics[2]) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	if err := verifyCanonicalData(d.cdABI.Events["Refunded"], l.Data); err != nil {
		return ChargeExchangeEvent{}, err
	}
	ev, err := d.cdFilter.ParseRefunded(l)
	if err != nil || ev.Id == ([32]byte{}) || ev.Payer == (common.Address{}) || !isPositiveUint256(ev.Amount) || ev.Reason > 2 {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	out.Kind = KindChargeRefunded
	out.DepositID = lowerHash(common.Hash(ev.Id))
	out.Payer = lowerAddr(ev.Payer)
	out.UsdcAmount = ev.Amount.String()
	out.Reason = ev.Reason
	if ev.WonBlockHash != ([32]byte{}) {
		out.WonBlockHash = lowerHash(common.Hash(ev.WonBlockHash))
	}
	return out, nil
}

func (d *ChargeEventDecoder) decodeChargeSpent(out ChargeExchangeEvent, l types.Log) (ChargeExchangeEvent, error) {
	if err := d.checkContract(l.Address, d.contracts.ChargeDeposit); err != nil {
		return ChargeExchangeEvent{}, err
	}
	if len(l.Topics) != 3 || !isTopicAddress(l.Topics[2]) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	if err := verifyCanonicalData(d.cdABI.Events["Spent"], l.Data); err != nil {
		return ChargeExchangeEvent{}, err
	}
	ev, err := d.cdFilter.ParseSpent(l)
	if err != nil || ev.Id == ([32]byte{}) || ev.To == (common.Address{}) || !isPositiveUint256(ev.Amount) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	out.Kind = KindChargeSpent
	out.DepositID = lowerHash(common.Hash(ev.Id))
	out.Beneficiary = lowerAddr(ev.To)
	out.UsdcAmount = ev.Amount.String()
	return out, nil
}

func (d *ChargeEventDecoder) decodeWonPaid(out ChargeExchangeEvent, l types.Log) (ChargeExchangeEvent, error) {
	if err := d.checkContract(l.Address, d.contracts.WonPool); err != nil {
		return ChargeExchangeEvent{}, err
	}
	if len(l.Topics) != 4 || !isTopicAddress(l.Topics[2]) || !isTopicAddress(l.Topics[3]) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	if err := verifyCanonicalData(d.wpABI.Events["Paid"], l.Data); err != nil {
		return ChargeExchangeEvent{}, err
	}
	ev, err := d.wpFilter.ParsePaid(l)
	if err != nil || ev.Id == ([32]byte{}) || ev.Board == (common.Address{}) || ev.Payer == (common.Address{}) ||
		!isPositiveUint256(ev.WonAmount) || !isPositiveUint256(ev.AssetAmount) || !isPositiveUint256(ev.Rate) ||
		ev.SourceChainId == nil || !ev.SourceChainId.IsUint64() || ev.SourceChainId.Uint64() == 0 ||
		ev.SourceDeposit == (common.Address{}) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	out.Kind = KindWonPaid
	out.DepositID = lowerHash(common.Hash(ev.Id))
	out.Board = lowerAddr(ev.Board)
	out.Payer = lowerAddr(ev.Payer)
	out.WonAmount = ev.WonAmount.String()
	out.AssetAmount = ev.AssetAmount.String()
	out.Rate = ev.Rate.String()
	out.Fast = ev.Fast
	out.SourceChainID = ev.SourceChainId.Uint64()
	out.SourceDeposit = lowerAddr(ev.SourceDeposit)
	out.SourceBlockHash = lowerHash(common.Hash(ev.SourceBlockHash))
	return out, nil
}

func (d *ChargeEventDecoder) decodeRedeemInitiated(out ChargeExchangeEvent, l types.Log) (ChargeExchangeEvent, error) {
	if err := d.checkContract(l.Address, d.contracts.WonReturnVault); err != nil {
		return ChargeExchangeEvent{}, err
	}
	if len(l.Topics) != 4 || !isTopicAddress(l.Topics[3]) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	if err := verifyCanonicalData(d.vrABI.Events["RedeemInitiated"], l.Data); err != nil {
		return ChargeExchangeEvent{}, err
	}
	ev, err := d.vrFilter.ParseRedeemInitiated(l)
	if err != nil || ev.RedeemId == ([32]byte{}) || ev.Board == (common.Address{}) || ev.Beneficiary == (common.Address{}) ||
		!isPositiveUint256(ev.WonAmount) || !isPositiveUint256(ev.UsdcAmount) || !isPositiveUint256(ev.Rate) ||
		ev.QuoteExpiry == 0 || ev.QuoteExpiry > math.MaxInt64 {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	out.Kind = KindRedeemInitiated
	out.RedeemID = lowerHash(common.Hash(ev.RedeemId))
	if ev.OriginDepositId != ([32]byte{}) {
		out.OriginDepositID = lowerHash(common.Hash(ev.OriginDepositId))
	}
	out.Board = lowerAddr(ev.Board)
	out.Beneficiary = lowerAddr(ev.Beneficiary)
	out.WonAmount = ev.WonAmount.String()
	out.UsdcAmount = ev.UsdcAmount.String()
	out.Rate = ev.Rate.String()
	out.QuoteExpiry = int64(ev.QuoteExpiry)
	return out, nil
}

func (d *ChargeEventDecoder) decodeRedeemCompleted(out ChargeExchangeEvent, l types.Log) (ChargeExchangeEvent, error) {
	if err := d.checkContract(l.Address, d.contracts.WonReturnVault); err != nil {
		return ChargeExchangeEvent{}, err
	}
	if len(l.Topics) != 3 || !isTopicAddress(l.Topics[2]) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	if err := verifyCanonicalData(d.vrABI.Events["RedeemCompleted"], l.Data); err != nil {
		return ChargeExchangeEvent{}, err
	}
	ev, err := d.vrFilter.ParseRedeemCompleted(l)
	if err != nil || ev.RedeemId == ([32]byte{}) || ev.ReserveSink == (common.Address{}) ||
		!isPositiveUint256(ev.WonAmount) || !isPositiveUint256(ev.AssetAmount) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	out.Kind = KindRedeemCompleted
	out.RedeemID = lowerHash(common.Hash(ev.RedeemId))
	out.ReserveSink = lowerAddr(ev.ReserveSink)
	out.WonAmount = ev.WonAmount.String()
	out.AssetAmount = ev.AssetAmount.String()
	if ev.SepoliaBlockHash != ([32]byte{}) {
		out.SepoliaBlockHash = lowerHash(common.Hash(ev.SepoliaBlockHash))
	}
	return out, nil
}

func (d *ChargeEventDecoder) decodeRedeemRefunded(out ChargeExchangeEvent, l types.Log) (ChargeExchangeEvent, error) {
	if err := d.checkContract(l.Address, d.contracts.WonReturnVault); err != nil {
		return ChargeExchangeEvent{}, err
	}
	if len(l.Topics) != 3 || !isTopicAddress(l.Topics[2]) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	if err := verifyCanonicalData(d.vrABI.Events["RedeemRefunded"], l.Data); err != nil {
		return ChargeExchangeEvent{}, err
	}
	ev, err := d.vrFilter.ParseRedeemRefunded(l)
	if err != nil || ev.RedeemId == ([32]byte{}) || ev.Board == (common.Address{}) ||
		!isPositiveUint256(ev.WonAmount) || !isPositiveUint256(ev.AssetAmount) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	out.Kind = KindRedeemRefunded
	out.RedeemID = lowerHash(common.Hash(ev.RedeemId))
	out.Board = lowerAddr(ev.Board)
	out.WonAmount = ev.WonAmount.String()
	out.AssetAmount = ev.AssetAmount.String()
	return out, nil
}

func (d *ChargeEventDecoder) decodeUsdcRedeemed(out ChargeExchangeEvent, l types.Log) (ChargeExchangeEvent, error) {
	if err := d.checkContract(l.Address, d.contracts.WonRedeem); err != nil {
		return ChargeExchangeEvent{}, err
	}
	if len(l.Topics) != 4 || !isTopicAddress(l.Topics[3]) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	if err := verifyCanonicalData(d.wrABI.Events["Redeemed"], l.Data); err != nil {
		return ChargeExchangeEvent{}, err
	}
	ev, err := d.wrFilter.ParseRedeemed(l)
	if err != nil || ev.RedeemId == ([32]byte{}) || ev.Beneficiary == (common.Address{}) ||
		!isPositiveUint256(ev.WonAmount) || !isPositiveUint256(ev.UsdcAmount) || ev.SourceBlockHash == ([32]byte{}) {
		return ChargeExchangeEvent{}, errInvalidExchangeLog
	}
	out.Kind = KindUsdcRedeemed
	out.RedeemID = lowerHash(common.Hash(ev.RedeemId))
	if ev.OriginDepositId != ([32]byte{}) {
		out.OriginDepositID = lowerHash(common.Hash(ev.OriginDepositId))
	}
	out.Beneficiary = lowerAddr(ev.Beneficiary)
	out.WonAmount = ev.WonAmount.String()
	out.UsdcAmount = ev.UsdcAmount.String()
	out.SourceBlockHash = lowerHash(common.Hash(ev.SourceBlockHash))
	return out, nil
}

func isTopicAddress(topic common.Hash) bool {
	for _, b := range topic[:12] {
		if b != 0 {
			return false
		}
	}
	return true
}

func isPositiveUint256(v *big.Int) bool {
	return v != nil && v.Sign() > 0 && v.BitLen() <= 256
}

func lowerAddr(addr common.Address) string { return strings.ToLower(addr.Hex()) }
func lowerHash(h common.Hash) string       { return strings.ToLower(h.Hex()) }
