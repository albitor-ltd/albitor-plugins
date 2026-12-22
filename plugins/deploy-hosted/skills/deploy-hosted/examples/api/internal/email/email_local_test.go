package email

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"webapp/internal/gateway"
)

const emailsJSON = `{"templates":[{"id":"invitation","variables":[
 {"name":"inviter_name","type":"text"},{"name":"accept_link","type":"link"}]},
 {"id":"digest","variables":[{"name":"count","type":"number"}]},
 {"id":"plain","variables":[]}]}`

// localRun is the environment of a local run with no address configured.
func localRun(k string) string {
	if k == "ALBITOR_LOCAL" {
		return "1"
	}
	return ""
}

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
	c, err := gateway.Open(localRun)
	if err != nil {
		t.Fatal(err)
	}
	RegisterLocal(c, localRun, wd)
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
		"inviter_name": Text("Sam"), "accept_link": NewLinks(localRun).To("/join"),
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
	link := NewLinks(localRun).To("/join")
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

func TestLocalStandInRefusesALinkOffTheAppsAddress(t *testing.T) {
	s := localSender(t, emailsJSON)
	for _, origin := range []string{"https://localhost", "https://abc.lambda-url.eu-west-2.on.aws", "https://app.example.org"} {
		_, err := s.Send(context.Background(), "invitation", "p@example.org", Vars{
			"inviter_name": Text("Sam"), "accept_link": link(origin, "/join"),
		})
		wantGateway(t, err, http.StatusBadRequest, "invalid_variable")
		var ge *gateway.Error
		if errors.As(err, &ge) && !strings.Contains(ge.Detail, AppOriginEnv) {
			t.Errorf("%s: detail %q does not name the setting", origin, ge.Detail)
		}
	}
}

func TestCheckSendComparesTheHostAsTheGatewayDoes(t *testing.T) {
	templates := []Template{{ID: "t", Variables: []Variable{{Name: "l", Type: "link"}}}}
	for value, ok := range map[string]bool{
		"https://shop.example.org/o?x=1#f": true,
		"https://SHOP.example.org/o":       true,
		"https://shop.example.org":         true,
		"https://shop.example.org:443/o":   false,
		"https://shop.example.org./o":      false,
		"https://www.shop.example.org/o":   false,
		"https://user@shop.example.org/o":  false,
		"http://shop.example.org/o":        false,
		"HTTPS://shop.example.org/o":       false,
		"https://shop.example.org/a%0Ab":   false,
		"https://localhost:8080/o":         false,
		"https://x.eu-west-2.on.aws/join":  false,
	} {
		err := CheckSend(templates, "https://shop.example.org", "t", map[string]string{"l": value})
		if (err == nil) != ok {
			t.Errorf("%s: err = %v, want accepted %v", value, err, ok)
		}
	}
}
