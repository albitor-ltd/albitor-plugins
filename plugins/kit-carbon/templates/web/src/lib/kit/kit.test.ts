// The kit's shell, rendered on the server the way a build prerenders it, loaded into a DOM and
// audited with axe. The test runs in Node and builds its own jsdom, because Vitest's
// jsdom environment would compile the components for the browser and this renders them for the
// server. jsdom has no layout, so colour contrast is audited from the tokens in contrast.test.ts
// and switched off here. The other pieces are tested beside this file, each against its own
// fixture in __fixtures__/ (button.test.ts, field.test.ts, table.test.ts, emptystate.test.ts,
// dialog.test.ts), so a piece an app never uses can go with its fixture and its test.
import type { JSDOM } from 'jsdom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { audit as auditDom, serverDom } from './__fixtures__/dom';
import ShellFixture from './__fixtures__/ShellFixture.svelte';
import { MAX_TOASTS, TOAST_DURATION_MS, toast } from './toast.svelte';

let dom: JSDOM;

async function mount(props: Record<string, unknown> = {}): Promise<HTMLElement> {
	dom = serverDom(ShellFixture, props);
	return dom.window.document.body;
}

const audit = () => auditDom(dom);

beforeEach(() => toast.clear());
afterEach(() => dom?.window.close());

describe('the shell', () => {
	it('has no axe violations', async () => {
		toast.push({ message: 'Saved', tone: 'success' });
		await mount();
		expect(await audit()).toEqual([]);
	});
});

describe('AppShell', () => {
	it('puts a skip link first and points it at the main landmark', async () => {
		const root = await mount();
		const first = root.querySelector('a, button');
		expect(first?.textContent).toMatch(/skip to main content/i);
		const target = (first as HTMLAnchorElement).getAttribute('href')!.slice(1);
		expect(root.querySelector(`main#${target}`)).not.toBeNull();
	});

	it('marks only the current page in the nav and labels the landmark', async () => {
		const root = await mount({ path: '/reports' });
		const nav = root.querySelector('nav')!;
		expect(nav.getAttribute('aria-label')).toBe('Main');
		const current = [...nav.querySelectorAll('[aria-current]')];
		expect(current).toHaveLength(1);
		expect(current[0].getAttribute('aria-current')).toBe('page');
		expect(current[0].textContent).toContain('Reports');
	});

	it('treats a nested path as inside its section, not as the page itself', async () => {
		const root = await mount({ path: '/reports/2026' });
		const current = [...root.querySelectorAll('nav [aria-current]')];
		expect(current).toHaveLength(1);
		expect(current[0].getAttribute('aria-current')).toBe('true');
	});

	it('does not treat a sibling path that shares a prefix as current', async () => {
		const root = await mount({ path: '/reports-archive' });
		expect(root.querySelectorAll('nav [aria-current]')).toHaveLength(0);
	});

	it('renders a nav label as text, never as markup', async () => {
		const root = await mount({ path: '/', extraNav: '<img src=x onerror=alert(1)>' });
		expect(root.querySelector('nav img')).toBeNull();
		expect(root.querySelector('nav')!.textContent).toContain('<img src=x onerror=alert(1)>');
	});
});

describe('main landmark', () => {
	it('can take focus when the skip link jumps to it', async () => {
		const root = await mount();
		expect(root.querySelector('main')!.getAttribute('tabindex')).toBe('-1');
	});
});

describe('AppShell mark', () => {
	it('draws the app mark beside the name with an empty alt', async () => {
		const root = await mount({ mark: '/brand/mark.svg' });
		const img = root.querySelector('header img')!;
		expect(img.getAttribute('src')).toBe('/brand/mark.svg');
		expect(img.getAttribute('alt')).toBe('');
		expect(root.querySelector('header')!.textContent).toContain('Example app');
	});

	it('stays text only without a mark', async () => {
		const root = await mount();
		expect(root.querySelector('header img')).toBeNull();
	});

	it('has no axe violations with a mark', async () => {
		await mount({ mark: '/brand/mark.svg' });
		expect(await audit()).toEqual([]);
	});
});

describe('Toaster', () => {
	it('announces a message politely and an error assertively', async () => {
		toast.push({ message: 'Saved', tone: 'success' });
		toast.push({ message: 'Could not save', tone: 'error' });
		const root = await mount();
		expect(root.querySelector('.toaster [role="status"]')?.textContent).toContain('Saved');
		expect(root.querySelector('.toaster [role="alert"]')?.textContent).toContain('Could not save');
	});

	it('puts an error only in the assertive region and a message only in the polite one', async () => {
		toast.push({ message: 'Saved', tone: 'success' });
		toast.push({ message: 'Could not save', tone: 'error' });
		const root = await mount();
		const polite = root.querySelector('.toaster [role="status"]')!.textContent;
		const urgent = root.querySelector('.toaster [role="alert"]')!.textContent;
		expect(polite).toContain('Saved');
		expect(polite).not.toContain('Could not save');
		expect(urgent).toContain('Could not save');
		expect(urgent).not.toContain('Saved');
	});

	it('keeps the live regions in the page when nothing is queued', async () => {
		const root = await mount();
		expect(root.querySelector('.toaster [role="status"]')).not.toBeNull();
		expect(root.querySelector('.toaster [role="alert"]')).not.toBeNull();
	});

	it('caps the queue so a loop cannot flood the page', () => {
		for (let i = 0; i < 100; i++) toast.push({ message: `m${i}` });
		expect(toast.items.length).toBeLessThanOrEqual(5);
		expect(toast.items.at(-1)?.message).toBe('m99');
	});

	it('dismisses by id and ignores an unknown id', () => {
		const id = toast.push({ message: 'a' });
		toast.dismiss('nope');
		expect(toast.items).toHaveLength(1);
		toast.dismiss(id);
		expect(toast.items).toHaveLength(0);
	});

	it('rejects a message that is empty or absurdly long', () => {
		expect(() => toast.push({ message: '' })).toThrow();
		expect(() => toast.push({ message: 'x'.repeat(501) })).toThrow();
	});
});

describe('toast auto-dismiss', () => {
	beforeEach(() => vi.useFakeTimers());
	afterEach(() => vi.useRealTimers());

	it('goes 10 seconds after it is shown', () => {
		toast.push({ message: 'Saved' });
		vi.advanceTimersByTime(TOAST_DURATION_MS - 1);
		expect(toast.items).toHaveLength(1);
		vi.advanceTimersByTime(1);
		expect(toast.items).toHaveLength(0);
	});

	it('stays while the pointer is over it or focus is inside it', () => {
		const hovered = toast.push({ message: 'a' });
		const focused = toast.push({ message: 'b' });
		toast.pause(hovered, 'hover');
		toast.pause(focused, 'focus');
		vi.advanceTimersByTime(TOAST_DURATION_MS * 5);
		expect(toast.items.map((t) => t.id)).toEqual([hovered, focused]);
	});

	it('goes after resume, with the time it had left', () => {
		const id = toast.push({ message: 'a' });
		vi.advanceTimersByTime(4000);
		toast.pause(id, 'hover');
		vi.advanceTimersByTime(60_000);
		toast.resume(id, 'hover');
		vi.advanceTimersByTime(TOAST_DURATION_MS - 4000 - 1);
		expect(toast.items).toHaveLength(1);
		vi.advanceTimersByTime(1);
		expect(toast.items).toHaveLength(0);
	});

	it('waits for hover and focus both to let go', () => {
		const id = toast.push({ message: 'a' });
		toast.pause(id, 'hover');
		toast.pause(id, 'focus');
		toast.resume(id, 'hover');
		vi.advanceTimersByTime(TOAST_DURATION_MS * 2);
		expect(toast.items).toHaveLength(1);
		toast.resume(id, 'focus');
		vi.advanceTimersByTime(TOAST_DURATION_MS);
		expect(toast.items).toHaveLength(0);
	});

	it('clears its timer on a manual dismiss, on clear and when the cap drops it', () => {
		const id = toast.push({ message: 'a' });
		toast.dismiss(id);
		toast.push({ message: 'b' });
		toast.clear();
		for (let i = 0; i < MAX_TOASTS + 2; i++) toast.push({ message: `m${i}` });
		expect(vi.getTimerCount()).toBe(MAX_TOASTS);
		toast.clear();
		expect(vi.getTimerCount()).toBe(0);
	});
});
