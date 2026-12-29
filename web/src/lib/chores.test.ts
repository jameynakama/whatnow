import { describe, expect, it } from 'vitest';
import type { Board, ChoreView, RoomView } from './api';
import { blankChore, byRoom, choreForm, doneToday, due, dueLabel, everyLabel, fieldsFrom, schedule, sendable } from './chores';

const room = (id: number, name: string): RoomView => ({ id, name, score: 50, due: 0, worst_id: null });

const chore = (id: number, next_due: string, over: Partial<ChoreView> = {}): ChoreView => ({
	id,
	room_id: 1,
	title: `chore ${id}`,
	notes: '',
	effort: 'S',
	mess_factor: 1,
	every_days: 7,
	due_on: null,
	last_done_on: null,
	cleanliness: 50,
	next_due,
	due: next_due <= '2026-10-05',
	overdue: 0,
	in_today: false,
	finished: false,
	...over
});

const board = (chores: ChoreView[]): Board => ({ date: '2026-10-05', rooms: [room(1, 'Kitchen'), room(2, 'Bathroom')], chores });
const ids = (cs: ChoreView[]) => cs.map((c) => c.id);

describe('chore lists', () => {
	it('Should list due chores by how overdue they are, then by mess factor', () => {
		const b = board([
			chore(1, '2026-10-05'),
			chore(2, '2026-10-05', { mess_factor: 3 }),
			chore(3, '2026-10-01', { overdue: 4 }),
			chore(4, '2026-10-06'),
			chore(5, '2026-10-01', { finished: true, due: false })
		]);
		expect(ids(due(b))).toEqual([3, 2, 1]);
	});

	it('Should group chores under their rooms, in the order the chores first name them', () => {
		const b = board([chore(1, '2026-10-01', { room_id: 2 }), chore(2, '2026-10-01'), chore(3, '2026-10-01', { room_id: 2 })]);
		expect(byRoom(b, b.chores).map((g) => [g.room.name, ids(g.chores)])).toEqual([
			['Bathroom', [1, 3]],
			['Kitchen', [2]]
		]);
	});

	it('Should schedule two weeks, with overdue chores under today and empty days left out', () => {
		const b = board([
			chore(1, '2026-10-18'),
			chore(2, '2026-10-19'),
			chore(3, '2026-10-01', { overdue: 4 }),
			chore(4, '2026-10-05'),
			chore(5, '2026-10-05', { finished: true, due: false })
		]);
		expect(schedule(b).map((d) => [d.date, ids(d.chores)])).toEqual([
			['2026-10-05', [3, 4]],
			['2026-10-18', [1]]
		]);
	});

	it('Should send only what is not in today yet', () => {
		expect(sendable([chore(1, '2026-10-05', { in_today: true }), chore(2, '2026-10-05')])).toEqual([2]);
	});

	it('Should list what was done today', () => {
		const b = board([chore(1, '2026-10-12', { last_done_on: '2026-10-05' }), chore(2, '2026-10-06', { last_done_on: '2026-10-04' })]);
		expect(ids(doneToday(b))).toEqual([1]);
	});
});

describe('chore labels', () => {
	it.each([
		['2026-10-05', 0, 'due today'],
		['2026-10-04', 1, '1 day overdue'],
		['2026-10-02', 3, '3 days overdue'],
		['2026-10-06', 0, 'due tomorrow']
	])('Should call a chore due %s "%s"', (next, overdue, want) => {
		expect(dueLabel(chore(1, next, { overdue }), '2026-10-05')).toBe(want);
	});

	it('Should name intervals plainly', () => {
		expect([1, 7, 10].map(everyLabel)).toEqual(['every day', 'every week', 'every 10 days']);
	});
});

describe('chore form', () => {
	it('Should make a repeating chore with its starting level and no date', () => {
		const form = { ...blankChore(), title: ' Mop ', every_days: 14, due_on: '2026-10-09', level: 30, mess_factor: 3 };
		expect(fieldsFrom(form)).toEqual({
			fields: { title: 'Mop', notes: '', effort: 'S', mess_factor: 3, every_days: 14, due_on: null, level: 30 }
		});
	});

	it('Should make a one-off with a date and no interval', () => {
		const form = { ...blankChore(), title: 'Fix tap', repeats: false, due_on: '2026-10-09' };
		expect(fieldsFrom(form)).toMatchObject({ fields: { every_days: null, due_on: '2026-10-09', level: null } });
	});

	it.each([
		['a blank title', { title: ' ' }],
		['an interval of 0', { every_days: 0 }],
		['a cleared interval', { every_days: null }],
		['part of a day', { every_days: 1.5 }],
		['too long an interval', { every_days: 3651 }],
		['a one-off with no date', { repeats: false }]
	])('Should refuse %s', (_, over) => {
		expect(fieldsFrom({ ...blankChore(), title: 'Mop', ...over })).toHaveProperty('error');
	});

	it('Should keep an edited chore as it was', () => {
		const c = chore(1, '2026-10-09', { every_days: null, due_on: '2026-10-09', cleanliness: null, mess_factor: 2 });
		expect(fieldsFrom(choreForm(c))).toMatchObject({
			fields: { title: 'chore 1', effort: 'S', mess_factor: 2, every_days: null, due_on: '2026-10-09' }
		});
	});
});
