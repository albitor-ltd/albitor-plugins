package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"webapp/internal/apikit"
)

// scopeMark joins a record's sort key to the walk scope it was written under.
const scopeMark = KeySeparator + "~"

// tombstone is the data of the row that says "this walk deleted the record at this key". It is
// JSON the adapters accept and encoding/json never produces, it is only read as a tombstone on a
// row of the caller's own scope, and a scoped Create or Replace refuses it as a record's data.
const tombstone = " null\t"

const (
	// shadowLookups bounds the reads a walk's Query makes at once.
	shadowLookups = 8
	// emptyPages bounds how many wholly shadowed pages a walk's Query reads past.
	emptyPages = 25
	// deleteAttempts bounds an unconditional scoped Delete racing another writer.
	deleteAttempts = 8
)

// Namespaced wraps a Store so a platform walk never changes an ordinary record: it sees its own
// changes, and nobody else does.
//
// A caller under a fixture scope (apikit.FixtureScope) writes only rows at the record's sort key
// plus "#~<scope>":
//
//   - Create makes the walk's own record, so a unique key, a counter row or a reference number the
//     walk creates never collides with a real user's, or another walk's.
//   - Replace of an ordinary record copies it: the copy holds the new content at the next revision,
//     and the ordinary row stays as it was.
//   - Delete of an ordinary record, or of the walk's copy of one, leaves a tombstone.
//
// Get reads the walk's row first and falls back to the ordinary one. Query drops every ordinary
// row the walk has a copy or tombstone of, so a page can hold fewer than Limit records while
// NextCursor is set. The scope marker is invisible: callers pass and receive the plain sort key.
// The walk's rows expire with FixtureTTL.
//
// An ordinary caller (no scope) passes straight through, and open.go wraps the adapter it picks.
func Namespaced(inner Store) Store { return namespaced{inner} }

type namespaced struct{ Store }

// revCreator is what both adapters offer beside Store: Create at a chosen revision, so a walk's
// copy of an ordinary record carries on from that record's revision and a revision read before the
// copy was made is stale after it.
type revCreator interface {
	createAt(ctx context.Context, r Record, rev int64) (Record, error)
}

// shadow creates a walk's row over an ordinary record that is at revision rev-1. A store wrapping
// an adapter without createAt gets revision 1.
func (n namespaced) shadow(ctx context.Context, r Record, rev int64) (Record, error) {
	if c, ok := n.Store.(revCreator); ok {
		return c.createAt(ctx, r, rev)
	}
	return n.Store.Create(ctx, r)
}

func scopedSK(sk, scope string) string { return sk + scopeMark + scope }

// plain returns r with the scope marker removed from its sort key.
func plain(r Record, scope string) Record {
	if r.Scope != "" && r.Scope == scope {
		r.SK = strings.TrimSuffix(r.SK, scopeMark+scope)
	}
	return r
}

func isTombstone(r Record, scope string) bool {
	return r.Scope == scope && string(r.Data) == tombstone
}

func checkScopedData(data []byte) error {
	if string(data) == tombstone {
		return fmt.Errorf("%w: data is reserved by the store", ErrInvalid)
	}
	return nil
}

func (n namespaced) Get(ctx context.Context, pk, sk string) (Record, error) {
	scope := apikit.FixtureScope(ctx)
	if scope == "" {
		return n.Store.Get(ctx, pk, sk)
	}
	r, err := n.Store.Get(ctx, pk, scopedSK(sk, scope))
	switch {
	case errors.Is(err, ErrNotFound):
		return n.Store.Get(ctx, pk, sk)
	case err != nil:
		return Record{}, err
	case isTombstone(r, scope):
		return Record{}, ErrNotFound
	}
	return plain(r, scope), nil
}

func (n namespaced) Create(ctx context.Context, r Record) (Record, error) {
	scope := apikit.FixtureScope(ctx)
	if scope == "" {
		return n.Store.Create(ctx, r)
	}
	if err := checkScopedData(r.Data); err != nil {
		return Record{}, err
	}
	r.SK = scopedSK(r.SK, scope)
	out, err := n.Store.Create(ctx, r)
	if errors.Is(err, ErrExists) {
		// A tombstone does not hold the key: remove it and create again, at revision 1.
		cur, getErr := n.Store.Get(ctx, r.PK, r.SK)
		if getErr == nil && isTombstone(cur, scope) && n.Store.Delete(ctx, r.PK, r.SK, cur.Rev) == nil {
			out, err = n.Store.Create(ctx, r)
		}
	}
	return plain(out, scope), err
}

func (n namespaced) Replace(ctx context.Context, r Record, expectedRev int64) (Record, error) {
	scope := apikit.FixtureScope(ctx)
	if scope == "" {
		return n.Store.Replace(ctx, r, expectedRev)
	}
	if err := checkWrite(r); err != nil {
		return Record{}, err
	}
	if err := checkRev(expectedRev, false); err != nil {
		return Record{}, err
	}
	if err := checkScopedData(r.Data); err != nil {
		return Record{}, err
	}
	own := r
	own.SK = scopedSK(r.SK, scope)
	cur, err := n.Store.Get(ctx, own.PK, own.SK)
	switch {
	case err == nil && isTombstone(cur, scope):
		return Record{}, ErrNotFound
	case err == nil:
		out, err := n.Store.Replace(ctx, own, expectedRev)
		return plain(out, scope), err
	case !errors.Is(err, ErrNotFound):
		return Record{}, err
	}
	// No row of the walk's own yet: copy the ordinary one, which stays as it is.
	base, err := n.Store.Get(ctx, r.PK, r.SK)
	if err != nil {
		return Record{}, err
	}
	if base.Rev != expectedRev {
		return Record{}, ErrConflict
	}
	out, err := n.shadow(ctx, own, expectedRev+1)
	if errors.Is(err, ErrExists) {
		return Record{}, ErrConflict
	}
	return plain(out, scope), err
}

func (n namespaced) Delete(ctx context.Context, pk, sk string, expectedRev int64) error {
	scope := apikit.FixtureScope(ctx)
	if scope == "" {
		return n.Store.Delete(ctx, pk, sk, expectedRev)
	}
	if err := checkKey(pk, sk); err != nil {
		return err
	}
	if err := checkRev(expectedRev, true); err != nil {
		return err
	}
	var err error
	for range deleteAttempts {
		err = n.deleteScoped(ctx, pk, sk, scope, expectedRev)
		raced := errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrExists)
		if expectedRev != 0 || !raced {
			break
		}
	}
	if errors.Is(err, ErrExists) {
		return ErrConflict
	}
	return err
}

// deleteScoped is one attempt at a walk's Delete. Nothing to delete is nil when unconditional.
func (n namespaced) deleteScoped(ctx context.Context, pk, sk, scope string, expectedRev int64) error {
	var gone error
	if expectedRev > 0 {
		gone = ErrNotFound
	}
	own, err := n.Store.Get(ctx, pk, scopedSK(sk, scope))
	switch {
	case errors.Is(err, ErrNotFound):
		base, err := n.Store.Get(ctx, pk, sk)
		switch {
		case errors.Is(err, ErrNotFound):
			return gone
		case err != nil:
			return err
		case expectedRev > 0 && base.Rev != expectedRev:
			return ErrConflict
		}
		dead := Record{PK: pk, SK: scopedSK(sk, scope), Data: []byte(tombstone)}
		_, err = n.shadow(ctx, dead, base.Rev+1)
		return err
	case err != nil:
		return err
	case isTombstone(own, scope):
		return gone
	case expectedRev > 0 && own.Rev != expectedRev:
		return ErrConflict
	}
	// The walk's own row. With no ordinary row behind it, remove it; otherwise a tombstone keeps
	// the ordinary one from showing through.
	_, err = n.Store.Get(ctx, pk, sk)
	switch {
	case errors.Is(err, ErrNotFound):
		return n.Store.Delete(ctx, pk, own.SK, own.Rev)
	case err != nil:
		return err
	}
	rev := own.Rev
	own.Data = []byte(tombstone)
	_, err = n.Store.Replace(ctx, own, rev)
	return err
}

func (n namespaced) Query(ctx context.Context, q Query) (apikit.Page[Record], error) {
	scope := apikit.FixtureScope(ctx)
	if scope == "" {
		return n.Store.Query(ctx, q)
	}
	for read := 1; ; read++ {
		page, err := n.Store.Query(ctx, q)
		if err != nil {
			return page, err
		}
		if page.Items, err = n.unshadowed(ctx, page.Items, scope); err != nil {
			return apikit.Page[Record]{Items: []Record{}}, err
		}
		// A caller may take an empty page for the end, so read on past a wholly shadowed one.
		if len(page.Items) > 0 || page.NextCursor == "" || read == emptyPages {
			return page, nil
		}
		q.Cursor = page.NextCursor
	}
}

// unshadowed is a page as the walk sees it, in the page's order: its own rows under their plain
// sort keys, without tombstones, and the ordinary rows it has no copy or tombstone of. Each
// ordinary row costs one read, since the walk's row may be on another page.
func (n namespaced) unshadowed(ctx context.Context, rows []Record, scope string) ([]Record, error) {
	drop := make([]bool, len(rows))
	errs := make([]error, len(rows))
	slots := make(chan struct{}, shadowLookups)
	var wg sync.WaitGroup
	for i, r := range rows {
		if r.Scope == scope {
			drop[i] = isTombstone(r, scope)
			continue
		}
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-slots; wg.Done() }()
			_, err := n.Store.Get(ctx, r.PK, scopedSK(r.SK, scope))
			switch {
			case err == nil:
				drop[i] = true
			// ErrInvalid: the key is too long to have a walk's row at all.
			case !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrInvalid):
				errs[i] = err
			}
		}()
	}
	wg.Wait()
	out := []Record{}
	for i, r := range rows {
		if errs[i] != nil {
			return nil, errs[i]
		}
		if !drop[i] {
			out = append(out, plain(r, scope))
		}
	}
	return out, nil
}
