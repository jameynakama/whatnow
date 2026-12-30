<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { chores } from '#lib/chores.svelte.ts';
	import { live } from '#lib/live.svelte.ts';
	import type { LayoutProps } from './$types';

	let { children }: LayoutProps = $props();

	const tabs = [
		{ href: '/chores', label: 'Rooms' },
		{ href: '/chores/today', label: 'Today' },
		{ href: '/chores/schedule', label: 'Schedule' },
		{ href: '/chores/all', label: 'All chores' }
	];
	const on = (href: string) =>
		page.url.pathname === href || (href === '/chores' && page.url.pathname.startsWith('/chores/rooms/'));

	onMount(() => chores.load());
</script>

<svelte:head>
	<title>Chores · whatnow</title>
</svelte:head>

<main>
	<header>
		<h1>Chores</h1>
		<a href="/">← whatnow</a>
	</header>
	{#if live.view && !live.view.settings.chores}
		<p>Chores is a beta, and it's off. Turn it on in <a href="/settings/beta">Settings</a>.</p>
	{:else if chores.board}
		<nav aria-label="Chores sections">
			{#each tabs as t (t.href)}
				<a class={['chip', { on: on(t.href) }]} href={t.href} aria-current={on(t.href) ? 'page' : undefined}>{t.label}</a>
			{/each}
		</nav>
		{@render children()}
	{:else}
		<p class="muted">Loading…</p>
	{/if}
</main>

<style>
	main {
		max-width: 780px;
		margin: 0 auto;
		padding: 16px;
		display: flex;
		flex-direction: column;
		gap: 16px;
	}
	header {
		display: flex;
		align-items: baseline;
		justify-content: space-between;
	}
	h1 {
		margin: 0;
		font-weight: var(--heavy);
	}
	nav {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
	}
	.chip {
		background: var(--card);
		color: var(--ink);
		text-decoration: none;
		font-size: 15px;
		padding: 4px 14px;
	}
	.chip.on {
		background: var(--chip);
	}
</style>
