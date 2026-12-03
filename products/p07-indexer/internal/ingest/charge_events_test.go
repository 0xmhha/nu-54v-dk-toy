package ingest

import (
	"math/big"
	"strings"
	"testing"

	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/chargedeposit"
	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/wonpool"
	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/wonredeem"
	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/wonreturnvault"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func packEventLog(t *testing.T, contractABI *abi.ABI, addr common.Address, eventName string, indexed []common.Hash, values ...any) types.Log {
	t.Helper()
	ev, ok := contractABI.Events[eventName]
	if !ok {
		t.Fatalf("event %s not found in ABI", eventName)
	}
	data, err := ev.Inputs.NonIndexed().Pack(values...)
	if err != nil {
		t.Fatalf("pack %s: %v", eventName, err)
	}
	return types.Log{
		Address:     addr,
		Topics:      append([]common.Hash{ev.ID}, indexed...),
		Data:        data,
		BlockNumber: 12345,
		TxHash:      common.HexToHash("0x1111111111111111111111111111111111111111111111111111111111111111"),
		BlockHash:   common.HexToHash("0x2222222222222222222222222222222222222222222222222222222222222222"),
		Index:       3,
	}
}

func TestChargeExchangeTopicSignaturesMatchCompiledSolidityABIs(t *testing.T) {
	cdABI, err := chargedeposit.ChargedepositMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	wpABI, err := wonpool.WonpoolMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	vrABI, err := wonreturnvault.WonreturnvaultMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	wrABI, err := wonredeem.WonredeemMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}

	checks := []struct {
		name string
		got  common.Hash
		want common.Hash
	}{
		{"ChargeDeposit.Deposited", TopicChargeDeposited, cdABI.Events["Deposited"].ID},
		{"ChargeDeposit.Completed", TopicChargeCompleted, cdABI.Events["Completed"].ID},
		{"ChargeDeposit.Contested", TopicChargeContested, cdABI.Events["Contested"].ID},
		{"ChargeDeposit.ContestAnswered", TopicChargeContestAnswered, cdABI.Events["ContestAnswered"].ID},
		{"ChargeDeposit.CompletionRejected", TopicChargeCompletionRejected, cdABI.Events["CompletionRejected"].ID},
		{"ChargeDeposit.Refunded", TopicChargeRefunded, cdABI.Events["Refunded"].ID},
		{"ChargeDeposit.Spent", TopicChargeSpent, cdABI.Events["Spent"].ID},
		{"WonPool.Paid", TopicWonPaid, wpABI.Events["Paid"].ID},
		{"WonReturnVault.RedeemInitiated", TopicRedeemInitiated, vrABI.Events["RedeemInitiated"].ID},
		{"WonReturnVault.RedeemCompleted", TopicRedeemCompleted, vrABI.Events["RedeemCompleted"].ID},
		{"WonReturnVault.RedeemRefunded", TopicRedeemRefunded, vrABI.Events["RedeemRefunded"].ID},
		{"WonRedeem.Redeemed", TopicUsdcRedeemed, wrABI.Events["Redeemed"].ID},
	}
	for _, tc := range checks {
		if tc.got != tc.want {
			t.Fatalf("%s topic mismatch: got %s want %s", tc.name, tc.got.Hex(), tc.want.Hex())
		}
	}
}

func TestChargeEventDecoderDecodesAllTenEventsAndRejectsMalformed(t *testing.T) {
	cdABI, _ := chargedeposit.ChargedepositMetaData.GetAbi()
	wpABI, _ := wonpool.WonpoolMetaData.GetAbi()
	vrABI, _ := wonreturnvault.WonreturnvaultMetaData.GetAbi()
	wrABI, _ := wonredeem.WonredeemMetaData.GetAbi()

	contracts := ChargeContracts{
		ChargeDeposit:  common.HexToAddress("0x5987011531B99084b1ff099Be55fC53833bF704b"),
		WonPool:        common.HexToAddress("0xfEe0cc1e688F06707810915FC7F946375F5bB0F9"),
		WonReturnVault: common.HexToAddress("0x3403D6C0651013ccFB384b221CbC8DBcABD5cd94"),
		WonRedeem:      common.HexToAddress("0x82E8392CE1416cB4a06B0834e42F30ba17fc36c8"),
	}
	sepDec, err := NewChargeEventDecoder(11155111, contracts)
	if err != nil {
		t.Fatal(err)
	}
	stbDec, err := NewChargeEventDecoder(8283, contracts)
	if err != nil {
		t.Fatal(err)
	}

	depositID := common.HexToHash("0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	redeemID := common.HexToHash("0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	wonBlock := common.HexToHash("0xcccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc")
	sepBlock := common.HexToHash("0xdddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd")
	quoteNum := common.HexToHash("0x0000000000000000000000000000000000000000000000000000000000000042")

	payer := common.HexToAddress("0x1000000000000000000000000000000000000001")
	board := common.HexToAddress("0x2000000000000000000000000000000000000002")
	sink := common.HexToAddress("0x3000000000000000000000000000000000000003")

	// 1. ChargeDeposit.Deposited
	depLog := packEventLog(t, cdABI, contracts.ChargeDeposit, "Deposited",
		[]common.Hash{depositID, common.BytesToHash(payer.Bytes()), common.BytesToHash(board.Bytes())},
		big.NewInt(200_000_000), big.NewInt(28_000_000), big.NewInt(140_000), uint8(1), uint64(1800000600), uint64(1800007800), [32]byte(quoteNum))
	ev, err := sepDec.Decode(depLog)
	if err != nil {
		t.Fatalf("Deposited decode: %v", err)
	}
	if ev.Kind != KindChargeDeposited || ev.DepositID != strings.ToLower(depositID.Hex()) ||
		ev.Payer != strings.ToLower(payer.Hex()) || ev.Board != strings.ToLower(board.Hex()) ||
		ev.UsdcAmount != "200000000" || ev.WonAmount != "28000000" || ev.Rate != "140000" || ev.Method != 1 {
		t.Fatalf("unexpected Deposited event: %+v", ev)
	}

	// 2. ChargeDeposit.Completed
	compLog := packEventLog(t, cdABI, contracts.ChargeDeposit, "Completed", []common.Hash{depositID}, [32]byte(wonBlock), false)
	ev, err = sepDec.Decode(compLog)
	if err != nil || ev.Kind != KindChargeCompleted || ev.WonBlockHash != strings.ToLower(wonBlock.Hex()) || ev.BySigners {
		t.Fatalf("unexpected Completed event: %+v err=%v", ev, err)
	}

	// 3. ChargeDeposit.Contested
	contLog := packEventLog(t, cdABI, contracts.ChargeDeposit, "Contested", []common.Hash{depositID}, uint64(1801209600))
	ev, err = sepDec.Decode(contLog)
	if err != nil || ev.Kind != KindChargeContested || ev.AnswerBy != 1801209600 {
		t.Fatalf("unexpected Contested event: %+v err=%v", ev, err)
	}

	// 4. ChargeDeposit.Refunded
	refLog := packEventLog(t, cdABI, contracts.ChargeDeposit, "Refunded",
		[]common.Hash{depositID, common.BytesToHash(payer.Bytes())},
		big.NewInt(200_000_000), uint8(0), [32]byte(wonBlock))
	ev, err = sepDec.Decode(refLog)
	if err != nil || ev.Kind != KindChargeRefunded || ev.UsdcAmount != "200000000" || ev.Reason != 0 {
		t.Fatalf("unexpected Refunded event: %+v err=%v", ev, err)
	}

	// 5. ChargeDeposit.Spent
	spentLog := packEventLog(t, cdABI, contracts.ChargeDeposit, "Spent",
		[]common.Hash{depositID, common.BytesToHash(payer.Bytes())}, big.NewInt(150_000_000))
	ev, err = sepDec.Decode(spentLog)
	if err != nil || ev.Kind != KindChargeSpent || ev.Beneficiary != strings.ToLower(payer.Hex()) || ev.UsdcAmount != "150000000" {
		t.Fatalf("unexpected Spent event: %+v err=%v", ev, err)
	}

	// 6. WonPool.Paid
	paidLog := packEventLog(t, wpABI, contracts.WonPool, "Paid",
		[]common.Hash{depositID, common.BytesToHash(board.Bytes()), common.BytesToHash(payer.Bytes())},
		big.NewInt(28_000_000), big.NewInt(28_000_000), big.NewInt(140_000), false,
		big.NewInt(11155111), contracts.ChargeDeposit, [32]byte(sepBlock))
	ev, err = stbDec.Decode(paidLog)
	if err != nil || ev.Kind != KindWonPaid || ev.WonAmount != "28000000" || ev.AssetAmount != "28000000" ||
		ev.SourceChainID != 11155111 || ev.SourceBlockHash != strings.ToLower(sepBlock.Hex()) {
		t.Fatalf("unexpected Paid event: %+v err=%v", ev, err)
	}

	// 7. WonReturnVault.RedeemInitiated
	initLog := packEventLog(t, vrABI, contracts.WonReturnVault, "RedeemInitiated",
		[]common.Hash{redeemID, depositID, common.BytesToHash(board.Bytes())},
		payer, big.NewInt(21_000_000), big.NewInt(150_000_000), big.NewInt(140_000), uint64(1800009000))
	ev, err = stbDec.Decode(initLog)
	if err != nil || ev.Kind != KindRedeemInitiated || ev.RedeemID != strings.ToLower(redeemID.Hex()) ||
		ev.OriginDepositID != strings.ToLower(depositID.Hex()) || ev.Beneficiary != strings.ToLower(payer.Hex()) ||
		ev.WonAmount != "21000000" || ev.UsdcAmount != "150000000" || ev.Rate != "140000" || ev.QuoteExpiry != 1800009000 {
		t.Fatalf("unexpected RedeemInitiated event: %+v err=%v", ev, err)
	}

	// 8. WonReturnVault.RedeemCompleted
	rCompLog := packEventLog(t, vrABI, contracts.WonReturnVault, "RedeemCompleted",
		[]common.Hash{redeemID, common.BytesToHash(sink.Bytes())},
		big.NewInt(21_000_000), big.NewInt(21_000_000), [32]byte(sepBlock))
	ev, err = stbDec.Decode(rCompLog)
	if err != nil || ev.Kind != KindRedeemCompleted || ev.ReserveSink != strings.ToLower(sink.Hex()) ||
		ev.AssetAmount != "21000000" || ev.SepoliaBlockHash != strings.ToLower(sepBlock.Hex()) {
		t.Fatalf("unexpected RedeemCompleted event: %+v err=%v", ev, err)
	}

	// 9. WonReturnVault.RedeemRefunded
	rRefLog := packEventLog(t, vrABI, contracts.WonReturnVault, "RedeemRefunded",
		[]common.Hash{redeemID, common.BytesToHash(board.Bytes())},
		big.NewInt(21_000_000), big.NewInt(21_000_000))
	ev, err = stbDec.Decode(rRefLog)
	if err != nil || ev.Kind != KindRedeemRefunded || ev.Board != strings.ToLower(board.Hex()) || ev.AssetAmount != "21000000" {
		t.Fatalf("unexpected RedeemRefunded event: %+v err=%v", ev, err)
	}

	// 10. WonRedeem.Redeemed
	redLog := packEventLog(t, wrABI, contracts.WonRedeem, "Redeemed",
		[]common.Hash{redeemID, depositID, common.BytesToHash(payer.Bytes())},
		big.NewInt(21_000_000), big.NewInt(150_000_000), [32]byte(wonBlock))
	ev, err = sepDec.Decode(redLog)
	if err != nil || ev.Kind != KindUsdcRedeemed || ev.RedeemID != strings.ToLower(redeemID.Hex()) ||
		ev.OriginDepositID != strings.ToLower(depositID.Hex()) || ev.Beneficiary != strings.ToLower(payer.Hex()) ||
		ev.UsdcAmount != "150000000" || ev.SourceBlockHash != strings.ToLower(wonBlock.Hex()) {
		t.Fatalf("unexpected Redeemed event: %+v err=%v", ev, err)
	}

	// Negative / attack checks
	badContract := depLog
	badContract.Address = common.HexToAddress("0xdeadbeef")
	if _, err := sepDec.Decode(badContract); err == nil {
		t.Fatal("accepted log from wrong contract")
	}

	removedLog := depLog
	removedLog.Removed = true
	if _, err := sepDec.Decode(removedLog); err == nil {
		t.Fatal("accepted removed log")
	}

	dirtyAddrTopic := depLog
	dirtyAddrTopic.Topics = append([]common.Hash(nil), depLog.Topics...)
	dirtyAddrTopic.Topics[2][0] = 0xff
	if _, err := sepDec.Decode(dirtyAddrTopic); err == nil {
		t.Fatal("accepted noncanonical indexed address topic")
	}

	trailingBytes := redLog
	trailingBytes.Data = append(append([]byte(nil), redLog.Data...), 0x00)
	if _, err := sepDec.Decode(trailingBytes); err == nil {
		t.Fatal("accepted noncanonical trailing ABI bytes")
	}

	unknownTopic := redLog
	unknownTopic.Topics = []common.Hash{common.HexToHash("0x9999")}
	if _, err := sepDec.Decode(unknownTopic); err == nil {
		t.Fatal("accepted unknown event topic")
	}
}

func TestChargeEventDecoderContestResolutionEvents(t *testing.T) {
	cdABI, err := chargedeposit.ChargedepositMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	contracts := ChargeContracts{
		ChargeDeposit: common.HexToAddress("0x5987011531B99084b1ff099Be55fC53833bF704b"),
	}
	sepDec, err := NewChargeEventDecoder(11155111, contracts)
	if err != nil {
		t.Fatal(err)
	}
	depositID := common.HexToHash("0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")

	// 1. ContestAnswered
	ansLog := packEventLog(t, cdABI, contracts.ChargeDeposit, "ContestAnswered", []common.Hash{depositID})
	ev, err := sepDec.Decode(ansLog)
	if err != nil || ev.Kind != KindChargeContestAnswered || ev.DepositID != strings.ToLower(depositID.Hex()) ||
		ev.SubjectID() != strings.ToLower(depositID.Hex()) || !ev.BySigners {
		t.Fatalf("unexpected ContestAnswered event: %+v err=%v", ev, err)
	}

	// 2. CompletionRejected
	rejLog := packEventLog(t, cdABI, contracts.ChargeDeposit, "CompletionRejected", []common.Hash{depositID})
	ev, err = sepDec.Decode(rejLog)
	if err != nil || ev.Kind != KindChargeCompletionRejected || ev.DepositID != strings.ToLower(depositID.Hex()) ||
		ev.SubjectID() != strings.ToLower(depositID.Hex()) || !ev.BySigners {
		t.Fatalf("unexpected CompletionRejected event: %+v err=%v", ev, err)
	}

	// Negative checks for both events: trailing data, zero depositId, wrong contract, wrong topic count.
	for _, base := range []types.Log{ansLog, rejLog} {
		withData := base
		withData.Data = []byte{0x00}
		if _, err := sepDec.Decode(withData); err == nil {
			t.Fatalf("accepted non-empty data for %s", base.Topics[0].Hex())
		}

		zeroID := base
		zeroID.Topics = []common.Hash{base.Topics[0], {}}
		if _, err := sepDec.Decode(zeroID); err == nil {
			t.Fatalf("accepted zero depositId for %s", base.Topics[0].Hex())
		}

		wrongContract := base
		wrongContract.Address = common.HexToAddress("0xdeadbeef")
		if _, err := sepDec.Decode(wrongContract); err == nil {
			t.Fatalf("accepted wrong contract for %s", base.Topics[0].Hex())
		}

		extraTopic := base
		extraTopic.Topics = append(append([]common.Hash(nil), base.Topics...), depositID)
		if _, err := sepDec.Decode(extraTopic); err == nil {
			t.Fatalf("accepted extra topic for %s", base.Topics[0].Hex())
		}
	}
}
