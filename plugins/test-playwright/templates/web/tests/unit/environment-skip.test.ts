// Starting point (test-playwright). Run with `npm run unit` from web/tests.
import assert from "node:assert/strict";
import { describe, it } from "node:test";
import { ENVIRONMENT_ONLY_SKIP, environmentOnlySkip } from "../helpers/environment-skip.ts";

function fake() {
	const annotations: { type: string; description?: string }[] = [];
	const skips: { condition: boolean; description: string }[] = [];
	return {
		annotations,
		skips,
		t: {
			skip: (condition: boolean, description: string) => void skips.push({ condition, description }),
			info: () => ({ annotations }),
		},
	};
}

describe("environmentOnlySkip", () => {
	it("marks the test and skips it with the reason when the condition holds", () => {
		const f = fake();
		environmentOnlySkip(f.t, true, "no local issuer: not a local run");
		assert.deepEqual(f.annotations, [{ type: ENVIRONMENT_ONLY_SKIP, description: "no local issuer: not a local run" }]);
		assert.deepEqual(f.skips, [{ condition: true, description: "no local issuer: not a local run" }]);
	});
	it("does nothing when the condition does not hold", () => {
		const f = fake();
		environmentOnlySkip(f.t, false, "no local issuer");
		assert.deepEqual(f.annotations, []);
		assert.deepEqual(f.skips, []);
	});
	it("uses the type the platform reads", () => {
		assert.equal(ENVIRONMENT_ONLY_SKIP, "environment-only-skip");
	});
});
