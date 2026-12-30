<script lang="ts">
	import { api } from '#lib/api.ts';
	import { choreCount, dayLabel, schedule, sendable } from '#lib/chores.ts';
	import { chores } from '#lib/chores.svelte.ts';
	import ChoreRow from '#lib/components/ChoreRow.svelte';
	import { toasts } from '#lib/toasts.svelte.ts';

	const board = $derived(chores.board!);
	const rooms = $derived(new Map(board.rooms.map((r) => [r.id, r.name])));

	const send = (ids: number[]) => toasts.track(`In today: ${choreCount(ids.length)}`, () => api.sendChores(ids));
</script>

<p class="muted">The next two weeks. Sending a later day brings its chores into today, to get ahead.</p>
{#each schedule(board) as day (day.date)}
	{const ids = $derived(sendable(day.chores))}
	{const label = $derived(day.date === board.date ? 'Today' : dayLabel(day.date))}
	<section aria-label={label}>
		<div class="head">
			<h2 class="label">{label}</h2>
			{#if ids.length}<button class="btn" onclick={() => send(ids)}>Send day →</button>{/if}
		</div>
		{#each day.chores as c (c.id)}<ChoreRow chore={c} today={board.date} room={rooms.get(c.room_id)} />{/each}
	</section>
{:else}
	<p class="muted">Nothing's coming up.</p>
{/each}

<style>
	p {
		margin: 0;
	}
	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		margin-bottom: 8px;
	}
	h2 {
		margin: 0;
	}
</style>
