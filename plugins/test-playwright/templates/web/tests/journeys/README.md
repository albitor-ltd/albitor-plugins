# Journey specs

One Playwright spec per journey, named for it: `web/tests/journeys/<journey>.spec.ts`. The first
line declares the journey it checks, `// @journey <id>`.

Import `test` and `expect` from `../helpers/journey` (or `../helpers/seed`, which adds
`fixtureScope`), never from `@playwright/test`, and wrap each screen in `journeyStep`. Read
`web/tests/helpers/journey.ts` and the `test-playwright` skill for the rules.

Specs here are written before the screens exist and then pinned: builders make them pass and cannot
change them.

A supplier-backed journey takes its sample input from `supplierTestInput` rather than typing an
invented value:

```ts
import { supplierTestInput } from "../helpers/supplier-input";

// Deployed walk: the supplier's documented test input; local run: the fixture value.
const registration = supplierTestInput("mot-history", "AB12 CDE");
await page.getByTestId("lookup-input").fill(registration);
```

When the input may only be a guess, read its kind and skip, rather than fail, if the live supplier
answers no record or an error. The walk then records the journey as unverified, with your reason.
A documented input that fails still fails the test:

```ts
import { skipIfGuessedInputUnanswered, supplierTestInputWithKind } from "../helpers/supplier-input";

const input = supplierTestInputWithKind("mot-history", "AB12 CDE");
await page.getByTestId("lookup-input").fill(input.input);
await page.getByTestId("lookup-submit").click();
const noRecord = await page.getByTestId("lookup-no-record").isVisible();
const error = await page.getByTestId("lookup-error").isVisible();
skipIfGuessedInputUnanswered(test.skip, "mot-history", input, { noRecord, error });
```
