package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"

	"webapp/internal/apikit"
	"webapp/internal/store"
	"webapp/internal/store/storetest"
)

// The in-memory adapter is what a local run and the app's specs use, so it
// must pass the same suite as the deployed adapter.
func TestMemoryConformance(t *testing.T) {
	storetest.Run(t, func(t *testing.T) store.Store { return store.Namespaced(store.NewMemory()) })
}

type countingStore struct {
	store.Store
	reads atomic.Int64
}

func (c *countingStore) Get(ctx context.Context, pk, sk string) (store.Record, error) {
	c.reads.Add(1)
	return c.Store.Get(ctx, pk, sk)
}

func TestNamespacedAddsNoReadForAnOrdinaryCaller(t *testing.T) {
	inner := &countingStore{Store: store.NewMemory()}
	s, ctx := store.Namespaced(inner), context.Background()
	r := store.Record{PK: "p", SK: "a", Data: json.RawMessage(`{}`)}
	if _, err := s.Create(ctx, r); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Replace(ctx, r, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Query(ctx, store.Query{PK: "p", Limit: 10}); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "p", "a", 2); err != nil {
		t.Fatal(err)
	}
	if n := inner.reads.Load(); n != 0 {
		t.Fatalf("%d reads, want none", n)
	}
}

// The data a walk's delete is stored as (namespaced.go).
const tombstoneData = " null\t"

func TestNamespacedReservesTheTombstoneUnderAScope(t *testing.T) {
	s := store.Namespaced(store.NewMemory())
	walk := apikit.WithFixtureScope(context.Background(), "0f8fad5b-d9cb-469f-a165-70867728950e")
	r := store.Record{PK: "p", SK: "a", Data: json.RawMessage(tombstoneData)}
	if _, err := s.Create(walk, r); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("scoped create = %v, want store.ErrInvalid", err)
	}
	if _, err := s.Replace(walk, r, 1); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("scoped replace = %v, want store.ErrInvalid", err)
	}
	// An ordinary record with those bytes is an ordinary record, to a walk too.
	if _, err := s.Create(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(walk, "p", "a"); err != nil {
		t.Fatalf("get = %v", err)
	}
}
