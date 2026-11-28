package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// The local stand-in for the gateway, for a run under ALBITOR_LOCAL=1.
//
// A gateway-backed route has no local path unless the app gives it one: the real gateway needs
// the deployed function's role and ALBITOR_SERVICES_URL, so a client built only when that is set
// leaves the route answering 503 "not configured" on every local boot, and the app cannot be
// seeded, walked or verified. The platform's local boot fails such a route as a product defect.
//
// Open returns this client under ALBITOR_LOCAL=1 (and refuses on a deployed function, as the
// local queue does). Each feature then registers what its operations answer:
//
//	svc.StandIn("translate", "TranslateText", func(ctx context.Context, req json.RawMessage) (any, error) {
//		return map[string]string{"TranslatedText": "[local] translated"}, nil
//	})
//
// A stand-in is a small, deterministic answer in the real response's shape, written to what the
// feature reads. It is not a copy of the service, and it makes no network call. CreateUploadSlot
// and Upload are built in (the bytes are kept in memory, LocalUpload reads them back), so a
// stand-in for a job start can find its input. An operation with no stand-in answers
// *Error 501 no_local_stand_in, which names it: add one rather than gating the route on the URL.

const (
	// CodeNoLocalStandIn is the answer of an operation that has no stand-in under ALBITOR_LOCAL=1.
	CodeNoLocalStandIn = "no_local_stand_in"
	// localSlotURL prefixes the URL of a local upload slot.
	localSlotURL = "local://slot/"
)

// StandIn answers one operation locally: req is the request JSON as Call was given it, and the
// returned value is encoded as the response. Return a *Error to rehearse a refusal.
type StandIn func(ctx context.Context, req json.RawMessage) (any, error)

type localServices struct {
	mu      sync.Mutex
	handler map[string]StandIn
	uploads map[string][]byte
}

func openLocal(env func(string) string) (*Client, error) {
	if env("AWS_LAMBDA_FUNCTION_NAME") != "" {
		return nil, errors.New("gateway: ALBITOR_LOCAL=1 on a deployed function: refusing the local stand-in")
	}
	l := &localServices{handler: map[string]StandIn{}, uploads: map[string][]byte{}}
	l.handler["*/CreateUploadSlot"] = func(_ context.Context, req json.RawMessage) (any, error) {
		var in slotRequest
		if err := json.Unmarshal(req, &in); err != nil || in.ContentType == "" || in.MaxBytes <= 0 {
			return nil, &Error{Status: http.StatusBadRequest, Code: "bad_request"}
		}
		b := make([]byte, 12)
		_, _ = rand.Read(b)
		h := "local-" + hex.EncodeToString(b)
		return slotResponse{UploadHandle: h, URL: localSlotURL + h, ExpiresAt: time.Now().Add(5 * time.Minute).UTC().Format(time.RFC3339)}, nil
	}
	return &Client{local: l}, nil
}

// Local reports whether c is the local stand-in client.
func (c *Client) Local() bool { return c.local != nil }

// StandIn registers the local answer for service/operation. It does nothing on a deployed
// client, so a feature registers its stand-ins unconditionally and the same code runs both ways.
func (c *Client) StandIn(service, operation string, f StandIn) {
	if c.local == nil {
		return
	}
	c.local.mu.Lock()
	defer c.local.mu.Unlock()
	c.local.handler[service+"/"+operation] = f
}

// LocalUpload returns the bytes Upload kept for a local slot's handle, for a stand-in to read.
func (c *Client) LocalUpload(handle string) ([]byte, bool) {
	if c.local == nil {
		return nil, false
	}
	c.local.mu.Lock()
	defer c.local.mu.Unlock()
	b, ok := c.local.uploads[handle]
	return b, ok
}

func (l *localServices) keep(handle string, data []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.uploads[handle] = append([]byte(nil), data...)
}

func (l *localServices) call(ctx context.Context, service, operation string, body []byte, resp any) error {
	l.mu.Lock()
	f, ok := l.handler[service+"/"+operation]
	if !ok {
		f, ok = l.handler["*/"+operation]
	}
	l.mu.Unlock()
	if !ok {
		return &Error{Status: http.StatusNotImplemented, Code: CodeNoLocalStandIn, Detail: fmt.Sprintf("%s/%s has no local stand-in", service, operation)}
	}
	out, err := f(ctx, json.RawMessage(body))
	if err != nil {
		return err
	}
	if resp == nil {
		return nil
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return fmt.Errorf("gateway: encode local response: %w", err)
	}
	if err := json.Unmarshal(raw, resp); err != nil {
		return fmt.Errorf("gateway: decode response: %w", err)
	}
	return nil
}
