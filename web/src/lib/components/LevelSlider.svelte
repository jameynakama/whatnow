<script lang="ts">
	interface Props {
		level: number;
		label: string;
		/** Saves the level it was let go at. Returns whether it stuck; if not, the slider goes back. */
		onset: (level: number) => Promise<boolean>;
	}
	let { level, label, onset }: Props = $props();

	/** Where the thumb is while it's dragged or saving. Otherwise it follows the level. */
	let dragged = $state<number | null>(null);
	const shown = $derived(dragged ?? Math.round(level));

	// A keyboard sends a change per step, so the write is only for a level that differs.
	async function set(e: Event & { currentTarget: HTMLInputElement }) {
		const input = e.currentTarget;
		const next = Number(input.value);
		if (next === Math.round(level) || !(await onset(next))) input.value = String(Math.round(level));
		dragged = null;
	}
</script>

<label>
	<input
		type="range"
		min="0"
		max="100"
		value={shown}
		aria-label={label}
		aria-valuetext="{shown}% clean"
		oninput={(e) => (dragged = Number(e.currentTarget.value))}
		onchange={set}
	/>
	<span class="percent">{shown}%</span>
</label>

<style>
	label {
		display: flex;
		align-items: center;
		gap: 10px;
	}
	input {
		flex: 1;
		min-width: 0;
		accent-color: var(--primary);
	}
	.percent {
		width: 4ch;
		text-align: right;
		font-weight: var(--heavy);
		font-variant-numeric: tabular-nums;
	}
</style>
