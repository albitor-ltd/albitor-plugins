// Starting point (test-playwright). Run with `npm run unit` from web/tests.
import assert from "node:assert/strict";
import { afterEach, describe, it } from "node:test";
import { SUPPLIER_NO_RECORD_CODE, SUPPLIER_UNAVAILABLE_CODE, skipIfGuessedInputUnanswered, supplierTestInput, supplierTestInputWithKind } from "../helpers/supplier-input.ts";

const KEY = "ALBITOR_JOURNEY_SUPPLIER_INPUTS";
afterEach(() => {
	delete process.env[KEY];
});

describe("supplierTestInput", () => {
	it("returns the documented input for the service", () => {
		process.env[KEY] = JSON.stringify({ mot: { input: "AB12CDE", source: "https://example.test/docs" } });
		assert.equal(supplierTestInput("mot", "FIXTURE"), "AB12CDE");
	});
	it("falls back when the variable is absent (local run)", () => {
		assert.equal(supplierTestInput("mot", "FIXTURE"), "FIXTURE");
	});
	it("falls back for bad JSON, a non-object, an unknown service or a bad entry", () => {
		for (const raw of ["{not json", "[]", "null", "42", "{}", '{"mot":null}', '{"mot":{"input":3}}', '{"mot":{"input":"  "}}']) {
			process.env[KEY] = raw;
			assert.equal(supplierTestInput("mot", "FIXTURE"), "FIXTURE", raw);
		}
	});
	it("does not read inherited keys", () => {
		process.env[KEY] = "{}";
		assert.equal(supplierTestInput("toString", "FIXTURE"), "FIXTURE");
	});
});

describe("supplierTestInputWithKind", () => {
	it("reads the kind, treating an absent or unknown kind as guessed", () => {
		process.env[KEY] = JSON.stringify({
			a: { input: "1", kind: "documented" },
			b: { input: "2", kind: "guessed" },
			c: { input: "3" },
			d: { input: "4", kind: "weird" },
		});
		assert.deepEqual(supplierTestInputWithKind("a", "F"), { input: "1", kind: "documented" });
		assert.deepEqual(supplierTestInputWithKind("b", "F"), { input: "2", kind: "guessed" });
		assert.deepEqual(supplierTestInputWithKind("c", "F"), { input: "3", kind: "guessed" });
		assert.deepEqual(supplierTestInputWithKind("d", "F"), { input: "4", kind: "guessed" });
	});
	it("never skips an answer without a supplier-side code: a route 404, a plain 500", () => {
		for (const answer of [
			{ noRecord: true, status: 404 },
			{ noRecord: true, status: 404, code: "not_found" },
			{ error: true, status: 500 },
			{ error: true, status: 500, code: "internal" },
			{ error: true },
		]) {
			let skipped = false;
			skipIfGuessedInputUnanswered(() => { skipped = true; }, "v", { kind: "guessed" }, answer);
			assert.equal(skipped, false, JSON.stringify(answer));
		}
	});
	it("skips the supplier-side codes for a guessed input only, naming the code", () => {
		for (const [status, code, words] of [
			[404, SUPPLIER_NO_RECORD_CODE, "found no record"],
			[502, SUPPLIER_UNAVAILABLE_CODE, "was unavailable"],
		] as const) {
			const reasons: string[] = [];
			assert.equal(skipIfGuessedInputUnanswered((_, r) => reasons.push(r), "v", { kind: "guessed" }, { status, code }), true);
			assert.equal(reasons.length, 1);
			assert.equal(reasons[0], `guessed supplier input unanswered: ${code}: v ${words}, so this path is unverified`);
			for (const kind of ["documented", "verified"] as const) {
				assert.equal(skipIfGuessedInputUnanswered(() => { throw new Error("skipped"); }, "v", { kind }, { status, code }), false);
			}
		}
	});
	it("keeps a verified kind, which never skips", () => {
		process.env[KEY] = JSON.stringify({ v: { input: "5", kind: "verified" } });
		const got = supplierTestInputWithKind("v", "F");
		assert.deepEqual(got, { input: "5", kind: "verified" });
		let skipped = false;
		skipIfGuessedInputUnanswered(() => { skipped = true; }, "v", got, { code: SUPPLIER_NO_RECORD_CODE });
		assert.equal(skipped, false);
	});
	it("treats the fixture fallback as documented", () => {
		assert.deepEqual(supplierTestInputWithKind("a", "F"), { input: "F", kind: "documented" });
		process.env[KEY] = "{not json";
		assert.deepEqual(supplierTestInputWithKind("a", "F"), { input: "F", kind: "documented" });
	});
});

describe("skipIfGuessedInputUnanswered", () => {
	const run = (kind: "documented" | "guessed", answer: { status?: number; code?: string; error?: boolean }) => {
		const calls: [boolean, string][] = [];
		const skipped = skipIfGuessedInputUnanswered((c, r) => calls.push([c, r]), "mot", { kind }, answer);
		return { skipped, calls };
	};
	it("skips a guessed input the supplier did not answer, naming the supplier and starting with the prefix", () => {
		for (const code of [SUPPLIER_NO_RECORD_CODE, SUPPLIER_UNAVAILABLE_CODE]) {
			const { skipped, calls } = run("guessed", { code });
			assert.equal(skipped, true);
			assert.equal(calls[0][0], true);
			assert.match(calls[0][1], /^guessed supplier input unanswered: supplier_\w+: mot /);
			assert.match(calls[0][1], /unverified/);
		}
	});
	it("lets a documented input fail", () => {
		for (const code of [SUPPLIER_NO_RECORD_CODE, SUPPLIER_UNAVAILABLE_CODE]) {
			const { skipped, calls } = run("documented", { code });
			assert.equal(skipped, false);
			assert.equal(calls.length, 0);
		}
	});
	it("never skips a rejected credential (401/403), even with a code", () => {
		for (const status of [401, 403]) {
			assert.equal(run("guessed", { status, code: SUPPLIER_UNAVAILABLE_CODE }).skipped, false, String(status));
		}
	});
	it("does not skip a 500 the app gave, which is the app's own fault", () => {
		assert.equal(run("guessed", { error: true, status: 500 }).skipped, false);
	});
	it("reads a documented kind from a real env entry and does not skip it", () => {
		process.env[KEY] = JSON.stringify({ mot: { input: "AB12CDE", source: "https://x.test", kind: "documented" } });
		const input = supplierTestInputWithKind("mot", "F");
		assert.equal(input.kind, "documented");
		const calls: unknown[] = [];
		assert.equal(skipIfGuessedInputUnanswered((c, r) => calls.push([c, r]), "mot", input, { code: SUPPLIER_NO_RECORD_CODE }), false);
		assert.equal(calls.length, 0);
	});
	it("does nothing when the supplier answered", () => {
		assert.equal(run("guessed", {}).skipped, false);
	});
});
