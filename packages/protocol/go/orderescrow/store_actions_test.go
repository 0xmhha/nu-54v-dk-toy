package orderescrow

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

// The store's signatures name the order state; the contract writes the same file (OrderStoreActionVector.t.sol).
func TestStoreActionsMatchContract(t *testing.T) {
	v := vectors(t, "order-store-actions.vectors")
	escrow, merchant, order := common.HexToAddress("0x1002"), common.HexToHash("0x7"), common.HexToHash("0x5")
	cases := []struct {
		action Action
		name   string
		state  uint8
	}{{Delivered, "delivered", StateLocked}, {Cancel, "cancel", StateLocked}, {Cancel, "cancel", StateDelivered},
		{Cancel, "cancel", StateDisputed}}
	for _, c := range cases {
		digest, err := StoreActionDigest(c.action, escrow, merchant, order, c.state)
		key := fmt.Sprintf("%s-%d", c.name, c.state)
		if err != nil || !bytes.Equal(digest[:], v[key]) {
			t.Errorf("%s: %x %v", key, digest, err)
		}
	}
	// A Locked-state action is the same digest the earlier helper gives.
	locked, err := ActionDigest(Cancel, escrow, merchant, order, 0)
	if err != nil || !bytes.Equal(locked[:], v["cancel-1"]) {
		t.Errorf("ActionDigest(Cancel) is not the Locked state: %x %v", locked, err)
	}
	for _, bad := range []struct {
		action Action
		state  uint8
	}{{Delivered, StateDelivered}, {Delivered, StateDisputed}, {Cancel, 0}, {Cancel, 4}, {Cancel, 5}, {Receipt, StateLocked}} {
		if _, err := StoreActionDigest(bad.action, escrow, merchant, order, bad.state); err == nil {
			t.Errorf("%s in state %d accepted", bad.action, bad.state)
		}
	}
	if _, err := StoreActionDigest(Cancel, common.Address{}, merchant, order, StateLocked); err == nil {
		t.Error("no escrow accepted")
	}
}
