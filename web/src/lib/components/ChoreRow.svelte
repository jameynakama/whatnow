<script lang="ts">
	import { api, type ChoreView } from '#lib/api.ts';
	import { dueLabel, everyLabel } from '#lib/chores.ts';
	import { toasts } from '#lib/toasts.svelte.ts';
	import LevelSlider from './LevelSlider.svelte';

	interface Props {
		chore: ChoreView;
		/** The board's date. */
		today: string;
		/** The chore's room, where the row isn't already under it. */
		room?: string;
		/** Shows the cleanliness slider, on the room's own page. */
		slider?: boolean;
		onedit?: () => void;
	}
	let { chore, today, room, slider = false, onedit }: Props = $props();

	// A repeating chore is there to do again, so its box unticks once the write lands.
	async function complete(e: Event & { currentTarget: HTMLInputElement }) {
		const box = e.currentTarget;
		await toasts.track(`Done: ${chore.title}`, () => api.completeChore(chore.id));
		box.checked = false;
	}
	const send = () => toasts.track(`In today: ${chore.title}`, () => api.sendChores([chore.id]));
	const takeOut = () => toasts.track(`Back to chores: ${chore.title}`, () => api.returnChores([chore.id]));
	const setLevel = (level: number) =>
		toasts.track(`${chore.title}: ${level}% clean`, () => api.setChoreLevel(chore.id, level));
</script>

<article data-chore={chore.id} class={['sticker', { due: chore.due }]}>
	{#if chore.finished}
		<span class="mark" aria-label="done">✓</span>
	{:else}
		<input type="checkbox" aria-label="Mark {chore.title} done" onchange={complete} />
	{/if}
	<div class="main">
		<span class="title">{room ? `${room}: ` : ''}{chore.title}</span>
		<span class="badges">
			<span class="badge">{chore.effort}</span>
			<span class="badge">{chore.every_days ? everyLabel(chore.every_days) : 'one-off'}</span>
			{#if !chore.finished}<span class={['badge', { late: chore.overdue > 0 }]}>{dueLabel(chore, today)}</span>{/if}
		</span>
		{#if chore.notes}<span class="notes">{chore.notes}</span>{/if}
		{#if slider && chore.cleanliness !== null}
			<LevelSlider level={chore.cleanliness} label="How clean: {chore.title}" onset={setLevel} />
		{/if}
	</div>
	{#if !chore.finished}
		<div class="actions">
			{#if chore.in_today}
				<button class="btn" aria-label="Take {chore.title} out of today" onclick={takeOut}>In today ✕</button>
			{:else}
				<button class="btn" aria-label="Send {chore.title} to today" onclick={send}>Send →</button>
			{/if}
			{#if onedit}<button class="btn" aria-label="Edit {chore.title}" onclick={onedit}>Edit</button>{/if}
		</div>
	{/if}
</article>

<style>
	article {
		display: flex;
		align-items: flex-start;
		flex-wrap: wrap;
		gap: 10px;
		padding: 10px 12px;
		margin-bottom: 10px;
	}
	.due {
		background: var(--should);
	}
	input[type='checkbox'],
	.mark {
		width: 20px;
		height: 20px;
		margin: 2px 0 0;
		accent-color: var(--primary);
		text-align: center;
		font-weight: var(--heavy);
	}
	.main {
		flex: 1 1 200px;
		min-width: 0;
		display: flex;
		flex-direction: column;
		gap: 4px;
	}
	.title {
		font-weight: var(--heavy);
		overflow-wrap: anywhere;
	}
	.badges {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
	}
	.badge {
		font-size: 11px;
		font-weight: var(--heavy);
		border: 1.5px solid var(--ink);
		border-radius: var(--pill);
		padding: 0 7px;
		background: var(--card);
	}
	.late {
		background: var(--must);
	}
	.notes {
		font-size: 13px;
		white-space: pre-line;
	}
	.actions {
		display: flex;
		gap: 8px;
		margin-left: auto;
	}
</style>
