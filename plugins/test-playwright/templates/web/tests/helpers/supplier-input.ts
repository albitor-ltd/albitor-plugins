// Starting point (test-playwright).

// On a deployed-preview walk the platform sets `ALBITOR_JOURNEY_SUPPLIER_INPUTS`, a JSON object
// keyed by the plan's supplier service id: `{"<service_id>": {"input": "...", "source": "https://..."}}`.
// Each `input` is the supplier's documented test example (or a known-valid value), so a
// supplier-backed journey exercises the real response path instead of a live "no record" answer.
// The variable is absent on the local run and when no supplier has a documented test input; the
// journey then uses its fixture/reference data. Never invent an input for a live lookup.

// The documented test input for `serviceId`, or `fallback` when the variable is absent, is not
// valid JSON, or holds no non-empty string input for that service. Never throws.
export function supplierTestInput(serviceId: string, fallback: string): string {
	const raw = process.env.ALBITOR_JOURNEY_SUPPLIER_INPUTS;
	if (!raw) return fallback;
	let parsed: unknown;
	try {
		parsed = JSON.parse(raw);
	} catch {
		return fallback;
	}
	if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) return fallback;
	if (!Object.hasOwn(parsed, serviceId)) return fallback;
	const entry = (parsed as Record<string, unknown>)[serviceId];
	if (typeof entry !== "object" || entry === null) return fallback;
	const input = (entry as Record<string, unknown>).input;
	return typeof input === "string" && input.trim() !== "" ? input : fallback;
}
