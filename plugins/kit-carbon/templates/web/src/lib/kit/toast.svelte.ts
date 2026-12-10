// A starting point, then yours: the toast queue the Toaster renders.
//
// Module state is fine here because the app is a client-rendered SPA: one browser, one queue.
// If you ever prerender, move the queue into context.

export type ToastTone = 'info' | 'success' | 'error';

export interface Toast {
	id: string;
	message: string;
	tone: ToastTone;
}

/** Most toasts shown at once; the oldest is dropped, so a loop cannot flood the page. */
export const MAX_TOASTS = 5;
/** Longest message. A toast is a sentence, not a log. */
export const MAX_MESSAGE = 500;
/** How long a toast stays, in milliseconds, counted only while nothing holds it. */
export const TOAST_DURATION_MS = 10_000;
/** What can hold a toast open: the pointer over it, or focus inside it (WCAG 2.2.1, 2.2.2). */
export type ToastHold = 'hover' | 'focus';

class ToastQueue {
	items = $state<Toast[]>([]);
	#next = 0;
	#timers = new Map<string, { handle: ReturnType<typeof setTimeout>; started: number; left: number }>();
	#holds = new Map<string, Set<ToastHold>>();

	/** Queue a message and return its id. The message is shown as text, never as markup. */
	push({ message, tone = 'info' }: { message: string; tone?: ToastTone }): string {
		if (typeof message !== 'string' || message.length === 0 || message.length > MAX_MESSAGE) {
			throw new Error(`a toast message is 1 to ${MAX_MESSAGE} characters`);
		}
		const id = `toast-${++this.#next}`;
		this.items = [...this.items, { id, message, tone }].slice(-MAX_TOASTS);
		this.#forget(this.#dropped());
		this.#start(id, TOAST_DURATION_MS);
		return id;
	}

	dismiss(id: string): void {
		this.#forget([id]);
		this.items = this.items.filter((t) => t.id !== id);
	}

	clear(): void {
		this.#forget([...this.#timers.keys(), ...this.#holds.keys()]);
		this.items = [];
	}

	/** Hold a toast open while the pointer is over it or focus is inside it. */
	pause(id: string, by: ToastHold): void {
		if (!this.items.some((t) => t.id === id)) return;
		const holds = this.#holds.get(id) ?? new Set<ToastHold>();
		const wasRunning = holds.size === 0;
		holds.add(by);
		this.#holds.set(id, holds);
		const timer = this.#timers.get(id);
		if (!timer || !wasRunning) return;
		clearTimeout(timer.handle);
		this.#timers.set(id, { ...timer, left: Math.max(0, timer.left - (Date.now() - timer.started)) });
	}

	/** Release a hold; once nothing holds the toast its remaining time runs on. */
	resume(id: string, by: ToastHold): void {
		const holds = this.#holds.get(id);
		if (!holds) return;
		holds.delete(by);
		if (holds.size > 0) return;
		this.#holds.delete(id);
		const timer = this.#timers.get(id);
		if (timer) this.#start(id, timer.left);
	}

	#start(id: string, ms: number): void {
		const handle = setTimeout(() => this.dismiss(id), ms);
		this.#timers.set(id, { handle, started: Date.now(), left: ms });
	}

	/** Ids that were pushed out of the list by the cap. */
	#dropped(): string[] {
		const live = new Set(this.items.map((t) => t.id));
		return [...this.#timers.keys()].filter((id) => !live.has(id));
	}

	#forget(ids: string[]): void {
		for (const id of ids) {
			const timer = this.#timers.get(id);
			if (timer) clearTimeout(timer.handle);
			this.#timers.delete(id);
			this.#holds.delete(id);
		}
	}
}

export const toast = new ToastQueue();
