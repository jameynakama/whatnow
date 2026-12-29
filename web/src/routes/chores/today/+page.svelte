<script lang="ts">
	import { api } from '#lib/api.ts';
	import { byRoom, choreCount, doneToday, due, sendable } from '#lib/chores.ts';
	import { chores } from '#lib/chores.svelte.ts';
	import ChoreRow from '#lib/components/ChoreRow.svelte';
	import { toasts } from '#lib/toasts.svelte.ts';

	const board = $derived(chores.board!);
	const waiting = $derived(due(board));
	const toSend = $derived(sendable(waiting));
	const done = $derived(doneToday(board));

	const sendAll = () => toasts.track(`In today: ${choreCount(toSend.length)}`, () => api.sendChores(toSend));
</script>

{#each byRoom(board, waiting) as g (g.room.id)}
	<section>
		<h2 class="label">{g.room.name}</h2>
		{#each g.chores as c (c.id)}<ChoreRow chore={c} today={board.date} />{/each}
	</section>
{:else}
	<p class="muted">Nothing's due today.</p>
{/each}
{#if toSend.length}
	<div><button class="btn primary" onclick={sendAll}>Send all to whatnow →</button></div>
{/if}
{#if done.length}
	<section>
		<h2 class="label">Done today</h2>
		<ul>
			{#each done as c (c.id)}<li>✓ {board.rooms.find((r) => r.id === c.room_id)?.name}: {c.title}</li>{/each}
		</ul>
	</section>
{/if}

<style>
	h2 {
		margin: 0 0 8px;
	}
	ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}
</style>
