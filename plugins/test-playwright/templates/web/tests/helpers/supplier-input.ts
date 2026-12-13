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

// The `code`s an app built from the api-go plugin puts in the JSON body of its own answer when the
// SUPPLIER could not give one: `{"error": "...", "code": "supplier_no_record"}` (a 404: no such
// record) or `{"error": "...", "code": "supplier_unavailable"}` (the supplier timed out, refused or
// answered a 5xx). These are the only two answers a guessed input may skip on.
export const SUPPLIER_NO_RECORD_CODE = "supplier_no_record";
export const SUPPLIER_UNAVAILABLE_CODE = "supplier_unavailable";

// The app's answer to a live supplier lookup, read from the response the screen got. `code` is the
// `code` in the response's JSON body (any status); `status` is the HTTP status. The helper skips
// ONLY when `code` is a supplier-side code above. A plain 500 or any other error answer has no such
// code, so it is the app's own fault and the walk fails (and becomes a finding); so does a rejected
// credential (401/403) or a bare 404 on the app's own route. `noRecord` and `error` are the
// screen's own flags and are ignored: a screen that says "error" proves nothing about who failed.
export type SupplierAnswer = { noRecord?: boolean; error?: boolean; status?: number; code?: string };

// Call right after the supplier-backed step, with the response's `status` and body `code`. When the
// input was only guessed and the app answered with a supplier-side code, the test is skipped with
// a reason that opens with the code: `guessed supplier input unanswered: supplier_no_record: <serviceId>
// found no record, so this path is unverified` or `... supplier_unavailable: <serviceId> was unavailable,
// so this path is unverified`. The platform's walk then records the journey
// as unverified, never a pass and never an app failure. A documented input (or the journey's own
// fixture), an auth rejection (401/403) and any answer without a supplier-side code are left to
// fail. Returns true when it skipped; the caller passes `test.skip` so this helper imports nothing.
export function skipIfGuessedInputUnanswered(
	skip: (condition: boolean, reason: string) => void,
	serviceId: string,
	input: { kind: SupplierInputKind },
	answer: SupplierAnswer,
): boolean {
	if (input.kind !== "guessed") return false;
	if (answer.status === 401 || answer.status === 403) return false;
	if (answer.code !== SUPPLIER_NO_RECORD_CODE && answer.code !== SUPPLIER_UNAVAILABLE_CODE) return false;
	const what = answer.code === SUPPLIER_UNAVAILABLE_CODE ? "was unavailable" : "found no record";
	skip(true, `${SKIP_REASON_PREFIX} ${answer.code}: ${serviceId} ${what}, so this path is unverified`);
	return true;
}
