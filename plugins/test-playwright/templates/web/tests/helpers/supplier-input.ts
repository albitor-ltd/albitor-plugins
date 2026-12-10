// Starting point (test-playwright).

// On a deployed-preview walk the platform sets `ALBITOR_JOURNEY_SUPPLIER_INPUTS`, a JSON object
// keyed by the plan's supplier service id:
// `{"<service_id>": {"input": "...", "source": "https://...", "kind": "documented"}}`.
// Each `input` is the supplier's documented test example (or a known-valid value), so a
// supplier-backed journey exercises the real response path instead of a live "no record" answer.
// Each entry also carries `kind`: "documented" when the supplier's own docs name the input, else
// "guessed" (an absent or unknown kind counts as guessed); "verified" (a value confirmed live) is
// held like "documented": it never skips. The variable is absent on the local
// run and when no supplier has a documented test input; the journey then uses its fixture or
// reference data. Never invent an input for a live lookup.

export type SupplierInputKind = "documented" | "verified" | "guessed";

// The documented test input for `serviceId`, or `fallback` when the variable is absent, is not
// valid JSON, or holds no non-empty string input for that service. Never throws.
export function supplierTestInput(serviceId: string, fallback: string): string {
	return supplierTestInputWithKind(serviceId, fallback).input;
}

// The input and its kind. The fallback is the journey's own fixture data, so it is `documented`:
// a fixture the spec controls fails for real. Only an input the platform supplied, and marked
// guessed or left unmarked, is `guessed`.
export function supplierTestInputWithKind(
	serviceId: string,
	fallback: string,
): { input: string; kind: SupplierInputKind } {
	const own = { input: fallback, kind: "documented" as const };
	const raw = process.env.ALBITOR_JOURNEY_SUPPLIER_INPUTS;
	if (!raw) return own;
	let parsed: unknown;
	try {
		parsed = JSON.parse(raw);
	} catch {
		return own;
	}
	if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) return own;
	if (!Object.hasOwn(parsed, serviceId)) return own;
	const entry = (parsed as Record<string, unknown>)[serviceId];
	if (typeof entry !== "object" || entry === null) return own;
	const { input, kind } = entry as Record<string, unknown>;
	if (typeof input !== "string" || input.trim() === "") return own;
	return { input, kind: kind === "documented" || kind === "verified" ? kind : "guessed" };
}

// The words every guessed-input skip opens with: the platform's walk driver reads them to record
// the journey as unverified (never a failed walk, never a finding against the app). Do not change.
export const SKIP_REASON_PREFIX = "guessed supplier input unanswered:";

// The `code` an app built from the api-go plugin puts in the JSON body of its own 404 when the
// supplier said there is no such record: `{"error": "...", "code": "supplier_no_record"}`. A 404
// without it is a route that is not there.
export const SUPPLIER_NO_RECORD_CODE = "supplier_no_record";

// The answer of a live supplier lookup. `noRecord`: the supplier said there is no such record.
// `error`: the supplier failed (a server or availability error) only. A rejected credential
// (401/403) and a missing route (a bare 404 on the app's own route) are wiring faults, not an
// unanswered guess: pass the route's HTTP `status` when you have it and the helper never skips
// them, so they fail. The one 404 that skips is the app's documented no-record answer: pass
// `status: 404` with `code` read from the response's JSON body, and it skips only when `code` is
// SUPPLIER_NO_RECORD_CODE and `noRecord` is set. Set `noRecord` only for the supplier's own
// no-record answer.
export type SupplierAnswer = { noRecord?: boolean; error?: boolean; status?: number; code?: string };

// Call right after the supplier-backed step, with the screen's answer. When the input was only
// guessed and the supplier found no record or errored, the test is skipped with a reason naming
// the supplier: the platform's walk then records the journey as unverified, never a pass and
// never an app failure. A documented input (or the journey's own fixture), an auth rejection
// (401/403) and a 404 that does not carry the no-record code are left to fail. Returns true when
// it skipped; the caller passes `test.skip` so this helper imports nothing.
export function skipIfGuessedInputUnanswered(
	skip: (condition: boolean, reason: string) => void,
	serviceId: string,
	input: { kind: SupplierInputKind },
	answer: SupplierAnswer,
): boolean {
	if (input.kind !== "guessed" || !(answer.noRecord || answer.error)) return false;
	if (answer.status === 401 || answer.status === 403) return false;
	if (answer.status === 404 && !(answer.noRecord && answer.code === SUPPLIER_NO_RECORD_CODE)) return false;
	const what = answer.error ? "answered an error" : "found no record";
	skip(true, `${SKIP_REASON_PREFIX} ${serviceId} ${what}, so this path is unverified`);
	return true;
}
