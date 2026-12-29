<script lang="ts">
	import { onMount } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { api } from '#lib/api.ts';
	import { byRoom, choreCount, due, dueLabel, sendable } from '#lib/chores.ts';
	import { chores } from '#lib/chores.svelte.ts';
	import { toasts } from '#lib/toasts.svelte.ts';

	interface Props {
		/** Shows nothing at all when no chore is waiting, rather than saying so. */
		quiet?: boolean;
	}
	let { quiet = false }: Props = $props();

	const ticked = new SvelteSet<number>();
	let adding = $state(false);

	const board = $derived(chores.board);
	const waiting = $derived(board ? due(board).filter((c) => !c.in_today) : []);
	// A chore sent or done elsewhere leaves the list, so its tick no longer counts.
	const ids = $derived(sendable(waiting).filter((id) => ticked.has(id)));

	onMount(() => chores.load());

	function toggle(id: number) {
		if (ticked.has(id)) ticked.delete(id);
		else ticked.add(id);
	}

	async function add() {
		const sending = ids;
		adding = true;
		if (await toasts.track(`In today: ${choreCount(sending.length)}`, () => api.sendChores(sending))) ticked.clear();
		adding = false;
	}
</script>

{#if board && (waiting.length || !quiet)}
	<section aria-label="Chores">
		<h2 class="label">Chores</h2>
		{#each byRoom(board, waiting) as g (g.room.id)}
			<h3>{g.room.name}</h3>
			<ul>
				{#each g.chores as c (c.id)}
					<li>
						<label>
							<input type="checkbox" checked={ticked.has(c.id)} onchange={() => toggle(c.id)} />
							<span class="title">{c.title}</span>
							<span class="muted">{c.effort} · {dueLabel(c, board.date)}</span>
						</label>
					</li>
				{/each}
			</ul>
		{:else}
			<p class="muted">No chores waiting. <a href="/chores">Open chores</a></p>
		{/each}
		{#if waiting.length}
			<div class="actions">
				<button class="btn primary" disabled={ids.length === 0 || adding} onclick={add}>Add {ids.length}</button>
				{#if !quiet}<a href="/chores">Open chores</a>{/if}
			</div>
		{/if}
	</section>
{/if}

<style>
	section {
		display: flex;
		flex-direction: column;
		gap: 6px;
	}
	h2,
	h3,
	p {
		margin: 0;
	}
	h3 {
		font-size: 14px;
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	li {
		padding: 2px 0;
	}
	label {
		display: flex;
		align-items: baseline;
		gap: 8px;
		cursor: pointer;
	}
	.title {
		flex: 1;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.actions {
		display: flex;
		align-items: center;
		gap: 12px;
	}
</style>
