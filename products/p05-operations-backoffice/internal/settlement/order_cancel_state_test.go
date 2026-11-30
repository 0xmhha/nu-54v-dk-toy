package settlement

import (
	"context"
	"testing"
	"time"

	escrowabi "github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/orderescrow"
	v2 "github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/settlementv2"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/orderescrow"
	"github.com/ethereum/go-ethereum/common"
)

// stateChain answers one order state, as the contract would.
type stateChain struct {
	Chain
	state uint8
}

func (c stateChain) orderState(context.Context, common.Address, [32]byte, [32]byte) (uint8, error) {
	return c.state, nil
}

// A store cancel names the order's current state, so the contract refuses it once the order has moved on; a stored
// cancel is accepted for the state it was signed in and no other order's.
func TestStoreCancelNamesTheOrderState(t *testing.T) {
	signer := fixtureSigner(101)
	target := Target{Contract: common.HexToAddress("0xe5c0"), ABI: EscrowABIHash}
	quote := Quote{Args: v2.PaymentTypesV2MerchantQuote{MerchantId: common.Hash{31: 7}, OrderId: common.Hash{31: 5}}}
	contract, err := escrowabi.OrderescrowMetaData.GetAbi()
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []uint8{orderescrow.StateLocked, orderescrow.StateDelivered, orderescrow.StateDisputed} {
		job := work{id: "job", branch: "shop", action: &escrowAction{kind: "cancel", quotes: []Quote{quote}}}
		w := &Worker{Chain: stateChain{state: state}, MerchantSigner: signer,
			MerchantSigners: map[string]common.Address{"shop": signer.Address()}, Now: time.Now}
		call, err := w.actionCall(context.Background(), job, target, time.Unix(1_800_000_000, 0))
		if err != nil {
			t.Fatal(err)
		}
		want, err := orderescrow.StoreActionDigest(orderescrow.Cancel, target.Contract, quote.Args.MerchantId, quote.Args.OrderId, state)
		if err != nil {
			t.Fatal(err)
		}
		stored, err := contract.Methods["cancel"].Inputs.Unpack(call.data[4:])
		if err != nil || !orderescrow.SignedBy(want, stored[2].([]byte), signer.Address()) {
			t.Fatalf("state %d: the cancel is not signed for it (%v)", state, err)
		}
		// A worker that later finds the stored bytes accepts them whatever the order's state is now.
		fresh := work{id: "job", branch: "shop", action: &escrowAction{kind: "cancel", quotes: []Quote{quote}}}
		if err := w.validateAction(fresh, target, call.data); err != nil {
			t.Fatalf("state %d: stored cancel refused: %v", state, err)
		}
		other := Quote{Args: v2.PaymentTypesV2MerchantQuote{MerchantId: common.Hash{31: 7}, OrderId: common.Hash{31: 6}}}
		if w.validateAction(work{id: "job", branch: "shop", action: &escrowAction{kind: "cancel", quotes: []Quote{other}}},
			target, call.data) == nil {
			t.Fatalf("state %d: a cancel for another order accepted", state)
		}
	}
	// Without a chain that reads the order, a disputed record names Disputed and anything else Locked.
	resolve := int64(1)
	w := &Worker{}
	if state, _ := w.cancelState(context.Background(), work{action: &escrowAction{quotes: []Quote{quote}, resolveBy: &resolve}}, target); state != orderescrow.StateDisputed {
		t.Fatalf("disputed record: %d", state)
	}
	if state, _ := w.cancelState(context.Background(), work{action: &escrowAction{quotes: []Quote{quote}}}, target); state != orderescrow.StateLocked {
		t.Fatalf("plain record: %d", state)
	}
	// A closed order (paid or refunded) is signed as Locked; the contract refuses the call on its state anyway.
	w = &Worker{Chain: stateChain{state: 4}}
	if state, _ := w.cancelState(context.Background(), work{action: &escrowAction{quotes: []Quote{quote}}}, target); state != orderescrow.StateLocked {
		t.Fatalf("closed order: %d", state)
	}
}
