package email

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"webapp/internal/gateway"
)

const emailsJSON = `{"templates":[{"id":"invitation","variables":[
 {"name":"inviter_name","type":"text"},{"name":"accept_link","type":"link"}]},
 {"id":"digest","variables":[{"name":"count","type":"number"}]},
 {"id":"plain","variables":[]}]}`

// localSender is a Sender over the local gateway client, registered against a repository whose
// platform emails file is emailsJSON, and started in a subdirectory as the api's own run is.
func localSender(t *testing.T, file string) *Sender {
	t.Helper()
	root := t.TempDir()
	if file != "" {
		if err := os.WriteFile(filepath.Join(root, EmailsFile), []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	wd := filepath.Join(root, "api")
	if err := os.MkdirAll(wd, 0o755); err != nil {
		t.Fatal(err)
	}
	c, err := gateway.Open(func(k string) string {
		if k == "ALBITOR_LOCAL" {
			return "1"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	RegisterLocal(c, func(string) string { return "" }, wd)
	s, err := New(c, []string{"invitation", "digest", "plain", "ghost"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func wantGateway(t *testing.T, err error, status int, code string) {
	t.Helper()
	var ge *gateway.Error
	if !errors.As(err, &ge) || ge.Status != status || ge.Code != code {
		t.Fatalf("err = %v, want %d %s", err, status, code)
	}
}

func TestLocalStandInAcceptsExactlyTheConfirmedPlaceholders(t *testing.T) {
	s := localSender(t, emailsJSON)
	res, err := s.Send(context.Background(), "invitation", "p@example.org", Vars{
		"inviter_name": Text("Sam"), "accept_link": Link("https://app.example.org", "/join"),
	})
	if err != nil || res.Disposition != Sent {
		t.Fatalf("exact send = %+v, %v", res, err)
	}
	if _, err := s.Send(context.Background(), "plain", "p@example.org", nil); err != nil {
		t.Fatalf("a template with no variables: %v", err)
	}
}

func TestLocalStandInRefusesWrongNamesTypesAndTemplates(t *testing.T) {
	s := localSender(t, emailsJSON)
	ctx := context.Background()
	link := Link("https://app.example.org", "/join")
	// The names a build once guessed instead of the confirmed ones.
	_, err := s.Send(ctx, "invitation", "p@example.org", Vars{"name": Text("Sam"), "accept_link": link})
	wantGateway(t, err, http.StatusBadRequest, "invalid_variable")
	_, err = s.Send(ctx, "invitation", "p@example.org", Vars{"inviter_name": Text("Sam")}) // missing
	wantGateway(t, err, http.StatusBadRequest, "invalid_variable")
	_, err = s.Send(ctx, "invitation", "p@example.org", Vars{"inviter_name": Text("Sam"), "accept_link": link, "extra": Text("x")})
	wantGateway(t, err, http.StatusBadRequest, "invalid_variable")
	_, err = s.Send(ctx, "invitation", "p@example.org", Vars{"inviter_name": Text("Sam"), "accept_link": Text("not a link")}) // wrong type
	wantGateway(t, err, http.StatusBadRequest, "invalid_variable")
	_, err = s.Send(ctx, "digest", "p@example.org", Vars{"count": Text("three")})
	wantGateway(t, err, http.StatusBadRequest, "invalid_variable")
	_, err = s.Send(ctx, "ghost", "p@example.org", nil) // declared in the manifest, not confirmed
	wantGateway(t, err, http.StatusNotFound, "unknown_template")
	if Classify(err) != OutcomeSkip {
		t.Error("unknown_template must classify as the real gateway's skip")
	}
}

func TestLocalStandInWithNoFileRefusesInsteadOfAccepting(t *testing.T) {
	s := localSender(t, "")
	_, err := s.Send(context.Background(), "plain", "p@example.org", nil)
	wantGateway(t, err, http.StatusInternalServerError, "local_stand_in_unconfigured")
}
