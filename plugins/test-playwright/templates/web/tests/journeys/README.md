# Journey specs

One Playwright spec per journey, named for it: `web/tests/journeys/<journey>.spec.ts`. The first
line declares the journey it checks, `// @journey <id>`.

Import `test` and `expect` from `../helpers/journey` (or `../helpers/seed`, which adds
`fixtureScope`), never from `@playwright/test`, and wrap each screen in `journeyStep`. Read
`web/tests/helpers/journey.ts` and the `test-playwright` skill for the rules.

A spec that creates a record by filling in a screen names it with `fixtureScope.uniqueName(...)`
and removes it in its last step (the app's delete control, or its API). Walks repeat on one preview,
so a fixed name left behind piles up as identical rows.

Specs here are written before the screens exist and then pinned: builders make them pass and cannot
change them.

A test that cannot run only because of where it runs (no local user pool, demo password or local
issuer) skips with `environmentOnlySkip(test, condition, reason)` from `../helpers/environment-skip`,
which adds the `environment-only-skip` annotation so the platform credits the journey from the
deployed walk. Use it only for the environment, never for a feature that is missing or failing: any
other skip is read as the spec's to mend.

A supplier-backed journey takes its sample input from `supplierTestInputWithKind` rather than typing
an invented value, and every step the input seeds goes through it. Plain `supplierTestInput` drops
the kind, so a step built on it hard-asserts an answer a guessed input cannot give: use it only
for a value no step asserts a supplier answer on.

Right after the step, pass the response's `status` and body `code` to `skipIfGuessedInputUnanswered`.
It skips ONLY when `code` is a supplier-side code the app wrote: `supplier_no_record` (a 404) or
`supplier_unavailable` (the supplier timed out, refused or answered 5xx); api-go writes both. The
walk then records the journey as unverified, with a reason naming the supplier and the code. A
documented or verified input that fails still fails the test, and so does anything without a
supplier-side code: a plain 500, a 401 or 403, a bare route 404. Capture the response and read its
body:

```ts
import { skipIfGuessedInputUnanswered, supplierTestInputWithKind } from "../helpers/supplier-input";

const input = supplierTestInputWithKind("mot-history", "AB12 CDE");
await page.getByLabel("Registration").fill(input.input);
const answered = page.waitForResponse((r) => r.url().includes("/api/lookup"));
await page.getByRole("button", { name: "Look up" }).click();
const response = await answered;
const body = await response.json().catch(() => ({}));
const result = page.getByRole("region", { name: "Result" });
const noRecord = page.getByText("No record found");
const error = page.getByRole("alert");
await expect(result.or(noRecord).or(error)).toBeVisible(); // wait for the answer first
skipIfGuessedInputUnanswered(test.skip, "mot-history", input, {
  status: response.status(),
  code: body.code,
});
await expect(result).toBeVisible(); // the one outcome the spec asserts
```
