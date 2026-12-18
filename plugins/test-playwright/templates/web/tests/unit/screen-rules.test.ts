// Starting point (test-playwright). Run with `npm run unit` from web/tests.
import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { authFor, CODE_CONTEXT_SELECTOR, onApp, safeOpenPath, sourceTextProblem, settledTitle, titleProblem, type TitlePage } from "../helpers/screen-rules.ts";

describe("titleProblem", () => {
	it("accepts a short name", () => {
		assert.equal(titleProblem("Claims queue"), "");
		assert.equal(titleProblem("  Home  "), "");
	});
	it("refuses an empty title", () => {
		assert.match(titleProblem(""), /no <title>/);
		assert.match(titleProblem("   "), /no <title>/);
	});
	it("refuses a title over 60 characters", () => {
		assert.match(titleProblem("x".repeat(61)), /61 characters/);
		assert.equal(titleProblem("x".repeat(60)), "");
	});
	it("refuses prose of more than one sentence", () => {
		assert.match(titleProblem("Solitaire. A classic card game. Have fun"), /prose/);
		assert.equal(titleProblem("Solitaire. A card game"), "");
	});
});

describe("onApp", () => {
	it("judges only http(s) pages on the app origin", () => {
		assert.equal(onApp("http://localhost:3000/a", "http://localhost:3000"), true);
		assert.equal(onApp("http://localhost:3001/a", "http://localhost:3000"), false);
		assert.equal(onApp("https://idp.example/login", "http://localhost:3000"), false);
	});
	it("refuses non-http schemes and unparseable urls", () => {
		assert.equal(onApp("about:blank", ""), false);
		assert.equal(onApp("javascript:alert(1)", ""), false);
		assert.equal(onApp("not a url", ""), false);
	});
	it("judges every http(s) page when the origin is unknown", () => {
		assert.equal(onApp("https://anywhere.example/", ""), true);
	});
});

describe("safeOpenPath", () => {
	it("accepts a path on the app's own origin", () => {
		assert.equal(safeOpenPath("/confirm?code=123"), "/confirm?code=123");
	});
	it("refuses anything a browser would read as another host", () => {
		for (const bad of ["//evil.example/x", "/\\evil.example", "https://evil.example/", "confirm", "", undefined, 7]) {
			assert.equal(safeOpenPath(bad), undefined, String(bad));
		}
	});
	it("refuses control characters and tab or newline tricks", () => {
		assert.equal(safeOpenPath("/a\n//evil.example"), undefined);
		assert.equal(safeOpenPath("/\t/evil.example"), undefined);
	});
});

describe("authFor", () => {
	const auth = { Authorization: "Bearer t" };
	it("adds the identity to a request to the app's origin only", () => {
		assert.deepEqual(authFor("http://localhost:3000/api/x", "http://localhost:3000", { a: "1" }, auth), {
			a: "1",
			Authorization: "Bearer t",
		});
		assert.equal(authFor("https://cdn.example/x.js", "http://localhost:3000", {}, auth), undefined);
		assert.equal(authFor("http://localhost:3001/", "http://localhost:3000", {}, auth), undefined);
	});
	it("never sends a bearer when the origin is unknown", () => {
		assert.equal(authFor("http://localhost:3000/", "", {}, auth), undefined);
	});
	it("does not overwrite an Authorization header the request already carries", () => {
		const got = authFor("http://localhost:3000/", "http://localhost:3000", { authorization: "Bearer own" }, auth);
		assert.equal(got, undefined);
	});
});

describe("sourceTextProblem", () => {
	it("refuses a line that starts with //", () => {
		assert.match(sourceTextProblem(["// Starting point: the claims header"]), /source text/);
		assert.match(sourceTextProblem(["  //TODO fix this"]), /source text/);
	});
	it("refuses a block of comment lines in one text node", () => {
		assert.match(sourceTextProblem(["\n// one\n// two\n"]), /source text/);
	});
	it("refuses a line that starts with /*", () => {
		assert.match(sourceTextProblem(["/* styles for the header */"]), /source text/);
	});
	it("refuses an HTML comment marker", () => {
		assert.match(sourceTextProblem(["Welcome <!-- todo -->"]), /source text/);
	});
	it("accepts ordinary text", () => {
		assert.equal(sourceTextProblem(["Claims queue", "Welcome back, Alice"]), "");
		assert.equal(sourceTextProblem([]), "");
	});
	it("accepts // in the middle of a sentence", () => {
		assert.equal(sourceTextProblem(["Pick a // b from the list"]), "");
		assert.equal(sourceTextProblem(["Use 1/2 or 3 * 4"]), "");
	});
	it("accepts urls", () => {
		assert.equal(sourceTextProblem(["See https://example.com/docs for more"]), "");
		assert.equal(sourceTextProblem(["http://localhost:3000/a"]), "");
		assert.equal(sourceTextProblem(["//cdn.example.com/x.js"]), "");
	});
	it("leaves code samples and editable regions to the extraction, which skips them", () => {
		// The page extraction (visibleTextChunks in journey.ts) drops text under these elements
		// before this rule sees it, so a code sample in <pre> never reaches sourceTextProblem.
		for (const el of ["pre", "code", "textarea", "input", "[contenteditable]"]) {
			assert.ok(CODE_CONTEXT_SELECTOR.split(", ").some((s) => s.startsWith(el)), el);
		}
		assert.match(CODE_CONTEXT_SELECTOR, /contenteditable\]:not\(\[contenteditable=false\]\)/);
	});
});

// A scripted page: each wait moves it on to the next {url, title} it reports.
function scripted(states: { url: string; title: string | Error }[]): TitlePage & { polls: number } {
	let i = 0;
	const page = {
		polls: 0,
		url: () => states[Math.min(i, states.length - 1)].url,
		title: async () => {
			const t = states[Math.min(i, states.length - 1)].title;
			if (t instanceof Error) throw t;
			return t;
		},
		waitForLoadState: async () => {},
		waitForTimeout: async () => {
			page.polls++;
			i++;
		},
	};
	return page;
}

describe("settledTitle", () => {
	const app = "https://app.example";
	const loading = "Loading https://app.example/api/auth/login?next=%2Fbookings";

	it("returns a settled title at once", async () => {
		const page = scripted([{ url: `${app}/`, title: "Bookings" }]);
		assert.equal(await settledTitle(page, app), "Bookings");
		assert.equal(page.polls, 0);
	});
	it("waits out a pending navigation's Loading placeholder", async () => {
		const page = scripted([
			{ url: `${app}/sign-in`, title: loading },
			{ url: `${app}/sign-in`, title: loading },
			{ url: `${app}/sign-in`, title: "Sign in" },
		]);
		assert.equal(await settledTitle(page, app), "Sign in");
		assert.equal(page.polls, 2);
	});
	it("waits out an SPA shell's empty title before hydration", async () => {
		const page = scripted([
			{ url: `${app}/`, title: "" },
			{ url: `${app}/`, title: "  " },
			{ url: `${app}/`, title: "Home" },
		]);
		assert.equal(await settledTitle(page, app), "Home");
	});
	it("skips the screen when the pending navigation leaves the app's origin", async () => {
		const page = scripted([
			{ url: `${app}/sign-in`, title: loading },
			{ url: "https://idp.example/login", title: "Sign in - Cognito" },
		]);
		assert.equal(await settledTitle(page, app), undefined);
	});
	it("never judges a Loading title that does not clear", async () => {
		const page = scripted([{ url: `${app}/sign-in`, title: loading }]);
		assert.equal(await settledTitle(page, app), undefined);
	});
	it("still reports a title that stays empty on the app", async () => {
		const page = scripted([{ url: `${app}/`, title: "" }]);
		assert.equal(await settledTitle(page, app), "");
	});
	it("returns undefined when the page has no document to ask", async () => {
		const page = scripted([{ url: `${app}/`, title: new Error("Execution context was destroyed") }]);
		assert.equal(await settledTitle(page, app), undefined);
	});
});
