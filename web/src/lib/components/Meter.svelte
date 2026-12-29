<script lang="ts">
	interface Props {
		/** 0 to 100. */
		level: number;
		label: string;
	}
	let { level, label }: Props = $props();
	const shown = $derived(Math.round(level));
</script>

<div class="meter" role="meter" aria-label={label} aria-valuenow={shown} aria-valuemin="0" aria-valuemax="100">
	<div class="fill" class:low={shown < 34} class:mid={shown >= 34 && shown < 67} style:width="{shown}%"></div>
</div>

<style>
	.meter {
		height: 16px;
		border: var(--line);
		border-radius: var(--pill);
		background: var(--card);
		overflow: hidden;
	}
	.fill {
		height: 100%;
		background: var(--success-ink);
	}
	.mid {
		background: var(--chip);
	}
	.low {
		background: var(--now);
	}
</style>
