<!-- Replaces the shell's empty AccountBar. Signed in it holds a link to the change-password screen
     and Sign out; signed out (the nav is shown there only on a declared public page, browse
     posture) it holds Sign in and Sign up, which carry where the visitor was as `next`. Sign up is
     the app's /sign-up screen; an invite-only app sends it on to /sign-in.
     Sign out is a POST form button, never a link: a link can be prefetched, or followed from a
     page the visitor does not control, and either would sign them out. The browser posts the form
     and the API answers 303 to /sign-in with the session cookies cleared. The API refuses a form
     post that did not come from this site. Work to finish first (wiping the data layer's local
     copy) is registered with onBeforeSignOut in lib/shell/signout.ts; without script the form
     still posts. -->
<script lang="ts">
	import { page } from '$app/state';
	import { runBeforeSignOut } from './signout';

	// The link is the way to the page whatever the app's navigation is (a hub or a single page has
	// none). It is drawn only when the app has the page, at the top level or in a route group.
	const passwordPage =
		Object.keys(
			import.meta.glob([
				'/src/routes/change-password/+page.svelte',
				'/src/routes/\\(*\\)/change-password/+page.svelte'
			])
		).length > 0;

	const here = $derived(encodeURIComponent(page.url.pathname + page.url.search));
	let busy = $state(false);
	let failed = $state(false);

	async function onsubmit(event: SubmitEvent) {
		const form = event.currentTarget as HTMLFormElement;
		event.preventDefault();
		busy = true;
		failed = false;
		if (await runBeforeSignOut()) {
			form.submit();
			return;
		}
		busy = false;
		failed = true;
	}
</script>

{#if page.data.signedIn}
	<div class="account-bar">
		{#if passwordPage}
			<a
				href="/change-password"
				data-testid="account-link"
				aria-current={page.url.pathname === '/change-password' ? 'page' : undefined}>Change password</a
			>
		{/if}
		<form method="POST" action="/api/auth/sign-out" data-testid="sign-out-form" {onsubmit}>
			<button type="submit" data-testid="sign-out-button" disabled={busy}>Sign out</button>
			{#if failed}
				<p role="alert" data-testid="sign-out-failed">You were not signed out: some changes have not been saved.</p>
			{/if}
		</form>
	</div>
{:else}
	<nav aria-label="Account">
		<a href="/sign-in?next={here}" data-testid="sign-in-link">Sign in</a>
		<a href="/sign-up?next={here}" data-testid="sign-up-link">Sign up</a>
	</nav>
{/if}

<style>
	.account-bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: flex-end;
		gap: 0 1rem;
	}
	.account-bar a,
	.account-bar button {
		min-height: 2.75rem;
	}
	.account-bar a {
		display: inline-flex;
		align-items: center;
	}
</style>
