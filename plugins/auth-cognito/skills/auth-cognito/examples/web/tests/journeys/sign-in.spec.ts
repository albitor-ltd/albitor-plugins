// @journey sign-in
// The sign-in journey: a signed-out
// visitor is sent to the sign-in screen and can reach the sign-up and reset screens from it, and a
// local test identity (alice, from the local issuer) reaches the app. Signing in with a
// password needs a user pool, so a deployed run's sign-in is the suite's one auth.setup.ts.
import { expect, type Page, test as base } from "@playwright/test";
import { expectNoA11yViolations } from "../helpers/a11y";
import { environmentOnlySkip } from "../helpers/environment-skip";
import { test as journey } from "../helpers/journey";
import { authHeader, localIssuerRunning, localTokens } from "../helpers/local-auth";
import { EMPTY_STORAGE_STATE } from "../helpers/storage-state";

base.describe("signed out", () => {
  base.use({ storageState: EMPTY_STORAGE_STATE });

  base("a signed-out visitor is sent to sign-in and back to where they were headed", async ({ page, request }) => {
    // The guard only asks the API who is signed in, so there must be an API that says nobody is.
    const me = await request.get("/api/me").catch(() => undefined);
    base.skip(!me || me.status() !== 401, "no API that refuses an anonymous visitor behind /api/me");

    await page.goto("/");
    await expect(page).toHaveURL(/\/sign-in\?next=%2F$/);
    await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
    // Role and label locators, not test ids: the form is the kit's SignInPage, which differs in
    // markup (and a little in wording) from kit to kit.
    await expect(page.getByLabel(/^Email/)).toBeVisible();
    await expect(page.getByLabel(/^Password/)).toBeVisible();
    await expect(page.getByRole("button", { name: /^Sign in/ })).toBeVisible();
    await expectNoA11yViolations(page);

    // Another page of the app is remembered, and only a path on this origin is.
    await page.goto("/reports?tab=2");
    await expect(page).toHaveURL(/\/sign-in\?next=%2Freports%3Ftab%3D2$/);
    await page.goto("/sign-in?next=%2F%2Fevil.example");
    await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
  });

  base("a signed-out visitor sees no app navigation and no Sign out", async ({ page, request }) => {
    const me = await request.get("/api/me").catch(() => undefined);
    base.skip(!me || me.status() !== 401, "no API that refuses an anonymous visitor behind /api/me");

    await page.goto("/sign-in");
    await expect(page.getByRole("heading", { level: 1, name: "Sign in" })).toBeVisible();
    // The seeded Home entry is the app's navigation; Sign out is the signed-in person's control.
    await expect(page.getByRole("link", { name: "Home" })).toHaveCount(0);
    await expect(page.getByTestId("sign-out-button")).toHaveCount(0);
  });

  base("the sign-up, confirm and reset screens are one click from sign-in and from each other", async ({ page, request }) => {
    const me = await request.get("/api/me").catch(() => undefined);
    base.skip(!me || me.status() !== 401, "no API that refuses an anonymous visitor behind /api/me");

    await page.goto("/sign-in");
    await page.getByRole("link", { name: "Create an account" }).click();
    await expect(page).toHaveURL(/\/sign-up$/);
    await expect(page.getByTestId("sign-up-form")).toBeVisible();
    await expectNoA11yViolations(page);

    await page.getByTestId("sign-up-sign-in-link").click();
    await page.getByRole("link", { name: "Forgot your password?" }).click();
    await expect(page).toHaveURL(/\/reset$/);
    await expect(page.getByTestId("reset-request-form")).toBeVisible();
    await expectNoA11yViolations(page);

    await page.goto("/confirm?email=a%40example.test");
    await expect(page.getByTestId("confirm-form")).toBeVisible();
    await expect(page.getByTestId("confirm-email")).toHaveValue("a@example.test");
    await expectNoA11yViolations(page);
  });
});

base.describe("an unconfirmed account can always get a new code", () => {
  base.use({ storageState: EMPTY_STORAGE_STATE });

  const answer = (page: Page, path: string, status: number, body?: object) =>
    page.route(`**/api/auth/${path}`, (route) =>
      route.fulfill(
        body
          ? { status, contentType: "application/json", body: JSON.stringify(body) }
          : { status },
      ),
    );

  base("sign-up on an existing account offers to confirm, which sends a new code once", async ({ page, request }) => {
    const me = await request.get("/api/me").catch(() => undefined);
    base.skip(!me || me.status() !== 401, "no API that refuses an anonymous visitor behind /api/me");

    let resends = 0;
    await answer(page, "sign-up", 409, { code: "exists", error: "an account with that email already exists" });
    await page.route("**/api/auth/resend", (route) => {
      resends += 1;
      return route.fulfill({ status: 204 });
    });
    await page.goto("/sign-up");
    await page.getByLabel(/^Email/).fill("a@example.test");
    await page.getByLabel(/^Password/).fill("not-a-real-password");
    await page.getByRole("button", { name: /^Create account/ }).click();
    await expect(page.getByTestId("sign-up-exists")).toContainText("An account with that email already exists.");
    await expectNoA11yViolations(page);

    await page.getByTestId("sign-up-confirm-link").click();
    await expect(page.getByTestId("confirm-notice")).toHaveText("If an account with a@example.test is waiting for confirmation, we've sent it a new code.");
    // The parameter is dropped, so a reload does not send another.
    await expect(page).toHaveURL(/\/confirm\?email=a%40example\.test$/);
    expect(resends).toBe(1);
    await page.reload();
    await expect(page.getByTestId("confirm-form")).toBeVisible();
    expect(resends).toBe(1);
  });

  base("sign-in on an unconfirmed account lands on confirm with a new code sent", async ({ page, request }) => {
    const me = await request.get("/api/me").catch(() => undefined);
    base.skip(!me || me.status() !== 401, "no API that refuses an anonymous visitor behind /api/me");

    await answer(page, "sign-in", 403, { code: "not_confirmed", error: "confirm your email address first" });
    await answer(page, "resend", 204);
    await page.goto("/sign-in");
    await page.getByLabel(/^Email/).fill("a@example.test");
    await page.getByLabel(/^Password/).fill("not-a-real-password");
    await page.getByRole("button", { name: /^Sign in/ }).click();
    await expect(page).toHaveURL(/\/confirm\?email=a%40example\.test/);
    await expect(page.getByTestId("confirm-notice")).toHaveText("If an account with a@example.test is waiting for confirmation, we've sent it a new code.");
    await expectNoA11yViolations(page);
  });

  base("the confirm screen always offers sign-in, and says so when the pool reports a confirmed account", async ({ page, request }) => {
    const me = await request.get("/api/me").catch(() => undefined);
    base.skip(!me || me.status() !== 401, "no API that refuses an anonymous visitor behind /api/me");

    await answer(page, "resend", 409, { code: "already_confirmed", error: "this email is already confirmed: sign in" });
    await page.goto("/confirm?email=a%40example.test&resend=1");
    await expect(page.getByTestId("confirm-sign-in-link")).toHaveAttribute("href", "/sign-in?email=a%40example.test");
    await expect(page.getByTestId("confirm-already")).toContainText("This email is already confirmed.");
    await expect(page.getByTestId("confirm-already").getByRole("link", { name: "Sign in" })).toBeVisible();
  });

  base("an expired code or a rate limit leaves the send-again button usable", async ({ page, request }) => {
    const me = await request.get("/api/me").catch(() => undefined);
    base.skip(!me || me.status() !== 401, "no API that refuses an anonymous visitor behind /api/me");

    await answer(page, "confirm", 400, { code: "expired_code", error: "that code has expired: ask for a new one" });
    await answer(page, "resend", 429, { code: "rate_limited", error: "too many attempts: wait a while and try again" });
    await page.goto("/confirm?email=a%40example.test");
    await page.getByLabel(/^Code/).fill("123456");
    await page.getByRole("button", { name: /^Confirm/ }).click();
    await expect(page.getByTestId("confirm-error")).toContainText("ask for a new one");
    await page.getByTestId("confirm-resend").click();
    await expect(page.getByTestId("confirm-error")).toContainText("wait a while");
    await expect(page.getByTestId("confirm-resend")).toBeEnabled();
  });
});

base.describe("an invite-only app", () => {
  base.use({ storageState: EMPTY_STORAGE_STATE });

  // GET /api/auth/config says how people get an account. Faked here, so it holds for any API.
  const inviteOnly = (page: Page) =>
    page.route("**/api/auth/config", (route) =>
      route.fulfill({ status: 200, contentType: "application/json", body: '{"sign_up":"invite_only"}' }),
    );

  base("offers no sign-up or reset, and the screens for them are unreachable", async ({ page, request }) => {
    const me = await request.get("/api/me").catch(() => undefined);
    base.skip(!me || me.status() !== 401, "no API that refuses an anonymous visitor behind /api/me");

    await inviteOnly(page);
    await page.goto("/sign-in");
    await expect(page.getByTestId("invite-only-note")).toBeVisible();
    await expect(page.getByRole("link", { name: "Create an account" })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "Forgot your password?" })).toHaveCount(0);
    await expectNoA11yViolations(page);

    for (const path of ["/sign-up", "/confirm", "/reset"]) {
      await page.goto(path);
      await expect(page).toHaveURL(/\/sign-in$/);
    }
  });
});

base.describe("a refused call is announced as an alert, not hung on a field", () => {
  base.use({ storageState: EMPTY_STORAGE_STATE });

  // A failure that is not about one field (the wrong password, an unreachable service) is a
  // role="alert" region, never a field's `error`, which would mark that field aria-invalid and, on
  // some kits, is not a live region at all (WCAG 3.3.1, 4.1.3). Proved in the browser by refusing
  // every auth call, so it holds for any kit and however a screen spells its error markup.
  const refuse = async (page: Page, except?: string) => {
    await page.route("**/api/auth/**", (route) =>
      except && route.request().url().endsWith(except)
        ? route.fulfill({ status: 200, contentType: "application/json", body: "{}" })
        : route.fulfill({
            status: 400,
            contentType: "application/json",
            body: JSON.stringify({ code: "refused", error: "That did not work." }),
          }),
    );
  };
  // The shell may hold other, empty alert regions (a toaster), so the one that carries the message.
  const refusal = (page: Page) => page.getByRole("alert").filter({ hasText: "That did not work." });
  const expectAlert = async (page: Page) => {
    await expect(refusal(page)).toBeVisible();
    await expect(page.locator("[aria-invalid=true]")).toHaveCount(0);
  };

  base("sign-in", async ({ page }) => {
    await refuse(page);
    await page.goto("/sign-in");
    await page.getByLabel(/^Email/).fill("a@example.test");
    await page.getByLabel(/^Password/).fill("not-a-real-password");
    await page.getByRole("button", { name: /^Sign in/ }).click();
    await expectAlert(page);
  });

  base("sign-up", async ({ page }) => {
    await refuse(page);
    await page.goto("/sign-up");
    await page.getByLabel(/^Email/).fill("a@example.test");
    await page.getByLabel(/^Password/).fill("not-a-real-password");
    await page.getByRole("button", { name: /^Create account/ }).click();
    await expectAlert(page);
    await expect(refusal(page)).toBeFocused();
  });

  base("confirm", async ({ page }) => {
    await refuse(page);
    await page.goto("/confirm?email=a%40example.test");
    await page.getByLabel(/^Code/).fill("123456");
    await page.getByRole("button", { name: /^Confirm/ }).click();
    await expectAlert(page);
    await expect(refusal(page)).toBeFocused();
  });

  base("reset, both steps", async ({ page }) => {
    await refuse(page, "/auth/forgot");
    await page.goto("/reset");
    await page.getByLabel(/^Email/).fill("a@example.test");
    await page.getByRole("button", { name: /^Send a code/ }).click();
    await expect(page.getByLabel(/^Code/)).toBeVisible();
    await page.getByLabel(/^Code/).fill("123456");
    await page.getByLabel(/^New password/).fill("not-a-real-password");
    await page.getByRole("button", { name: /^Set new password/ }).click();
    await expectAlert(page);
    await expect(refusal(page)).toBeFocused();

    // And the first step, on a fresh load.
    await page.unroute("**/api/auth/**");
    await refuse(page);
    await page.goto("/reset");
    await page.getByLabel(/^Email/).fill("a@example.test");
    await page.getByRole("button", { name: /^Send a code/ }).click();
    await expectAlert(page);
    await expect(refusal(page)).toBeFocused();
  });
});

journey.describe("signed in through the local issuer", () => {
  journey.beforeEach(async ({ request }) => {
    environmentOnlySkip(journey, !(await localIssuerRunning(request)), "no local issuer: not a local run with ALBITOR_LOCAL_AUTH=1");
  });

  journey("a local identity reaches the app, and the API knows who it is", async ({ page, request }) => {
    const alice = await localTokens(request, "alice");
    // The journey fixture already signs the context in as alice; ask the API directly as well.
    const me = await request.get("/api/me", { headers: authHeader(alice) });
    expect(me.status()).toBe(200);
    expect(await me.json()).toMatchObject({ sub: alice.sub, email: "alice@example.test" });

    await page.goto("/");
    await expect(page).not.toHaveURL(/\/sign-in/);
    await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
  });

  journey("the other identities are other people", async ({ request }) => {
    const bob = await localTokens(request, "bob");
    const admin = await localTokens(request, "admin");
    const asBob = await (await request.get("/api/me", { headers: authHeader(bob) })).json();
    const asAdmin = await (await request.get("/api/me", { headers: authHeader(admin) })).json();
    expect(asBob.sub).not.toBe(asAdmin.sub);
    expect(asAdmin.groups).toEqual(["admin"]);
  });

  journey("a signed-in person can reach the change-password screen, and People is not offered in an open app", async ({ page }) => {
    // By clicking, not by address: the link must be there whatever the app's navigation is.
    await page.goto("/");
    await page.getByTestId("account-link").click();
    await expect(page.getByRole("heading", { level: 1, name: "Change password" })).toBeVisible();
    await expect(page.getByTestId("change-password-form")).toBeVisible();
    await expectNoA11yViolations(page);

    await page.goto("/people");
    await expect(page.getByTestId("people-open")).toBeVisible();
  });

  journey("deleting an account asks for the password, shows a refusal, and ends on the sign-in screen", async ({ page }) => {
    // The spec answers the deletion call itself, so the suite's account survives. What proves the
    // account really goes (the same credentials stop signing in) is the API's own test,
    // TestDeleteAccountRemovesTheAccountSoItCannotSignInAgain. Do not point a journey at a real
    // deletion: a seeded account is the suite's only way in.
    let deletes = 0;
    await page.route("**/api/auth/delete", (route) => {
      deletes += 1;
      return deletes === 1
        ? route.fulfill({ status: 401, contentType: "application/json", body: JSON.stringify({ code: "invalid_credentials", error: "your password is not right" }) })
        : route.fulfill({ status: 204 });
    });
    await page.goto("/change-password");
    await page.getByTestId("delete-account-link").click();
    await expect(page.getByRole("heading", { level: 1, name: "Are you sure you want to delete your account?" })).toBeVisible();
    await expectNoA11yViolations(page);

    await page.getByTestId("delete-account-password").fill("not-the-password");
    await page.getByRole("button", { name: "Yes, delete my account" }).click();
    await expect(page.getByTestId("delete-account-error")).toHaveText("your password is not right");
    await expect(page).toHaveURL(/\/delete-account$/);

    await page.getByRole("button", { name: "Yes, delete my account" }).click();
    await expect(page).toHaveURL(/\/sign-in/);
    expect(deletes).toBe(2);
  });

  journey("sign out is a POST form button, not a link", async ({ page }) => {
    await page.goto("/");
    const form = page.getByTestId("sign-out-form");
    await expect(form).toHaveAttribute("method", /post/i);
    await expect(form).toHaveAttribute("action", "/api/auth/sign-out");
    await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Sign out" })).toHaveCount(0);
  });
});
