package chainview

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// slowChain serves a fake chain with a fixed delay per call and records peak concurrency.
type slowChain struct {
	fakeChain
	delay  time.Duration
	active atomic.Int32
	peak   atomic.Int32
}

func (c *slowChain) enter() func() {
	now := c.active.Add(1)
	for {
		peak := c.peak.Load()
		if now <= peak || c.peak.CompareAndSwap(peak, now) {
			break
		}
	}
	time.Sleep(c.delay)
	return func() { c.active.Add(-1) }
}

func (c *slowChain) Header(ctx context.Context, height int64) (Header, error) {
	defer c.enter()()
	return c.fakeChain.Header(ctx, height)
}

func (c *slowChain) Block(ctx context.Context, header Header) (Block, error) {
	defer c.enter()()
	return c.fakeChain.Block(ctx, header)
}

func linearChain(n int64) map[int64]Block {
	blocks := make(map[int64]Block, n)
	for height := int64(1); height <= n; height++ {
		blocks[height] = sampleBlock(height, byte(height), byte(height-1))
	}
	return blocks
}

func TestFetchRangeReturnsBlocksInHeightOrder(t *testing.T) {
	const count = 3 * fetchWorkers
	source := &slowChain{fakeChain: fakeChain{blocks: linearChain(count)}, delay: 5 * time.Millisecond}
	blocks, err := fetchRange(context.Background(), source, 1, count)
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != count {
		t.Fatalf("got %d blocks, want %d", len(blocks), count)
	}
	for i, block := range blocks {
		if block.Height != int64(i+1) {
			t.Fatalf("block %d has height %d", i, block.Height)
		}
	}
	if peak := source.peak.Load(); peak < 2 || peak > fetchWorkers {
		t.Fatalf("peak concurrency %d, want 2..%d", peak, fetchWorkers)
	}
}

func TestFetchRangeFailsWhenAnyBlockFails(t *testing.T) {
	cases := []struct {
		name   string
		source Source
		to     int64
	}{
		{"missing receipts", &fakeChain{blocks: linearChain(40), fault: 37}, 40},
		{"missing header", &fakeChain{blocks: map[int64]Block{1: sampleBlock(1, 1, 0), 3: sampleBlock(3, 3, 2)}}, 3},
		{"wrong height", &fakeChain{blocks: map[int64]Block{1: sampleBlock(1, 1, 0), 2: sampleBlock(7, 2, 1)}}, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := fetchRange(context.Background(), tc.source, 1, tc.to); err == nil {
				t.Fatal("accepted a range with an unavailable or mismatched block")
			}
		})
	}
}

func TestFetchRangeRejectsBlockThatContradictsHeader(t *testing.T) {
	source := &mismatchChain{fakeChain: fakeChain{blocks: linearChain(4)}}
	if _, err := fetchRange(context.Background(), source, 1, 4); err == nil {
		t.Fatal("accepted a block whose header differs from the requested header")
	}
}

type mismatchChain struct{ fakeChain }

func (c *mismatchChain) Block(ctx context.Context, header Header) (Block, error) {
	if header.Height == 3 {
		return sampleBlock(3, 99, 2), nil
	}
	return c.fakeChain.Block(ctx, header)
}

func TestFetchRangeStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	source := &cancelAwareChain{fakeChain: fakeChain{blocks: linearChain(8)}}
	if _, err := fetchRange(ctx, source, 1, 8); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context.Canceled", err)
	}
}

type cancelAwareChain struct{ fakeChain }

func (c *cancelAwareChain) Header(ctx context.Context, height int64) (Header, error) {
	if err := ctx.Err(); err != nil {
		return Header{}, err
	}
	return c.fakeChain.Header(ctx, height)
}
