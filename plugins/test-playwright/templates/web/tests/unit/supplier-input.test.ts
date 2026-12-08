// Starting point (test-playwright). Run with `npm run unit` from web/tests.
import assert from "node:assert/strict";
import { afterEach, describe, it } from "node:test";
import { supplierTestInput } from "../helpers/supplier-input.ts";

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
