<script lang="ts">
	interface Props {
		label: string;
		/** What's asked before deleting, such as "Delete Mop?". */
		question: string;
		ondelete: () => void;
	}
	let { label, question, ondelete }: Props = $props();

	let asking = $state(false);
</script>

{#if asking}
	<div class="ask" role="group" aria-label={question}>
		<span>{question}</span>
		<button type="button" class="btn delete" onclick={ondelete}>Delete</button>
		<!-- The button that was clicked is gone, so focus moves to the safe answer. -->
		<button type="button" class="btn" {@attach (node) => node.focus()} onclick={() => (asking = false)}>Keep it</button>
	</div>
{:else}
	<button type="button" class="btn delete" onclick={() => (asking = true)}>{label}</button>
{/if}

<style>
	.ask {
		flex: 1 1 100%;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: flex-end;
		gap: 8px;
	}
	span {
		font-weight: var(--heavy);
		overflow-wrap: anywhere;
	}
	.delete {
		margin-left: auto;
		color: var(--danger);
	}
	.ask .delete {
		margin-left: 0;
	}
</style>
