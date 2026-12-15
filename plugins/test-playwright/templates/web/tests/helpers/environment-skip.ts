// Skip a test whose environment cannot run it, and say so in a way the platform reads.
//
// Use it ONLY for a skip caused purely by where the test runs: no local user pool, no demo
// password, no local identity issuer, no deployed identity provider on a local boot. The platform's
// local verify reads the annotation as "this run could not judge the journey" and credits the
// journey from the deployed preview walk, which has the environment. It raises no finding and does
// not retry. NEVER use it for a feature that is missing or failing, a screen that does not render
// or an API that does not answer: that is the app's or the spec's to mend, and an unmarked
// `test.skip` is read as exactly that.
//
// `t` is the Playwright `test` (or `journey`, `base`): it must be called inside a running test or
// hook, so `info()` is the test's own.

export const ENVIRONMENT_ONLY_SKIP = "environment-only-skip";

export type EnvironmentSkipper = {
	skip(condition: boolean, description: string): void;
	info(): { annotations: { type: string; description?: string }[] };
};

// When `condition` holds, mark the test as environment-only skipped and skip it with `reason`.
// Returns nothing: test.skip throws to end the test.
export function environmentOnlySkip(t: EnvironmentSkipper, condition: boolean, reason: string): void {
	if (!condition) return;
	t.info().annotations.push({ type: ENVIRONMENT_ONLY_SKIP, description: reason });
	t.skip(true, reason);
}
