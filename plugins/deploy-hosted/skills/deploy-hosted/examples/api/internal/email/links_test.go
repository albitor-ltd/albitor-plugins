package email

import (
	"context"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLinksComeFromTheSetting(t *testing.T) {
	const set = "https://shop.example.org"
	for name, tc := range map[string]struct {
		env  map[string]string
		want string // "" means refused
	}{
		"deployed":           {map[string]string{AppOriginEnv: set, "AWS_LAMBDA_FUNCTION_NAME": "f"}, set + "/o/1"},
		"local, unset":       {map[string]string{"ALBITOR_LOCAL": "1"}, LocalOrigin + "/o/1"},
		"local, set":         {map[string]string{"ALBITOR_LOCAL": "1", AppOriginEnv: set}, set + "/o/1"},
		"unset":              {nil, ""},
		"deployed, unset":    {map[string]string{"AWS_LAMBDA_FUNCTION_NAME": "f"}, ""},
		"deployed, as local": {map[string]string{"AWS_LAMBDA_FUNCTION_NAME": "f", "ALBITOR_LOCAL": "1"}, ""},
		"not https":          {map[string]string{AppOriginEnv: "http://localhost:5173"}, ""},
		"trailing slash":     {map[string]string{AppOriginEnv: set + "/"}, ""},
	} {
		v := NewLinks(env(tc.env)).To("/o/1")
		if v.value != tc.want || (v.err == nil) != (tc.want != "") {
			t.Errorf("%s: %q, %v; want %q", name, v.value, v.err, tc.want)
		}
	}
}

func TestSendWithTheSettingUnsetFailsBeforeTheCall(t *testing.T) {
	f := &fake{}
	links := NewLinks(env(map[string]string{"AWS_LAMBDA_FUNCTION_NAME": "f"}))
	_, err := newSender(t, f).Send(context.Background(), "order-receipt", "a@example.org", Vars{"track": links.To("/o")})
	if err == nil || !strings.Contains(err.Error(), AppOriginEnv) {
		t.Fatalf("err = %v, want one naming %s", err, AppOriginEnv)
	}
	if f.calls != 0 {
		t.Fatalf("the gateway was called %d times", f.calls)
	}
}

func TestLinkPathMayHoldNoSpaces(t *testing.T) {
	for _, path := range []string{"/a b", "/a%20b", "/a?q=b%20c", "/a\nb"} {
		v := link("https://shop.example.org", path)
		if v.err == nil || !strings.Contains(v.err.Error(), "no spaces") {
			t.Errorf("%q: err = %v, want the no-spaces refusal", path, v.err)
		}
	}
}
