package email

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"webapp/internal/gateway"
)

// The typed local stand-in for the gateway's email service, for a run under ALBITOR_LOCAL=1.
//
// The real gateway refuses a send whose values are not exactly the template's placeholders: a
// missing, extra or wrongly typed one is 400 invalid_variable, and an unknown template is 404
// unknown_template. A stand-in that accepts anything passes every local walk and fails every send
// once deployed, so this one holds the same line. What it checks against is the file the platform
// writes at compose and refreshes on every build whose email picks change, email-templates.json:
// {"templates":[{"id":"...","variables":[{"name":"...","type":"text|number|link"}]}]}. A link value
// must be on the app's own host (AppOriginEnv, else LocalOrigin), by the gateway's own rule. It
// approximates the gateway's other rules, it is not a copy of them: it checks names, types and
// shape, not the length or the control characters of a text, so a send it passes can still be
// refused once deployed.
// Never write that file by hand and never copy its names into code another way: read what the
// file says, so a rename in the platform is a failing local send, not a surprise in production.

const (
	// EmailsFile is where the platform writes the confirmed templates, from the repository root.
	EmailsFile = "email-templates.json"
	// EmailsFileEnv names the file explicitly, for a run whose working directory is not inside the
	// repository.
	EmailsFileEnv = "EMAIL_TEMPLATES_FILE"

	codeInvalidVariable = "invalid_variable"
	codeUnknownTemplate = "unknown_template"
)

// Template is one confirmed template of the platform's emails file.
type Template struct {
	ID        string     `json:"id"`
	Variables []Variable `json:"variables"`
}

// Variable is one placeholder a send must carry: its name and type (text, number or link).
type Variable struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// RegisterLocal registers the typed email stand-in on c: SendTemplatedEmail answers a sent
// disposition when the variables are exactly the template's, and the gateway's own refusal
// otherwise. It does nothing on a deployed client, so main calls it unconditionally. getenv is
// os.Getenv in main, and gives the app's address as it does to NewLinks; wd is where the search for
// the emails file starts ("" for the working directory). The file is read on every send, so a
// refreshed one needs no restart. A missing or unreadable file refuses each send 500 with what to
// do, never accepts it: a stand-in that cannot check must not pass.
func RegisterLocal(c *gateway.Client, getenv func(string) string, wd string) {
	var n atomic.Int64
	c.StandIn(Service, "SendTemplatedEmail", func(_ context.Context, req json.RawMessage) (any, error) {
		var in struct {
			TemplateID string            `json:"TemplateId"`
			To         string            `json:"To"`
			Variables  map[string]string `json:"Variables"`
		}
		if err := json.Unmarshal(req, &in); err != nil || in.TemplateID == "" || in.To == "" {
			return nil, &gateway.Error{Status: http.StatusBadRequest, Code: "bad_request"}
		}
		templates, err := LoadTemplates(getenv, wd)
		if err != nil {
			return nil, &gateway.Error{Status: http.StatusInternalServerError, Code: "local_stand_in_unconfigured", Detail: err.Error()}
		}
		if err := CheckSend(templates, appOrigin(getenv), in.TemplateID, in.Variables); err != nil {
			return nil, err
		}
		return map[string]string{"MessageId": fmt.Sprintf("local-%d", n.Add(1)), "Disposition": string(Sent)}, nil
	})
}

// LoadTemplates reads the platform's emails file: the one EmailsFileEnv names, else the first
// EmailsFile found walking up from wd (the working directory when "").
func LoadTemplates(getenv func(string) string, wd string) ([]Template, error) {
	path := strings.TrimSpace(getenv(EmailsFileEnv))
	if path == "" {
		dir := wd
		if dir == "" {
			var err error
			if dir, err = os.Getwd(); err != nil {
				return nil, fmt.Errorf("email: no working directory to find %s from: %w", EmailsFile, err)
			}
		}
		for {
			p := filepath.Join(dir, filepath.FromSlash(EmailsFile))
			if _, err := os.Stat(p); err == nil {
				path = p
				break
			}
			up := filepath.Dir(dir)
			if up == dir {
				return nil, fmt.Errorf("email: %s not found above %s: the platform writes it at compose, so a repository without it has no confirmed templates (set %s to point at it)", EmailsFile, wd, EmailsFileEnv)
			}
			dir = up
		}
	}
	raw, err := os.ReadFile(path) //nolint:gosec // the platform's own file, named by the app's environment.
	if err != nil {
		return nil, fmt.Errorf("email: read %s: %w", path, err)
	}
	var f struct {
		Templates []Template `json:"templates"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("email: %s is not the platform's emails file: %w", path, err)
	}
	return f.Templates, nil
}

// CheckSend holds a send to the platform's confirmed templates as the gateway does: an unknown
// template is 404 unknown_template; a missing, extra or wrongly typed value, or a
// link off origin's host, is 400 invalid_variable. Both are *gateway.Error, so Classify reads them as the real answers.
func CheckSend(templates []Template, origin, id string, vars map[string]string) error {
	i := slices.IndexFunc(templates, func(t Template) bool { return t.ID == id })
	if i < 0 {
		return &gateway.Error{Status: http.StatusNotFound, Code: codeUnknownTemplate, Detail: fmt.Sprintf("%q is not a confirmed template", id)}
	}
	bad := func(format string, args ...any) error {
		return &gateway.Error{Status: http.StatusBadRequest, Code: codeInvalidVariable, Detail: fmt.Sprintf(format, args...)}
	}
	declared := map[string]bool{}
	for _, v := range templates[i].Variables {
		declared[v.Name] = true
	}
	for name := range vars {
		if !declared[name] {
			return bad("%q is not a placeholder of this template", name)
		}
	}
	for _, v := range templates[i].Variables {
		val, ok := vars[v.Name]
		if !ok {
			return bad("%q is missing", v.Name)
		}
		if err := checkValue(v.Type, val, strings.TrimPrefix(origin, "https://")); err != nil {
			return bad("%q: %v", v.Name, err)
		}
	}
	return nil
}

func checkValue(typ, v, appHost string) error {
	switch typ {
	case "text":
		if strings.TrimSpace(v) == "" || strings.ContainsAny(v, "\r\n\t") || strings.Contains(v, "://") {
			return errors.New("text must be one non-empty line with no link")
		}
	case "number":
		if !numberPattern.MatchString(v) {
			return errors.New("number must be a non-negative integer or plain decimal")
		}
	case "link":
		if utf8.RuneCountInString(v) > MaxVarRunes || !linkAllowed(v, appHost) {
			return errors.New("link must be an https link on the app's own address: build it with Links.To from " +
				AppOriginEnv + ", never from a request header")
		}
	default:
		return fmt.Errorf("unknown placeholder type %q", typ)
	}
	return nil
}
