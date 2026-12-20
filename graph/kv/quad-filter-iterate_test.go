package kv_test

import (
	"errors"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/aperturerobotics/cayley/graph"
	"github.com/aperturerobotics/cayley/quad"
	"github.com/aperturerobotics/cayley/writer"
)

// TestIterateFilteredQuadsMatchesCollector checks that streaming one filter
// yields the collector's quads in its order with the same store reads, across
// a prefix scan longer than one batch, an unindexed predicate scan, a full
// scan, a removed quad and a value the store lacks.
func TestIterateFilteredQuadsMatchesCollector(t *testing.T) {
	// Write 250 links from one hub, more than two batches, and a few others.
	ctx, qs, hook, closeStore := newHookedQuadStore(t)
	defer closeStore()
	qw, err := writer.NewSingle(qs, graph.IgnoreOpts{})
	require.NoError(t, err)
	for i := range 250 {
		require.NoError(t, qw.AddQuad(ctx, quad.MakeIRI("hub", "p", "o"+strconv.Itoa(i), "")))
	}
	require.NoError(t, qw.AddQuad(ctx, quad.MakeIRI("x", "p", "o1", "l")))
	require.NoError(t, qw.AddQuad(ctx, quad.MakeIRI("x", "q", "o2", "")))
	require.NoError(t, qw.RemoveQuad(ctx, quad.MakeIRI("hub", "p", "o7", "")))

	// Each filter streams the collector's result and makes the same reads.
	for _, filter := range []quad.Quad{
		quad.MakeIRI("hub", "p", "", ""),
		quad.MakeIRI("", "p", "", ""),
		quad.MakeIRI("", "p", "", "l"),
		quad.MakeIRI("", "", "o1", ""),
		quad.MakeIRI("missing", "p", "", ""),
		{},
	} {
		hook.log()
		want, err := qs.CollectFilteredQuadsBatch(ctx, []quad.Quad{filter}, 0)
		require.NoError(t, err)
		wantOps := hook.log()

		var got []quad.Quad
		err = qs.IterateFilteredQuads(ctx, filter, func(q quad.Quad) (bool, error) {
			got = append(got, q)
			return true, nil
		})
		require.NoError(t, err)
		require.Equal(t, want[0], got, "filter %v", filter)
		require.Equal(t, wantOps, hook.log(), "filter %v", filter)
	}
}

// TestIterateFilteredQuadsStops checks that the callback ends the iteration
// at once, by declining or by failing, inside the first batch and past it.
func TestIterateFilteredQuadsStops(t *testing.T) {
	// Write 150 links from one hub, more than one batch.
	ctx, qs, _, closeStore := newHookedQuadStore(t)
	defer closeStore()
	qw, err := writer.NewSingle(qs, graph.IgnoreOpts{})
	require.NoError(t, err)
	for i := range 150 {
		require.NoError(t, qw.AddQuad(ctx, quad.MakeIRI("hub", "p", "o"+strconv.Itoa(i), "")))
	}

	// Declining stops after the quad it declined, for both scan paths.
	for _, filter := range []quad.Quad{quad.MakeIRI("hub", "", "", ""), {}} {
		for _, stopAt := range []int{1, 120} {
			var calls int
			err := qs.IterateFilteredQuads(ctx, filter, func(quad.Quad) (bool, error) {
				calls++
				return calls < stopAt, nil
			})
			require.NoError(t, err)
			require.Equal(t, stopAt, calls, "filter %v", filter)
		}
	}

	// A failure stops the iteration and returns.
	errStop := errors.New("stop")
	var calls int
	err = qs.IterateFilteredQuads(ctx, quad.MakeIRI("hub", "p", "", ""), func(quad.Quad) (bool, error) {
		calls++
		return true, errStop
	})
	require.ErrorIs(t, err, errStop)
	require.Equal(t, 1, calls)
}
