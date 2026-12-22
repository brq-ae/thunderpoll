import { expect, test, type Browser, type Page } from '@playwright/test';
import jsQR from 'jsqr';
import { healthy, press, signIn } from './help';

// Pages left open would slow down every test after them.
test.afterEach(async ({ browser }) => {
  await Promise.all(browser.contexts().map((c) => c.close()));
});

const words = {
  'en-GB': { start: /^Start question/, show: 'Show results', undo: 'Undo start', hide: 'Hide results', again: 'Show results again', in: "You're in", choose: 'Choose one answer.', saved: 'Saved', first: 'Should we move to a 4-day week?', option: 'Yes, as a trial first', other: 'No, keep five days', mine: 'Your answer', finished: 'Voting has finished.', letter: 'B' },
  'ar-AE': { start: /^بدء السؤال/, show: 'عرض النتائج', undo: 'تراجع عن البدء', hide: 'إخفاء النتائج', again: 'عرض النتائج مرة أخرى', in: 'تم الانضمام', choose: 'يرجى اختيار إجابة واحدة.', saved: 'تم الحفظ', first: 'هل ننتقل إلى أسبوع عمل من أربعة أيام؟', option: 'نعم، كتجربة أولاً', other: 'لا، نبقى على خمسة أيام', mine: 'إجابتك', finished: 'انتهى التصويت.', letter: 'ب' },
} as const;
type Locale = keyof typeof words;

// Nothing on the big screen may cover or run off anything else.
async function roomy(screen: Page) {
  const at = await screen.evaluate(() => {
    const box = (q: string) => document.querySelector(q)!.getBoundingClientRect();
    return { title: box('h1').bottom, top: box('.middle > *').top, bottom: box('.middle > *').bottom, foot: box('footer').top, end: box('footer').bottom, height: innerHeight };
  });
  expect(at.top).toBeGreaterThanOrEqual(at.title);
  expect(at.foot).toBeGreaterThanOrEqual(at.bottom);
  expect(at.height).toBeGreaterThanOrEqual(at.end);
}


// The host's big button ignores presses just after it changes; keep pressing
// until the page has moved on, as a person would.
async function pressUntil(page: Page, name: string | RegExp, done: () => Promise<void>) {
  await expect(async () => {
    const button = page.getByRole('button', { name, exact: true });
    if (await button.isVisible()) await button.click({ timeout: 500 });
    await done();
  }).toPass();
}

async function event(browser: Browser, locale: Locale, colorScheme: 'light' | 'dark' = 'light', open = true) {
  const w = words[locale];
  const problems: string[] = [];
  const watch = (p: Page) => p.on('pageerror', (e) => problems.push(e.message)).on('console', (m) => {
    if (m.type() === 'error' && /Content Security Policy/.test(m.text())) problems.push(m.text());
  });
  const desk = await browser.newContext({ locale, colorScheme, viewport: { width: 390, height: 844 } });
  const host = await desk.newPage();
  watch(host);
  await signIn(desk.request);
  // Every test gets its own event.
  const made = await desk.request.post('/host/events', { data: { do: 'sample' }, headers: { 'Accept-Language': locale } });
  const { id } = await made.json();
  if (open) expect((await desk.request.post(`/host/events/${id}/do`, { data: { do: 'open' } })).status()).toBe(200);
  await host.goto(`/host/events/${id}`);
  const code: string = await host.evaluate(() => JSON.parse(document.getElementById('boot')!.textContent!).state.code);
  const join = async (options = {}) => {
    const context = await browser.newContext({ locale, colorScheme, viewport: { width: 320, height: 640 }, hasTouch: true, ...options });
    const page = await context.newPage();
    watch(page);
    await page.goto(`/${code}`);
    return page;
  };
  const openScreen = async () => {
    const page = await desk.newPage();
    watch(page);
    await page.setViewportSize({ width: 1280, height: 720 });
    await page.goto(`/screen/${id}`);
    return page;
  };
  return { w, id, host, code, join, openScreen, problems };
}

for (const [locale, scheme] of [['en-GB', 'light'], ['ar-AE', 'light'], ['en-GB', 'dark'], ['ar-AE', 'dark']] as const) {
  test(`a whole question, ${locale} ${scheme}`, async ({ browser }) => {
    const { w, host, code, join, openScreen, problems } = await event(browser, locale, scheme);
    const name = (s: string) => `${locale.slice(0, 2)}-${scheme}-${s}`;
    const screen = await openScreen();
    const [a, b] = [await join(), await join()];
    await expect(a.getByRole('heading', { name: w.in })).toBeVisible();
    await expect(screen.getByText(`localhost:12103/${code}`)).toBeVisible();
    await expect(screen.locator('.soft strong')).toHaveText('2');
    await healthy(a, name('1-phone-waiting'));
    await healthy(screen, name('1-screen-join'));
    await healthy(host, name('1-host-waiting'));

    // A hurried double press must start the question, not reveal its results.
    await host.getByRole('button', { name: w.start }).dblclick();
    await expect(a.getByRole('heading', { name: w.first })).toBeVisible();
    await expect(a.getByText(w.choose)).toBeVisible();
    await a.getByRole('button', { name: w.option }).click();
    await expect(a.getByText(w.saved)).toBeVisible();
    await b.getByRole('button', { name: w.option }).click();
    await expect(b.getByText(w.saved)).toBeVisible();
    await b.getByRole('button', { name: w.other }).click();
    await expect(b.getByRole('button', { name: w.other })).toHaveAttribute('aria-pressed', 'true');
    await expect(b.getByText(w.saved)).toBeVisible();
    await expect(screen.locator('.count strong')).toHaveText('2');
    await expect(screen.getByText('%')).toHaveCount(0);
    await expect(screen.locator('.c1 b')).toHaveText(w.letter);
    await healthy(a, name('2-phone-voted'));
    await roomy(screen);
    await healthy(screen, name('2-screen-voting'));
    await healthy(host, name('2-host-voting'));

    await a.reload();
    await expect(a.getByRole('button', { name: w.option })).toHaveAttribute('aria-pressed', 'true');

    await pressUntil(host, w.show, () => expect(host.getByRole('button', { name: w.hide })).toBeVisible({ timeout: 1500 }));
    for (const page of [a, b, screen]) await expect(page.getByText('50%')).toHaveCount(2);
    await expect(a.locator('li', { hasText: w.mine })).toContainText(w.option);
    await expect(b.locator('li', { hasText: w.mine })).toContainText(w.other);
    await screen.waitForFunction(() => document.getAnimations().every((x) => x.playState === 'finished'));
    await healthy(a, name('3-phone-results'));
    await roomy(screen);
    await healthy(screen, name('3-screen-results'));
    await healthy(host, name('3-host-results'));

    await pressUntil(host, w.hide, () => expect(host.getByRole('button', { name: w.again })).toBeVisible({ timeout: 1500 }));
    await expect(a.getByText(w.finished)).toBeVisible();
    await expect(screen.getByText('%')).toHaveCount(0);
    expect(problems).toEqual([]);
  });
}

test('an answer given without signal arrives later, and is not called saved before', async ({ browser }) => {
  const { w, host, join } = await event(browser, 'en-GB');
  const phone = await join();
  await press(host, w.start);
  await expect(phone.getByRole('heading', { name: w.first })).toBeVisible();
  await phone.context().setOffline(true);
  await phone.getByRole('button', { name: w.option }).click();
  await expect(phone.getByText('Not sent yet. Trying again…')).toBeVisible();
  await expect(phone.getByText(w.saved)).toHaveCount(0);
  await phone.context().setOffline(false);
  await expect(phone.getByText(w.saved)).toBeVisible();
  await expect(host.getByText('Answered: 1')).toBeVisible();
});

test('an answer that comes too late is admitted honestly', async ({ browser }) => {
  const { w, host, join } = await event(browser, 'en-GB');
  const phone = await join();
  await press(host, w.start);
  await expect(phone.getByRole('heading', { name: w.first })).toBeVisible();
  let free = () => {};
  const held = new Promise<void>((done) => (free = done));
  await phone.route('**/vote', async (route) => { await held; await route.continue(); });
  await phone.getByRole('button', { name: w.option }).click();
  await pressUntil(host, w.show, () => expect(host.getByRole('button', { name: w.hide })).toBeVisible({ timeout: 1500 }));
  free();
  await expect(phone.getByText('Voting closed before your answer arrived.')).toBeVisible();
  await expect(phone.locator('li', { hasText: w.mine })).toHaveCount(0);
});

test('phones still follow along when the live channel is blocked', async ({ browser }) => {
  const { w, host, code, join } = await event(browser, 'en-GB');
  const phone = await join();
  await phone.route(`**/p/${code}/live`, (route) => route.abort());
  await phone.reload();
  await press(host, w.start);
  await expect(phone.getByRole('heading', { name: w.first })).toBeVisible({ timeout: 12_000 });
  await phone.getByRole('button', { name: w.option }).click();
  await expect(phone.getByText(w.saved)).toBeVisible();
  await pressUntil(host, w.show, () => expect(host.getByRole('button', { name: w.hide })).toBeVisible({ timeout: 1500 }));
  await expect(phone.getByText('100%')).toBeVisible({ timeout: 8000 });
  await expect(phone.getByText('Reconnecting…')).toHaveCount(0);
});

test('people can answer before any code has loaded', async ({ browser }) => {
  const { w, host, join } = await event(browser, 'ar-AE');
  await press(host, w.start);
  await expect(host.getByRole('button', { name: w.undo })).toBeVisible();
  const phone = await join({ javaScriptEnabled: false });
  await phone.getByRole('button', { name: w.option }).click();
  await expect(phone.locator('[aria-pressed=true]')).toContainText(w.option);
  await phone.screenshot({ path: 'test-results/shots/ar-no-code.png' });
  await expect(host.locator('.now strong').last()).toHaveText('1');
});

test('the QR code leads to the event', async ({ browser }) => {
  const { code, openScreen } = await event(browser, 'en-GB');
  const screen = await openScreen();
  const img = screen.getByRole('img');
  await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(0);
  const { data, size } = await img.evaluate((i: HTMLImageElement) => {
    const c = document.createElement('canvas');
    c.width = c.height = i.naturalWidth;
    const g = c.getContext('2d')!;
    g.drawImage(i, 0, 0);
    return { data: [...g.getImageData(0, 0, c.width, c.height).data], size: c.width };
  });
  expect(jsQR(new Uint8ClampedArray(data), size, size)?.data).toBe(`http://localhost:12103/${code}`);
});

test('a start can be undone', async ({ browser }) => {
  const { w, host, join } = await event(browser, 'en-GB');
  const phone = await join();
  await press(host, w.start);
  await expect(phone.getByRole('heading', { name: w.first })).toBeVisible();
  await pressUntil(host, w.undo, () => expect(phone.getByRole('heading', { name: w.in })).toBeVisible({ timeout: 1500 }));
});

test('preparing an event saves by itself, even through a lost connection', async ({ browser }) => {
  const { host, join } = await event(browser, 'en-GB', 'light', false);
  const early = await join();
  await expect(early.getByRole('heading', { name: 'Almost time' })).toBeVisible();
  await healthy(early, 'en-phone-early');
  await host.getByLabel('Event name').fill('Team day');
  await expect(host.getByText('✓ Saved')).toBeVisible();

  const items = host.locator('ol > li');
  await press(host, '+ Add a question');
  await expect(items).toHaveCount(4);
  await host.getByLabel('Question 4').fill('Tea or coffee?');
  await host.getByLabel('Answer 1').fill('Tea');
  await host.getByLabel('Answer 2').fill('Tea');
  await press(host, 'Done');
  await expect(items.last()).toContainText('at least two different answers');
  await items.last().getByRole('button', { name: /^Edit/ }).click();
  await host.context().setOffline(true);
  await host.getByLabel('Answer 2').fill('Coffee');
  await expect(host.getByText('Not saved yet. Trying again…')).toBeVisible();
  await press(host, 'Done');
  await expect(host.getByLabel('Answer 2')).toHaveValue('Coffee');
  await host.context().setOffline(false);
  await expect(items.last()).toContainText('Tea · Coffee');
  await items.last().getByRole('button', { name: /^Edit/ }).click();
  await healthy(host, 'en-host-editing');
  await press(host, 'Done');

  await items.last().getByRole('button', { name: /^Move up/ }).click();
  await expect(items.nth(2)).toContainText('Tea or coffee?');
  await items.nth(2).getByRole('button', { name: /^Delete/ }).click();
  await expect(items).toHaveCount(3);
  await press(host, 'Undo');
  await expect(items.nth(2)).toContainText('Tea or coffee?');
  await host.reload();
  await expect(host.getByLabel('Event name')).toHaveValue('Team day');
  await expect(items.nth(2)).toContainText('Tea · Coffee');
  await host.evaluate(() => scrollTo(0, 0));
  await healthy(host, 'en-host-prepare');

  await press(host, 'Open the event');
  await expect(early.getByRole('heading', { name: "You're in" })).toBeVisible();
});

test('words typed just before starting are the ones people see', async ({ browser }) => {
  const { w, host, join } = await event(browser, 'en-GB');
  const phone = await join();
  await host.locator('ol > li').first().getByRole('button', { name: /^Edit/ }).click();
  await host.getByLabel('Question 1', { exact: true }).fill('Fresh words?');
  await press(host, w.start);
  await expect(phone.getByRole('heading', { name: 'Fresh words?' })).toBeVisible();
});

for (const locale of ['en-GB', 'ar-AE'] as const) {
  test(`rehearsing leaves the real event untouched, ${locale}`, async ({ browser }) => {
    const l = {
      'en-GB': { name: 'Event name', rehearse: 'Rehearse', mark: 'Rehearsal', finish: 'Finish the rehearsal', over: 'The rehearsal has finished', more: /^More/ },
      'ar-AE': { name: 'اسم الفعالية', rehearse: 'تجربة', mark: 'تجربة', finish: 'إنهاء التجربة', over: 'انتهت التجربة', more: /^المزيد/ },
    }[locale];
    const { w, id, host, code, join } = await event(browser, locale, 'light', false);
    const lang = locale.slice(0, 2);
    const real = await join();
    await host.getByLabel(l.name).fill('Dress 1');
    await press(host, l.rehearse);
    await expect(host.getByRole('button', { name: l.finish })).toBeVisible();
    await expect(host.getByRole('heading', { name: 'Dress 1' })).toBeVisible();
    await healthy(host, `${lang}-rehearsal-host`);
    const boot = await host.evaluate(() => JSON.parse(document.getElementById('boot')!.textContent!));
    expect(boot.state.code).not.toBe(code);

    const phone = await real.context().newPage();
    await phone.goto(`/${boot.state.code}`);
    const screen = await host.context().newPage();
    await screen.setViewportSize({ width: 1280, height: 720 });
    await screen.goto(`/screen/${boot.id}`);
    for (const page of [phone, screen]) await expect(page.locator('.mark')).toHaveText(l.mark);
    await healthy(screen, `${lang}-rehearsal-screen-join`);
    await press(host, w.start);
    await phone.getByRole('button', { name: w.option }).click();
    await expect(phone.getByText(w.saved)).toBeVisible();
    await healthy(phone, `${lang}-rehearsal-phone`);
    await expect(screen.locator('.count strong')).toHaveText('1');
    await roomy(screen);
    await healthy(screen, `${lang}-rehearsal-screen`);
    expect(await real.locator('.mark').count()).toBe(0);

    await pressUntil(host, l.finish, () => expect(host).toHaveURL(`/host/events/${id}`, { timeout: 1500 }));
    await expect(phone.getByRole('heading', { name: l.over })).toBeVisible();
    await expect(host.getByLabel(l.name)).toHaveValue('Dress 1');
    await healthy(host, `${lang}-rehearsal-after`);
    await host.goto('/host');
    const row = host.locator('li', { has: host.locator(`a[href="/host/events/${id}"]`) });
    await expect(host.locator(`a[href="/host/events/${boot.id}"]`)).toHaveCount(0);
    await row.getByRole('button', { name: l.more }).click();
    await row.getByRole('button', { name: l.rehearse }).click();
    await expect(host.getByRole('button', { name: l.finish })).toBeVisible();
  });
}

for (const locale of ['en-GB', 'ar-AE'] as const) {
  test(`ending an event and looking after the list, ${locale}`, async ({ browser }) => {
    const l = {
      'en-GB': { end: 'End the event', sure: 'Press again to end it for everyone', over: 'This event has finished', thanks: 'Thank you for taking part!', again: 'Open it again', full: 'Full screen', exit: 'Exit full screen', more: /^More/, copy: 'Make a copy', remove: 'Delete', undo: 'Undo', title: 'Sample event' },
      'ar-AE': { end: 'إنهاء الفعالية', sure: 'اضغط مرة أخرى لإنهائها للجميع', over: 'انتهت الفعالية', thanks: 'شكرًا على المشاركة!', again: 'افتتاحها من جديد', full: 'ملء الشاشة', exit: 'إنهاء ملء الشاشة', more: /^المزيد/, copy: 'إنشاء نسخة', remove: 'حذف', undo: 'تراجع', title: 'فعالية تجريبية' },
    }[locale];
    const { w, id, host, join, openScreen } = await event(browser, locale);
    const lang = locale.slice(0, 2);
    const [phone, screen] = [await join(), await openScreen()];
    const exit = screen.getByRole('button', { name: l.exit, exact: true });
    await press(screen, l.full);
    await expect(screen.getByRole('button')).toHaveCount(0);
    await press(host, w.start);
    await phone.getByRole('button', { name: w.option }).click();
    await expect(phone.getByText(w.saved)).toBeVisible();
    await host.goto('/host');
    const row = (n: number) => host.locator('li', { has: host.locator(`a[href="/host/events/${n}"]`) });
    await expect(row(id)).toContainText('1 / 3');
    await healthy(host, `${lang}-events`);
    await row(id).getByRole('link').click();

    await press(host, l.end);
    await pressUntil(host, l.sure, () => expect(host.getByRole('button', { name: l.again })).toBeVisible({ timeout: 1500 }));
    await expect(phone.getByRole('heading', { name: l.over })).toBeVisible();
    await expect(screen.getByRole('heading', { name: l.thanks })).toBeVisible();
    await healthy(screen, `${lang}-screen-over`);
    await exit.click();
    await expect(screen.getByRole('button', { name: l.full, exact: true })).toBeVisible();
    await expect(exit).toHaveCount(0);
    await expect(host.getByText('100%')).toBeVisible();
    await healthy(phone, `${lang}-phone-over`);
    await healthy(host, `${lang}-host-results`);

    await host.goto('/host');
    await row(id).getByRole('button', { name: l.more }).click();
    await press(host, l.copy);
    await expect(row(id + 1)).toContainText(l.title);
    await row(id).getByRole('button', { name: l.more }).click();
    await healthy(host, `${lang}-events-more`);
    await press(host, l.remove);
    await expect(row(id)).toHaveCount(0);
    await press(host, l.undo);
    await expect(row(id)).toHaveCount(1);
  });
}

test('the longest question still fits the big screen', async ({ browser }) => {
  const { host, openScreen } = await event(browser, 'ar-AE');
  const id = await host.evaluate(() => JSON.parse(document.getElementById('boot')!.textContent!).id);
  const act = async (order: object) => {
    const res = await host.request.post(`/host/events/${id}/do`, { data: order });
    expect(res.status()).toBe(200);
    return (await res.json()).state;
  };
  const long = (n: number, tail = '') => ('كلمات طويلة للاختبار '.repeat(12).slice(0, n - tail.length) + tail).trim();
  const added = await act({ do: 'add', question: long(200, 'س'), options: [1, 2, 3, 4, 5, 6].map((i) => long(100, `س${i}`)) });
  const poll = added.polls.at(-1).id;
  await act({ do: 'start', poll });
  const screen = await openScreen();
  for (const phase of ['voting', 'results']) {
    if (phase === 'results') {
      await act({ do: 'show', poll });
      await expect(screen.getByText('%')).toHaveCount(6);
    }
    for (const [width, height] of [[1280, 720], [1024, 768], [1920, 1080]] as const) {
      await screen.setViewportSize({ width, height });
      await screen.evaluate(() => new Promise(requestAnimationFrame));
      await roomy(screen);
    }
    await screen.screenshot({ path: `test-results/shots/ar-longest-${phase}.png` });
  }
});

test('a wrong number is explained', async ({ page }) => {
  await page.goto('/?code=12');
  await expect(page.getByRole('alert')).toHaveText('No event uses that number. Check it and try again.');
  await page.goto('/000000');
  await expect(page.getByRole('alert')).toBeVisible();
  await healthy(page, 'en-wrong-number');
});
