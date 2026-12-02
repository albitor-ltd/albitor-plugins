package gateway

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestModelComesFromTheEnvironmentAndFailsWhenMissing(t *testing.T) {
	got, err := Model(env(map[string]string{ModelEnv: " an-alias "}))
	if err != nil || got != "an-alias" {
		t.Fatalf("Model = %q, %v", got, err)
	}
	if _, err := Model(env(nil)); !errors.Is(err, ErrModelNotConfigured) {
		t.Fatalf("missing BEDROCK_MODEL: %v", err)
	}
}

func TestModelsSplitsAndTrims(t *testing.T) {
	got := Models(env(map[string]string{ModelsEnv: "a, b,,c"}))
	if len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Fatalf("Models = %v", got)
	}
	if len(Models(env(nil))) != 0 {
		t.Fatal("no declared models must be empty")
	}
}

func TestUserMessageForRefusals(t *testing.T) {
	nd := fmt.Errorf("wrapped: %w", &Error{Status: http.StatusForbidden, Code: "not_declared"})
	if !NotDeclared(nd) || !Refused(nd) {
		t.Fatal("not_declared must be a refusal")
	}
	for name, err := range map[string]error{
		"not_declared": nd,
		"forbidden":    &Error{Status: http.StatusForbidden, Code: "service_disabled"},
		"credits":      ErrCreditsExhausted,
		"daily":        &Error{Status: http.StatusPaymentRequired, Code: CodeCapReached, Limit: "daily"},
	} {
		msg, ok := UserMessage(err)
		if !ok || msg == "" {
			t.Errorf("%s: no user message", name)
		}
		if !Refused(err) {
			t.Errorf("%s: a queue consumer must treat it as failed", name)
		}
	}
	if _, ok := UserMessage(&Error{Status: 500, Code: "upstream_error"}); ok {
		t.Fatal("a fault is not a refusal")
	}
	if _, ok := UserMessage(errors.New("boom")); ok {
		t.Fatal("a plain error is not a refusal")
	}
}
