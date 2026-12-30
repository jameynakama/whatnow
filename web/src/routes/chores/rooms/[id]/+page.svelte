<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, type ChoreView } from '#lib/api.ts';
	import { choreCount } from '#lib/chores.ts';
	import { chores } from '#lib/chores.svelte.ts';
	import ChoreForm from '#lib/components/ChoreForm.svelte';
	import ChoreRow from '#lib/components/ChoreRow.svelte';
	import ConfirmDelete from '#lib/components/ConfirmDelete.svelte';
	import Meter from '#lib/components/Meter.svelte';
	import { toasts } from '#lib/toasts.svelte.ts';

	const id = $derived(Number(page.params.id));
	const room = $derived(chores.board?.rooms.find((r) => r.id === id));
	const mine = $derived(chores.board?.chores.filter((c) => c.room_id === id) ?? []);

	const question = $derived(`Delete ${room?.name}${mine.length ? ` and its ${choreCount(mine.length)}` : ''}?`);

	/** The chore open in the form. Null is a new one. */
	let editing = $state<ChoreView | null | undefined>(undefined);
	let name = $state<string | null>(null);

	async function rename(e: SubmitEvent) {
		e.preventDefault();
		const next = name?.trim() ?? '';
		if (await toasts.track(`Renamed: ${next}`, () => api.renameRoom(id, next))) name = null;
	}

	async function remove() {
		if (!room) return;
		const text = mine.length ? `Deleted ${room.name} and ${choreCount(mine.length)}` : `Deleted ${room.name}`;
		if (await toasts.track(text, () => api.deleteRoom(id))) goto('/chores');
	}
</script>

{#if room && chores.board}
	<section class="sticker head">
		{#if name === null}
			<div class="row">
				<h2>{room.name}</h2>
				<button class="btn" onclick={() => (name = room.name)}>Rename</button>
				<ConfirmDelete label="Delete room" {question} ondelete={remove} />
			</div>
		{:else}
			<form class="row" onsubmit={rename}>
				<input class="field" aria-label="Room name" bind:value={name} />
				<button class="btn primary">Save</button>
				<button type="button" class="btn" onclick={() => (name = null)}>Cancel</button>
			</form>
		{/if}
		{#if room.score !== null}
			<div class="score">
				<Meter level={room.score} label="{room.name} cleanliness" />
				<span>{Math.round(room.score)}%</span>
			</div>
		{/if}
	</section>
	<div>
		{#each mine as c (c.id)}
			<ChoreRow chore={c} today={chores.board.date} slider onedit={() => (editing = c)} />
		{:else}
			<p class="muted">No chores here yet.</p>
		{/each}
		<button class="btn primary" onclick={() => (editing = null)}>+ Chore</button>
	</div>
	{#if editing !== undefined}
		<ChoreForm roomId={id} chore={editing} onclose={() => (editing = undefined)} />
	{/if}
{:else}
	<p>That room isn't here any more. <a href="/chores">Back to rooms</a></p>
{/if}

<style>
	.head {
		display: flex;
		flex-direction: column;
		gap: 10px;
		padding: 14px 16px;
	}
	.row {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 8px;
	}
	.row .field {
		flex: 1 1 160px;
		width: auto;
	}
	h2 {
		flex: 1 1 160px;
		margin: 0;
		overflow-wrap: anywhere;
	}
	p {
		margin: 0;
	}
	.score {
		display: grid;
		grid-template-columns: 1fr auto;
		align-items: center;
		gap: 10px;
		font-weight: var(--heavy);
	}
</style>
