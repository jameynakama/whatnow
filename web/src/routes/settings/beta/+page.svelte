<script lang="ts">
	import { api } from '#lib/api.ts';
	import { live } from '#lib/live.svelte.ts';
	import { toasts } from '#lib/toasts.svelte.ts';

	let saving = $state(false);

	// Saves at once, like the theme picker.
	async function toggle(e: Event & { currentTarget: HTMLInputElement }) {
		if (!live.view) return;
		const box = e.currentTarget;
		saving = true;
		try {
			live.view = await api.saveSettings({ ...live.view.settings, chores: box.checked });
		} catch (err) {
			toasts.error(err);
			box.checked = !box.checked;
		} finally {
			saving = false;
		}
	}
</script>

<p class="muted">Features still being worked out. They may change, and they stay off until you turn them on.</p>
{#if live.view}
	<section class="sticker">
		<label>
			<input type="checkbox" checked={live.view.settings.chores} disabled={saving} aria-describedby="about-chores" onchange={toggle} />
			Chores
		</label>
		<p id="about-chores">
			Track how clean each room is as it gets dirty again over time, see what's due, and bring chores into
			your day. Finishing one in either place finishes it in both.
		</p>
		<p class="muted">Turning it off hides your rooms and chores but keeps them.</p>
		{#if live.view.settings.chores}<a href="/chores">Open chores →</a>{/if}
	</section>
{:else}
	<p class="muted">Loading…</p>
{/if}

<style>
	section {
		padding: 20px;
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	label {
		display: flex;
		align-items: center;
		gap: 10px;
		font-size: 18px;
		font-weight: var(--heavy);
	}
	input {
		width: 20px;
		height: 20px;
		margin: 0;
		accent-color: var(--primary);
	}
	p {
		margin: 0;
	}
</style>
