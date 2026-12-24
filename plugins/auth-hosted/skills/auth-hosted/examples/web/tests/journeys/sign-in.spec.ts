// @journey sign-in
// The sign-in journey: a
// signed-out visitor is handed to the API's sign-in (which goes to Cognito's hosted page), a sign-in
// that cannot finish says so and does not loop, the refusal page for an address the app does not
// allow, and a signed-in person's account and deletion screens and its Sign out button. There is no password
// field anywhere in the app, and this spec never types into Cognito's page: the suite's one
// auth.setup.ts signs in there, and every other project here starts from its saved session.
//
// Nothing here deletes an account or ends the suite's session: the calls that would are answered by
// the spec itself.
import { expect, test as base } from "@playwright/test";
import { expectNoA11yViolations } from "../helpers/a11y";
import { test as journey } from "../helpers/journey";
import { environmentOnlySkip } from "../helpers/environment-skip";
import { isForeignHost } from "../helpers/hosted-signin";
import { EMPTY_STORAGE_STATE } from "../helpers/storage-state";

// Whether this walk drives a DEPLOYED app (a preview, or this bundle against a deployed API): the
// same test auth.setup.ts uses. There the identity provider is real and is NEVER stubbed: a stand-in
// page would mean no check ever sees the Cognito managed login the app is delivered with. Only a
// local mock boot, which has no user pool, gets the stand-in.
const deployed = !!((process.env.PLAYWRIGHT_API_ORIGIN || "").trim() || (process.env.ALBITOR_JOURNEY_BASE_URL || "").trim());

// The browser is sent to the API, which sends it to Cognito. Report what it was asked for. Locally,
// stand in for that first request so the spec stays on the app; deployed, only watch it go by.
async function captureLoginRequests(page: import("@playwright/test").Page): Promise<URL[]> {
  const seen: URL[] = [];
  if (deployed) {
    page.on("request", (req) => {
      const u = new URL(req.url());
      if (u.pathname === "/api/auth/login") seen.push(u);
    });
    return seen;
  }
  await page.route("**/api/auth/login**", (route) => {
    seen.push(new URL(route.request().url()));
    return route.fulfill({ status: 200, contentType: "text/html", body: "<title>Hosted sign-in</title><p>stand-in</p>" });
  });
  return seen;
}

base.describe("signed out", () => {
  base.use({ storageState: EMPTY_STORAGE_STATE });

  base("a signed-out visitor is handed to the API's sign-in, remembering where they were headed", async ({ page, request }) => {
    // The guard only asks the API who is signed in, so there must be an API that says nobody is.
    const me = await request.get("/api/me").catch(() => undefined);
    base.skip(!me || me.status() !== 401, "no API that refuses an anonymous visitor behind /api/me");

    const logins = await captureLoginRequests(page);
    await page.goto("/reports?tab=2");
    await expect.poll(() => logins.length).toBeGreaterThan(0);
    expect(logins[0]!.pathname).toBe("/api/auth/login");
    expect(logins[0]!.searchParams.get("next")).toBe("/reports?tab=2");
  });

  base("on a deployed app, sign-in reaches the real hosted login page, with a form, and is never stubbed", async ({ page, request }) => {
    environmentOnlySkip(base, !deployed, "environment-only: a local mock boot has no identity provider to reach");
    const me = await request.get("/api/me").catch(() => undefined);
    base.skip(!me || me.status() !== 401, "no API that refuses an anonymous visitor behind /api/me");

    const appBase = (process.env.ALBITOR_JOURNEY_BASE_URL || "").trim() || String(base.info().project.use.baseURL ?? "");
    await page.goto("/sign-in");
    // The browser leaves the app for the provider's own host. Nothing is typed there: this spec
    // holds no credentials, and auth.setup.ts is the one place that signs in.
    await expect.poll(() => isForeignHost(appBase, page.url()), { timeout: 30_000 }).toBe(true);
    await expect(page.locator("form").first()).toBeVisible();
    await expect(page.locator("input[type=password]").first()).toBeVisible();
  });

  base("only a path on this site is remembered", async ({ page, request }) => {
    const me = await request.get("/api/me").catch(() => undefined);
    base.skip(!me || me.status() !== 401, "no API that refuses an anonymous visitor behind /api/me");

    const logins = await captureLoginRequests(page);
    await page.goto("/sign-in?next=%2F%2Fevil.example");
    await expect.poll(() => logins.length).toBeGreaterThan(0);
    expect(logins[0]!.searchParams.get("next")).toBe("/");
  });

  base("a sign-in that could not finish says so, and does not send the person round again", async ({ page }) => {
    const logins = await captureLoginRequests(page);
    await page.goto("/sign-in?error=expired");
    await expect(page.getByRole("heading", { level: 1, name: "We could not sign you in" })).toBeVisible();
    await expect(page.getByRole("alert").filter({ hasText: "took too long" })).toBeVisible();
    // No password field, here or on the page the redirect lands on: Cognito owns that.
    await expect(page.locator("input[type=password]")).toHaveCount(0);
    await expectNoA11yViolations(page);

    await page.waitForTimeout(500);
    expect(logins).toHaveLength(0);

    await page.getByRole("button", { name: "Continue to sign in" }).click();
    await expect.poll(() => logins.length).toBe(1);

    // A code this page does not know is a general message, never reflected into the page.
    await page.goto("/sign-in?error=%3Cb%3Eboom%3C%2Fb%3E");
    // The shell may hold an empty alert region of its own.
    await expect(page.getByRole("alert").filter({ hasText: /\S/ })).toHaveText("We could not finish signing you in.");
  });

  base("visiting sign-in twice hands the visitor over both times", async ({ page }) => {
    const logins = await captureLoginRequests(page);
    await page.goto("/sign-in");
    await expect.poll(() => logins.length).toBe(1);
    await page.goto("/sign-in");
    await expect.poll(() => logins.length).toBe(2);
  });

  base("a sign-in that keeps no session is not sent round a second time", async ({ page, request }) => {
    environmentOnlySkip(base, deployed, "environment-only: the loop is made by standing in for the identity provider");
    const me = await request.get("/api/me").catch(() => undefined);
    base.skip(!me || me.status() !== 401, "no API that refuses an anonymous visitor behind /api/me");

    // Stand in for a sign-in that comes back to where the person was headed with no session, as
    // when the browser drops the cookies: the guard sends them to sign in again.
    const logins: URL[] = [];
    await page.route("**/api/auth/login**", (route) => {
      const url = new URL(route.request().url());
      logins.push(url);
      return route.fulfill({
        status: 200,
        contentType: "text/html",
        body: `<meta http-equiv="refresh" content="0;url=${url.searchParams.get("next") ?? "/"}"><title>Signing you in</title>`,
      });
    });
    await page.goto("/reports");
    await expect(page.getByRole("heading", { level: 1, name: "We could not keep you signed in" })).toBeVisible();
    await page.waitForTimeout(500);
    expect(logins).toHaveLength(1);
    await expectNoA11yViolations(page);
  });

  base("an address the app does not allow gets the refusal page, with a way out", async ({ page }) => {
    await page.goto("/not-allowed");
    await expect(
      page.getByRole("heading", { level: 1, name: "You cannot use this service with that email address" }),
    ).toBeVisible();
    // A POST form, never a link: a link to sign out could be followed from another site.
    const form = page.getByTestId("not-allowed-sign-out-form");
    await expect(form).toHaveAttribute("method", /post/i);
    await expect(form).toHaveAttribute("action", "/api/auth/sign-out");
    await expect(page.getByRole("button", { name: "Sign out and use a different email address" })).toBeVisible();
    await expect(page.getByRole("link", { name: /sign out/i })).toHaveCount(0);
    // A signed-out visitor sees no app navigation and no Sign out control.
    await expect(page.getByRole("link", { name: "Home" })).toHaveCount(0);
    await expect(page.getByTestId("sign-out-button")).toHaveCount(0);
    await expect(page.locator("input[type=password]")).toHaveCount(0);
    await expectNoA11yViolations(page);
  });
});

journey.describe("signed in", () => {
  journey("the account page offers deletion only behind a confirmation", async ({ page }) => {
    // Whatever happens, the spec itself answers the deletion call, so the suite's account survives.
    await page.route("**/api/auth/delete", (route) =>
      route.fulfill({
        status: 403,
        contentType: "application/json",
        body: JSON.stringify({ code: "scope_missing", error: "this app cannot delete accounts yet: its sign-in is not set up to allow it" }),
      }),
    );

    // By clicking, not by address: the link must be there whatever the app's navigation is.
    await page.goto("/");
    await page.getByTestId("account-link").click();
    await expect(page).toHaveURL(/\/account$/);
    await expect(page.getByRole("heading", { level: 1, name: "Your account" })).toBeVisible();
    await expect(page.getByRole("heading", { level: 2, name: "Delete your account" })).toBeVisible();
    await expect(page.getByTestId("account-email")).toContainText("@");
    await expectNoA11yViolations(page);

    await page.getByRole("button", { name: "Delete account" }).click();
    await expect(page).toHaveURL(/\/account\/delete$/);
    await expect(page.getByRole("heading", { level: 1, name: "Are you sure you want to delete your account?" })).toBeVisible();
    await expectNoA11yViolations(page);

    // Cancel changes nothing.
    await page.getByRole("link", { name: "Cancel" }).click();
    await expect(page).toHaveURL(/\/account$/);

    // A refusal is announced as an alert, with the reason, and the person stays where they are.
    await page.getByRole("button", { name: "Delete account" }).click();
    await page.getByRole("button", { name: "Yes, delete my account" }).click();
    await expect(page.getByRole("alert").filter({ hasText: "cannot delete accounts" })).toBeFocused();
    await expect(page).toHaveURL(/\/account\/delete$/);
  });

  journey("sign out is a POST form button, not a link, that signs out by fetch and then navigates to Cognito's sign-out page", async ({ page }) => {
    await page.goto("/");
    const form = page.getByTestId("sign-out-form");
    await expect(form).toHaveAttribute("method", /post/i);
    await expect(form).toHaveAttribute("action", "/api/auth/sign-out");
    await expect(page.getByRole("link", { name: "Sign out" })).toHaveCount(0);

    // The call must not really end the suite's session: answer it as the API does, with the
    // Cognito page's URL, and answer that page too. It is a fetch, then a navigation: the hosted
    // site's CSP has form-action 'self', so a form post answered by a 303 to Cognito is blocked
    // (the browser reports it as a CSP violation and the person stays signed in on the page).
    const methods: string[] = [];
    await page.route("**/api/auth/sign-out", (route) => {
      methods.push(`${route.request().method()} ${route.request().resourceType()}`);
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ logout_url: "https://logout.example.test/logout?client_id=c" }),
      });
    });
    await page.route("https://logout.example.test/**", (route) =>
      route.fulfill({ status: 200, contentType: "text/html", body: "<title>Signed out</title>" }),
    );
    const violations: string[] = [];
    page.on("console", (m) => {
      if (/Content Security Policy|form-action/i.test(m.text())) violations.push(m.text());
    });
    const reached = page.waitForRequest("https://logout.example.test/**");
    await page.getByRole("button", { name: "Sign out" }).click();
    await reached;
    expect(methods).toEqual(["POST fetch"]);
    expect(violations).toEqual([]);
  });
});
