package chainview

import (
	"context"
	"errors"

	"golang.org/x/sync/errgroup"
)

// fetchWorkers bounds the RPC calls one poll keeps in flight. Each block costs a header, a
// block and a receipts call, and catching up block by block left most of the poll deadline
// waiting on round trips.
const fetchWorkers = 16

// fetchWindow is how many blocks a poll fetches before checking them, so a crowded block or a
// failed fetch stops the poll without having asked for the rest of the batch.
const fetchWindow = 2 * fetchWorkers

// fetchRange reads the blocks from..to (inclusive) concurrently and returns them in height
// order. It checks each block against its own header only; the caller still verifies the
// parent links in order, so fetching out of order cannot admit a block from another branch.
func fetchRange(ctx context.Context, source Source, from, to int64) ([]Block, error) {
	if to < from {
		return nil, nil
	}
	blocks := make([]Block, to-from+1)
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(fetchWorkers)
	for i := range blocks {
		height := from + int64(i)
		group.Go(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			head, err := source.Header(ctx, height)
			if err != nil {
				return err
			}
			if head.Height != height {
				return errors.New("RPC returned a header for another height")
			}
			block, err := source.Block(ctx, head)
			if err != nil {
				return err
			}
			if block.Header != head {
				return errors.New("receipt block does not match its requested header")
			}
			blocks[i] = block
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	return blocks, nil
}
