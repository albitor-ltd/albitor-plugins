package gateway

import (
	"errors"
	"os"
	"strings"
)

// The platform sets these from the models the manifest declares for bedrock under
// services.callable: ModelEnv is the first declared alias, ModelsEnv every
// declared alias, comma-joined in manifest order. Code never writes an alias as a
// literal: the manifest check fails a build that does, and the gateway refuses an
// undeclared model with 403 not_declared.
const (
	ModelEnv  = "BEDROCK_MODEL"
	ModelsEnv = "BEDROCK_MODELS"
)

// ErrModelNotConfigured means BEDROCK_MODEL is unset: the manifest declares no
// bedrock models. It is a build bug, so fail at startup or on the call with this
// text rather than fall back to a model of your own.
var ErrModelNotConfigured = errors.New("gateway: BEDROCK_MODEL is not set; declare models under the bedrock entry of services.callable in the manifest")

// Model returns the model alias to put in a Converse request's modelId. Pass
// os.Getenv. Resolve it once at startup (a missing value then stops the feature
// from being wired) and keep it; never build the alias from a literal.
func Model(getenv func(string) string) (string, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	m := strings.TrimSpace(getenv(ModelEnv))
	if m == "" {
		return "", ErrModelNotConfigured
	}
	return m, nil
}

// Models returns every declared alias, for an app that offers a choice among
// them. It is empty when none is declared.
func Models(getenv func(string) string) []string {
	if getenv == nil {
		getenv = os.Getenv
	}
	var out []string
	for _, m := range strings.Split(getenv(ModelsEnv), ",") {
		if m = strings.TrimSpace(m); m != "" {
			out = append(out, m)
		}
	}
	return out
}

// Refused reports a gateway refusal that retrying cannot fix: the app may not make
// the call (403: not_declared, service_disabled, app_disabled, residency) or has no
// credit or allowance left (402). A queue consumer treats it as a failed job, never
// a successful one.
func Refused(err error) bool { return Unavailable(err) }

// NotDeclared reports a 403 not_declared: the call named a service, feature or
// model the manifest does not declare. It is a build bug; log it with the error
// text and show the end user UserMessage.
func NotDeclared(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == 403 && e.Code == "not_declared"
}

// UserMessage is the text to show an end user for a gateway refusal, and whether
// err was one. It never carries the code, a figure or the word "credits". A daily
// limit names no time here: use DailyLimitReached when the time is wanted.
func UserMessage(err error) (string, bool) {
	switch {
	case err == nil:
		return "", false
	case NotDeclared(err):
		return "This feature is not set up for this app yet, so it cannot run right now.", true
	}
	if _, daily := DailyLimitReached(err); daily {
		return "The daily limit for this feature has been reached. Try again tomorrow.", true
	}
	if Unavailable(err) {
		return "This feature is unavailable right now.", true
	}
	return "", false
}
