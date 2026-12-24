<!-- Replaces the shell's empty AccountBar. Signed in it holds a link to the account page and Sign
     out; signed out (the nav is shown there only on a declared public page, browse posture) it
     holds Sign in and Sign up, which carry where the visitor was as `next`. Cognito's hosted page
     offers sign-up as well as sign-in, so both links go through /sign-in.
     Sign out is a POST form button, never a link: a link can be prefetched, or followed from a
     page the visitor does not control, and either would sign them out. With script (always, in a
     browser) the submit is intercepted: the work registered with onBeforeSignOut in
     lib/shell/signout.ts runs first (wiping the data layer's local copy), then the API is called by
     fetch and the page navigates to Cognito's sign-out page, which clears Cognito's own cookie (so
     the next "Sign in" asks for the password again). It is not a plain form post answered by 303:
     the hosted site's CSP has form-action 'self', which blocks a form whose redirect leaves the
     site. Without script the form still posts and the API clears the session, but the browser may
     refuse the redirect. -->
<script lang="ts">
	import { page } from '$app/state';
	import { signOutAndLeave } from '../auth/client';
	import { runBeforeSignOut } from './signout';

	// The link is the way to the page whatever the app's navigation is (a hub or a single page has
	// none). It is drawn only when the app has the page, at the top level or in a route group.
	const accountPage =
		Object.keys(
			import.meta.glob([
				'/src/routes/account/+page.svelte',
				'/src/routes/\\(*\\)/account/+page.svelte'
			])
		).length > 0;

	const here = $derived(encodeURIComponent(page.url.pathname + page.url.search));
	let busy = $state(false);
	let failed = $state(false);

	async function onsubmit(event: SubmitEvent) {
		event.preventDefault();
		busy = true;
		failed = false;
		if ((await runBeforeSignOut()) && (await signOutAndLeave()).ok) return;
		busy = false;
		failed = true;
	}
</script>

{#if page.data.signedIn}
	<div class="account-bar">
		{#if accountPage}
			<a
				href="/account"
				data-testid="account-link"
				aria-current={page.url.pathname === '/account' ? 'page' : undefined}>Account</a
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
		<a href="/sign-in?next={here}" data-testid="sign-up-link">Sign up</a>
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
