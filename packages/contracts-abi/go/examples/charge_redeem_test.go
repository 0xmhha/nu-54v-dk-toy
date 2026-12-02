package examples

import (
	"testing"

	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/chargedeposit"
	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/fixedrateprovider"
	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/wonpool"
	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/wonredeem"
	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/wonreturnvault"
)

func TestChargeAndRedeemBindingsExposeExpectedEventsAndMethods(t *testing.T) {
	cdABI, err := chargedeposit.ChargedepositMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range []string{"Deposited", "Completed", "Contested", "Refunded", "Spent", "SpenderChanged"} {
		if _, ok := cdABI.Events[ev]; !ok {
			t.Fatalf("ChargeDeposit missing event %s", ev)
		}
	}
	for _, fn := range []string{"depositWithAuthorization", "complete", "spend", "setSpender"} {
		if _, ok := cdABI.Methods[fn]; !ok {
			t.Fatalf("ChargeDeposit missing method %s", fn)
		}
	}

	wpABI, err := wonpool.WonpoolMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := wpABI.Events["Paid"]; !ok {
		t.Fatal("WonPool missing Paid event")
	}
	if _, ok := wpABI.Methods["pay"]; !ok {
		t.Fatal("WonPool missing pay method")
	}

	frpABI, err := fixedrateprovider.FixedrateproviderMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range []string{"latestRate", "wonFor", "usdcFor"} {
		if _, ok := frpABI.Methods[fn]; !ok {
			t.Fatalf("FixedRateProvider missing method %s", fn)
		}
	}

	vaultABI, err := wonreturnvault.WonreturnvaultMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range []string{"RedeemInitiated", "RedeemCompleted", "RedeemRefunded"} {
		if _, ok := vaultABI.Events[ev]; !ok {
			t.Fatalf("WonReturnVault missing event %s", ev)
		}
	}
	for _, fn := range []string{
		"initiateRedeemWithAuthorization",
		"initiateRedeemWithReceiveAuthorization",
		"initiateRedeem",
		"completeRedeem",
		"refundRedeemBySigners",
	} {
		if _, ok := vaultABI.Methods[fn]; !ok {
			t.Fatalf("WonReturnVault missing method %s", fn)
		}
	}

	redeemABI, err := wonredeem.WonredeemMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range []string{"Redeemed", "RedeemSplitSpent"} {
		if _, ok := redeemABI.Events[ev]; !ok {
			t.Fatalf("WonRedeem missing event %s", ev)
		}
	}
	for _, fn := range []string{"redeem", "redeemFromMultipleDeposits", "redeemIdOf", "attestationDigest"} {
		if _, ok := redeemABI.Methods[fn]; !ok {
			t.Fatalf("WonRedeem missing method %s", fn)
		}
	}
}
