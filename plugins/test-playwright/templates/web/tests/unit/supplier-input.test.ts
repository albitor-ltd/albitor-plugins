// Starting point (test-playwright). Run with `npm run unit` from web/tests.
import assert from "node:assert/strict";
import { afterEach, describe, it } from "node:test";
import { SUPPLIER_NO_RECORD_CODE, skipIfGuessedInputUnanswered, supplierTestInput, supplierTestInputWithKind } from "../helpers/supplier-input.ts";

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
	it("never skips a route 404, with or without a wrong code", () => {
		for (const answer of [
			{ noRecord: true, status: 404 },
			{ noRecord: true, status: 404, code: "not_found" },
			{ error: true, status: 404, code: SUPPLIER_NO_RECORD_CODE },
		]) {
			let skipped = false;
			skipIfGuessedInputUnanswered(() => { skipped = true; }, "v", { kind: "guessed" }, answer);
			assert.equal(skipped, false, JSON.stringify(answer));
		}
	});
	it("skips the app's documented no-record 404 for a guessed input only", () => {
		const answer = { noRecord: true, status: 404, code: SUPPLIER_NO_RECORD_CODE };
		let skipped = false;
		assert.equal(skipIfGuessedInputUnanswered(() => { skipped = true; }, "v", { kind: "guessed" }, answer), true);
		assert.equal(skipped, true);
		for (const kind of ["documented", "verified"] as const) {
			assert.equal(skipIfGuessedInputUnanswered(() => { throw new Error("skipped"); }, "v", { kind }, answer), false);
		}
	});
	it("keeps a verified kind, which never skips", () => {
		process.env[KEY] = JSON.stringify({ v: { input: "5", kind: "verified" } });
		const got = supplierTestInputWithKind("v", "F");
		assert.deepEqual(got, { input: "5", kind: "verified" });
		let skipped = false;
		skipIfGuessedInputUnanswered(() => { skipped = true; }, "v", got, { noRecord: true });
		assert.equal(skipped, false);
	});
	it("treats the fixture fallback as documented", () => {
		assert.deepEqual(supplierTestInputWithKind("a", "F"), { input: "F", kind: "documented" });
		process.env[KEY] = "{not json";
		assert.deepEqual(supplierTestInputWithKind("a", "F"), { input: "F", kind: "documented" });
	});
});

describe("skipIfGuessedInputUnanswered", () => {
	const run = (
		kind: "documented" | "guessed",
		answer: { noRecord?: boolean; error?: boolean; status?: number },
	) => {
		const calls: [boolean, string][] = [];
		const skipped = skipIfGuessedInputUnanswered((c, r) => calls.push([c, r]), "mot", { kind }, answer);
		return { skipped, calls };
	};
	it("skips a guessed input that got no record or an error, naming the supplier", () => {
		for (const answer of [{ noRecord: true }, { error: true }]) {
			const { skipped, calls } = run("guessed", answer);
			assert.equal(skipped, true);
			assert.equal(calls.length, 1);
			assert.equal(calls[0][0], true);
			assert.match(calls[0][1], /mot /);
			assert.match(calls[0][1], /^guessed supplier input unanswered: /);
			assert.match(calls[0][1], /unverified/);
		}
	});
	it("lets a documented input fail", () => {
		for (const answer of [{ noRecord: true }, { error: true }]) {
			const { skipped, calls } = run("documented", answer);
			assert.equal(skipped, false);
			assert.equal(calls.length, 0);
		}
	});
	it("skips when both noRecord and error are set, naming the error", () => {
		const { skipped, calls } = run("guessed", { noRecord: true, error: true });
		assert.equal(skipped, true);
		assert.match(calls[0][1], /answered an error/);
	});
	it("never skips a rejected credential (401/403)", () => {
		for (const status of [401, 403]) {
			const { skipped, calls } = run("guessed", { error: true, status });
			assert.equal(skipped, false, String(status));
			assert.equal(calls.length, 0);
		}
		assert.equal(run("guessed", { error: true, status: 503 }).skipped, true);
	});
	it("reads a documented kind from a real env entry and does not skip it", () => {
		process.env[KEY] = JSON.stringify({ mot: { input: "AB12CDE", source: "https://x.test", kind: "documented" } });
		const input = supplierTestInputWithKind("mot", "F");
		assert.equal(input.kind, "documented");
		const calls: unknown[] = [];
		assert.equal(skipIfGuessedInputUnanswered((c, r) => calls.push([c, r]), "mot", input, { noRecord: true }), false);
		assert.equal(calls.length, 0);
	});
	it("does nothing when the supplier answered", () => {
		assert.equal(run("guessed", {}).skipped, false);
	});
});
