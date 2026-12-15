import { describe, expect, it } from 'vitest';

// The sign-in page may offer "Forgot your password?" only when the app lets people register
// themselves. In an invite-only app there is no self-service reset: an administrator resets it
// from People. A page that links /reset unconditionally shows a link that cannot work. Seeded, so
// an app that rewrites its sign-in page cannot drop the rule.
const pages = import.meta.glob('../../routes/**/sign-in/+page.svelte', {
	query: '?raw',
	import: 'default',
	eager: true
}) as Record<string, string>;

describe('the sign-in page', () => {
	it('finds the sign-in page to check', () => {
		expect(
			Object.keys(pages).length,
			'no sign-in +page.svelte matched the glob, so the reset rule is not being checked'
		).toBeGreaterThan(0);
	});

	it('links the reset page only when sign-up is open', () => {
		for (const [path, source] of Object.entries(pages)) {
			const resets = source.split('\n').filter((line) => line.includes('/reset'));
			for (const line of resets) {
				expect(line, `${path}: /reset must be offered only when mode === 'open'`).toMatch(
					/mode\s*===\s*'open'|mode\s*!==\s*'invite_only'/
				);
			}
		}
	});
});
