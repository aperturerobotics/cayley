package kv

import (
	"context"

	"github.com/aperturerobotics/cayley/quad"
)

// QuadFilterIterator streams the full quads matching one quad filter.
type QuadFilterIterator interface {
	// IterateFilteredQuads calls cb with each quad matching filter until cb
	// returns false or an error.
	IterateFilteredQuads(ctx context.Context, filter quad.Quad, cb func(quad.Quad) (bool, error)) error
}

// IterateFilteredQuads calls cb with each quad matching filter, in the order
// and with the reads of CollectFilteredQuadsBatch for that one filter, until
// cb returns false or an error. A nil value in a direction matches any value.
//
// It reads each nextBatch of primitives and their values in one batch, as
// the collector does, but holds only that batch of quads rather than every
// match, so a filter with many matches costs one batch of memory. An
// unindexed filter with a value also holds its posted IDs. cb runs inside
// one read transaction while the scan stays open on it, so it must not write
// the store.
func (qs *QuadStore) IterateFilteredQuads(ctx context.Context, filter quad.Quad, cb func(quad.Quad) (bool, error)) error {
	// Open one read transaction for the whole iteration.
	tx, err := qs.db.Tx(ctx, false)
	if err != nil {
		return err
	}
	defer tx.Close()

	// Resolve the filter's values. A value the store lacks matches nothing.
	resolved, err := qs.resolveQuadBatchFilters(ctx, tx, []quad.Quad{filter})
	if err != nil {
		return err
	}
	f := resolved[0]
	if !f.valid {
		return nil
	}

	// Hand each quad to cb until it declines.
	sink := quadSink{
		wants: func(int) bool { return true },
		put: func(_ int, q quad.Quad) (bool, error) {
			more, err := cb(q)
			return !more, err
		},
	}

	// Scan the filter's index prefix, or its candidate IDs when no prefix
	// serves it.
	if len(f.vals) == 0 || f.index == nil {
		return qs.scanUnindexedQuadFilter(ctx, tx, f, 0, sink)
	}
	group := quadFilterScanGroup{index: *f.index, vals: f.vals, filterIndexes: []int{0}}
	return qs.scanQuadFilterGroup(ctx, tx, resolved, group, sink)
}

// _ is a type assertion
var _ QuadFilterIterator = (*QuadStore)(nil)
