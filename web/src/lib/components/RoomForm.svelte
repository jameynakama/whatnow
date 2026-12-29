<script lang="ts">
	import { onMount } from 'svelte';
	import { api, type ChoreFields, type RoomType } from '#lib/api.ts';
	import { blankChore, fieldsFrom, type ChoreForm } from '#lib/chores.ts';
	import { toasts } from '#lib/toasts.svelte.ts';
	import Sheet from './Sheet.svelte';

	let { onclose }: { onclose: () => void } = $props();

	let types = $state<RoomType[]>([]);
	let type = $state('');
	let name = $state('');
	/** How clean the room is now, which every chore starts at. */
	let level = $state(50);
	let picks = $state<{ on: boolean; form: ChoreForm }[]>([]);
	let problem = $state('');
	let saving = $state(false);

	onMount(() => {
		api.chorePresets().then((t) => (types = t), (err) => toasts.error(err));
	});

	// A name typed by hand stays. One a type filled in follows the type.
	function choose() {
		const chosen = types.find((t) => t.name === type);
		if (!name.trim() || types.some((t) => t.name === name)) name = type;
		picks = (chosen?.chores ?? []).map((p) => ({ on: true, form: { ...blankChore(), ...p } }));
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		problem = name.trim() ? '' : 'A room needs a name.';
		const fields: ChoreFields[] = [];
		for (const p of picks.filter((p) => p.on)) {
			const result = fieldsFrom({ ...p.form, level });
			if ('error' in result) problem ||= result.error;
			else fields.push(result.fields);
		}
		if (problem) return;
		saving = true;
		const ok = await toasts.track(`Added: ${name.trim()}`, () => api.createRoom(name.trim(), fields));
		saving = false;
		if (ok) onclose();
	}
</script>

<Sheet title="New room" {onclose}>
	<form onsubmit={save} novalidate>
		<div class="row">
			<label>
				<span class="label">Kind</span>
				<select class="field" bind:value={type} onchange={choose}>
					<option value="">Blank</option>
					{#each types as t (t.name)}<option value={t.name}>{t.name}</option>{/each}
				</select>
			</label>
			<label>
				<span class="label">Name</span>
				<input class="field" bind:value={name} />
			</label>
		</div>
		{#if picks.length}
			<fieldset>
				<legend class="label">Chores</legend>
				{#each picks as p, i (i)}
					<div class="pick">
						<input type="checkbox" aria-label="Include {p.form.title}" bind:checked={p.on} />
						<input class="field" aria-label="Chore {i + 1}" bind:value={p.form.title} disabled={!p.on} />
						<span class="every">every</span>
						<input class="field days" type="number" min="1" max="3650" aria-label="Days between: {p.form.title}" bind:value={p.form.every_days} disabled={!p.on} />
						<span>days</span>
					</div>
				{/each}
			</fieldset>
			<label>
				<span class="label">How clean is it now? {level}%</span>
				<input type="range" min="0" max="100" bind:value={level} />
			</label>
		{/if}
		{#if problem}<p class="problem" role="alert">{problem}</p>{/if}
		<div class="actions">
			<button class="btn primary" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button>
			<button type="button" class="btn" onclick={onclose}>Cancel</button>
		</div>
	</form>
</Sheet>

<style>
	form,
	fieldset {
		display: flex;
		flex-direction: column;
		gap: 12px;
	}
	fieldset {
		border: none;
		margin: 0;
		padding: 0;
		gap: 8px;
	}
	legend {
		padding: 0;
		margin-bottom: 6px;
	}
	label {
		display: flex;
		flex-direction: column;
		gap: 4px;
		flex: 1;
		min-width: 0;
	}
	.row,
	.actions {
		display: flex;
		gap: 12px;
	}
	.pick {
		display: flex;
		align-items: center;
		gap: 8px;
	}
	.pick .field {
		flex: 1;
		min-width: 0;
	}
	.pick .days {
		flex: 0 0 76px;
	}
	@media (max-width: 480px) {
		.every {
			display: none;
		}
		.pick .days {
			flex-basis: 60px;
		}
	}
	input[type='checkbox'],
	input[type='range'] {
		accent-color: var(--primary);
	}
	input[type='checkbox'] {
		width: 20px;
		height: 20px;
	}
	.problem {
		margin: 0;
		color: var(--danger);
		font-weight: var(--heavy);
	}
</style>
