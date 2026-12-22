package email

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The address of a link in a mail comes from one setting, never from a request. The platform sets
// AppOriginEnv on every function (HTTP, scheduled and queue), and the gateway accepts a link only
// on that host. A request's Host or X-Forwarded-Host header can name an internal host, which the
// gateway refuses (400 invalid_variable), and a schedule or a queue consumer has no request.

const (
	// AppOriginEnv holds the app's own address, "https://<host>" with no trailing slash. With a
	// customer's own domain it is still the platform's host, which is the one the gateway accepts.
	AppOriginEnv = "STACK_APP_ORIGIN"
	// LocalOrigin stands in for it under ALBITOR_LOCAL=1 when it is unset. The name is reserved
	// and never resolves.
	LocalOrigin = "https://app.invalid"
)

// Links builds the links the app's mails carry. Make one in main and pass it to whatever sends.
type Links struct{ origin string }

// NewLinks reads the app's address through getenv (os.Getenv in main). It never fails, so an app
// with the setting missing still starts: each send that carries a link is refused before the call.
func NewLinks(getenv func(string) string) Links { return Links{origin: appOrigin(getenv)} }

// To is a link to path, which starts with "/", on the app's own address.
func (l Links) To(path string) Var {
	if l.origin == "" {
		return Var{err: errors.New(AppOriginEnv + " is not set, so there is no address to link to")}
	}
	return link(l.origin, path)
}

// appOrigin is the setting, else LocalOrigin for a local run, else "".
func appOrigin(getenv func(string) string) string {
	if v := strings.TrimSpace(getenv(AppOriginEnv)); v != "" {
		return v
	}
	if strings.TrimSpace(getenv("ALBITOR_LOCAL")) == "1" && getenv("AWS_LAMBDA_FUNCTION_NAME") == "" {
		return LocalOrigin
	}
	return ""
}

// link joins an origin and a path, and holds the result to the gateway's rule, so a wrong one
// fails here, not by reaching a stranger.
func link(origin, path string) Var {
	host, ok := strings.CutPrefix(origin, "https://")
	if !ok || host == "" || strings.ContainsAny(host, "/?#@: ") {
		return Var{err: errors.New(AppOriginEnv + " must be https://<host>")}
	}
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return Var{err: errors.New("link path must start with a single /")}
	}
	s := origin + path
	if utf8.RuneCountInString(s) > MaxVarRunes {
		return Var{err: fmt.Errorf("link is over %d characters", MaxVarRunes)}
	}
	if !linkAllowed(s, host) {
		return Var{err: errors.New("link path must be a clean URL path with no spaces, encoded or not")}
	}
	return Var{value: s}
}

// linkAllowed is the gateway's rule for a link value: an https URL whose host is the app's
// (compared without case), with no port, user, space or hidden character, written as a URL parser
// would write it back.
func linkAllowed(raw, appHost string) bool {
	if appHost == "" || hidden(raw) {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" {
		return false
	}
	if hidden(u.Path) || hidden(u.Fragment) {
		return false
	}
	if q, err := url.PathUnescape(u.RawQuery); err != nil || hidden(q) {
		return false
	}
	return u.Host == u.Hostname() && strings.EqualFold(u.Host, appHost) && u.String() == raw
}

func hidden(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	})
}
