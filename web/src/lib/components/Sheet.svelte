<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		title: string;
		onclose: () => void;
		children: Snippet;
	}
	let { title, onclose, children }: Props = $props();
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && onclose()} />

<div class="scrim" role="presentation" onclick={onclose}></div>
<div class="sticker sheet" role="dialog" aria-modal="true" aria-label={title}>
	<header>
		<h2>{title}</h2>
		<button type="button" class="close" aria-label="Close" onclick={onclose}>✕</button>
	</header>
	{@render children()}
</div>

<style>
	.scrim {
		position: fixed;
		inset: 0;
		background: color-mix(in srgb, var(--ink) 40%, transparent);
		z-index: 40;
	}
	.sheet {
		position: fixed;
		top: 5vh;
		left: 50%;
		transform: translateX(-50%);
		width: min(560px, calc(100vw - 32px));
		max-height: 90vh;
		overflow-y: auto;
		z-index: 41;
		background: var(--paper);
		padding: 18px 20px;
	}
	header {
		display: flex;
		justify-content: space-between;
		align-items: center;
		margin-bottom: 12px;
	}
	h2 {
		margin: 0;
		font-weight: var(--heavy);
	}
	.close {
		background: none;
		border: none;
	}
</style>
