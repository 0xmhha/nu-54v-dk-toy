package chainview

import (
	"context"
	"os"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A failed fetch past the first window commits the checked blocks before it, and a later poll
// continues from there; a forked block inside a window still rejects the whole poll.
func TestPostgresPollCommitsCheckedWindows(t *testing.T) {
	url := os.Getenv("P07_CHAINVIEW_TEST_URL")
	if url == "" {
		t.Skip("P07_CHAINVIEW_TEST_URL not set")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	repository := &Repository{db: db}
	generationID := "c1d2e3f4-0000-4000-8000-0000000000a2"
	profile := Profile{StreamID: "c1d2e3f4-0000-4000-8000-0000000000a1", GenerationID: generationID, Version: 2,
		ChainID: 8283, Contract: common.HexToAddress("0xcafe01"), Asset: common.HexToAddress("0xbeef01"), ABIHash: v2ABIHash,
		Manifest:    "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210",
		StartHeight: 1, StartHash: common.Hash{31: 1}, CodeHash: common.Hash{31: 98}}
	if err := repository.Register(ctx, profile); err != nil {
		t.Fatal(err)
	}
	const tip = fetchWindow + 8
	blocks := map[int64]Block{}
	for height := int64(1); height <= tip; height++ {
		blocks[height] = sampleBlock(height, byte(height), byte(height-1))
	}
	stored := func() int {
		var count int
		if err := db.QueryRow(ctx, "SELECT count(*) FROM chainview.block WHERE generation_id=$1", generationID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}

	forked := sampleBlock(5, 5, 77)
	source := &fakeChain{blocks: blocks, final: 1}
	source.blocks[5] = forked
	reader := Reader{Profile: profile, Source: source, DB: repository}
	if err := reader.Poll(ctx); err == nil {
		t.Fatal("accepted a window whose parent links break")
	}
	if got := stored(); got != 0 {
		t.Fatalf("stored %d blocks from a broken window", got)
	}

	source.blocks[5] = sampleBlock(5, 5, 4)
	source.fault = fetchWindow + 3
	if err := reader.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if got := stored(); got != fetchWindow {
		t.Fatalf("stored %d blocks, want the first window of %d", got, fetchWindow)
	}

	source.fault = 0
	if err := reader.Poll(ctx); err != nil {
		t.Fatal(err)
	}
	if got := stored(); got != tip {
		t.Fatalf("stored %d blocks after recovery, want %d", got, tip)
	}
}
