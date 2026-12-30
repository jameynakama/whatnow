<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type ChorePreset, type ChoreView, type RoomType } from '#lib/api.ts';
	import { blankChore, choreForm, fieldsFrom } from '#lib/chores.ts';
	import { toasts } from '#lib/toasts.svelte.ts';
	import ConfirmDelete from './ConfirmDelete.svelte';
	import Sheet from './Sheet.svelte';

	interface Props {
		roomId: number;
		/** Null makes a new chore. */
		chore: ChoreView | null;
		onclose: () => void;
	}
	let { roomId, chore, onclose }: Props = $props();

	// Seeded once, so a refetch mid-edit doesn't wipe what's typed.
	// svelte-ignore state_referenced_locally
	let form = $state(chore ? choreForm(chore) : blankChore());
	let presets = $state<RoomType[]>([]);
	let picked = $state('');
	let problem = $state('');
	let saving = $state(false);

	/** Whether the level is asked for: only as a chore starts repeating. Its slider sets it after. */
	const asksLevel = $derived(form.repeats && chore?.every_days == null);

	onMount(() => {
		if (!chore) api.chorePresets().then((p) => (presets = p), (err) => toasts.error(err));
	});

	function usePreset() {
		const [type, i] = picked.split('/').map(Number);
		const preset: ChorePreset | undefined = presets[type]?.chores[i];
		if (preset) form = { ...form, ...preset, repeats: true };
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		const result = fieldsFrom(form);
		if ('error' in result) {
			problem = result.error;
			return;
		}
		saving = true;
		const { fields } = result;
		const ok = await toasts.track(chore ? `Saved: ${fields.title}` : `Added: ${fields.title}`, () =>
			chore ? api.updateChore(chore.id, fields) : api.createChore(roomId, fields)
		);
		saving = false;
		if (ok) onclose();
	}

	async function remove() {
		if (chore && (await toasts.track(`Deleted: ${chore.title}`, () => api.deleteChore(chore.id)))) onclose();
	}
</script>

<Sheet title={chore ? 'Edit chore' : 'New chore'} {onclose}>
	<form onsubmit={save} novalidate>
		{#if presets.length}
			<label>
				<span class="label">Start from</span>
				<select class="field" bind:value={picked} onchange={usePreset}>
					<option value="">Scratch</option>
					{#each presets as type, t (type.name)}
						<optgroup label={type.name}>
							{#each type.chores as p, i (p.title)}<option value="{t}/{i}">{p.title}</option>{/each}
						</optgroup>
					{/each}
				</select>
			</label>
		{/if}
		<label>
			<span class="label">Title</span>
			<input class="field" bind:value={form.title} />
		</label>
		<label>
			<span class="label">Notes</span>
			<textarea class="field" rows="2" bind:value={form.notes}></textarea>
		</label>
		<div class="row">
			<label>
				<span class="label">How often</span>
				<select class="field" bind:value={form.repeats}>
					<option value={true}>Repeats</option>
					<option value={false}>One-off</option>
				</select>
			</label>
			{#if form.repeats}
				<label>
					<span class="label">Days between</span>
					<input class="field" type="number" min="1" max="3650" bind:value={form.every_days} />
				</label>
			{:else}
				<label>
					<span class="label">Due</span>
					<input class="field" type="date" bind:value={form.due_on} />
				</label>
			{/if}
		</div>
		<div class="row">
			<label>
				<span class="label">Effort</span>
				<select class="field" bind:value={form.effort}>
					<option value="S">S, under an hour</option>
					<option value="M">M, one to three hours</option>
					<option value="L">L, more</option>
				</select>
			</label>
			<label>
				<span class="label">Mess factor</span>
				<select class="field" bind:value={form.mess_factor}>
					<option value={1}>1, barely shows</option>
					<option value={2}>2, matters</option>
					<option value={3}>3, gross if skipped</option>
				</select>
			</label>
		</div>
		{#if asksLevel}
			<label>
				<span class="label">How clean is it now? {form.level}%</span>
				<input type="range" min="0" max="100" bind:value={form.level} />
			</label>
		{/if}
		{#if problem}<p class="problem" role="alert">{problem}</p>{/if}
		<div class="actions">
			<button class="btn primary" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button>
			<button type="button" class="btn" onclick={onclose}>Cancel</button>
			{#if chore}<ConfirmDelete label="Delete" question="Delete {chore.title}?" ondelete={remove} />{/if}
		</div>
	</form>
</Sheet>

<style>
	form {
		display: flex;
		flex-direction: column;
		gap: 12px;
	}
	label {
		display: flex;
		flex-direction: column;
		gap: 4px;
		flex: 1;
		min-width: 0;
	}
	.row {
		display: flex;
		gap: 12px;
	}
	input[type='range'] {
		accent-color: var(--primary);
	}
	.problem {
		margin: 0;
		color: var(--danger);
		font-weight: var(--heavy);
	}
	.actions {
		display: flex;
		flex-wrap: wrap;
		gap: 10px;
	}
</style>
