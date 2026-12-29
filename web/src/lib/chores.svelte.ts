import { api, type Board } from './api';
import { toasts } from './toasts.svelte';

const debounce = 100;

/** The house, refetched whole whenever the server says something changed. */
class ChoresState {
	board = $state<Board | null>(null);
	#timer: ReturnType<typeof setTimeout> | undefined;

	async refresh(): Promise<void> {
		this.board = await api.chores();
	}

	/** Loads the board for a screen that needs it, saying so if it can't. */
	load(): void {
		this.refresh().catch((err) => toasts.error(err));
	}

	/** Refreshes once a burst of changes settles, if any screen has loaded the board. */
	changed(): void {
		if (!this.board) return;
		clearTimeout(this.#timer);
		this.#timer = setTimeout(() => this.load(), debounce);
	}
}

export const chores = new ChoresState();
