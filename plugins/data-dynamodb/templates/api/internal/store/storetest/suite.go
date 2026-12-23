// Package storetest is the data-store@1 conformance suite. Run it against every
// adapter: a behaviour a handler relies on is one each adapter must have.
//
//	func TestMemoryConformance(t *testing.T) {
//		storetest.Run(t, func(t *testing.T) store.Store { return store.Namespaced(store.NewMemory()) })
//	}
//
// Every case works in partitions of its own, so adapters backed by one shared
// table (DynamoDB Local) can run the suite without cleaning up between cases.
package storetest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"webapp/internal/apikit"
	"webapp/internal/store"
)

// Run executes the suite. newStore returns a store over an empty or shared
// table; it may be called once per case.
func Run(t *testing.T, newStore func(t *testing.T) store.Store) {
	t.Helper()
	cases := []struct {
		name string
		run  func(t *testing.T, s store.Store)
	}{
		{"create then get round-trips the record", caseRoundTrip},
		{"create at a taken key is ErrExists and keeps the first record", caseCreateTwice},
		{"get of a missing record is ErrNotFound", caseGetMissing},
		{"replace needs the revision read, and bumps it", caseReplace},
		{"replace of a missing record is ErrNotFound", caseReplaceMissing},
		{"delete is idempotent unconditionally and revision-checked otherwise", caseDelete},
		{"a returned record is a copy", caseCopies},
		{"invalid keys, data and revisions are ErrInvalid", caseInvalid},
		{"query lists a partition in sort-key order, and in reverse", caseQueryOrder},
		{"query narrows by sort-key prefix, literally", caseQueryPrefix},
		{"query never crosses partitions", caseQueryIsolation},
		{"query pages without a gap or a repeat, and the last page has no cursor", casePaging},
		{"query pages in reverse", casePagingReverse},
		{"a cursor from another partition or prefix, or a forged one, is refused", caseCursors},
		{"query limits are enforced, never clamped", caseLimits},
		{"a record written under a fixture scope is hidden from every other caller", caseScopeHidden},
		{"a walk's record does not hold the ordinary key, and a walk edits and deletes only its own row", caseScopeHeldKey},
		{"a fixture scope sees its own records and the ordinary ones", caseScopeVisible},
		{"a replace keeps a record's scope, and a scoped replace never changes an ordinary record", caseScopeReplace},
		{"a scoped replace copies an ordinary record only at its revision", caseScopeCopyConflict},
		{"a scoped delete hides an ordinary record from that walk alone", caseScopeDelete},
		{"a scoped create succeeds over the walk's delete", caseScopeRecreate},
		{"a scoped query shows each record once, as the walk left it, across pages", caseScopeQueryCopies},
		{"concurrent scoped replaces of an ordinary record admit exactly one", caseScopeConcurrentReplace},
		{"concurrent creates at one key admit exactly one", caseConcurrentCreate},
		{"concurrent replaces at one revision admit exactly one", caseConcurrentReplace},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { c.run(t, newStore(t)) })
	}
}

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

// partition returns a partition key no other case, run or test shares.
func partition(t *testing.T, kind string) string {
	t.Helper()
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	pk, err := store.Key("CONFORMANCE", hex.EncodeToString(b[:]), kind)
	if err != nil {
		t.Fatal(err)
	}
	return pk
}

func rec(pk, sk, data string) store.Record {
	return store.Record{PK: pk, SK: sk, Data: json.RawMessage(data)}
}

func mustCreate(t *testing.T, s store.Store, pk, sk, data string) store.Record {
	t.Helper()
	r, err := s.Create(ctx(t), rec(pk, sk, data))
	if err != nil {
		t.Fatalf("create %s/%s: %v", pk, sk, err)
	}
	return r
}

func skOf(items []store.Record) []string {
	out := make([]string, len(items))
	for i, r := range items {
		out[i] = r.SK
	}
	return out
}

func sameStrings(a, b []string) bool {
	return strings.Join(a, "\x00") == strings.Join(b, "\x00") && len(a) == len(b)
}

func caseRoundTrip(t *testing.T, s store.Store) {
	pk := partition(t, "rt")
	data := `{"title":"café \"quoted\"","n":[1,2,3],"nested":{"ok":true}}`
	created := mustCreate(t, s, pk, "a", data)
	if created.Rev != 1 || created.PK != pk || created.SK != "a" {
		t.Fatalf("created = %+v, want revision 1 at the key", created)
	}
	got, err := s.Get(ctx(t), pk, "a")
	if err != nil {
		t.Fatal(err)
	}
	var want, have any
	if err := json.Unmarshal([]byte(data), &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(got.Data, &have); err != nil {
		t.Fatalf("stored data is not JSON: %v", err)
	}
	if fmt.Sprint(want) != fmt.Sprint(have) || got.Rev != 1 {
		t.Fatalf("got %s rev %d, want %s rev 1", got.Data, got.Rev, data)
	}
}

func caseCreateTwice(t *testing.T, s store.Store) {
	pk := partition(t, "twice")
	mustCreate(t, s, pk, "a", `{"v":1}`)
	if _, err := s.Create(ctx(t), rec(pk, "a", `{"v":2}`)); !errors.Is(err, store.ErrExists) {
		t.Fatalf("second create = %v, want ErrExists", err)
	}
	got, err := s.Get(ctx(t), pk, "a")
	if err != nil || string(got.Data) != `{"v":1}` || got.Rev != 1 {
		t.Fatalf("after a refused create got %s rev %d err %v, want the first record untouched", got.Data, got.Rev, err)
	}
}

func caseGetMissing(t *testing.T, s store.Store) {
	if _, err := s.Get(ctx(t), partition(t, "none"), "x"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("get = %v, want ErrNotFound", err)
	}
}

func caseReplace(t *testing.T, s store.Store) {
	pk := partition(t, "rep")
	mustCreate(t, s, pk, "a", `{"v":1}`)

	r2, err := s.Replace(ctx(t), rec(pk, "a", `{"v":2}`), 1)
	if err != nil || r2.Rev != 2 {
		t.Fatalf("replace at rev 1 = %+v, %v; want rev 2", r2, err)
	}
	// The revision the caller read is now stale.
	if _, err := s.Replace(ctx(t), rec(pk, "a", `{"v":3}`), 1); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("replace at a stale rev = %v, want ErrConflict", err)
	}
	got, _ := s.Get(ctx(t), pk, "a")
	if string(got.Data) != `{"v":2}` || got.Rev != 2 {
		t.Fatalf("a refused replace changed the record: %s rev %d", got.Data, got.Rev)
	}
	// An ahead-of-store revision is a conflict too, not a write.
	if _, err := s.Replace(ctx(t), rec(pk, "a", `{"v":9}`), 7); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("replace at a future rev = %v, want ErrConflict", err)
	}
	r3, err := s.Replace(ctx(t), rec(pk, "a", `{"v":3}`), 2)
	if err != nil || r3.Rev != 3 {
		t.Fatalf("replace at rev 2 = %+v, %v; want rev 3", r3, err)
	}
}

func caseReplaceMissing(t *testing.T, s store.Store) {
	_, err := s.Replace(ctx(t), rec(partition(t, "repmiss"), "a", `{}`), 1)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("replace of nothing = %v, want ErrNotFound (and no record created)", err)
	}
}

func caseDelete(t *testing.T, s store.Store) {
	pk := partition(t, "del")
	mustCreate(t, s, pk, "a", `{}`)

	if err := s.Delete(ctx(t), pk, "a", 5); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("delete at the wrong rev = %v, want ErrConflict", err)
	}
	if _, err := s.Get(ctx(t), pk, "a"); err != nil {
		t.Fatalf("a refused delete removed the record: %v", err)
	}
	if err := s.Delete(ctx(t), pk, "a", 1); err != nil {
		t.Fatalf("delete at rev 1 = %v", err)
	}
	if _, err := s.Get(ctx(t), pk, "a"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("get after delete = %v, want ErrNotFound", err)
	}
	if err := s.Delete(ctx(t), pk, "a", 1); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("revision-checked delete of nothing = %v, want ErrNotFound", err)
	}
	if err := s.Delete(ctx(t), pk, "a", 0); err != nil {
		t.Fatalf("unconditional delete of nothing = %v, want nil", err)
	}
	mustCreate(t, s, pk, "b", `{}`)
	if err := s.Delete(ctx(t), pk, "b", 0); err != nil {
		t.Fatalf("unconditional delete = %v", err)
	}
	if _, err := s.Get(ctx(t), pk, "b"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("get after unconditional delete = %v, want ErrNotFound", err)
	}
}

func caseCopies(t *testing.T, s store.Store) {
	pk := partition(t, "copy")
	in := rec(pk, "a", `{"v":1}`)
	created, err := s.Create(ctx(t), in)
	if err != nil {
		t.Fatal(err)
	}
	in.Data[2] = 'X' // the caller's buffer must not be the store's
	created.Data[2] = 'Y'
	got, _ := s.Get(ctx(t), pk, "a")
	if !bytes.Equal(got.Data, []byte(`{"v":1}`)) {
		t.Fatalf("a caller mutated the stored record through a shared buffer: %s", got.Data)
	}
	got.Data[2] = 'Z'
	again, _ := s.Get(ctx(t), pk, "a")
	if !bytes.Equal(again.Data, []byte(`{"v":1}`)) {
		t.Fatalf("a returned record aliases the store: %s", again.Data)
	}
}

func caseInvalid(t *testing.T, s store.Store) {
	pk := partition(t, "inv")
	long := strings.Repeat("k", store.MaxKeyBytes+1)
	big := `{"x":"` + strings.Repeat("a", store.MaxDataBytes) + `"}`
	bad := []struct {
		name string
		err  error
	}{
		{"empty pk", func() error { _, e := s.Create(ctx(t), rec("", "a", `{}`)); return e }()},
		{"empty sk", func() error { _, e := s.Create(ctx(t), rec(pk, "", `{}`)); return e }()},
		{"long pk", func() error { _, e := s.Create(ctx(t), rec(long, "a", `{}`)); return e }()},
		{"long sk", func() error { _, e := s.Create(ctx(t), rec(pk, long, `{}`)); return e }()},
		{"control char in sk", func() error { _, e := s.Create(ctx(t), rec(pk, "a\x00b", `{}`)); return e }()},
		{"invalid utf-8", func() error { _, e := s.Create(ctx(t), rec(pk, "a\xffb", `{}`)); return e }()},
		{"empty data", func() error { _, e := s.Create(ctx(t), rec(pk, "a", ``)); return e }()},
		{"data with invalid utf-8", func() error { _, e := s.Create(ctx(t), rec(pk, "a", "{\"v\":\"\xff\"}")); return e }()},
		{"data not json", func() error { _, e := s.Create(ctx(t), rec(pk, "a", `{nope`)); return e }()},
		{"oversize data", func() error { _, e := s.Create(ctx(t), rec(pk, "a", big)); return e }()},
		{"replace at rev 0", func() error { _, e := s.Replace(ctx(t), rec(pk, "a", `{}`), 0); return e }()},
		{"replace at negative rev", func() error { _, e := s.Replace(ctx(t), rec(pk, "a", `{}`), -1); return e }()},
		{"delete at negative rev", s.Delete(ctx(t), pk, "a", -1)},
		{"get with empty sk", func() error { _, e := s.Get(ctx(t), pk, ""); return e }()},
		{"delete with empty pk", s.Delete(ctx(t), "", "a", 0)},
	}
	for _, b := range bad {
		if !errors.Is(b.err, store.ErrInvalid) {
			t.Errorf("%s = %v, want ErrInvalid", b.name, b.err)
		}
	}
	if _, err := s.Get(ctx(t), pk, "a"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an invalid write left a record behind: %v", err)
	}
}

// keys inserted out of order, to prove the order is the store's.
var unordered = []string{"m", "c", "z", "a", "k", "b", "y", "d"}

func seed(t *testing.T, s store.Store, pk string, sks []string) {
	t.Helper()
	for _, sk := range sks {
		mustCreate(t, s, pk, sk, fmt.Sprintf(`{"sk":%q}`, sk))
	}
}

func caseQueryOrder(t *testing.T, s store.Store) {
	pk := partition(t, "ord")
	seed(t, s, pk, unordered)
	asc := []string{"a", "b", "c", "d", "k", "m", "y", "z"}

	page, err := s.Query(ctx(t), store.Query{PK: pk, Limit: 100})
	if err != nil || !sameStrings(skOf(page.Items), asc) || page.NextCursor != "" {
		t.Fatalf("ascending = %v cursor %q err %v, want %v and no cursor", skOf(page.Items), page.NextCursor, err, asc)
	}
	desc := []string{"z", "y", "m", "k", "d", "c", "b", "a"}
	page, err = s.Query(ctx(t), store.Query{PK: pk, Limit: 100, Reverse: true})
	if err != nil || !sameStrings(skOf(page.Items), desc) {
		t.Fatalf("descending = %v err %v, want %v", skOf(page.Items), err, desc)
	}
	empty, err := s.Query(ctx(t), store.Query{PK: partition(t, "nothing"), Limit: 5})
	if err != nil || empty.Items == nil || len(empty.Items) != 0 || empty.NextCursor != "" {
		t.Fatalf("empty partition = %+v err %v, want an empty non-nil page", empty, err)
	}
}

func caseQueryPrefix(t *testing.T, s store.Store) {
	pk := partition(t, "pre")
	// Wildcard-looking characters are literal: a prefix is not a pattern.
	seed(t, s, pk, []string{"inv#a1", "inv#a2", "inv%", "inv_x", "ord#a1", "in"})
	page, err := s.Query(ctx(t), store.Query{PK: pk, SKPrefix: "inv#", Limit: 100})
	if err != nil || !sameStrings(skOf(page.Items), []string{"inv#a1", "inv#a2"}) {
		t.Fatalf("prefix inv# = %v err %v", skOf(page.Items), err)
	}
	page, err = s.Query(ctx(t), store.Query{PK: pk, SKPrefix: "inv%", Limit: 100})
	if err != nil || !sameStrings(skOf(page.Items), []string{"inv%"}) {
		t.Fatalf("prefix inv%% = %v err %v, want only the literal match", skOf(page.Items), err)
	}
	page, err = s.Query(ctx(t), store.Query{PK: pk, SKPrefix: "zzz", Limit: 100})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("prefix zzz = %v err %v, want none", skOf(page.Items), err)
	}
}

func caseQueryIsolation(t *testing.T, s store.Store) {
	alice, err := store.Key("OWNER", "alice", "ITEM")
	if err != nil {
		t.Fatal(err)
	}
	bob, _ := store.Key("OWNER", "bob", "ITEM")
	// Same sort keys under both owners, distinct under a shared prefix owner.
	prefix := partition(t, "iso")
	alice, bob = prefix+alice, prefix+bob
	seed(t, s, alice, []string{"1", "2"})
	seed(t, s, bob, []string{"1", "3"})
	for pk, want := range map[string][]string{alice: {"1", "2"}, bob: {"1", "3"}} {
		page, err := s.Query(ctx(t), store.Query{PK: pk, Limit: 100})
		if err != nil || !sameStrings(skOf(page.Items), want) {
			t.Fatalf("%s = %v err %v, want %v", pk, skOf(page.Items), err, want)
		}
	}
	if _, err := s.Get(ctx(t), alice, "3"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("alice reads bob's key: %v", err)
	}
	// A request-supplied owner cannot reach into another partition through Key.
	if _, err := store.Key("OWNER", "bob#ITEM", "ITEM"); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("Key accepted a separator in a part: %v", err)
	}
}

func casePaging(t *testing.T, s store.Store) {
	pk := partition(t, "page")
	var all []string
	for i := 0; i < 7; i++ {
		all = append(all, fmt.Sprintf("k%02d", i))
	}
	seed(t, s, pk, all)

	for _, limit := range []int{1, 2, 3, 7, 8} {
		var got []string
		cursor := ""
		pages := 0
		for {
			page, err := s.Query(ctx(t), store.Query{PK: pk, Limit: limit, Cursor: cursor})
			if err != nil {
				t.Fatalf("limit %d: %v", limit, err)
			}
			if len(page.Items) > limit {
				t.Fatalf("limit %d: page of %d", limit, len(page.Items))
			}
			got = append(got, skOf(page.Items)...)
			pages++
			if page.NextCursor == "" {
				break
			}
			if len(page.Items) != limit {
				t.Fatalf("limit %d: a cursor on a short page of %d", limit, len(page.Items))
			}
			cursor = page.NextCursor
			if pages > 20 {
				t.Fatalf("limit %d: paging does not terminate", limit)
			}
		}
		if !sameStrings(got, all) {
			t.Fatalf("limit %d: paged %v, want %v", limit, got, all)
		}
		// A cursor means at least one more record: an exactly-full last page has none.
		if limit == 7 && pages != 1 {
			t.Fatalf("limit 7 over 7 records took %d pages, want 1 (no empty trailing page)", pages)
		}
	}
}

func casePagingReverse(t *testing.T, s store.Store) {
	pk := partition(t, "pagerev")
	seed(t, s, pk, unordered)
	var got []string
	cursor := ""
	for i := 0; i < 20; i++ {
		page, err := s.Query(ctx(t), store.Query{PK: pk, Limit: 3, Reverse: true, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, skOf(page.Items)...)
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	if want := []string{"z", "y", "m", "k", "d", "c", "b", "a"}; !sameStrings(got, want) {
		t.Fatalf("reverse paging = %v, want %v", got, want)
	}
}

func caseCursors(t *testing.T, s store.Store) {
	pkA, pkB := partition(t, "curA"), partition(t, "curB")
	seed(t, s, pkA, []string{"inv#1", "inv#2", "inv#3"})
	seed(t, s, pkB, []string{"inv#1", "inv#2", "inv#3"})
	page, err := s.Query(ctx(t), store.Query{PK: pkA, SKPrefix: "inv#", Limit: 1})
	if err != nil || page.NextCursor == "" {
		t.Fatalf("setup page = %+v err %v", page, err)
	}
	forged := []struct {
		name string
		q    store.Query
	}{
		{"cursor of another partition", store.Query{PK: pkB, SKPrefix: "inv#", Limit: 1, Cursor: page.NextCursor}},
		{"cursor of another prefix", store.Query{PK: pkA, SKPrefix: "other", Limit: 1, Cursor: page.NextCursor}},
		{"not base64", store.Query{PK: pkA, Limit: 1, Cursor: "!!!"}},
		{"base64 of nothing we issued", store.Query{PK: pkA, Limit: 1, Cursor: "aGVsbG8"}},
		{"oversize", store.Query{PK: pkA, Limit: 1, Cursor: strings.Repeat("A", 4096)}},
	}
	for _, f := range forged {
		_, err := s.Query(ctx(t), f.q)
		if !errors.Is(err, apikit.ErrInvalidCursor) {
			t.Errorf("%s = %v, want apikit.ErrInvalidCursor", f.name, err)
		}
	}
	// And the genuine cursor still works against its own partition and prefix.
	next, err := s.Query(ctx(t), store.Query{PK: pkA, SKPrefix: "inv#", Limit: 1, Cursor: page.NextCursor})
	if err != nil || !sameStrings(skOf(next.Items), []string{"inv#2"}) {
		t.Fatalf("resume = %v err %v, want inv#2", skOf(next.Items), err)
	}
}

func caseLimits(t *testing.T, s store.Store) {
	pk := partition(t, "lim")
	seed(t, s, pk, []string{"a", "b"})
	for _, limit := range []int{0, -1, apikit.MaxPageLimit + 1} {
		if _, err := s.Query(ctx(t), store.Query{PK: pk, Limit: limit}); !errors.Is(err, store.ErrInvalid) {
			t.Errorf("limit %d = %v, want ErrInvalid", limit, err)
		}
	}
	if _, err := s.Query(ctx(t), store.Query{PK: "", Limit: 1}); !errors.Is(err, store.ErrInvalid) {
		t.Errorf("empty pk = %v, want ErrInvalid", err)
	}
	if page, err := s.Query(ctx(t), store.Query{PK: pk, Limit: apikit.MaxPageLimit}); err != nil || len(page.Items) != 2 {
		t.Errorf("max limit = %v err %v", skOf(page.Items), err)
	}
}

// race runs fn n times at once and returns the errors.
func race(n int, fn func(i int) error) []error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn(i)
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

func caseConcurrentCreate(t *testing.T, s store.Store) {
	pk := partition(t, "racec")
	errs := race(8, func(i int) error {
		_, err := s.Create(ctx(t), rec(pk, "a", fmt.Sprintf(`{"writer":%d}`, i)))
		return err
	})
	won := 0
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, store.ErrExists):
			t.Errorf("a losing create = %v, want ErrExists", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d creates won, want exactly 1", won)
	}
}

func caseConcurrentReplace(t *testing.T, s store.Store) {
	pk := partition(t, "racer")
	mustCreate(t, s, pk, "a", `{"v":0}`)
	errs := race(8, func(i int) error {
		_, err := s.Replace(ctx(t), rec(pk, "a", fmt.Sprintf(`{"v":%d}`, i+1)), 1)
		return err
	})
	won := 0
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, store.ErrConflict):
			t.Errorf("a losing replace = %v, want ErrConflict", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d replaces won at revision 1, want exactly 1", won)
	}
	if got, _ := s.Get(ctx(t), pk, "a"); got.Rev != 2 {
		t.Fatalf("revision after the race = %d, want 2", got.Rev)
	}
}

const walkA = "0f8fad5b-d9cb-469f-a165-70867728950e"
const walkB = "1a2b3c4d-d9cb-469f-a165-70867728950e"

func under(t *testing.T, scope string) context.Context {
	return apikit.WithFixtureScope(ctx(t), scope)
}

func caseScopeHidden(t *testing.T, s store.Store) {
	pk := partition(t, "scope-hidden")
	made, err := s.Create(under(t, walkA), rec(pk, "walk", `{"v":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if made.Scope != walkA || made.ExpiresAt <= time.Now().Unix() {
		t.Fatalf("created = %+v, want the walk's scope and a future expiry", made)
	}
	mustCreate(t, s, pk, "real", `{"v":2}`)
	for name, c := range map[string]context.Context{"an ordinary caller": ctx(t), "another walk": under(t, walkB)} {
		if _, err := s.Get(c, pk, "walk"); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%s: get = %v, want ErrNotFound", name, err)
		}
		page, err := s.Query(c, store.Query{PK: pk, Limit: 10})
		if err != nil || len(page.Items) != 1 || page.Items[0].SK != "real" {
			t.Fatalf("%s: query = %v %v, want only the ordinary record", name, skOf(page.Items), err)
		}
		if _, err := s.Replace(c, rec(pk, "walk", `{"v":9}`), 1); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%s: replace = %v, want ErrNotFound", name, err)
		}
		if err := s.Delete(c, pk, "walk", 1); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%s: delete = %v, want ErrNotFound", name, err)
		}
		if err := s.Delete(c, pk, "walk", 0); err != nil {
			t.Fatalf("%s: unconditional delete = %v, want nil", name, err)
		}
	}
	// None of that touched the walk's own record.
	got, err := s.Get(under(t, walkA), pk, "walk")
	if err != nil || string(got.Data) != `{"v":1}` || got.Rev != 1 {
		t.Fatalf("the walk's record = %s rev %d err %v, want it untouched", got.Data, got.Rev, err)
	}
}

func caseScopeVisible(t *testing.T, s store.Store) {
	pk := partition(t, "scope-visible")
	mustCreate(t, s, pk, "a-real", `{}`)
	if _, err := s.Create(under(t, walkA), rec(pk, "b-walk", `{}`)); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, s, pk, "c-real", `{}`)
	page, err := s.Query(under(t, walkA), store.Query{PK: pk, Limit: 10})
	if err != nil || !sameStrings(skOf(page.Items), []string{"a-real", "b-walk", "c-real"}) {
		t.Fatalf("the walk sees %v (%v), want its own record among the ordinary ones", skOf(page.Items), err)
	}
	// Another walk's rows in the middle of a page never cost the caller a record or a cursor.
	for _, sk := range []string{"b1", "b2", "b3", "b4"} {
		if _, err := s.Create(under(t, walkB), rec(pk, sk, `{}`)); err != nil {
			t.Fatal(err)
		}
	}
	var seen []string
	cursor := ""
	for range 10 {
		page, err := s.Query(ctx(t), store.Query{PK: pk, Limit: 1, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		seen = append(seen, skOf(page.Items)...)
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	if !sameStrings(seen, []string{"a-real", "c-real"}) {
		t.Fatalf("an ordinary caller paging by one saw %v, want only the ordinary records", seen)
	}
}

func caseScopeReplace(t *testing.T, s store.Store) {
	pk := partition(t, "scope-replace")
	if _, err := s.Create(under(t, walkA), rec(pk, "walk", `{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	// A replace built without the scope still keeps the stored one.
	again, err := s.Replace(under(t, walkA), rec(pk, "walk", `{"v":2}`), 1)
	if err != nil || again.Rev != 2 || again.Scope != walkA || again.ExpiresAt == 0 {
		t.Fatalf("replace = %+v %v, want revision 2 under the same scope", again, err)
	}
	if _, err := s.Get(ctx(t), pk, "walk"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("after the replace an ordinary caller got %v, want ErrNotFound", err)
	}
	// A walk editing a real record edits a copy of its own: the real one is untouched.
	real := mustCreate(t, s, pk, "real", `{"v":1}`)
	edited, err := s.Replace(under(t, walkA), rec(pk, "real", `{"v":2}`), real.Rev)
	if err != nil || edited.SK != "real" || edited.Scope != walkA || edited.ExpiresAt <= time.Now().Unix() || edited.Rev != 2 {
		t.Fatalf("scoped replace of a real record = %+v %v, want the walk's expiring copy at revision 2", edited, err)
	}
	for name, c := range others(t) {
		got, err := s.Get(c, pk, "real")
		if err != nil || got.Scope != "" || got.ExpiresAt != 0 || got.Rev != 1 || string(got.Data) != `{"v":1}` {
			t.Fatalf("%s: real record = %+v %v, want it unchanged", name, got, err)
		}
	}
	if got, err := s.Get(under(t, walkA), pk, "real"); err != nil || string(got.Data) != `{"v":2}` || got.Rev != 2 || got.SK != "real" {
		t.Fatalf("the walk reads %+v %v, want its copy", got, err)
	}
	// The copy is what the walk replaces from now on; the revision read before it is stale.
	if _, err := s.Replace(under(t, walkA), rec(pk, "real", `{"v":8}`), real.Rev); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("replace at the revision from before the copy = %v, want ErrConflict", err)
	}
	again, err = s.Replace(under(t, walkA), rec(pk, "real", `{"v":3}`), edited.Rev)
	if err != nil || again.Rev != 3 || string(again.Data) != `{"v":3}` {
		t.Fatalf("second replace of the copy = %+v %v", again, err)
	}
	if got, _ := s.Get(ctx(t), pk, "real"); got.Rev != 1 || string(got.Data) != `{"v":1}` {
		t.Fatalf("real record = %+v, want it unchanged", got)
	}
}

// others are the callers who must never see what walk A does.
func others(t *testing.T) map[string]context.Context {
	return map[string]context.Context{"an ordinary caller": ctx(t), "another walk": under(t, walkB)}
}

// unchanged fails unless every caller but walk A reads data at revision 1.
func unchanged(t *testing.T, s store.Store, pk, sk, data string) {
	t.Helper()
	for name, c := range others(t) {
		got, err := s.Get(c, pk, sk)
		if err != nil || got.Rev != 1 || string(got.Data) != data {
			t.Fatalf("%s: get %s = %s rev %d %v, want %s at revision 1", name, sk, got.Data, got.Rev, err, data)
		}
		page, err := s.Query(c, store.Query{PK: pk, SKPrefix: sk, Limit: 10})
		if err != nil || len(page.Items) != 1 || string(page.Items[0].Data) != data {
			t.Fatalf("%s: query %s = %v %v, want the one unchanged record", name, sk, skOf(page.Items), err)
		}
	}
}

func caseScopeCopyConflict(t *testing.T, s store.Store) {
	pk := partition(t, "scope-conflict")
	mustCreate(t, s, pk, "a", `{"v":1}`)
	if _, err := s.Replace(under(t, walkA), rec(pk, "a", `{"v":2}`), 7); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("scoped replace at the wrong revision = %v, want ErrConflict", err)
	}
	if _, err := s.Replace(under(t, walkA), rec(pk, "a", `{"v":2}`), 0); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("scoped replace at revision 0 = %v, want ErrInvalid", err)
	}
	if _, err := s.Replace(under(t, walkA), rec(pk, "none", `{}`), 1); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("scoped replace of nothing = %v, want ErrNotFound", err)
	}
	if got, err := s.Get(under(t, walkA), pk, "a"); err != nil || got.Scope != "" {
		t.Fatalf("after refused replaces the walk reads %+v %v, want the ordinary record", got, err)
	}
}

func caseScopeDelete(t *testing.T, s store.Store) {
	pk := partition(t, "scope-delete")
	// plain has no copy when the walk deletes it; copied has one.
	for _, sk := range []string{"plain", "copied", "forced"} {
		mustCreate(t, s, pk, sk, `{"v":1}`)
	}
	walk := under(t, walkA)
	if err := s.Delete(walk, pk, "plain", 5); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("scoped delete at the wrong revision = %v, want ErrConflict", err)
	}
	if err := s.Delete(walk, pk, "plain", 1); err != nil {
		t.Fatalf("scoped delete = %v", err)
	}
	copied, err := s.Replace(walk, rec(pk, "copied", `{"v":2}`), 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(walk, pk, "copied", 1); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("delete of the copy at a stale revision = %v, want ErrConflict", err)
	}
	if err := s.Delete(walk, pk, "copied", copied.Rev); err != nil {
		t.Fatalf("delete of the copy = %v", err)
	}
	if err := s.Delete(walk, pk, "forced", 0); err != nil {
		t.Fatalf("unconditional scoped delete = %v", err)
	}
	for _, sk := range []string{"plain", "copied", "forced"} {
		if _, err := s.Get(walk, pk, sk); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("the walk still reads %s: %v", sk, err)
		}
		for _, rev := range []int64{1, 2, 3} {
			if _, err := s.Replace(walk, rec(pk, sk, `{"v":9}`), rev); !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("replace of deleted %s at %d = %v, want ErrNotFound", sk, rev, err)
			}
			if err := s.Delete(walk, pk, sk, rev); !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("second delete of %s at %d = %v, want ErrNotFound", sk, rev, err)
			}
		}
		if err := s.Delete(walk, pk, sk, 0); err != nil {
			t.Fatalf("second unconditional delete of %s = %v, want nil", sk, err)
		}
		unchanged(t, s, pk, sk, `{"v":1}`)
	}
	page, err := s.Query(walk, store.Query{PK: pk, Limit: 10})
	if err != nil || page.Items == nil || len(page.Items) != 0 || page.NextCursor != "" {
		t.Fatalf("the walk's query = %v %v, want an empty page", skOf(page.Items), err)
	}
}

func caseScopeRecreate(t *testing.T, s store.Store) {
	pk := partition(t, "scope-recreate")
	mustCreate(t, s, pk, "a", `{"v":1}`)
	walk := under(t, walkA)
	for round := range 2 {
		if err := s.Delete(walk, pk, "a", 0); err != nil {
			t.Fatal(err)
		}
		made, err := s.Create(walk, rec(pk, "a", `{"v":2}`))
		if err != nil || made.Rev != 1 || made.SK != "a" || made.Scope != walkA {
			t.Fatalf("round %d: create after delete = %+v %v, want the walk's record at revision 1", round, made, err)
		}
		if _, err := s.Create(walk, rec(pk, "a", `{"v":3}`)); !errors.Is(err, store.ErrExists) {
			t.Fatalf("round %d: second create = %v, want ErrExists", round, err)
		}
		page, err := s.Query(walk, store.Query{PK: pk, Limit: 10})
		if err != nil || len(page.Items) != 1 || string(page.Items[0].Data) != `{"v":2}` {
			t.Fatalf("round %d: query = %v %v, want the new record alone", round, skOf(page.Items), err)
		}
	}
	// Deleting the re-created record does not bring the ordinary one back.
	if err := s.Delete(walk, pk, "a", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(walk, pk, "a"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("after deleting the re-created record the walk reads %v, want ErrNotFound", err)
	}
	unchanged(t, s, pk, "a", `{"v":1}`)
}

// walkPages reads a whole partition under c, failing on an empty page that claims more follows.
func walkPages(t *testing.T, s store.Store, c context.Context, q store.Query) []string {
	t.Helper()
	var seen []string
	for range 50 {
		page, err := s.Query(c, q)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Items) > q.Limit || (len(page.Items) == 0 && page.NextCursor != "") {
			t.Fatalf("limit %d: page of %d with cursor %q", q.Limit, len(page.Items), page.NextCursor)
		}
		for _, r := range page.Items {
			seen = append(seen, r.SK+"="+string(r.Data))
		}
		if q.Cursor = page.NextCursor; q.Cursor == "" {
			return seen
		}
	}
	t.Fatal("paging does not terminate")
	return nil
}

func caseScopeQueryCopies(t *testing.T, s store.Store) {
	pk := partition(t, "scope-query")
	for _, sk := range []string{"a", "b", "c", "d", "e"} {
		mustCreate(t, s, pk, sk, `"pending"`)
	}
	walk := under(t, walkA)
	for _, sk := range []string{"a", "c"} {
		if _, err := s.Replace(walk, rec(pk, sk, `"done"`), 1); err != nil {
			t.Fatal(err)
		}
	}
	for _, sk := range []string{"b", "d"} {
		if err := s.Delete(walk, pk, sk, 1); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{`a="done"`, `c="done"`, `e="pending"`}
	reversed := []string{want[2], want[1], want[0]}
	ordinary := []string{`a="pending"`, `b="pending"`, `c="pending"`, `d="pending"`, `e="pending"`}
	// Every limit, so a record and the walk's row for it land on different pages.
	for limit := 1; limit <= 6; limit++ {
		if got := walkPages(t, s, walk, store.Query{PK: pk, Limit: limit}); !sameStrings(got, want) {
			t.Fatalf("limit %d: the walk sees %v, want %v", limit, got, want)
		}
		if got := walkPages(t, s, walk, store.Query{PK: pk, Limit: limit, Reverse: true}); !sameStrings(got, reversed) {
			t.Fatalf("limit %d reversed: the walk sees %v, want %v", limit, got, reversed)
		}
		for name, c := range others(t) {
			if got := walkPages(t, s, c, store.Query{PK: pk, Limit: limit}); !sameStrings(got, ordinary) {
				t.Fatalf("limit %d: %s sees %v, want %v", limit, name, got, ordinary)
			}
		}
	}
	// An index kept as rows of its own: the walk moves one from pending to done.
	index := partition(t, "scope-index")
	mustCreate(t, s, index, "pending#1", `1`)
	if err := s.Delete(walk, index, "pending#1", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(walk, rec(index, "done#1", `1`)); err != nil {
		t.Fatal(err)
	}
	if got := walkPages(t, s, walk, store.Query{PK: index, SKPrefix: "pending#", Limit: 10}); len(got) != 0 {
		t.Fatalf("the walk's pending index = %v, want empty", got)
	}
	if got := walkPages(t, s, ctx(t), store.Query{PK: index, Limit: 10}); !sameStrings(got, []string{"pending#1=1"}) {
		t.Fatalf("the ordinary index = %v, want it unchanged", got)
	}
}

func caseScopeConcurrentReplace(t *testing.T, s store.Store) {
	pk := partition(t, "scope-race")
	mustCreate(t, s, pk, "a", `{"v":0}`)
	errs := race(8, func(i int) error {
		_, err := s.Replace(under(t, walkA), rec(pk, "a", fmt.Sprintf(`{"v":%d}`, i+1)), 1)
		return err
	})
	won := 0
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, store.ErrConflict):
			t.Errorf("a losing replace = %v, want ErrConflict", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d replaces won at revision 1, want exactly 1", won)
	}
	unchanged(t, s, pk, "a", `{"v":0}`)
}

// A walk's record does not occupy the ordinary key: the same logical key is free for a real user and
// for another walk (Namespaced puts the scope into the stored sort key), so a unique value a walk
// used, or a shared counter it wrote, never makes a real create answer ErrExists. Each caller still
// reads and deletes only its own row at that key, and a revision-checked Delete of a hidden record
// answers ErrNotFound.
func caseScopeHeldKey(t *testing.T, s store.Store) {
	pk := partition(t, "scope-held")
	if _, err := s.Create(under(t, walkA), rec(pk, "walk", `{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(under(t, walkA), rec(pk, "walk", `{"v":1}`)); !errors.Is(err, store.ErrExists) {
		t.Fatalf("the same walk creating the key twice = %v, want ErrExists", err)
	}
	for name, c := range map[string]context.Context{"an ordinary caller": ctx(t), "another walk": under(t, walkB)} {
		if err := s.Delete(c, pk, "walk", 1); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%s: delete = %v, want ErrNotFound", name, err)
		}
		made, err := s.Create(c, rec(pk, "walk", `{"v":9}`))
		if err != nil || made.SK != "walk" {
			t.Fatalf("%s: create = %+v %v, want the key free and the plain sort key back", name, made, err)
		}
		got, err := s.Get(c, pk, "walk")
		if err != nil || string(got.Data) != `{"v":9}` || got.SK != "walk" {
			t.Fatalf("%s: get = %s %v, want its own record", name, got.Data, err)
		}
		if err := s.Delete(c, pk, "walk", 0); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Get(under(t, walkA), pk, "walk")
	if err != nil || string(got.Data) != `{"v":1}` || got.Rev != 1 || got.SK != "walk" {
		t.Fatalf("the walk's record = %+v err %v, want it untouched under the plain sort key", got, err)
	}
	// The walk edits and deletes its own row, not the ordinary one that shares the key, and the
	// ordinary one does not show through afterwards.
	real := mustCreate(t, s, pk, "walk", `{"v":2}`)
	if r, err := s.Replace(under(t, walkA), rec(pk, "walk", `{"v":3}`), 1); err != nil || r.SK != "walk" || r.Rev != 2 {
		t.Fatalf("walk replace = %+v %v", r, err)
	}
	if got, _ := s.Get(ctx(t), pk, "walk"); got.Rev != real.Rev || string(got.Data) != `{"v":2}` {
		t.Fatalf("the ordinary record = %s rev %d, want it untouched", got.Data, got.Rev)
	}
	if err := s.Delete(under(t, walkA), pk, "walk", 2); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get(under(t, walkA), pk, "walk"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("after the walk deleted the record it sees %s %v, want ErrNotFound", got.Data, err)
	}
	unchanged(t, s, pk, "walk", `{"v":2}`)
}
