package compose

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// fakeAWS is an `aws` that records every call and answers from files, so the scripts the deploy
// target ships can be run end to end with no account:
//
//	params/<name>  the SSM parameter's value (a missing file is ParameterNotFound)
//	denied/<name>  the parameter read fails with AccessDenied
//	users          usernames that already exist in the pool, one per line
//	status/<user>  admin-get-user's UserStatus for a user (a missing file is UserNotFoundException)
//	denied/get-user, denied/update-user  that call fails with AccessDenied
//	broken/update-user  that call fails with another error
//	stays-unconfirmed  a temporary password leaves an UNCONFIRMED user as it is; without it the user
//	               moves to FORCE_CHANGE_PASSWORD
//
//	groups         admin-add-user-to-group appends "<user> <group>" lines to this file
//	seeded         the same for the reserved platform-seeded group, kept apart so "who is in which
//	               role" reads as it always did
//
// admin-set-user-password's request file is copied to set.log, because that file is the only place
// the password may be.
const fakeAWS = `#!/usr/bin/env bash
echo "$*" >>"$FAKE/calls.log"
arg() { local want="$1"; shift; while [ $# -gt 0 ]; do [ "$1" = "$want" ] && { echo "$2"; return; }; shift; done; }
case "$1 $2" in
  "ssm get-parameter")
    name="$(basename "$(arg --name "$@")")"
    if [ -e "$FAKE/denied/$name" ]; then echo "An error occurred (AccessDeniedException)" >&2; exit 254; fi
    if [ ! -e "$FAKE/params/$name" ]; then echo "An error occurred (ParameterNotFound)" >&2; exit 254; fi
    cat "$FAKE/params/$name"
    ;;
  "cognito-idp admin-create-user")
    user="$(arg --username "$@")"
    if [ -z "$user" ]; then
      req="$(arg --cli-input-json "$@" | sed 's#^file://##')"
      user="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["Username"])' "$req")"
      cat "$req" >>"$FAKE/create.log"
      echo >>"$FAKE/create.log"
    fi
    if grep -qx "$user" "$FAKE/users" 2>/dev/null; then echo "An error occurred (UsernameExistsException)" >&2; exit 254; fi
    echo "$user" >>"$FAKE/users"
    ;;
  "cognito-idp admin-set-user-password")
    req="$(arg --cli-input-json "$@" | sed 's#^file://##')"
    cat "$req" >>"$FAKE/set.log"
    echo >>"$FAKE/set.log"
    user="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["Username"])' "$req")"
    if [ "$(cat "$FAKE/status/$user" 2>/dev/null)" = "UNCONFIRMED" ] && [ ! -e "$FAKE/stays-unconfirmed" ]; then
      echo FORCE_CHANGE_PASSWORD >"$FAKE/status/$user"
    fi
    ;;
  "cognito-idp admin-add-user-to-group")
    if [ "$(arg --group-name "$@")" = "platform-seeded" ]; then
      echo "$(arg --username "$@")" >>"$FAKE/seeded"
    else
      echo "$(arg --username "$@") $(arg --group-name "$@")" >>"$FAKE/groups"
    fi
    ;;
  "cognito-idp admin-update-user-attributes")
    if [ -e "$FAKE/denied/update-user" ]; then echo "An error occurred (AccessDeniedException)" >&2; exit 254; fi
    if [ -e "$FAKE/broken/update-user" ]; then echo "An error occurred (InternalErrorException)" >&2; exit 254; fi
    ;;
  "cognito-idp admin-get-user")
    if [ -e "$FAKE/denied/get-user" ]; then echo "An error occurred (AccessDeniedException)" >&2; exit 254; fi
    user="$(arg --username "$@")"
    [ -e "$FAKE/status/$user" ] || { echo "An error occurred (UserNotFoundException)" >&2; exit 254; }
    cat "$FAKE/status/$user"
    ;;
  *) echo "unexpected aws call: $*" >&2; exit 99 ;;
esac
`

type scriptRun struct {
	dir    string
	out    string
	err    error
	output string
}

// runScript runs one shipped script against a fake aws. files seeds the fake's state.
func runScript(t *testing.T, script string, files map[string]string, args ...string) *scriptRun {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "aws"), []byte(fakeAWS), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return execScript(t, dir, script, args...)
}

// execScript runs script once in a directory runScript prepared, so a second call is a rerun.
func execScript(t *testing.T, dir, script string, args ...string) *scriptRun {
	t.Helper()
	bin := filepath.Join(dir, "bin")
	ghOut := filepath.Join(dir, "gh_output")
	cmd := exec.Command("bash", append([]string{filepath.Join(byoaDir(t), "templates", "scripts", script)}, args...)...)
	cmd.Env = append(os.Environ(),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"FAKE="+dir, "GITHUB_REPOSITORY=acme/tracker", "GITHUB_OUTPUT="+ghOut)
	out, err := cmd.CombinedOutput()
	status, _ := os.ReadFile(ghOut)
	return &scriptRun{dir: dir, out: strings.TrimSpace(string(status)), err: err, output: string(out)}
}

func (r *scriptRun) read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.dir, name))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

const testPool = "eu-west-2_AbCdEf123"

// testSegment is deliberately not the repository name the harness sets (acme/tracker): the path
// segment is what the platform wrote, not what GitHub calls the repository.
const testSegment = "tracker-app"

var bothPasswords = map[string]string{
	"params/ALBITOR_DEMO_ACCOUNT_PASSWORD":     "demo-Pw-0123456789",
	"params/ALBITOR_VERIFIER_ACCOUNT_PASSWORD": "verifier-Pw-0123456789",
}

// TestSeedPlatformAccountsSeedsBothAccountsWithoutPuttingAPasswordOnACommandLine proves the
// seeding ADR-0071 asks of every deploy: both accounts created without email, each with its own
// permanent password, and neither password in any argument another process could list.
func TestSeedPlatformAccountsSeedsBothAccountsWithoutPuttingAPasswordOnACommandLine(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", bothPasswords, testPool, testSegment)
	if r.err != nil {
		t.Fatalf("seed failed: %v\n%s", r.err, r.output)
	}
	if r.out != "seed_status=seeded\nseeded_roles=" {
		t.Errorf("seed_status = %q, want seeded", r.out)
	}
	users := r.read(t, "users")
	for _, u := range []string{"demo@albitor-demo.invalid", "verifier@albitor-verify.invalid"} {
		if !strings.Contains(users, u) {
			t.Errorf("%s was not created; created: %q", u, users)
		}
	}
	calls := r.read(t, "calls.log")
	if !strings.Contains(calls, "--message-action SUPPRESS") {
		t.Errorf("an account was created without SUPPRESS, so the pool would email a reserved domain:\n%s", calls)
	}
	if !strings.Contains(calls, "/albitor/apps/tracker-app/secrets/ALBITOR_DEMO_ACCOUNT_PASSWORD") ||
		!strings.Contains(calls, "/albitor/apps/tracker-app/secrets/ALBITOR_VERIFIER_ACCOUNT_PASSWORD") {
		t.Errorf("a password was not read from the app's secret path:\n%s", calls)
	}
	for _, pw := range bothPasswords {
		if strings.Contains(calls, pw) || strings.Contains(r.output, pw) {
			t.Errorf("a password reached a command line or the log:\n%s\n%s", calls, r.output)
		}
		if !strings.Contains(r.read(t, "set.log"), pw) {
			t.Errorf("a password never reached admin-set-user-password's request file")
		}
	}
	if !strings.Contains(r.read(t, "set.log"), `"Permanent": true`) {
		t.Errorf("a password was set without Permanent, leaving the account in FORCE_CHANGE_PASSWORD")
	}
}

// TestSeedPlatformAccountsAddsBothAccountsToTheAdminGroupOnly: roles are the platform's job, so the
// demo and verifier accounts land in the declared admin group and nowhere else, and the receipt's
// seeded_roles says so.
func TestSeedPlatformAccountsAddsBothAccountsToTheAdminGroupOnly(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", bothPasswords, testPool, testSegment, "reviewer")
	if r.err != nil {
		t.Fatalf("seed failed: %v\n%s", r.err, r.output)
	}
	if r.out != "seed_status=seeded\nseeded_roles=reviewer" {
		t.Errorf("outputs = %q, want seeded and seeded_roles=reviewer", r.out)
	}
	want := "demo@albitor-demo.invalid reviewer\nverifier@albitor-verify.invalid reviewer\n"
	if got := r.read(t, "groups"); got != want {
		t.Errorf("group memberships = %q, want %q", got, want)
	}
	// Re-running (the accounts now exist) adds them again, which Cognito accepts.
	files := map[string]string{"users": "demo@albitor-demo.invalid\nverifier@albitor-verify.invalid\n"}
	for k, v := range bothPasswords {
		files[k] = v
	}
	r = runScript(t, "seed-platform-accounts.sh", files, testPool, testSegment, "reviewer")
	if r.err != nil || r.out != "seed_status=seeded\nseeded_roles=reviewer" || r.read(t, "groups") != want {
		t.Errorf("a re-run = %v %q %q", r.err, r.out, r.read(t, "groups"))
	}
}

// TestSeedPlatformAccountsGivesEachRoleItsOwnAccountInItsOwnGroupOnly (auth@2): every declared group
// gets one account of its own holding that group and no other. The demo account is not given the
// other groups, and seeded_roles lists every role whose account was seeded.
func TestSeedPlatformAccountsGivesEachRoleItsOwnAccountInItsOwnGroupOnly(t *testing.T) {
	files := map[string]string{
		"params/ALBITOR_ROLE_ADMIN_ACCOUNT_PASSWORD":         "admin-Pw-0123456789",
		"params/ALBITOR_ROLE_FIELD_OFFICER_ACCOUNT_PASSWORD": "field-Pw-0123456789",
	}
	for k, v := range bothPasswords {
		files[k] = v
	}
	r := runScript(t, "seed-platform-accounts.sh", files, testPool, testSegment, "admin", "admin,field-officer")
	if r.err != nil {
		t.Fatalf("seed failed: %v\n%s", r.err, r.output)
	}
	if r.out != "seed_status=seeded\nseeded_roles=admin,field-officer" {
		t.Errorf("outputs = %q", r.out)
	}
	want := "demo@albitor-demo.invalid admin\nverifier@albitor-verify.invalid admin\n" +
		"admin@albitor-role.invalid admin\nfield-officer@albitor-role.invalid field-officer\n"
	if got := r.read(t, "groups"); got != want {
		t.Errorf("group memberships = %q, want %q", got, want)
	}
	if got := r.read(t, "set.log"); !strings.Contains(got, "field-Pw-0123456789") {
		t.Errorf("the role account's own password was not set")
	}
	if strings.Contains(r.read(t, "calls.log"), "field-Pw-0123456789") {
		t.Error("a role password reached a command line")
	}
}

// A role whose password parameter is missing is a loud skip: it is not claimed, the deploy does not
// fail, and seed_status keeps its demo and verifier vocabulary.
func TestSeedPlatformAccountsClaimsOnlyTheRolesItSeeded(t *testing.T) {
	files := map[string]string{"params/ALBITOR_ROLE_ADMIN_ACCOUNT_PASSWORD": "admin-Pw-0123456789"}
	for k, v := range bothPasswords {
		files[k] = v
	}
	r := runScript(t, "seed-platform-accounts.sh", files, testPool, testSegment, "admin", "admin,reviewer")
	if r.err != nil || r.out != "seed_status=seeded\nseeded_roles=admin" {
		t.Errorf("= %v %q", r.err, r.out)
	}
	if !strings.Contains(r.output, "::warning title=seed-skipped::") || strings.Contains(r.read(t, "groups"), "reviewer") {
		t.Errorf("a missing role password was not a loud skip:\n%s", r.output)
	}
	// With no admin account of its own the admin group is still claimed through demo and verifier.
	r = runScript(t, "seed-platform-accounts.sh", bothPasswords, testPool, testSegment, "admin", "admin,reviewer")
	if r.err != nil || r.out != "seed_status=seeded\nseeded_roles=admin" {
		t.Errorf("no role passwords = %v %q", r.err, r.out)
	}
}

func TestSeedPlatformAccountsRefusesARoleThatIsNotAGroupName(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", bothPasswords, testPool, testSegment, "admin", "admin,Bad_Role")
	if r.err == nil || strings.Contains(r.read(t, "calls.log"), "admin-create-user") {
		t.Errorf("a bad role was accepted: %v", r.err)
	}
}

// TestSeedPlatformAccountsClaimsNoRoleWhenAnAccountIsSkipped: seeded_roles is the group only when
// both accounts were seeded and added; a skipped account leaves it empty.
func TestSeedPlatformAccountsClaimsNoRoleWhenAnAccountIsSkipped(t *testing.T) {
	cases := map[string]struct {
		files  map[string]string
		status string
	}{
		"verifier missing": {map[string]string{"params/ALBITOR_DEMO_ACCOUNT_PASSWORD": "demo-Pw-0123456789"}, "seed_status=skipped_unprovisioned:verifier\nseeded_roles="},
		"demo missing":     {map[string]string{"params/ALBITOR_VERIFIER_ACCOUNT_PASSWORD": "v-Pw-0123456789"}, "seed_status=skipped_unprovisioned:demo\nseeded_roles="},
	}
	for name, c := range cases {
		r := runScript(t, "seed-platform-accounts.sh", c.files, testPool, testSegment, "reviewer")
		if r.err != nil || r.out != c.status {
			t.Errorf("%s: %v %q, want %q", name, r.err, r.out, c.status)
		}
	}
}

// TestSeedPlatformAccountsWithoutAnAdminGroupAddsNobody: an app with no groups has one kind of
// account, so no group call is made and seeded_roles is empty.
func TestSeedPlatformAccountsWithoutAnAdminGroupAddsNobody(t *testing.T) {
	for _, args := range [][]string{{testPool, testSegment}, {testPool, testSegment, ""}} {
		r := runScript(t, "seed-platform-accounts.sh", bothPasswords, args...)
		if r.err != nil || r.out != "seed_status=seeded\nseeded_roles=" {
			t.Errorf("args %q = %v %q", args, r.err, r.out)
		}
		if got := r.read(t, "groups"); got != "" {
			t.Errorf("a role group call was made with no admin group:\n%s", got)
		}
	}
	r := runScript(t, "seed-platform-accounts.sh", bothPasswords, testPool, testSegment, "Bad;Group")
	if r.err == nil || r.read(t, "calls.log") != "" {
		t.Errorf("a malformed group reached the cli: %v", r.err)
	}
}

// TestSeedPlatformAccountsIsIdempotent: the second deploy finds both accounts and resets them.
func TestSeedPlatformAccountsIsIdempotent(t *testing.T) {
	files := map[string]string{"users": "demo@albitor-demo.invalid\nverifier@albitor-verify.invalid\n"}
	for k, v := range bothPasswords {
		files[k] = v
	}
	r := runScript(t, "seed-platform-accounts.sh", files, testPool, testSegment)
	if r.err != nil || r.out != "seed_status=seeded\nseeded_roles=" {
		t.Fatalf("a second seed = %v %q\n%s", r.err, r.out, r.output)
	}
	if strings.Count(r.read(t, "set.log"), `"Permanent": true`) != 2 {
		t.Errorf("an existing account's password was not reset")
	}
}

// TestSeedPlatformAccountsSkipsLoudlyOnlyForAMissingParameter pins the fail-closed split: no
// parameter is a warning the app's owner cannot fix; every other read failure fails the deploy.
func TestSeedPlatformAccountsSkipsLoudlyOnlyForAMissingParameter(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", map[string]string{"params/ALBITOR_VERIFIER_ACCOUNT_PASSWORD": "v-Pw-0123456789"}, testPool, testSegment)
	if r.err != nil {
		t.Fatalf("a missing demo parameter failed the deploy: %v\n%s", r.err, r.output)
	}
	if r.out != "seed_status=skipped_unprovisioned:demo\nseeded_roles=" || !strings.Contains(r.output, "::warning title=seed-skipped::") {
		t.Errorf("status %q, output %q: want a named, annotated skip", r.out, r.output)
	}
	if !strings.Contains(r.read(t, "users"), "verifier@albitor-verify.invalid") {
		t.Error("the verifier was not seeded because the demo parameter was missing")
	}

	denied := map[string]string{"denied/ALBITOR_DEMO_ACCOUNT_PASSWORD": "", "params/ALBITOR_VERIFIER_ACCOUNT_PASSWORD": "v-Pw-0123456789"}
	r = runScript(t, "seed-platform-accounts.sh", denied, testPool, testSegment)
	if r.err == nil {
		t.Fatalf("a denied read was treated as a skip:\n%s", r.output)
	}
	if !strings.Contains(r.read(t, "users"), "verifier@albitor-verify.invalid") {
		t.Error("a failed demo read stopped the verifier being seeded: both are attempted")
	}

	placeholder := map[string]string{"params/ALBITOR_DEMO_ACCOUNT_PASSWORD": "__albitor_pending__", "params/ALBITOR_VERIFIER_ACCOUNT_PASSWORD": "v-Pw-0123456789"}
	r = runScript(t, "seed-platform-accounts.sh", placeholder, testPool, testSegment)
	if r.err != nil || r.out != "seed_status=skipped_unprovisioned:demo\nseeded_roles=" || strings.Contains(r.read(t, "users"), "demo@") {
		t.Errorf("the reservation placeholder was seeded as a password: %v %q", r.err, r.out)
	}
}

// TestSeedPlatformAccountsNeedsNoPoolAndRefusesAnythingElse: an app without auth seeds nothing, and
// a value that is not a pool id never reaches the cli.
func TestSeedPlatformAccountsNeedsNoPoolAndRefusesAnythingElse(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", bothPasswords, "", testSegment)
	if r.err != nil || r.out != "seed_status=no_pool\nseeded_roles=" || r.read(t, "calls.log") != "" {
		t.Errorf("no pool = %v %q calls %q", r.err, r.out, r.read(t, "calls.log"))
	}
	r = runScript(t, "seed-platform-accounts.sh", bothPasswords, "eu-west-2_x; echo pwned", testSegment)
	if r.err == nil || r.read(t, "calls.log") != "" {
		t.Errorf("a malformed pool id reached the cli: %v", r.err)
	}
}

// TestSeedPlatformAccountsFailsLoudlyWithoutTheSecretsSegment: the segment is what the platform
// wrote into deploy.env. Falling back to the repository name would read another path, find no
// parameter and skip quietly, so its absence is a reported failure instead.
func TestSeedPlatformAccountsFailsLoudlyWithoutTheSecretsSegment(t *testing.T) {
	for _, segment := range []string{"", "../escape", "a b", "x;id"} {
		r := runScript(t, "seed-platform-accounts.sh", bothPasswords, testPool, segment)
		if r.err == nil || r.out != "seed_status=failed:no_secrets_segment\nseeded_roles=" || r.read(t, "calls.log") != "" {
			t.Errorf("segment %q: err %v status %q calls %q, want a reported failure with no aws call", segment, r.err, r.out, r.read(t, "calls.log"))
		}
	}
	// No pool is still no pool: the segment only matters when there is something to seed.
	if r := runScript(t, "seed-platform-accounts.sh", bothPasswords, ""); r.err != nil || r.out != "seed_status=no_pool\nseeded_roles=" {
		t.Errorf("no pool and no segment = %v %q", r.err, r.out)
	}
}

// TestDeployWorkflowSeedsOnlyAfterTheApplyAndOnlyOnDev: the seed needs the pool the apply makes,
// runs on the build target alone (Albitor's P6), and comes after the bundle ships, so a failed seed
// cannot leave the new CSP fronting the old shell. The receipt that reports it comes last.
func TestDeployWorkflowSeedsOnlyAfterTheApplyAndOnlyOnDev(t *testing.T) {
	sub := byoaSubject(t)
	s := string(sub.Tree["templates/.github/workflows/deploy.yml"])
	apply, ship, seed, receipt := strings.Index(s, "- name: terraform apply\n"), strings.Index(s, "name: ship the web bundle"), strings.Index(s, "name: seed the platform accounts"), strings.Index(s, "name: print the app url")
	if apply < 0 || ship < apply || seed < ship || receipt < seed {
		t.Fatalf("want apply, ship, seed, receipt in that order (apply %d, ship %d, seed %d, receipt %d)", apply, ship, seed, receipt)
	}
	step := s[seed:receipt]
	if !strings.Contains(step, "if: ${{ env.ENVIRONMENT == 'preview' || env.ENVIRONMENT == 'dev' }}") {
		t.Error("the seed is not limited to the build-target environments")
	}
	if !strings.Contains(step, "scripts/seed-platform-accounts.sh") {
		t.Error("the seed step does not run the managed script")
	}
	if !strings.Contains(step, "output -raw auth_groups") {
		t.Error("the seed step does not hand the script every declared group")
	}
	if !strings.Contains(step, "id: seed") {
		t.Error("the seed step has no id, so its seed_status cannot reach the receipt")
	}
	if regexp.MustCompile(`(?i)password`).MatchString(step[strings.Index(step, "run:"):]) {
		t.Error("the seed step handles a password itself; only the script may")
	}
}

// TestDeployReceiptCarriesWhatThePlatformReads: the platform's sign-in check reads these keys from
// the one receipt line (core.DeployReceipt: url, commit_sha, auth_user_pool_id, auth_client_id,
// seed_status). A key dropped here reads as "no sign-in" and the check goes unverified, so each key
// is pinned, and each reaches the receipt through a job output.
func TestDeployReceiptCarriesWhatThePlatformReads(t *testing.T) {
	sub := byoaSubject(t)
	s := string(sub.Tree["templates/.github/workflows/deploy.yml"])
	start := strings.Index(s, "printf '::notice title=deploy-receipt::")
	if start < 0 {
		t.Fatal("no deploy receipt")
	}
	receipt := s[start : start+strings.Index(s[start:], "\n")]
	for _, key := range []string{"url", "commit_sha", "auth_user_pool_id", "auth_client_id", "seed_status"} {
		if !strings.Contains(receipt, `"`+key+`"`) {
			t.Errorf("the receipt does not carry %q:\n%s", key, receipt)
		}
	}
	for _, out := range []string{"auth_user_pool_id", "auth_client_id", "seed_status"} {
		if !strings.Contains(s, out+": ${{ steps.app_url.outputs."+out+" }}") {
			t.Errorf("the deploy job does not expose %q as an output", out)
		}
		if !strings.Contains(s, "needs.deploy.outputs."+out) {
			t.Errorf("the ship job does not read %q", out)
		}
	}
	if !strings.Contains(s, "steps.seed.outputs.seed_status") {
		t.Error("the receipt's seed_status is not the seed step's")
	}
	if !strings.Contains(s, "ALBITOR_APP_SECRETS_SEGMENT") || !strings.Contains(s, `"$SECRETS_SEGMENT"`) {
		t.Error("the seed is not given the platform-written secrets segment")
	}
}

// TestDeployWorkflowHandsTheLiveShellToTheApply: the apply changes the CSP before the bundle ships,
// so the HTML the bucket serves now (not what an earlier plan expected) is copied out before the
// apply and handed to it, with a first deploy (no bucket in the state) copying nothing.
func TestDeployWorkflowHandsTheLiveShellToTheApply(t *testing.T) {
	sub := byoaSubject(t)
	s := string(sub.Tree["templates/.github/workflows/deploy.yml"])
	read := strings.Index(s, "name: copy the live shell")
	if read < 0 {
		t.Fatal("no step copies the live shell")
	}
	apply := strings.Index(s[read:], "- name: terraform apply\n")
	if apply < 0 {
		t.Fatal("no apply follows the copy of the live shell")
	}
	apply += read
	step := s[read:apply]
	if !strings.Contains(step, `.spa_bucket.value // ""`) || !strings.Contains(step, "--include '*.html'") {
		t.Error("the copy does not take the bucket from the state, tolerating its absence, and copy its HTML")
	}
	if strings.Contains(step, "csp_script_hashes") {
		t.Error("the live hashes come from what the state planned, not what the bucket serves")
	}
	if !strings.Contains(s[apply:], "TF_VAR_previous_web_build_dir: ${{ steps.live_shell.outputs.dir }}") {
		t.Error("the apply is not handed the live shell")
	}
}

const (
	ownerParams = "params/ALBITOR_OWNER_EMAIL"
	ownerPW     = "params/ALBITOR_OWNER_TEMP_PASSWORD"
)

func withOwner(extra map[string]string) map[string]string {
	files := map[string]string{ownerParams: "Ada@Example.com", ownerPW: "Temp-Pw-0123456789"}
	for k, v := range bothPasswords {
		files[k] = v
	}
	for k, v := range extra {
		files[k] = v
	}
	return files
}

// TestSeedPlatformAccountsSeedsTheOwnerWithATemporaryPasswordAndNoEmail: in invite_only the owner
// is created with SUPPRESS, a verified address, the temporary password in the request file only,
// and the admin group. seed_status keeps its vocabulary; owner_status is a key of its own.
func TestSeedPlatformAccountsSeedsTheOwnerWithATemporaryPasswordAndNoEmail(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", withOwner(nil), testPool, testSegment, "admin", "admin", "invite_only")
	if r.err != nil {
		t.Fatalf("seed failed: %v\n%s", r.err, r.output)
	}
	if r.out != "seed_status=seeded\nseeded_roles=admin,admin\nowner_status=seeded" && r.out != "seed_status=seeded\nseeded_roles=admin\nowner_status=seeded" {
		t.Errorf("outputs = %q", r.out)
	}
	if !strings.Contains(r.read(t, "users"), "ada@example.com") {
		t.Errorf("the owner was not created (lower-cased): %q", r.read(t, "users"))
	}
	calls := r.read(t, "calls.log")
	if strings.Contains(calls, "Temp-Pw-0123456789") || strings.Contains(r.output, "Temp-Pw-0123456789") {
		t.Errorf("the temporary password reached a command line or the log:\n%s", calls)
	}
	create := r.read(t, "create.log")
	if !strings.Contains(create, "Temp-Pw-0123456789") || !strings.Contains(create, `"email_verified"`) {
		t.Errorf("the create request lacks the temporary password or a verified address: %s", create)
	}
	if !regexp.MustCompile(`admin-create-user --message-action SUPPRESS --cli-input-json`).MatchString(calls) {
		t.Errorf("the owner was created without SUPPRESS:\n%s", calls)
	}
	if !strings.Contains(r.read(t, "groups"), "ada@example.com admin") {
		t.Errorf("the owner is not in the admin group: %q", r.read(t, "groups"))
	}
	if strings.Contains(r.read(t, "set.log"), "Temp-Pw-0123456789") {
		t.Error("the owner's password was set as permanent: it must stay temporary")
	}
}

// Only the owner joins the user-admin group (the People screen's gate); the platform's fixtures
// never do, and an existing owner is re-ensured in both groups without a password change.
func TestSeedPlatformAccountsPutsOnlyTheOwnerInTheUserAdminGroup(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", withOwner(map[string]string{"params/ALBITOR_VERIFIER_B_ACCOUNT_PASSWORD": "vb-Pw-0123456789"}),
		testPool, testSegment, "admin", "", "invite_only", "user-admins")
	if r.err != nil {
		t.Fatalf("seed failed: %v\n%s", r.err, r.output)
	}
	groups := r.read(t, "groups")
	if !strings.Contains(groups, "ada@example.com admin\n") || !strings.Contains(groups, "ada@example.com user-admins\n") {
		t.Errorf("the owner is not in both groups: %q", groups)
	}
	if strings.Count(groups, "user-admins") != 1 {
		t.Errorf("an account other than the owner joined user-admins: %q", groups)
	}
	r = runScript(t, "seed-platform-accounts.sh", withOwner(map[string]string{"users": "ada@example.com\n"}),
		testPool, testSegment, "admin", "", "invite_only", "user-admins")
	if r.err != nil || !strings.Contains(r.read(t, "groups"), "ada@example.com user-admins") || strings.Contains(r.read(t, "set.log"), "ada@example.com") {
		t.Errorf("an existing owner was not re-ensured in user-admins, or had a password set: %v %q", r.err, r.read(t, "groups"))
	}
}

// People administration is a permission any declared group can hold: the owner joins every listed
// group (and the admin group), once each, and no fixture joins any of them.
func TestSeedPlatformAccountsPutsTheOwnerInEveryUserAdminGroup(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", withOwner(map[string]string{"params/ALBITOR_VERIFIER_B_ACCOUNT_PASSWORD": "vb-Pw-0123456789"}),
		testPool, testSegment, "manager", "manager,owner,staff", "invite_only", "manager,owner")
	if r.err != nil {
		t.Fatalf("seed failed: %v\n%s", r.err, r.output)
	}
	groups := r.read(t, "groups")
	for _, want := range []string{"ada@example.com manager\n", "ada@example.com owner\n"} {
		if strings.Count(groups, want) != 1 {
			t.Errorf("want one %q line, got %q", want, groups)
		}
	}
	if strings.Contains(groups, "ada@example.com staff") || strings.Contains(groups, "verifier-b@albitor-verify.invalid owner") {
		t.Errorf("a group outside the list was joined, or a fixture joined a user-admin group: %q", groups)
	}
}

// An owner who already exists keeps the password they chose: no create succeeds, no password is set.
func TestSeedPlatformAccountsNeverTouchesAnExistingOwner(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", withOwner(map[string]string{"users": "ada@example.com\n"}),
		testPool, testSegment, "admin", "", "invite_only")
	if r.err != nil || !strings.HasSuffix(r.out, "owner_status=exists") {
		t.Fatalf("= %v %q", r.err, r.out)
	}
	if strings.Contains(r.read(t, "set.log"), "Temp-Pw-0123456789") || strings.Contains(r.read(t, "set.log"), "ada@example.com") {
		t.Error("an existing owner's password was touched")
	}
	if !strings.Contains(r.read(t, "groups"), "ada@example.com admin") {
		t.Error("an existing owner was not re-ensured in the admin group")
	}
}

// A platform that has not yet written the owner's parameters is a loud skip, not a red deploy.
func TestSeedPlatformAccountsOwnerAbsentIsASkipNotAFailure(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", bothPasswords, testPool, testSegment, "admin", "", "invite_only")
	if r.err != nil || r.out != "seed_status=seeded\nseeded_roles=admin\nowner_status=absent" {
		t.Fatalf("= %v %q", r.err, r.out)
	}
	if !strings.Contains(r.output, "::warning title=seed-skipped::") {
		t.Errorf("no loud skip:\n%s", r.output)
	}
}

// An unreadable owner parameter is not "missing": it fails the step.
func TestSeedPlatformAccountsOwnerReadDeniedFails(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", withOwner(map[string]string{"denied/ALBITOR_OWNER_TEMP_PASSWORD": ""}),
		testPool, testSegment, "admin", "", "invite_only")
	if r.err == nil {
		t.Errorf("a denied owner read was treated as a skip: %q", r.out)
	}
}

// An open app with no group to manage it has nobody to seed: anyone may register.
func TestSeedPlatformAccountsOpenModeWithoutGroupsSeedsNoOwner(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", withOwner(nil), testPool, testSegment, "", "", "open")
	if r.err != nil || !strings.HasSuffix(r.out, "owner_status=skipped_open") {
		t.Fatalf("= %v %q", r.err, r.out)
	}
	if strings.Contains(r.read(t, "users"), "ada@example.com") {
		t.Error("an owner was created in an open app with no groups")
	}
}

// An open app with an admin group seeds its owner as an invite-only one does: the first sign-up never
// becomes an admin, so nothing else would manage it.
func TestSeedPlatformAccountsOpenModeWithAnAdminGroupSeedsTheOwner(t *testing.T) {
	r := runScript(t, "seed-platform-accounts.sh", withOwner(nil), testPool, testSegment, "admin", "", "open")
	if r.err != nil || !strings.HasSuffix(r.out, "owner_status=seeded") {
		t.Fatalf("= %v %q\n%s", r.err, r.out, r.output)
	}
	if create := r.read(t, "create.log"); !strings.Contains(create, "Temp-Pw-0123456789") || !strings.Contains(create, `"email_verified"`) {
		t.Errorf("the create request lacks the temporary password or a verified address: %s", create)
	}
	if !strings.Contains(r.read(t, "groups"), "ada@example.com admin\n") {
		t.Errorf("the owner is not in the admin group: %q", r.read(t, "groups"))
	}
	if strings.Contains(r.read(t, "calls.log"), "Temp-Pw-0123456789") || strings.Contains(r.output, "Temp-Pw-0123456789") {
		t.Error("the temporary password reached a command line or the log")
	}
}

// In open mode anyone may have registered the owner's address first. What the account's status
// proves decides what the seed may do to it.
func TestSeedPlatformAccountsOpenModeWithAnExistingOwnerAccount(t *testing.T) {
	cases := []struct {
		name        string
		files       map[string]string
		ownerStatus string
		groups      bool
		replaced    bool
		fails       bool
		stuck       bool
	}{
		{name: "confirmed", files: map[string]string{"status/ada@example.com": "CONFIRMED"}, ownerStatus: "exists", groups: true},
		{name: "seeded before", files: map[string]string{"status/ada@example.com": "FORCE_CHANGE_PASSWORD"}, ownerStatus: "exists", groups: true},
		{name: "reset required", files: map[string]string{"status/ada@example.com": "RESET_REQUIRED"}, ownerStatus: "exists", groups: true},
		{name: "unconfirmed", files: map[string]string{"status/ada@example.com": "UNCONFIRMED"}, ownerStatus: "seeded", groups: true, replaced: true},
		{name: "unconfirmed, verify refused", files: map[string]string{"status/ada@example.com": "UNCONFIRMED", "denied/update-user": ""}, ownerStatus: "seeded", groups: true, replaced: true},
		{name: "unconfirmed, still unconfirmed", files: map[string]string{"status/ada@example.com": "UNCONFIRMED", "stays-unconfirmed": ""}, ownerStatus: "absent", replaced: true, stuck: true},
		{name: "another state", files: map[string]string{"status/ada@example.com": "EXTERNAL_PROVIDER"}, ownerStatus: "absent"},
		{name: "status read refused", files: map[string]string{"denied/get-user": ""}, ownerStatus: "absent"},
		{name: "status unreadable", files: nil, ownerStatus: "absent", fails: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := withOwner(c.files)
			files["users"] = "ada@example.com\n"
			r := runScript(t, "seed-platform-accounts.sh", files, testPool, testSegment, "admin", "", "open")
			if (r.err != nil) != c.fails || !strings.HasSuffix(r.out, "owner_status="+c.ownerStatus) {
				t.Fatalf("= %v %q\n%s", r.err, r.out, r.output)
			}
			if got := strings.Contains(r.read(t, "groups"), "ada@example.com admin\n"); got != c.groups {
				t.Errorf("added to the admin group = %v, want %v", got, c.groups)
			}
			calls := r.read(t, "calls.log")
			if strings.Contains(calls, "Temp-Pw-0123456789") || strings.Contains(r.output, "Temp-Pw-0123456789") {
				t.Error("the temporary password reached a command line or the log")
			}
			set := r.read(t, "set.log")
			if got := strings.Contains(set, "ada@example.com"); got != c.replaced {
				t.Errorf("password set = %v, want %v", got, c.replaced)
			}
			if !c.replaced {
				return
			}
			if c.stuck {
				if strings.Contains(calls, "admin-update-user-attributes") || !strings.Contains(r.output, "::warning title=owner-not-added::") {
					t.Errorf("an account that did not move was verified or not warned about:\n%s", r.output)
				}
				return
			}
			if !strings.Contains(set, `"Password": "Temp-Pw-0123456789", "Permanent": false`) {
				t.Errorf("the password was not replaced with the temporary one: %s", set)
			}
			// The stranger's password must be gone before the account is given any power.
			verify := strings.Index(calls, "admin-update-user-attributes --user-pool-id "+testPool+" --username ada@example.com --user-attributes Name=email_verified,Value=true")
			group := strings.Index(calls, "--username ada@example.com --group-name admin")
			last := strings.LastIndex(calls[:group], "admin-set-user-password")
			if verify < 0 || last < strings.Index(calls, "--username ada@example.com --query UserStatus") || verify < last {
				t.Errorf("want status, password, verified, group in that order:\n%s", calls)
			}
		})
	}
}

// A run that stops after replacing an unconfirmed owner's password, before the address is marked
// verified, is finished by the next one.
func TestSeedPlatformAccountsOpenModeRerunVerifiesTheOwner(t *testing.T) {
	files := withOwner(map[string]string{"status/ada@example.com": "UNCONFIRMED", "broken/update-user": ""})
	files["users"] = "ada@example.com\n"
	args := []string{testPool, testSegment, "admin", "", "open"}
	r := runScript(t, "seed-platform-accounts.sh", files, args...)
	if r.err == nil || strings.Contains(r.read(t, "groups"), "ada@example.com") {
		t.Fatalf("the first run = %v, groups %q\n%s", r.err, r.read(t, "groups"), r.output)
	}
	for _, name := range []string{"broken/update-user", "gh_output", "calls.log"} {
		if err := os.Remove(filepath.Join(r.dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	r = execScript(t, r.dir, "seed-platform-accounts.sh", args...)
	if r.err != nil || !strings.HasSuffix(r.out, "owner_status=exists") {
		t.Fatalf("the rerun = %v %q\n%s", r.err, r.out, r.output)
	}
	calls := r.read(t, "calls.log")
	verify := strings.Index(calls, "--username ada@example.com --user-attributes Name=email_verified,Value=true")
	group := strings.Index(calls, "--username ada@example.com --group-name admin")
	if verify < 0 || group < verify {
		t.Errorf("want verified before the group:\n%s", calls)
	}
}

// verifier-b is the second verifier identity: a permanent password, in no group when the app
// declares no lower role than the admin group, and its absence never changes seed_status.
func TestSeedPlatformAccountsSeedsVerifierBWithoutAGroup(t *testing.T) {
	files := map[string]string{"params/ALBITOR_VERIFIER_B_ACCOUNT_PASSWORD": "vb-Pw-0123456789"}
	for k, v := range bothPasswords {
		files[k] = v
	}
	r := runScript(t, "seed-platform-accounts.sh", files, testPool, testSegment, "admin")
	if r.err != nil || r.out != "seed_status=seeded\nseeded_roles=admin" {
		t.Fatalf("= %v %q", r.err, r.out)
	}
	if !strings.Contains(r.read(t, "users"), "verifier-b@albitor-verify.invalid") ||
		!strings.Contains(r.read(t, "set.log"), "vb-Pw-0123456789") {
		t.Error("verifier-b was not seeded with its password")
	}
	if strings.Contains(r.read(t, "groups"), "verifier-b") {
		t.Error("verifier-b joined a group")
	}
	r = runScript(t, "seed-platform-accounts.sh", bothPasswords, testPool, testSegment, "admin")
	if r.err != nil || r.out != "seed_status=seeded\nseeded_roles=admin" {
		t.Errorf("a missing verifier-b changed the status: %v %q", r.err, r.out)
	}
}

// verifier-b is the second identity for "another role is refused" specs (albitor-ltd/albitor#5758),
// so it is never an admin: it joins the lowest declared role that manages nobody (the last group
// in the list that is neither the admin group nor the user-admin group), and claims no role in
// seeded_roles.
func TestSeedPlatformAccountsPutsVerifierBInTheLowestNonManageRole(t *testing.T) {
	files := map[string]string{"params/ALBITOR_VERIFIER_B_ACCOUNT_PASSWORD": "vb-Pw-0123456789"}
	for k, v := range bothPasswords {
		files[k] = v
	}
	cases := []struct {
		name, roles, userAdmin, want string
	}{
		{"last non-admin", "admin,reviewer,viewer", "", "verifier-b@albitor-verify.invalid viewer"},
		{"user-admin group skipped", "admin,reviewer,staff", "staff", "verifier-b@albitor-verify.invalid reviewer"},
		{"admin listed last", "reviewer,admin", "", "verifier-b@albitor-verify.invalid reviewer"},
		{"several user-admin groups skipped", "admin,reviewer,staff,owner", "staff,owner", "verifier-b@albitor-verify.invalid reviewer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := runScript(t, "seed-platform-accounts.sh", files, testPool, testSegment, "admin", tc.roles, "invite_only", tc.userAdmin)
			groups := r.read(t, "groups")
			if !strings.Contains(groups, tc.want+"\n") {
				t.Errorf("groups = %q, want a line %q", groups, tc.want)
			}
			if strings.Contains(groups, "verifier-b@albitor-verify.invalid admin") {
				t.Errorf("verifier-b joined the admin group: %q", groups)
			}
			for _, g := range strings.Split(tc.userAdmin, ",") {
				if g != "" && strings.Contains(groups, "verifier-b@albitor-verify.invalid "+g+"\n") {
					t.Errorf("verifier-b joined the user-admin group %s: %q", g, groups)
				}
			}
		})
	}
	// Only the admin group declared: there is no lower role, so verifier-b holds none.
	r := runScript(t, "seed-platform-accounts.sh", files, testPool, testSegment, "admin", "admin")
	if strings.Contains(r.read(t, "groups"), "verifier-b") {
		t.Errorf("verifier-b joined a group with no lower role: %q", r.read(t, "groups"))
	}
}

// TestSeedPlatformAccountsPutsEveryFixtureInTheSeededGroupAndNobodyElse: the API exempts the
// platform's accounts from a signup_domains list by membership of platform-seeded, so each fixture
// (demo, verifier, verifier-b, every role account) joins it, with or without role groups, and the
// owner (a real person) never does. A re-run adds them again, which is how an account seeded before
// the group existed is brought in.
func TestSeedPlatformAccountsPutsEveryFixtureInTheSeededGroupAndNobodyElse(t *testing.T) {
	files := withOwner(map[string]string{
		"params/ALBITOR_VERIFIER_B_ACCOUNT_PASSWORD":    "vb-Pw-0123456789",
		"params/ALBITOR_ROLE_REVIEWER_ACCOUNT_PASSWORD": "rr-Pw-0123456789",
	})
	r := runScript(t, "seed-platform-accounts.sh", files, testPool, testSegment, "admin", "admin,reviewer", "invite_only", "user-admins")
	if r.err != nil {
		t.Fatalf("seed failed: %v\n%s", r.err, r.output)
	}
	want := "demo@albitor-demo.invalid\nverifier@albitor-verify.invalid\nverifier-b@albitor-verify.invalid\nreviewer@albitor-role.invalid\n"
	if got := r.read(t, "seeded"); got != want {
		t.Errorf("seeded group members = %q, want %q", got, want)
	}
	if strings.Contains(r.read(t, "seeded"), "ada@example.com") {
		t.Error("the owner joined the seeded group")
	}
	// An app with no role groups still seeds its fixtures into it.
	r = runScript(t, "seed-platform-accounts.sh", bothPasswords, testPool, testSegment)
	if r.err != nil || r.read(t, "seeded") != "demo@albitor-demo.invalid\nverifier@albitor-verify.invalid\n" {
		t.Errorf("no role groups: %v %q", r.err, r.read(t, "seeded"))
	}
}
