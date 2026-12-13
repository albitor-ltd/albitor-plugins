// Package supplier is a worked example of calling an external supplier's HTTP API. Rename the
// package, the type and the fields to the supplier's own, taking every field from its documented
// response.
package supplier

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// EnvBaseURL names the config entry holding the supplier's base URL. Declare it in albitor.yaml
// `config` (not secret) with the value the person gave. It has no default in code: a URL guessed
// from memory is a wrong host that reads like a network fault.
const EnvBaseURL = "SUPPLIER_BASE_URL"

// EnvAPIKey names the secret holding the supplier's credential. Rename it to the supplier's own.
const EnvAPIKey = "SUPPLIER_API_KEY"

// Lookup is the supplier's documented response, field for field. Add a field only when the
// supplier's documentation gives it. Both fields are required: a response without one is an
// error, not a zero value, so a gap shows on the first call rather than in the deployed walk.
type Lookup struct {
	Reference string `json:"reference"`
	Status    string `json:"status"`
	Due       string `json:"due"` // a calendar date, 2006-01-02
}

// Client calls the supplier. Build it with New.
type Client struct {
	base   string
	http   *http.Client
	sample bool
}

// New reads the base URL from getenv (pass os.Getenv) and fails clearly when it is unset or not an
// absolute http(s) URL. Call it at start, or on first use, so a missing entry is named.
//
// The one rule for a local run: under ALBITOR_LOCAL=1 with no credential, the client serves a
// sample (Fetch returns a Record marked Sample) instead of failing, so no route answers 503 "not
// configured" locally; with the credential it calls the live supplier. Deployed, with no
// ALBITOR_LOCAL, a missing base URL still fails clearly.
func New(getenv func(string) string) (*Client, error) {
	if getenv("ALBITOR_LOCAL") == "1" && strings.TrimSpace(getenv(EnvAPIKey)) == "" {
		return &Client{sample: true}, nil
	}
	raw := strings.TrimRight(strings.TrimSpace(getenv(EnvBaseURL)), "/")
	if raw == "" {
		return nil, errors.New(EnvBaseURL + " is not set")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%s is not an absolute http(s) URL", EnvBaseURL)
	}
	return &Client{base: raw, http: &http.Client{Timeout: 10 * time.Second}}, nil
}

// Fetch is Get wrapped as the app's Record: a sample record from the documented example body when the
// client is in its local no-credential mode, a real one otherwise. Routes call Fetch, so a sample
// is marked on every path and Persistable refuses it.
func (c *Client) Fetch(ctx context.Context, reference string) (Record, error) {
	if c.sample {
		return LoadFixture([]byte(SampleBody), time.Now())
	}
	l, err := c.Get(ctx, reference)
	if err != nil {
		return Record{}, err
	}
	return Real(l), nil
}

// Get fetches one record by reference. A 404 is ErrNotFound; a transport failure (timeout, refused
// connection) or a 5xx is ErrUnavailable; any other non-200 is an error, and so is a body the app
// cannot decode (an app fault, never reported as the supplier being unavailable).
func (c *Client) Get(ctx context.Context, reference string) (Lookup, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/lookups/"+url.PathEscape(reference), nil)
	if err != nil {
		return Lookup{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return Lookup{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return Lookup{}, ErrNotFound
	default:
		if resp.StatusCode >= 500 {
			return Lookup{}, fmt.Errorf("%w: answered %d", ErrUnavailable, resp.StatusCode)
		}
		return Lookup{}, fmt.Errorf("supplier answered %d", resp.StatusCode)
	}
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return Lookup{}, fmt.Errorf("supplier response: %w", err)
	}
	for _, field := range []string{"reference", "status", "due"} {
		if _, ok := raw[field]; !ok {
			return Lookup{}, fmt.Errorf("supplier response lacks %q", field)
		}
	}
	var l Lookup
	for field, dst := range map[string]*string{"reference": &l.Reference, "status": &l.Status, "due": &l.Due} {
		if err := json.Unmarshal(raw[field], dst); err != nil {
			return Lookup{}, fmt.Errorf("supplier response field %q: %w", field, err)
		}
	}
	return l, nil
}

// ErrNotFound is the supplier's own "no such record", which is an answer, not a fault.
var ErrNotFound = errors.New("supplier has no such record")

// NoRecordCode is the "code" an app route puts in the JSON body of its own 404 when the supplier
// answered ErrNotFound: {"error": "...", "code": "supplier_no_record"}. The journey tests read it
// to tell the supplier's "no record" from a route that is not there (a bare 404, which is a fault).
const NoRecordCode = "supplier_no_record"

// NoRecordBody is that 404 body. A route does
// `apikit.WriteJSON(w, http.StatusNotFound, supplier.NoRecordBody())` when `errors.Is(err, ErrNotFound)`.
func NoRecordBody() map[string]string {
	return map[string]string{"error": "the supplier has no record for that reference", "code": NoRecordCode}
}

// ErrUnavailable is the supplier itself failing to answer: it timed out, refused the connection or
// answered a 5xx. It is the supplier's fault, not the app's. A decode failure, a missing field or a
// bug in the route is NOT this: those stay plain errors (a 500), so a walk fails on them.
var ErrUnavailable = errors.New("supplier unavailable")

// UnavailableCode is the "code" an app route puts in the JSON body of its answer when the supplier
// was unavailable: {"error": "...", "code": "supplier_unavailable"}. The journey tests read it (with
// supplier_no_record) to record a guessed input the supplier could not answer as unverified; any
// other error, such as a plain 500, fails the walk.
const UnavailableCode = "supplier_unavailable"

// UnavailableBody is that body. A route does
// `apikit.WriteJSON(w, http.StatusBadGateway, supplier.UnavailableBody())` when
// `errors.Is(err, ErrUnavailable)`.
func UnavailableBody() map[string]string {
	return map[string]string{"error": "the supplier did not answer", "code": UnavailableCode}
}
