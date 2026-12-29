<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, type ChoreView } from '#lib/api.ts';
	import { choreCount } from '#lib/chores.ts';
	import { chores } from '#lib/chores.svelte.ts';
	import ChoreForm from '#lib/components/ChoreForm.svelte';
	import ChoreRow from '#lib/components/ChoreRow.svelte';
	import LevelSlider from '#lib/components/LevelSlider.svelte';
	import { toasts } from '#lib/toasts.svelte.ts';

	const id = $derived(Number(page.params.id));
	const room = $derived(chores.board?.rooms.find((r) => r.id === id));
	const mine = $derived(chores.board?.chores.filter((c) => c.room_id === id) ?? []);

	/** The chore open in the form. Null is a new one. */
	let editing = $state<ChoreView | null | undefined>(undefined);
	let name = $state<string | null>(null);

	async function lower(level: number): Promise<boolean> {
		if (!room || level >= (room.score ?? 0)) return false;
		return toasts.track(`${room.name}: down to ${level}%`, () => api.lowerRoom(id, level));
	}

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
				<button class="btn delete" onclick={remove}>Delete room</button>
			</div>
		{:else}
			<form class="row" onsubmit={rename}>
				<input class="field" aria-label="Room name" bind:value={name} />
				<button class="btn primary">Save</button>
				<button type="button" class="btn" onclick={() => (name = null)}>Cancel</button>
			</form>
		{/if}
		{#if room.score !== null}
			<LevelSlider level={room.score} label="How clean: {room.name}" onset={lower} />
			<p class="muted">Drag it down when the whole room gets messy. Doing its chores brings it back up.</p>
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
		font-size: 14px;
	}
	.delete {
		color: var(--danger);
	}
</style>
