package chainview

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// A payout the token refused is recorded as its own fact, naming the account and the amount, so the operations
// server does not take the order's released or cancelled fact for money that arrived.
func TestDecodeCreditedPayout(t *testing.T) {
	profile := orderProfile()
	decoder, err := NewDecoder(profile)
	if err != nil {
		t.Fatal(err)
	}
	ids := []common.Hash{orderMerchant, {31: 21}}
	amount := big.NewInt(6_500_000)
	credited := orderLog(t, profile, "OrderCredited", ids, orderBeneficiary, amount)
	if !decoder.matchesOrder(credited) {
		t.Fatal("credited payout not recognised as an order fact")
	}
	event, err := decoder.Decode(credited, types.ReceiptStatusSuccessful)
	if err != nil {
		t.Fatal(err)
	}
	if event.Kind != "credited" || event.Recipient != lower(orderBeneficiary) || event.Amount != "6500000" ||
		event.Asset != lower(profile.Asset) || event.Reason != nil || event.Payer != "" {
		t.Fatalf("credited fact: %+v", event)
	}
	for name, bad := range map[string]types.Log{
		"zero account": orderLog(t, profile, "OrderCredited", ids, common.Address{}, amount),
		"zero amount":  orderLog(t, profile, "OrderCredited", ids, orderBeneficiary, big.NewInt(0)),
		"zero order":   orderLog(t, profile, "OrderCredited", []common.Hash{orderMerchant, {}}, orderBeneficiary, amount),
	} {
		if _, err := decoder.Decode(bad, types.ReceiptStatusSuccessful); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// A withdrawal of credited money is not an order fact.
	withdrawn := orderLog(t, profile, "ClaimableWithdrawn", []common.Hash{common.BytesToHash(orderBeneficiary[:]),
		common.BytesToHash(orderPayer[:])}, amount)
	if decoder.matchesOrder(withdrawn) {
		t.Fatal("a withdrawal was taken for an order fact")
	}
}
