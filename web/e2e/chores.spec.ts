import type { APIRequestContext, Page } from '@playwright/test';
import { expect, setUp, startDay, test } from './fixtures';

async function turnOn(request: APIRequestContext): Promise<void> {
	const view = await (await request.get('/api/v1/settings')).json();
	const res = await request.put('/api/v1/settings', { data: { ...view.settings, chores: true } });
	expect(res.ok()).toBe(true);
}

/** A kitchen with one due chore, and one due in three days. */
async function kitchen(request: APIRequestContext): Promise<void> {
	const chore = (title: string, every_days: number, level: number) => ({
		title, notes: '', effort: 'S', mess_factor: 2, every_days, due_on: null, level
	});
	const res = await request.post('/api/v1/rooms', {
		data: { name: 'Kitchen', chores: [chore('Mop', 7, 0), chore('Dust', 3, 100)] }
	});
	expect(res.ok()).toBe(true);
}

const said = (page: Page, text: string) => page.getByRole('status').filter({ hasText: text });
const unplanned = (page: Page) =>
	page.locator('section').filter({ has: page.getByRole('heading', { name: 'Unplanned' }) });

test('chores stay out of the way until Settings turns them on', async ({ page, request }) => {
	await setUp(request);
	await startDay(request, 'buy milk');
	await page.goto('/');
	await page.getByLabel('Menu').click();
	await expect(page.getByRole('link', { name: 'All tasks' })).toBeVisible();
	await expect(page.getByRole('link', { name: 'Chores' })).toHaveCount(0);

	await page.goto('/settings');
	await page.getByRole('link', { name: 'Beta' }).click();
	const toggle = page.getByRole('checkbox', { name: 'Chores' });
	await toggle.check();
	await page.getByRole('link', { name: 'Open chores' }).click();
	await expect(page.getByText('No rooms yet')).toBeVisible();
	await page.goto('/');
	await page.getByLabel('Menu').click();
	await expect(page.getByRole('link', { name: 'Chores' })).toBeVisible();

	// Picking a theme saves the whole settings document, and must keep chores on.
	await page.goto('/settings');
	await page.getByLabel('Paper').check();
	await expect(page.locator('html')).toHaveAttribute('data-theme', 'paper');
	await page.goto('/settings/beta');
	await expect(toggle).toBeChecked();

	await toggle.uncheck();
	await expect(page.getByRole('link', { name: 'Open chores' })).toHaveCount(0);
	await page.goto('/chores');
	await expect(page.getByText("it's off")).toBeVisible();
});

test('a chore from a preset goes through the morning and cleans its room', async ({ page, request }) => {
	await setUp(request);
	await turnOn(request);
	await page.goto('/chores');
	await page.getByRole('button', { name: '+ Room' }).click();
	const form = page.getByRole('dialog', { name: 'New room' });
	await form.getByLabel('Kind').selectOption('Bathroom');
	for (const extra of ['Sink and counter', 'Mirror', 'Shower or tub', 'Mop', 'Wash towels']) {
		await form.getByRole('button', { name: `Remove ${extra}` }).click();
	}
	await form.getByRole('button', { name: '+ Chore' }).click();
	await page.keyboard.type('Empty bin');
	// Another kind swaps its own chores in, and leaves the one typed by hand.
	await form.getByLabel('Kind').selectOption('Office');
	await expect(form.getByRole('button', { name: 'Remove Clear desk' })).toBeVisible();
	await expect(form.getByRole('button', { name: 'Remove Empty bin' })).toBeVisible();
	await form.getByLabel('Kind').selectOption('Bathroom');
	for (const extra of ['Sink and counter', 'Mirror', 'Shower or tub', 'Mop', 'Wash towels']) {
		await form.getByRole('button', { name: `Remove ${extra}` }).click();
	}
	await form.getByLabel(/How clean is it now/).fill('0');
	await form.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByRole('meter', { name: 'Bathroom cleanliness' })).toHaveAttribute('aria-valuenow', '0');
	await expect(page.getByText('2 due · worst: Toilet')).toBeVisible();

	await page.goto('/morning');
	await page.getByRole('region', { name: 'Chores' }).getByLabel('Toilet').check();
	await page.getByRole('button', { name: 'Add 1' }).click();
	await expect(said(page, 'In today: 1 chore')).toBeVisible();
	await page.getByRole('region', { name: 'Chores' }).getByLabel('Empty bin').check();
	await page.getByRole('button', { name: 'Add 1' }).click();
	// With nothing left to offer, the morning drops the picker.
	await expect(page.getByRole('region', { name: 'Chores' })).toHaveCount(0);
	await page.getByRole('button', { name: 'Skip' }).click();
	await page.getByRole('button', { name: 'Plan my day →' }).click();
	await page.getByRole('button', { name: "Let's go →" }).click();

	await page.locator('article', { hasText: 'Bathroom: Toilet' }).getByLabel('Mark done').check();
	await expect(said(page, 'Done: Bathroom: Toilet')).toBeVisible();
	await page.goto('/chores');
	// The toilet's mess factor is 3 and the bin's is 1.
	await expect(page.getByRole('meter', { name: 'Bathroom cleanliness' })).toHaveAttribute('aria-valuenow', '75');
});

test('a day sent from the schedule waits in Unplanned, and can go back', async ({ page, request }) => {
	await setUp(request);
	await turnOn(request);
	await kitchen(request);
	await startDay(request, 'buy milk');
	await page.goto('/chores/schedule');
	await page.getByRole('button', { name: 'Send day →' }).last().click();
	await expect(page.getByRole('button', { name: 'Take Dust out of today' })).toBeVisible();

	await page.goto('/');
	const card = unplanned(page).locator('article', { hasText: 'Kitchen: Dust' });
	await card.getByLabel('More actions').click();
	await expect(card.getByRole('button', { name: 'Push to tomorrow' })).toHaveCount(0);
	await card.getByRole('button', { name: 'Back to chores' }).click();
	await expect(card).toHaveCount(0);

	// The button on Today offers what's due, for a day that's already going.
	await page.getByRole('button', { name: 'Chores' }).click();
	await page.getByLabel('Mop').check();
	await page.getByRole('button', { name: 'Add 1' }).click();
	await expect(unplanned(page).getByText('Kitchen: Mop')).toBeVisible();
	await expect(page.getByText('No chores waiting.')).toBeVisible();
});

test('wrap-up leaves an unfinished chore out of triage and returns it', async ({ page, request }) => {
	await setUp(request);
	await turnOn(request);
	await kitchen(request);
	const board = await (await request.get('/api/v1/chores')).json();
	const mop = board.chores.find((c: { title: string }) => c.title === 'Mop');
	await request.post('/api/v1/chores/send', { data: { ids: [mop.id] } });
	await startDay(request, 'buy milk');

	await page.goto('/wrap');
	await page.getByRole('button', { name: 'Next →' }).click();
	await expect(page.getByText('buy milk')).toBeVisible();
	await expect(page.getByText('Kitchen: Mop')).toHaveCount(0);
	await page.getByRole('button', { name: 'Next →' }).click();
	await page.getByRole('button', { name: 'Wrap up' }).click();
	await expect(page.getByRole('heading', { name: 'Goodnight 🌙' })).toBeVisible();

	await page.goto('/chores/today');
	await expect(page.getByRole('button', { name: 'Send Mop to today' })).toBeVisible();
});

test("a chore's slider moves its room's score, which can't be set by hand", async ({ page, request }) => {
	await setUp(request);
	await turnOn(request);
	await kitchen(request);
	await page.goto('/chores');
	await page.getByRole('link', { name: /Kitchen/ }).click();
	const room = page.getByRole('meter', { name: 'Kitchen cleanliness' });
	await expect(room).toHaveAttribute('aria-valuenow', '50');
	await expect(page.getByRole('slider')).toHaveCount(2);
	await page.getByLabel('How clean: Dust').fill('20');
	await expect(room).toHaveAttribute('aria-valuenow', '10');
	await page.getByRole('button', { name: 'Undo' }).click();
	await expect(room).toHaveAttribute('aria-valuenow', '50');

	await page.getByRole('button', { name: 'Edit Dust' }).click();
	const form = page.getByRole('dialog', { name: 'Edit chore' });
	await form.getByLabel('Days between').fill('0');
	await form.getByRole('button', { name: 'Save' }).click();
	await expect(form.getByRole('alert')).toContainText('1 to 3650 days');
	await form.getByLabel('Days between').fill('30');
	await form.getByRole('button', { name: 'Save' }).click();
	await expect(page.getByText('every 30 days')).toBeVisible();
});

test('deleting a chore or a room asks first', async ({ page, request }) => {
	await setUp(request);
	await turnOn(request);
	await kitchen(request);
	await page.goto('/chores');
	await page.getByRole('link', { name: /Kitchen/ }).click();

	await page.getByRole('button', { name: 'Edit Dust' }).click();
	const form = page.getByRole('dialog', { name: 'Edit chore' });
	await form.getByRole('button', { name: 'Delete' }).click();
	const askChore = form.getByRole('group', { name: 'Delete Dust?' });
	await askChore.getByRole('button', { name: 'Keep it' }).click();
	await expect(askChore).toHaveCount(0);
	await form.getByRole('button', { name: 'Delete' }).click();
	await askChore.getByRole('button', { name: 'Delete' }).click();
	await expect(form).toHaveCount(0);
	await expect(page.getByText('Dust', { exact: true })).toHaveCount(0);

	await page.getByRole('button', { name: 'Delete room' }).click();
	const askRoom = page.getByRole('group', { name: 'Delete Kitchen and its 1 chore?' });
	await expect(page.getByRole('heading', { name: 'Kitchen' })).toBeVisible();
	await askRoom.getByRole('button', { name: 'Delete' }).click();
	await expect(page.getByText('No rooms yet')).toBeVisible();
});
