import type { Board, ChoreFields, ChoreView, RoomView, Size } from './api';
import { addDays } from './time';

/** Unfinished chores that are due, longest overdue first, then the ones that matter most. */
export function due(board: Board): ChoreView[] {
	return board.chores
		.filter((c) => c.due)
		.sort((a, b) => b.overdue - a.overdue || b.mess_factor - a.mess_factor);
}

export function doneToday(board: Board): ChoreView[] {
	return board.chores.filter((c) => c.last_done_on === board.date);
}

export interface RoomGroup {
	room: RoomView;
	chores: ChoreView[];
}

/** Chores under their rooms, in the order the chores first name them. */
export function byRoom(board: Board, chores: ChoreView[]): RoomGroup[] {
	const groups = new Map<number, RoomGroup>();
	for (const c of chores) {
		const group = groups.get(c.room_id);
		const room = board.rooms.find((r) => r.id === c.room_id);
		if (group) group.chores.push(c);
		else if (room) groups.set(c.room_id, { room, chores: [c] });
	}
	return [...groups.values()];
}

export interface ScheduleDay {
	date: string;
	chores: ChoreView[];
}

/** Each chore on the day it's next due, with overdue ones under today. Empty days are left out. */
export function schedule(board: Board, days = 14): ScheduleDay[] {
	const end = addDays(board.date, days);
	const out = new Map<string, ChoreView[]>([[board.date, due(board)]]);
	for (const c of board.chores) {
		if (!c.due && !c.finished && c.next_due < end) out.set(c.next_due, [...(out.get(c.next_due) ?? []), c]);
	}
	return [...out]
		.filter(([, chores]) => chores.length)
		.sort(([a], [b]) => a.localeCompare(b))
		.map(([date, chores]) => ({ date, chores }));
}

/** The chores that sending would add to today. */
export function sendable(chores: ChoreView[]): number[] {
	return chores.filter((c) => !c.in_today).map((c) => c.id);
}

/** A date like "Thu, Oct 8". */
export function dayLabel(date: string): string {
	return new Date(`${date}T12:00:00`).toLocaleDateString(undefined, { weekday: 'short', month: 'short', day: 'numeric' });
}

export function dueLabel(c: ChoreView, today: string): string {
	if (c.overdue === 1) return '1 day overdue';
	if (c.overdue > 1) return `${c.overdue} days overdue`;
	if (c.next_due === today) return 'due today';
	if (c.next_due === addDays(today, 1)) return 'due tomorrow';
	return `due ${dayLabel(c.next_due)}`;
}

export function everyLabel(days: number): string {
	if (days === 1) return 'every day';
	return days === 7 ? 'every week' : `every ${days} days`;
}

/** "3 chores", for toasts. */
export function choreCount(n: number): string {
	return `${n} ${n === 1 ? 'chore' : 'chores'}`;
}

/** The chore form's values. It keeps both an interval and a date, so switching kinds loses neither. */
export interface ChoreForm {
	title: string;
	notes: string;
	effort: Size;
	mess_factor: number;
	repeats: boolean;
	/** Null while the number field is empty. */
	every_days: number | null;
	due_on: string;
	/** How clean it is now. Sent only for a chore that repeats. */
	level: number;
}

export function blankChore(): ChoreForm {
	return { title: '', notes: '', effort: 'S', mess_factor: 1, repeats: true, every_days: 7, due_on: '', level: 50 };
}

export function choreForm(c: ChoreView): ChoreForm {
	return {
		title: c.title,
		notes: c.notes,
		effort: c.effort,
		mess_factor: c.mess_factor,
		repeats: c.every_days !== null,
		every_days: c.every_days ?? 7,
		due_on: c.due_on ?? '',
		level: c.cleanliness ?? 50
	};
}

const maxEveryDays = 3650;

export function fieldsFrom(form: ChoreForm): { fields: ChoreFields } | { error: string } {
	const title = form.title.trim();
	const every = form.every_days ?? 0;
	if (!title) return { error: 'A chore needs a title.' };
	if (form.repeats && (!Number.isInteger(every) || every < 1 || every > maxEveryDays)) {
		return { error: `${title} can repeat every 1 to ${maxEveryDays} days.` };
	}
	if (!form.repeats && !form.due_on) return { error: `${title} needs a due date.` };
	return {
		fields: {
			title,
			notes: form.notes,
			effort: form.effort,
			mess_factor: form.mess_factor,
			every_days: form.repeats ? every : null,
			due_on: form.repeats ? null : form.due_on,
			level: form.repeats ? form.level : null
		}
	};
}
