# Journey specs

One Playwright spec per journey, named for it: `web/tests/journeys/<journey>.spec.ts`. The first
line declares the journey it checks, `// @journey <id>`.

Import `test` and `expect` from `../helpers/journey` (or `../helpers/seed`, which adds
`fixtureScope`), never from `@playwright/test`, and wrap each screen in `journeyStep`. Read
`web/tests/helpers/journey.ts` and the `test-playwright` skill for the rules.

Specs here are written before the screens exist and then pinned: builders make them pass and cannot
change them.

A supplier-backed journey takes its sample input from `supplierTestInputWithKind` rather than typing
an invented value, and every step the input seeds goes through it. Plain `supplierTestInput` drops
the kind, so a step built on it hard-asserts an answer a guessed input cannot give: use it only
for a value no step asserts a supplier answer on.

Right after the step, pass the screen's answer to `skipIfGuessedInputUnanswered`: if the live supplier
answers no record or an error. The walk then records the journey as unverified, with your reason.
A documented or verified input that fails still fails the test, and so does a 401, 403 or bare
route 404 (pass `status`). The app's own documented no-record answer is a 404 whose JSON body has
`"code": "supplier_no_record"` (api-go writes it): capture the response, and pass `status: 404`
with that `code` and `noRecord: true` and the helper skips; a 404 without the code fails as a
missing route:

```ts
import { skipIfGuessedInputUnanswered, supplierTestInputWithKind } from "../helpers/supplier-input";

const input = supplierTestInputWithKind("mot-history", "AB12 CDE");
await page.getByTestId("lookup-input").fill(input.input);
const answered = page.waitForResponse((r) => r.url().includes("/api/lookup"));
await page.getByTestId("lookup-submit").click();
const response = await answered;
const body = await response.json().catch(() => ({}));
const result = page.getByTestId("lookup-result");
const noRecord = page.getByTestId("lookup-no-record");
const error = page.getByTestId("lookup-error");
await expect(result.or(noRecord).or(error)).toBeVisible(); // wait for the answer first
skipIfGuessedInputUnanswered(test.skip, "mot-history", input, {
  noRecord: await noRecord.isVisible(),
  error: await error.isVisible(),
  status: response.status(),
  code: body.code,
});
await expect(result).toBeVisible(); // the one outcome the spec asserts
```
