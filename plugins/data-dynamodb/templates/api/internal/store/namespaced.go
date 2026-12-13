package store

import (
	"context"
	"errors"
	"strings"

	"webapp/internal/apikit"
)

// scopeMark joins a record's sort key to the walk scope it was written under.
const scopeMark = KeySeparator + "~"

// Namespaced wraps a Store so a platform walk's records never collide with anyone else's keys.
//
// A caller under a fixture scope (apikit.FixtureScope) writes every record at its sort key plus
// "#~<scope>", so a unique key, a counter row or a reference number the walk creates is its own
// row: a real user, or another walk, using the same value still succeeds. The scope marker is
// invisible to the caller: Get, Replace, Delete and Query take and return the plain sort key.
// A scoped caller reads its own record first and falls back to the ordinary one, so it still sees
// and edits real data (reference rows, the signed-in account's records). Query lists the walk's
// rows beside the ordinary ones, so a logical key can appear twice for a walk.
//
// An ordinary caller (no scope) passes straight through, and open.go wraps the adapter it picks.
func Namespaced(inner Store) Store { return namespaced{inner} }

type namespaced struct{ Store }

func scopedSK(sk, scope string) string { return sk + scopeMark + scope }

// plain returns r with the scope marker removed from its sort key.
func plain(r Record, scope string) Record {
	if r.Scope != "" && r.Scope == scope {
		r.SK = strings.TrimSuffix(r.SK, scopeMark+scope)
	}
	return r
}

func (n namespaced) Get(ctx context.Context, pk, sk string) (Record, error) {
	scope := apikit.FixtureScope(ctx)
	if scope == "" {
		return n.Store.Get(ctx, pk, sk)
	}
	r, err := n.Store.Get(ctx, pk, scopedSK(sk, scope))
	if errors.Is(err, ErrNotFound) {
		return n.Store.Get(ctx, pk, sk)
	}
	return plain(r, scope), err
}

func (n namespaced) Create(ctx context.Context, r Record) (Record, error) {
	scope := apikit.FixtureScope(ctx)
	if scope == "" {
		return n.Store.Create(ctx, r)
	}
	r.SK = scopedSK(r.SK, scope)
	out, err := n.Store.Create(ctx, r)
	return plain(out, scope), err
}

func (n namespaced) Replace(ctx context.Context, r Record, expectedRev int64) (Record, error) {
	scope := apikit.FixtureScope(ctx)
	if scope == "" {
		return n.Store.Replace(ctx, r, expectedRev)
	}
	own := r
	own.SK = scopedSK(r.SK, scope)
	out, err := n.Store.Replace(ctx, own, expectedRev)
	if errors.Is(err, ErrNotFound) {
		return n.Store.Replace(ctx, r, expectedRev)
	}
	return plain(out, scope), err
}

func (n namespaced) Delete(ctx context.Context, pk, sk string, expectedRev int64) error {
	scope := apikit.FixtureScope(ctx)
	if scope == "" {
		return n.Store.Delete(ctx, pk, sk, expectedRev)
	}
	err := n.Store.Delete(ctx, pk, scopedSK(sk, scope), expectedRev)
	if expectedRev == 0 || errors.Is(err, ErrNotFound) {
		// Unconditional delete removes both; a revision delete falls back to the ordinary row.
		if err2 := n.Store.Delete(ctx, pk, sk, expectedRev); err == nil || err2 != nil {
			return err2
		}
	}
	return err
}

func (n namespaced) Query(ctx context.Context, q Query) (apikit.Page[Record], error) {
	page, err := n.Store.Query(ctx, q)
	if scope := apikit.FixtureScope(ctx); scope != "" {
		for i := range page.Items {
			page.Items[i] = plain(page.Items[i], scope)
		}
	}
	return page, err
}
