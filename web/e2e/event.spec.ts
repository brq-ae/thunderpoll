import AxeBuilder from '@axe-core/playwright';
import { expect, test, type Browser, type Page } from '@playwright/test';
import jsQR from 'jsqr';

const words = {
  'en-GB': { enter: 'Enter', start: /^Start:/, show: 'Show results', undo: 'Undo start', hide: 'Hide results', again: 'Show results again', in: "You're in", choose: 'Choose one answer.', saved: 'Saved', first: 'Should we move to a 4-day week?', option: 'Yes, as a trial first', other: 'No, keep five days', mine: 'Your answer', finished: 'Voting has finished.', letter: 'B' },
  'ar-AE': { enter: 'دخول', start: /^بدء:/, show: 'عرض النتائج', undo: 'تراجع عن البدء', hide: 'إخفاء النتائج', again: 'عرض النتائج مرة أخرى', in: 'تم الانضمام', choose: 'يرجى اختيار إجابة واحدة.', saved: 'تم الحفظ', first: 'هل ننتقل إلى أسبوع عمل من أربعة أيام؟', option: 'نعم، كتجربة أولاً', other: 'لا، نبقى على خمسة أيام', mine: 'إجابتك', finished: 'انتهى التصويت.', letter: 'ب' },
} as const;
type Locale = keyof typeof words;

async function healthy(page: Page, name: string) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), `${name} is too wide`).toBeLessThanOrEqual(0);
  expect((await new AxeBuilder({ page }).analyze()).violations, name).toEqual([]);
  await page.screenshot({ path: `test-results/shots/${name}.png` });
}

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

// Pages left open would slow down every test after them.
test.afterEach(async ({ browser }) => {
  await Promise.all(browser.contexts().map((c) => c.close()));
});

const press = (page: Page, name: string | RegExp) => page.getByRole('button', { name, exact: true }).click();

// The host's big button ignores presses just after it changes; keep pressing
// until the page has moved on, as a person would.
async function pressUntil(page: Page, name: string | RegExp, done: () => Promise<void>) {
  await expect(async () => {
    const button = page.getByRole('button', { name, exact: true });
    if (await button.isVisible()) await button.click({ timeout: 500 });
    await done();
  }).toPass();
}

async function event(browser: Browser, locale: Locale, colorScheme: 'light' | 'dark' = 'light') {
  const w = words[locale];
  const problems: string[] = [];
  const watch = (p: Page) => p.on('pageerror', (e) => problems.push(e.message)).on('console', (m) => {
    if (m.type() === 'error' && /Content Security Policy/.test(m.text())) problems.push(m.text());
  });
  const desk = await browser.newContext({ locale, colorScheme, viewport: { width: 390, height: 844 } });
  const host = await desk.newPage();
  watch(host);
  await host.goto('/host');
  await host.getByRole('textbox').fill('deve lopm ent2');
  await press(host, w.enter);
  await expect(host.getByRole('button', { name: w.start }).or(host.getByRole('button', { name: w.show, exact: true })).or(host.getByRole('heading', { level: 2 }).first()).first()).toBeVisible();
  // Every test gets its own event.
  const id = await host.evaluate(() => JSON.parse(document.getElementById('boot')!.textContent!).id);
  expect((await desk.request.post(`/host/events/${id}/do`, { data: { do: 'fresh' }, headers: { 'Accept-Language': locale } })).status()).toBe(204);
  await host.reload();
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
    await page.goto('/screen');
    return page;
  };
  return { w, host, code, join, openScreen, problems };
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

test('the host can add a question and undo a start', async ({ browser }) => {
  const { w, host, join } = await event(browser, 'en-GB');
  const phone = await join();
  await host.getByText('Add a question').click();
  await host.getByLabel('Question', { exact: true }).fill('Tea or coffee?');
  await host.getByLabel('Answer 1').fill('Tea');
  await host.getByLabel('Answer 2').fill('Tea');
  await press(host, 'Add to the list');
  await expect(host.getByRole('alert')).toHaveText('Write a question and at least two different answers.');
  await host.getByLabel('Answer 2').fill('Coffee');
  await healthy(host, 'en-host-adding');
  await press(host, 'Add to the list');
  await expect(host.getByRole('listitem').filter({ hasText: 'Tea or coffee?' })).toContainText('Ready');
  await press(host, w.start);
  await expect(phone.getByRole('heading', { name: w.first })).toBeVisible();
  await pressUntil(host, w.undo, () => expect(phone.getByRole('heading', { name: w.in })).toBeVisible({ timeout: 1500 }));
});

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

test('a wrong number and a wrong host code are explained', async ({ page }) => {
  await page.goto('/?code=12');
  await expect(page.getByRole('alert')).toHaveText('No event uses that number. Check it and try again.');
  await page.goto('/000000');
  await expect(page.getByRole('alert')).toBeVisible();
  await healthy(page, 'en-wrong-number');
  await page.goto('/host');
  await page.getByRole('textbox').fill('nope');
  await press(page, 'Enter');
  await expect(page.getByRole('alert')).toContainText('That code is not right.');
  await healthy(page, 'en-wrong-code');
});
