<script lang="ts">
	import type { ChoreView } from '#lib/api.ts';
	import { byRoom } from '#lib/chores.ts';
	import { chores } from '#lib/chores.svelte.ts';
	import ChoreForm from '#lib/components/ChoreForm.svelte';
	import ChoreRow from '#lib/components/ChoreRow.svelte';

	const board = $derived(chores.board!);
	const groups = $derived(byRoom(board, board.chores.filter((c) => !c.finished)));
	let editing = $state<ChoreView | null>(null);
</script>

{#each groups as g (g.room.id)}
	<section>
		<h2 class="label">{g.room.name}</h2>
		{#each g.chores as c (c.id)}<ChoreRow chore={c} today={board.date} onedit={() => (editing = c)} />{/each}
	</section>
{:else}
	<p class="muted">No chores yet. <a href="/chores">Add a room</a> to start.</p>
{/each}
{#if editing}
	<ChoreForm roomId={editing.room_id} chore={editing} onclose={() => (editing = null)} />
{/if}

<style>
	h2 {
		margin: 0 0 8px;
	}
</style>
