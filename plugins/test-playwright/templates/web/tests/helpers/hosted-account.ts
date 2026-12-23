// Starting point (test-playwright). Signing a new account up, and in, on the identity provider's
// hosted page (Cognito managed login), for a journey spec on a deployed app.
//
// USE THESE, NOT CLICK-THEN-FILL. The hosted page is another application: it changes its address
// before it swaps its form, so a fill straight after "Create an account" lands in the sign-in form
// that is still showing; and the app's /sign-in page redirects after it has loaded, so a
// `isVisible()` straight after `page.goto("/sign-in")` answers false and the sign-in is skipped.
// These wait for the form that is really there.
import { test, type Locator, type Page } from "@playwright/test";
import { isAuthPlumbing, isForeignHost, isSignInRoute, withoutQuery } from "./hosted-signin.ts";
import type { WalkVerification } from "./mailbox-contract.ts";

export type HostedAccount = { address: string; password: string };

// SELF-CONTAINED ON PURPOSE: an app seeded by an earlier version of this harness gets this file as a
// new one and keeps its own older helpers, so this imports only what those have always had.

// Cognito managed login's pages. Sign-up and code confirmation are written for managed login only:
// the sign-up form is recognised by its second password field.
const HOSTED_USERNAME = "input[name=username]:visible";
const HOSTED_PASSWORD = "input[name=password]:visible";
const HOSTED_SUBMIT = 'button[type="submit"]:visible, input[name="signInSubmitButton"]:visible';
const HOSTED_ERROR = '#loginErrorMessage:visible, .errorMessage-customizable:visible, [role="alert"]:visible';
const SIGN_IN_STEP_MS = 5_000;
// Long enough for a cold start. Each helper extends the test's timeout by its own waits, so a stuck
// step still fails by naming what it waited for.
const HOSTED_WAIT_MS = 20_000;

// fillSecret sets a password without Playwright's fill(), which prints it in the report's step title.
async function fillSecret(field: Locator, secret: string): Promise<void> {
	await field.evaluate(
		(el, value) => {
			const input = el as HTMLInputElement;
			const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set;
			set?.call(input, value);
			input.dispatchEvent(new Event("input", { bubbles: true }));
			input.dispatchEvent(new Event("change", { bubbles: true }));
		},
		secret,
		{ timeout: SIGN_IN_STEP_MS },
	);
}

// Only the sign-up form asks for the password twice.
const CONFIRM_FIELD = "input[name=confirmPassword]:visible";
const CREATE_ACCOUNT = /create an account|sign up/i;
// Where the provider asks for the emailed code, after a sign-up.
const CODE_FIELD = "input[name=code]:visible";
const POLL_MS = 250;

const shows = (page: Page, selector: string) => page.locator(selector).first().isVisible().catch(() => false);

// The app's own origin, when the browser is on a page of the app that is neither /sign-in nor the
// auth plumbing: a place a sign-in ends.
function appPage(base: string, current: string): boolean {
	if (!/^https?:/.test(current)) return false;
	const now = new URL(current);
	return !isForeignHost(base, current) && !isAuthPlumbing(now) && !isSignInRoute(now);
}

async function signedIn(page: Page, base: string): Promise<boolean> {
	if (!appPage(base, page.url())) return false;
	const res = await page.request.get(new URL("/api/me", base).href).catch(() => undefined);
	return res?.status() === 200;
}

// What the page's alerts say, or "": empty alert regions say nothing.
async function alertText(page: Page): Promise<string> {
	const alerts = page.locator(HOSTED_ERROR).filter({ hasText: /\S/ });
	const said = await alerts.allInnerTexts().catch(() => []);
	return said.map((text) => text.trim()).join(" / ");
}

// Gives the running test the time a helper's own waits may take, as the walk mailbox does, so a
// stuck wait ends before the test's timeout and its message is the one reported.
function allowFor(waits: number): void {
	try {
		const current = test.info().timeout;
		if (current > 0) test.setTimeout(current + waits * HOSTED_WAIT_MS);
	} catch {
		// Not inside a running test: nothing to extend.
	}
}

// until polls `check` until it answers something. An alert never ends the wait early (a banner can
// sit on a page that is about to move on); a wait that runs out says what it was waiting for, where
// the browser is and what that page's alerts say. `base` is the app, when the wait is on it.
async function until<T>(page: Page, what: string, check: () => Promise<T | undefined>, base?: string): Promise<T> {
	const deadline = Date.now() + HOSTED_WAIT_MS;
	for (;;) {
		const got = await check();
		if (got !== undefined) return got;
		if (Date.now() >= deadline) break;
		await page.waitForTimeout(POLL_MS);
	}
	const at = withoutQuery(page.url());
	const said = await alertText(page);
	const waited = `timed out waiting for ${what}; the browser is at ${at}`;
	if (!said) throw new Error(waited);
	const onSignIn = base && /^https?:/.test(page.url()) && !isForeignHost(base, page.url()) && isSignInRoute(new URL(page.url()));
	throw new Error(
		onSignIn
			? `the app's own /sign-in page did not hand over to the provider; it says: ${said} (${waited})`
			: `${waited}; the page says: ${said}`,
	);
}

// The base the app is on: the config's baseURL, which a relative goto resolves against.
function appBaseURL(baseURL: string | undefined): string {
	const base = baseURL || (process.env.ALBITOR_JOURNEY_BASE_URL || "").trim();
	if (!base) throw new Error("no app address: pass the test's baseURL");
	return base;
}

// signUpOnHostedPage registers `account` as a new visitor. Call it once the browser is on its way to
// the provider (after clicking the app's "Sign up", or `page.goto("/sign-in")`): it waits for the
// provider's form, moves to the sign-up form, waits until that form is the one showing, fills and
// submits it, and returns when the provider asks for the emailed code (or has sent the browser back
// to the app). It types no code: pass `awaitVerification()`'s answer to `confirmOnHostedPage`.
export async function signUpOnHostedPage(page: Page, account: HostedAccount): Promise<void> {
	allowFor(3);
	const first = await until(page, "the provider's sign-in or sign-up form", async () => {
		if (await shows(page, CONFIRM_FIELD)) return "sign-up";
		return (await shows(page, HOSTED_USERNAME)) && (await shows(page, HOSTED_PASSWORD)) ? "sign-in" : undefined;
	});
	if (first === "sign-in") {
		await page.getByRole("link", { name: CREATE_ACCOUNT }).first().click({ timeout: SIGN_IN_STEP_MS });
	}
	await until(page, "the provider's sign-up form (a second password field)", async () =>
		(await shows(page, CONFIRM_FIELD)) ? true : undefined,
	);

	const password = page.locator(HOSTED_PASSWORD).first();
	const confirm = page.locator(CONFIRM_FIELD).first();
	try {
		await page.locator(HOSTED_USERNAME).first().fill(account.address, { timeout: SIGN_IN_STEP_MS });
		await fillSecret(password, account.password);
		await fillSecret(confirm, account.password);
		await page.locator(HOSTED_SUBMIT).first().click({ timeout: SIGN_IN_STEP_MS });
		const provider = new URL(page.url()).origin;
		await until(page, "the provider to take the sign-up and ask for the emailed code", async () => {
			if (await shows(page, CODE_FIELD)) return true;
			if (isForeignHost(provider, page.url())) return true;
			return undefined;
		});
	} catch (err) {
		// No failure snapshot may hold the password.
		await fillSecret(password, "").catch(() => {});
		await fillSecret(confirm, "").catch(() => {});
		throw err;
	}
}

// confirmOnHostedPage acts on what `awaitVerification()` answered after signUpOnHostedPage: it types
// a `code` into the provider's code screen, or opens the app's `open` link. `confirmed` and
// `followed` mean the account is already confirmed, so it types nothing. Sign in after it.
export async function confirmOnHostedPage(page: Page, sent: WalkVerification): Promise<void> {
	if (sent.open) {
		await page.goto(sent.open);
		return;
	}
	if (!sent.code) return;
	allowFor(2);
	await until(page, "the provider's code field", async () =>
		(await shows(page, CODE_FIELD)) ? true : undefined,
	);
	const provider = new URL(page.url()).origin;
	await page.locator(CODE_FIELD).first().fill(sent.code, { timeout: SIGN_IN_STEP_MS });
	await page.locator(HOSTED_SUBMIT).first().click({ timeout: SIGN_IN_STEP_MS });
	await until(page, "the provider to accept the emailed code", async () => {
		if (isForeignHost(provider, page.url())) return isAuthPlumbing(new URL(page.url())) ? undefined : true;
		if (await shows(page, CODE_FIELD)) return undefined;
		return (await shows(page, HOSTED_PASSWORD)) ? true : undefined;
	});
}

// signInOnHostedPage signs `account` in. Call it after `page.goto("/sign-in")` or a click on the
// app's "Sign in", with the test's `baseURL`. It waits for whichever comes first, the provider's
// sign-in form or the app signed in (the provider still had a session, so no form appears), fills
// the form only if it shows, and returns on a page of the app where GET /api/me answers 200.
export async function signInOnHostedPage(page: Page, account: HostedAccount, baseURL?: string): Promise<void> {
	const base = appBaseURL(baseURL);
	allowFor(2);
	const landed = await until(page, "the provider's sign-in form or the app signed in", async () => {
		if (await signedIn(page, base)) return "app";
		// The sign-up form has these fields too.
		const form = (await shows(page, HOSTED_USERNAME)) && (await shows(page, HOSTED_PASSWORD));
		return form && isForeignHost(base, page.url()) && !(await shows(page, CONFIRM_FIELD)) ? "form" : undefined;
	}, base);
	if (landed === "app") return;

	const password = page.locator(HOSTED_PASSWORD).first();
	try {
		await page.locator(HOSTED_USERNAME).first().fill(account.address, { timeout: SIGN_IN_STEP_MS });
		await fillSecret(password, account.password);
		await page.locator(HOSTED_SUBMIT).first().click({ timeout: SIGN_IN_STEP_MS });
		await until(page, "the app signed in after the provider's sign-in form", async () => {
			return (await signedIn(page, base)) ? true : undefined;
		}, base);
	} catch (err) {
		await fillSecret(password, "").catch(() => {});
		throw err;
	}
}
