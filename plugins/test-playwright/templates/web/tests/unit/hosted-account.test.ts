// Starting point (test-playwright). Run with `npm run unit` from web/tests (needs Chromium:
// `npx playwright install chromium`).
//
// The hosted sign-up and sign-in helpers against a stand-in app and provider that behave as the
// real ones do where a spec goes wrong: the app's /sign-in redirects only after it has loaded, and
// the provider changes its address before it swaps the sign-in form for the sign-up form. The
// naive steps fail on it; the helpers pass.
import assert from "node:assert/strict";
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { after, before, beforeEach, describe, it } from "node:test";
import { chromium, type Browser, type Page } from "@playwright/test";
import {
	confirmOnHostedPage,
	expectWrongPasswordRefused,
	signInOnHostedPage,
	signUpOnHostedPage,
} from "../helpers/hosted-account.ts";

const account = { address: "walk@walk.example.test", password: "Pw-Stand-in-1234" };
const DELAY_MS = 600;
const BANNER = "This is a preview environment.";
const HELD = "You signed in, but this browser did not keep the session.";
const WRONG_CODE = "Invalid verification code provided, please try again.";

let browser: Browser;
let app: Server;
let provider: Server;
let appURL = "";
let providerURL = "";
// What the provider was given, as "form:address".
let submitted: string[] = [];

const html = (body: string) => `<!doctype html><meta charset="utf-8"><title>Stand-in</title><body>${body}`;

const SIGN_IN = `<h2>Sign in</h2><form action="/did/sign-in"><input name="username" type="email">
<input name="password" type="password"><button type="submit">Sign in</button></form>
<a href="/signup">Create an account</a>`;
const SIGN_UP = `<h2>Sign up</h2><form action="/did/sign-up"><input name="username" type="email">
<input name="password" type="password"><input name="confirmPassword" type="password"><button type="submit">Sign up</button></form>`;
const CODE = `<h2>Confirm your account</h2><form action="/did/code"><input name="code"><button type="submit">Confirm account</button></form>`;

// The provider as one page: "Create an account" changes the address at once and the form later.
const providerPage = `<main id="screen">${SIGN_IN}</main><script>
document.addEventListener("click", (event) => {
  if (event.target.textContent !== "Create an account") return;
  event.preventDefault();
  history.pushState({}, "", "/signup");
  setTimeout(() => { screen_.innerHTML = ${JSON.stringify(SIGN_UP)}; }, ${DELAY_MS});
});
const screen_ = document.getElementById("screen");
</script>`;

// How each page answers a wrong password. v2 is managed login's markup: no alert role. clean is a
// page that says nothing, with the groups and the empty announcer any page may hold.
const REFUSED = "Incorrect username or password.";
const REFUSALS: Record<string, string> = {
	v2: `<div role="group">Invalid input: ${REFUSED}</div><div aria-live="assertive">, Invalid input: ${REFUSED}</div>`,
	classic: `<p id="loginErrorMessage">${REFUSED}</p>`,
	alert: `<div role="alert">${REFUSED}</div>`,
	clean: `<div role="group">Remember this device</div><div aria-live="assertive"></div>`,
};
const refusingPage = (kind: string) => `<form><div role="group"><label>Email address <input name="username" type="email"></label></div>
<label>Password <input name="password" type="password"></label><button type="submit">Sign in</button></form>
<div role="group">Keep me signed in</div><div aria-live="assertive"></div><div id="said"></div><script>
document.querySelector("form").addEventListener("submit", (event) => {
  event.preventDefault();
  said.innerHTML = ${JSON.stringify(REFUSALS[kind] ?? "")};
});
</script>`;

const listen = (server: Server) =>
	new Promise<number>((resolve) => server.listen(0, () => resolve((server.address() as AddressInfo).port)));

before(async () => {
	browser = await chromium.launch();
	app = createServer((req, res) => {
		const url = new URL(req.url!, appURL);
		const session = /(^|; )session=1/.test(req.headers.cookie ?? "");
		if (url.pathname === "/api/me") {
			res.writeHead(session ? 200 : 401).end("{}");
			return;
		}
		if (url.pathname === "/sign-in" && /(^|; )inapp=1/.test(req.headers.cookie ?? "")) {
			res.writeHead(200, { "Content-Type": "text/html" }).end(html(refusingPage("alert")));
			return;
		}
		if (url.pathname === "/api/auth/callback") {
			res.writeHead(200, { "Set-Cookie": "session=1; Path=/", "Content-Type": "text/html" });
			res.end(`<meta http-equiv="refresh" content="0;url=/">`);
			return;
		}
		res.writeHead(200, { "Content-Type": "text/html" });
		// An app whose sign-in page holds the browser back, as one with an older loop guard does.
		if (url.pathname === "/sign-in" && /(^|; )held=1/.test(req.headers.cookie ?? "")) {
			res.end(html(`<div role="alert"></div><h1>We could not keep you signed in</h1><p role="alert">${HELD}</p>`));
			return;
		}
		if (url.pathname !== "/sign-in") {
			res.end(html("<h1>Home</h1>"));
			return;
		}
		// The provider still holding a session sends the browser straight back.
		const to = /(^|; )provider-session=1/.test(req.headers.cookie ?? "") ? `${appURL}/api/auth/callback` : `${providerURL}/login`;
		// A cookie or environment banner that is an alert, on a page that is about to hand over.
		const banner = /(^|; )banner=1/.test(req.headers.cookie ?? "") ? `<div role="alert">${BANNER}</div>` : "";
		res.end(html(`${banner}<p>Continuing to sign in</p><script>setTimeout(() => location.replace(${JSON.stringify(to)}), ${DELAY_MS})</script>`));
	});
	provider = createServer((req, res) => {
		const url = new URL(req.url!, providerURL);
		if (url.pathname.startsWith("/did/")) {
			const form = url.pathname.slice("/did/".length);
			submitted.push(`${form}:${url.searchParams.get(form === "code" ? "code" : "username")}`);
			if (form === "sign-in") {
				res.writeHead(302, { Location: `${appURL}/api/auth/callback` }).end();
				return;
			}
			const wrong = form === "code" && url.searchParams.get("code") === "000000";
			const next = wrong ? `<div role="alert">${WRONG_CODE}</div>${CODE}` : form === "sign-up" ? CODE : SIGN_IN;
			res.writeHead(200, { "Content-Type": "text/html" }).end(html(next));
			return;
		}
		if (url.pathname === "/refusing") {
			res.writeHead(200, { "Content-Type": "text/html" }).end(html(refusingPage(url.searchParams.get("as") ?? "")));
			return;
		}
		res.writeHead(200, { "Content-Type": "text/html" }).end(html(providerPage));
	});
	appURL = `http://127.0.0.1:${await listen(app)}`;
	providerURL = `http://localhost:${await listen(provider)}`;
});

after(async () => {
	await browser?.close();
	app?.close();
	provider?.close();
});

beforeEach(() => {
	submitted = [];
});

async function withPage(run: (page: Page) => Promise<void>): Promise<void> {
	const context = await browser.newContext({ baseURL: appURL });
	try {
		await run(await context.newPage());
	} finally {
		await context.close();
	}
}

describe("the steps a spec takes without the helpers", () => {
	it("see no form straight after going to /sign-in", () =>
		withPage(async (page) => {
			await page.goto("/sign-in");
			assert.equal(await page.locator("input[name=username]").isVisible(), false);
		}));

	it("fill the sign-in form, which is still showing after Create an account", () =>
		withPage(async (page) => {
			await page.goto("/sign-in");
			await page.getByRole("link", { name: "Create an account" }).click();
			await page.waitForURL(/\/signup/);
			await page.locator("input[name=username]").fill(account.address);
			await page.locator("button[type=submit]").click();
			await page.waitForURL((u) => !u.pathname.startsWith("/signup"));
			assert.deepEqual(submitted, [`sign-in:${account.address}`]);
		}));
});

describe("signUpOnHostedPage", () => {
	it("fills the sign-up form once it is showing and stops at the code screen", () =>
		withPage(async (page) => {
			await page.goto("/sign-in");
			await signUpOnHostedPage(page, account);
			assert.deepEqual(submitted, [`sign-up:${account.address}`]);
			assert.equal(await page.locator("input[name=code]").isVisible(), true);
		}));

	it("types no code for an account the platform confirmed, and types one it was given", () =>
		withPage(async (page) => {
			await page.goto("/sign-in");
			await signUpOnHostedPage(page, account);
			await confirmOnHostedPage(page, { confirmed: true });
			assert.equal(await page.locator("input[name=code]").inputValue(), "");
			assert.equal(submitted.length, 1);
			await confirmOnHostedPage(page, { code: "123456" });
			assert.equal(submitted[1], "code:123456");
		}));
});

describe("confirmOnHostedPage", () => {
	it("quotes the provider's error for a code it refuses", () =>
		withPage(async (page) => {
			await page.goto("/sign-in");
			await signUpOnHostedPage(page, account);
			await assert.rejects(confirmOnHostedPage(page, { code: "000000" }), (err: Error) => {
				assert.match(err.message, /^timed out waiting for the provider to accept the emailed code; the browser is at /);
				assert.ok(err.message.endsWith(`; the page says: ${WRONG_CODE}`), err.message);
				return true;
			});
		}));
});

describe("signInOnHostedPage", () => {
	it("says the app's own sign-in page held back, and what it says", () =>
		withPage(async (page) => {
			await page.context().addCookies([{ name: "held", value: "1", url: appURL }]);
			await page.goto("/sign-in");
			await assert.rejects(signInOnHostedPage(page, account, appURL), (err: Error) => {
				const want = `the app's own /sign-in page did not hand over to the provider; it says: ${HELD} (timed out`;
				assert.ok(err.message.startsWith(want), err.message);
				return true;
			});
		}));

	it("waits past an alert banner on a sign-in page that is about to hand over", () =>
		withPage(async (page) => {
			await page.context().addCookies([{ name: "banner", value: "1", url: appURL }]);
			await page.goto("/sign-in");
			await page.getByRole("alert").waitFor();
			await signInOnHostedPage(page, account, appURL);
			assert.deepEqual(submitted, [`sign-in:${account.address}`]);
		}));

	it("waits for the provider's form, fills it and returns signed in", () =>
		withPage(async (page) => {
			await page.goto("/sign-in");
			await signInOnHostedPage(page, account, appURL);
			assert.deepEqual(submitted, [`sign-in:${account.address}`]);
			assert.equal(new URL(page.url()).pathname, "/");
		}));

	it("fills nothing when the provider still has a session", () =>
		withPage(async (page) => {
			await page.context().addCookies([{ name: "provider-session", value: "1", url: appURL }]);
			await page.goto("/sign-in");
			await signInOnHostedPage(page, account, appURL);
			assert.deepEqual(submitted, []);
			assert.equal(new URL(page.url()).pathname, "/");
		}));

	it("names what it was waiting for", () =>
		withPage(async (page) => {
			await page.goto("/");
			await assert.rejects(signInOnHostedPage(page, account, appURL), /waiting for the provider's sign-in form or the app signed in/);
		}));
});

describe("expectWrongPasswordRefused", () => {
	for (const kind of ["v2", "classic", "alert"]) {
		it(`reads the ${kind} refusal, the same for any address`, () =>
			withPage(async (page) => {
				await page.goto(`${providerURL}/refusing?as=${kind}`);
				assert.equal(await expectWrongPasswordRefused(page, account.address, appURL), REFUSED);
				await page.goto(`${providerURL}/refusing?as=${kind}`);
				assert.equal(await expectWrongPasswordRefused(page, "nobody@walk.example.test", appURL), REFUSED);
			}));
	}

	it("reads the refusal of the app's own form", () =>
		withPage(async (page) => {
			await page.context().addCookies([{ name: "inapp", value: "1", url: appURL }]);
			await page.goto("/sign-in");
			assert.equal(await expectWrongPasswordRefused(page, account.address, appURL), REFUSED);
		}));

	it("does not read a group or an empty announcer as a refusal", () =>
		withPage(async (page) => {
			await page.goto(`${providerURL}/refusing?as=clean`);
			await assert.rejects(expectWrongPasswordRefused(page, account.address, appURL), (err: Error) => {
				assert.match(err.message, /^timed out waiting for the wrong password to be refused/);
				assert.doesNotMatch(err.message, /the page says/);
				return true;
			});
		}));
});
