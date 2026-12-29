<script lang="ts">
	import { chores } from '#lib/chores.svelte.ts';
	import Meter from '#lib/components/Meter.svelte';
	import RoomForm from '#lib/components/RoomForm.svelte';

	let adding = $state(false);
	const titles = $derived(new Map(chores.board?.chores.map((c) => [c.id, c.title])));
</script>

{#each chores.board?.rooms ?? [] as r (r.id)}
	<a class="sticker room" href="/chores/rooms/{r.id}">
		<span class="top">
			<span class="name">{r.name}</span>
			{#if r.score !== null}<span class="score">{Math.round(r.score)}%</span>{/if}
		</span>
		{#if r.score !== null}<Meter level={r.score} label="{r.name} cleanliness" />{/if}
		<span class="muted">
			{r.due ? `${r.due} due` : 'Nothing due'}{r.worst_id ? ` · worst: ${titles.get(r.worst_id)}` : ''}
		</span>
	</a>
{:else}
	<p class="muted">No rooms yet. Add one, and pick from its usual chores.</p>
{/each}
<div><button class="btn primary" onclick={() => (adding = true)}>+ Room</button></div>
{#if adding}<RoomForm onclose={() => (adding = false)} />{/if}

<style>
	.room {
		display: flex;
		flex-direction: column;
		gap: 6px;
		padding: 12px 16px;
		color: var(--ink);
		text-decoration: none;
		font-weight: normal;
	}
	.top {
		display: flex;
		justify-content: space-between;
		font-size: 18px;
		font-weight: var(--heavy);
	}
	.name {
		overflow-wrap: anywhere;
	}
</style>
