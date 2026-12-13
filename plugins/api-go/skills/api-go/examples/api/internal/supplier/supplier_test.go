package supplier

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// documentedResponse is the supplier's documented 200 body for GET /lookups/{reference}, copied
// from its documentation: exactly the documented fields and no others. Do not add a field to
// make a test or a screen pass. If the app needs a value the supplier does not return, that is
// a gap in the plan to report, and the fixture stays as documented.
const documentedResponse = `{"reference":"R-100","status":"active","due":"2026-01-15"}`

func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestNewFailsClearlyWhenTheBaseURLIsUnset(t *testing.T) {
	for _, env := range []map[string]string{{}, {EnvBaseURL: "  "}} {
		if _, err := New(envOf(env)); err == nil || !strings.Contains(err.Error(), EnvBaseURL+" is not set") {
			t.Errorf("env %v: err = %v, want %q named", env, err, EnvBaseURL+" is not set")
		}
	}
	if _, err := New(envOf(map[string]string{EnvBaseURL: "example.test/api"})); err == nil {
		t.Error("a base URL with no scheme was accepted")
	}
}

func TestLocalRunWithNoCredentialServesAMarkedSampleNeverANotConfiguredError(t *testing.T) {
	c, err := New(envOf(map[string]string{"ALBITOR_LOCAL": "1"}))
	if err != nil {
		t.Fatalf("a local run with no credential must not fail as not configured: %v", err)
	}
	rec, err := c.Fetch(context.Background(), "R-100")
	if err != nil || !rec.Sample || rec.Reference == "" {
		t.Fatalf("rec %+v, err %v: want a sample record", rec, err)
	}
	if !errors.Is(rec.Persistable(), ErrSample) {
		t.Error("a sample is never persistable")
	}
}

func TestLocalRunWithTheCredentialCallsTheLiveSupplier(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(documentedResponse))
	}))
	t.Cleanup(srv.Close)
	c, err := New(envOf(map[string]string{"ALBITOR_LOCAL": "1", EnvAPIKey: "k", EnvBaseURL: srv.URL}))
	if err != nil {
		t.Fatal(err)
	}
	rec, err := c.Fetch(context.Background(), "R-100")
	if err != nil || rec.Sample {
		t.Fatalf("rec %+v, err %v: want a real record", rec, err)
	}
}

func TestTheFixtureHasOnlyTheDocumentedFields(t *testing.T) {
	dec := json.NewDecoder(bytes.NewReader([]byte(documentedResponse)))
	dec.DisallowUnknownFields()
	var l Lookup
	if err := dec.Decode(&l); err != nil {
		t.Fatalf("the fixture carries a field Lookup (the documented response) lacks: %v", err)
	}
}

func serve(t *testing.T, status int, body string) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/lookups/R-100" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	c, err := New(envOf(map[string]string{EnvBaseURL: srv.URL + "/"}))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestGetReadsTheDocumentedResponse(t *testing.T) {
	got, err := serve(t, http.StatusOK, documentedResponse).Get(context.Background(), "R-100")
	if err != nil {
		t.Fatal(err)
	}
	if got != (Lookup{Reference: "R-100", Status: "active", Due: "2026-01-15"}) {
		t.Errorf("got %+v", got)
	}
}

func TestAMissingDocumentedFieldIsAnErrorNotAZeroValue(t *testing.T) {
	_, err := serve(t, http.StatusOK, `{"reference":"R-100","due":"2026-01-15"}`).Get(context.Background(), "R-100")
	if err == nil || !strings.Contains(err.Error(), `"status"`) {
		t.Errorf("err = %v, want the missing field named", err)
	}
}

func TestNotFoundIsAnAnswer(t *testing.T) {
	_, err := serve(t, http.StatusNotFound, "").Get(context.Background(), "R-100")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestAServerErrorFromTheSupplierIsUnavailable(t *testing.T) {
	_, err := serve(t, http.StatusServiceUnavailable, "").Get(context.Background(), "R-100")
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v, want ErrUnavailable", err)
	}
}

func TestAnUndecodableBodyIsNotUnavailable(t *testing.T) {
	_, err := serve(t, http.StatusOK, `{"reference":`).Get(context.Background(), "R-100")
	if err == nil || errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v, want an app error that is not ErrUnavailable", err)
	}
}

func TestTheUnavailableBodyCarriesItsCode(t *testing.T) {
	if got := UnavailableBody()["code"]; got != "supplier_unavailable" {
		t.Errorf("code = %q", got)
	}
}
