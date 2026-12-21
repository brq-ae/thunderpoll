import { expect, test, type APIRequestContext } from '@playwright/test';
import { healthy, press, signIn, username } from './help';

test.afterEach(async ({ browser }) => {
  await Promise.all(browser.contexts().map((c) => c.close()));
});

const words = {
  'en-GB': { events: 'Events', account: 'Account', aiOpen: 'Create with AI', aiTitle: 'Create an event with AI', close: 'Close', newEvent: 'New event', back: 'Your events', discard: 'Discard event', sure: 'Yes, discard this event', keep: 'No, keep it', discarded: 'Event discarded', undo: 'Undo', strict: 'Strict', setTimers: 'Set timers', all: 'Select all', seconds: 'Seconds to answer', strictOn: /^Strict: answers close/, apply: 'Apply', changed: 'Timers changed', open: 'Open the event', start: /^Start:/, now: 'Show the answers now', plus: 'More time: +15 s' },
  'ar-AE': { events: 'الفعاليات', account: 'الحساب', aiOpen: 'إنشاء بالذكاء الاصطناعي', aiTitle: 'إنشاء فعالية بالذكاء الاصطناعي', close: 'إغلاق', newEvent: 'فعالية جديدة', back: 'فعالياتك', discard: 'إلغاء الفعالية', sure: 'نعم، ألغِ هذه الفعالية', keep: 'لا، أبقِها', discarded: 'تم إلغاء الفعالية', undo: 'تراجع', strict: 'صارم', setTimers: 'ضبط المؤقتات', all: 'تحديد الكل', seconds: 'ثواني الإجابة', strictOn: /^صارم: تُغلق/, apply: 'تطبيق', changed: 'تم تغيير المؤقتات', open: 'افتتاح الفعالية', start: /^بدء:/, now: 'عرض الخيارات الآن', plus: 'وقت إضافي: +15 ث' },
} as const;

type Card = { id: number; title: string };
const list = async (r: APIRequestContext): Promise<Card[]> => (await r.get('/host/events')).json();
const state = async (r: APIRequestContext, id: number) => (await (await r.get(`/host/events/${id}/state`)).json()).state;

for (const [locale, colorScheme] of [['en-GB', 'light'], ['ar-AE', 'dark']] as const) {
  test(`tabs, ways back, discarding and timers, ${locale}`, async ({ browser }) => {
    test.setTimeout(90_000);
    const w = words[locale];
    const shot = (name: string) => `${locale.slice(0, 2)}-tools-${name}`;
    const desk = await browser.newContext({ locale, colorScheme, viewport: { width: 390, height: 844 } });
    const page = await desk.newPage();
    const problems: string[] = [];
    page.on('pageerror', (e) => problems.push(e.message));
    await signIn(desk.request);
    const r = desk.request;
    const headers = { 'Accept-Language': locale };

    // Tabs: Events first, each part on its own.
    await page.goto('/host');
    await expect(page.getByRole('tab', { name: w.events })).toHaveAttribute('aria-selected', 'true');
    await page.getByRole('tab', { name: w.account }).click();
    await expect(page.getByText(`${w.account}: ${username}`)).toBeVisible();
    await expect(page.getByRole('button', { name: w.newEvent, exact: true })).toHaveCount(0);
    await healthy(page, shot('account'));
    await page.getByRole('tab', { name: w.account }).press(locale === 'ar-AE' ? 'ArrowRight' : 'ArrowLeft');
    await expect(page.getByRole('tab', { name: w.events })).toBeFocused();

    // The AI box closes with its ✕.
    await page.goto('/host');
    const made = (await r.post('/host/events', { data: { do: 'empty' }, headers }).then((x) => x.json())).id as number;
    await page.reload();
    await press(page, w.aiOpen);
    await expect(page.getByRole('heading', { name: w.aiTitle })).toBeVisible();
    await healthy(page, shot('ai-open'));
    await press(page, w.close);
    await expect(page.getByRole('heading', { name: w.aiTitle })).toHaveCount(0);

    // A new event left empty is not kept.
    const before = (await list(r)).length;
    await press(page, w.newEvent);
    await expect(page.getByRole('link', { name: w.back })).toBeVisible();
    await healthy(page, shot('new-event'));
    await page.getByRole('link', { name: w.back }).click();
    await expect(page.getByRole('tab', { name: w.events })).toBeVisible();
    expect((await list(r)).length).toBe(before);

    // Discarding asks once, and can be undone.
    await r.post(`/host/events/${made}/do`, { data: { do: 'rename', title: 'Keep me?', lang: locale.slice(0, 2) } });
    await page.goto(`/host/events/${made}`);
    await press(page, w.discard);
    await press(page, w.keep);
    await press(page, w.discard);
    await expect(page.getByRole('button', { name: w.sure })).toBeVisible();
    await healthy(page, shot('discard'));
    await press(page, w.sure);
    await expect(page.getByText(w.discarded)).toBeVisible();
    expect((await list(r)).some((e) => e.id === made)).toBe(false);
    await press(page, w.undo);
    await expect.poll(async () => (await list(r)).some((e) => e.id === made)).toBe(true);
    await expect(page).not.toHaveURL(/discarded/);

    // Timers: one strict tick, then many at once.
    const add = (data: object) => r.post(`/host/events/${made}/do`, { data: { do: 'add', ...data } });
    await add({ kind: 'quiz', question: 'One?', options: ['a', 'b'], correct: 0, seconds: 30 });
    await add({ kind: 'typed', question: 'Two?', options: ['x'], seconds: 30 });
    await add({ kind: 'quiz', question: 'Three?', options: ['a', 'b'], correct: 1, seconds: 30 });
    await page.goto(`/host/events/${made}`);
    await page.getByRole('checkbox', { name: `${w.strict}: One?` }).check();
    await expect.poll(async () => (await state(r, made)).polls[0].strict).toBe(true);
    await press(page, w.setTimers);
    await expect(page.getByRole('checkbox', { name: w.all })).toBeChecked();
    await page.getByRole('group', { name: w.setTimers }).getByRole('checkbox', { name: /Three\?/ }).uncheck();
    await page.getByLabel(w.seconds, { exact: true }).last().selectOption('60');
    await page.getByRole('radio', { name: w.strictOn }).check();
    await healthy(page, shot('timers'));
    await press(page, w.apply);
    await expect(page.getByText(w.changed)).toBeVisible();
    const polls = (await state(r, made)).polls;
    expect(polls.map((p: { seconds: number; strict?: boolean }) => `${p.seconds}${p.strict ? 's' : ''}`)).toEqual(['60s', '60s', '30']);

    // While a question runs, more time is one press, and a double press counts once.
    await press(page, w.open);
    await expect(async () => {
      await page.getByRole('button', { name: w.start }).click({ timeout: 500 });
      await expect(page.getByRole('button', { name: w.now })).toBeVisible({ timeout: 1000 });
    }).toPass();
    await press(page, w.now);
    await page.getByRole('button', { name: w.plus }).dblclick();
    await expect.poll(async () => (await state(r, made)).poll?.seconds).toBe(75);
    await healthy(page, shot('more-time'));
    expect(problems).toEqual([]);
  });
}

test('a second device joins the rehearsal', async ({ browser }) => {
  const tablet = await browser.newContext({ viewport: { width: 1024, height: 768 } });
  await signIn(tablet.request);
  const { id } = await (await tablet.request.post('/host/events', { data: { do: 'sample' } })).json();
  const t = await tablet.newPage();
  await t.goto(`/host/events/${id}`);
  await press(t, 'Rehearse');
  await expect(t.getByText('Rehearsal', { exact: true })).toBeVisible();

  const phone = await (await browser.newContext({ viewport: { width: 390, height: 844 }, storageState: await tablet.storageState() })).newPage();
  await phone.goto('/host');
  await expect(phone.getByText(/Rehearsing now/).first()).toBeVisible();
  await phone.goto(`/host/events/${id}`);
  await expect(phone.getByText('A rehearsal of this event is running, maybe on another device.')).toBeVisible();
  await healthy(phone, 'en-tools-rehearsal-running');
  await phone.getByRole('link', { name: 'Go to the rehearsal' }).click();
  await expect(phone.getByRole('button', { name: 'Finish the rehearsal' })).toBeVisible();
  // Both devices run the same rehearsal: what one does, the other sees.
  await expect(async () => {
    await phone.getByRole('button', { name: /^Start:/ }).click({ timeout: 500 });
    await expect(t.getByRole('button', { name: /^Show/ }).first()).toBeVisible({ timeout: 1000 });
  }).toPass();
});
