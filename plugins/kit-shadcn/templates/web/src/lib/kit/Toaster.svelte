<!-- A starting point, then yours: render once, near the root. Messages come from
     toast.push(). A toast goes after 10 seconds (TOAST_DURATION_MS), but the timer stops while the
     pointer is over it or focus is inside it, so nobody is cut off mid-read (WCAG 2.2.1, 2.2.2);
     each toast also has a dismiss button. Both live regions are always in the page, because a region
     inserted together with its message is often not announced. -->
<script lang="ts">
	import { toast } from './toast.svelte';

	const polite = $derived(toast.items.filter((t) => t.tone !== 'error'));
	const urgent = $derived(toast.items.filter((t) => t.tone === 'error'));
</script>

<div class="toaster">
	<div role="status">
		{#each polite as t (t.id)}
			<p
				class={t.tone}
				onmouseenter={() => toast.pause(t.id, 'hover')}
				onmouseleave={() => toast.resume(t.id, 'hover')}
				onfocusin={() => toast.pause(t.id, 'focus')}
				onfocusout={() => toast.resume(t.id, 'focus')}
			>
				<span>{t.message}</span>
				<button type="button" onclick={() => toast.dismiss(t.id)}>
					Dismiss<span class="sr">: {t.message}</span>
				</button>
			</p>
		{/each}
	</div>
	<div role="alert">
		{#each urgent as t (t.id)}
			<p
				class={t.tone}
				onmouseenter={() => toast.pause(t.id, 'hover')}
				onmouseleave={() => toast.resume(t.id, 'hover')}
				onfocusin={() => toast.pause(t.id, 'focus')}
				onfocusout={() => toast.resume(t.id, 'focus')}
			>
				<span>{t.message}</span>
				<button type="button" onclick={() => toast.dismiss(t.id)}>
					Dismiss<span class="sr">: {t.message}</span>
				</button>
			</p>
		{/each}
	</div>
</div>

<style>
	.toaster {
		position: fixed;
		inset-block-end: calc(var(--space-4) + var(--tab-bar-offset, 0px));
		inset-inline-end: var(--space-4);
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
		max-width: min(24rem, calc(100vw - 2rem));
		z-index: 20;
	}
	p {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-4);
		margin: 0 0 var(--space-2);
		padding: var(--space-3) var(--space-4);
		background: var(--surface);
		color: var(--foreground);
		border: var(--border-width) solid var(--input);
		border-inline-start-width: 6px;
		border-radius: var(--radius);
		box-shadow: var(--shadow-overlay);
	}
	p.success {
		border-inline-start-color: var(--success-edge);
	}
	p.error {
		border-color: var(--destructive);
	}
	button {
		min-height: 2rem;
		padding: 0 var(--space-3);
		background: transparent;
		color: inherit;
		border: var(--border-width) solid var(--input);
		border-radius: var(--radius);
		font: inherit;
		cursor: pointer;
	}
	button:focus-visible {
		outline: var(--focus-width) solid var(--ring);
		outline-offset: 2px;
	}
	.sr {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
</style>
