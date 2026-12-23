import { expect, test, type Page } from '@playwright/test';
import { healthy, press, signIn } from './help';

test.afterEach(async ({ browser }) => {
  await Promise.all(browser.contexts().map((c) => c.close()));
});

const words = {
  'en-GB': { scale: '+ Add a scale', cloud: '+ Add a word cloud', question: /^Question \d/, points: 'Points on the scale', low: 'What 1 means (optional)', high: 'What the top means (optional)', done: 'Done', open: 'Open the event', start: /^Start question/, show: 'Show results', showWords: 'Show the words', average: 'Average', word: 'Your word', send: 'Send', saved: '✓ Saved. You can change it.', hidden: 'Show again: idiot', review: 'Words so far. Only you see this list, and hidden words never reach the screen.', end: 'End the event', sure: 'Press again to end it for everyone' },
  'ar-AE': { scale: '+ إضافة مقياس', cloud: '+ إضافة سحابة كلمات', question: /^السؤال \d/, points: 'درجات المقياس', low: 'معنى 1 (اختياري)', high: 'معنى الدرجة العليا (اختياري)', done: 'تم', open: 'افتتاح الفعالية', start: /^بدء السؤال/, show: 'عرض النتائج', showWords: 'عرض الكلمات', average: 'المتوسط', word: 'كلمتك', send: 'إرسال', saved: '✓ تم الحفظ. يمكن تغييرها.', hidden: 'إظهار مجددًا: idiot', review: 'الكلمات حتى الآن. هذه القائمة تظهر لك فقط، والكلمات المخفية لا تصل إلى الشاشة أبدًا.', end: 'إنهاء الفعالية', sure: 'اضغط مرة أخرى لإنهائها للجميع' },
} as const;

for (const [locale, colorScheme] of [['en-GB', 'light'], ['ar-AE', 'dark']] as const) {
  test(`a scale and a word cloud, ${locale}`, async ({ browser }) => {
    test.setTimeout(90_000);
    const w = words[locale];
    const shot = (name: string) => `${locale.slice(0, 2)}-words-${name}`;
    const problems: string[] = [];
    const watch = (p: Page) => p.on('pageerror', (e) => problems.push(e.message));
    const desk = await browser.newContext({ locale, colorScheme, viewport: { width: 390, height: 844 } });
    const host = await desk.newPage();
    watch(host);
    await signIn(desk.request);
    const { id } = await (await desk.request.post('/host/events', { data: { do: 'empty' }, headers: { 'Accept-Language': locale } })).json();
    await host.goto(`/host/events/${id}`);
    const next = (name: string | RegExp, done: () => Promise<void>) => expect(async () => {
      const button = host.getByRole('button', { name, exact: true });
      if (await button.isVisible()) await button.click({ timeout: 500 });
      await done();
    }).toPass();

    await press(host, w.scale);
    await host.getByLabel(w.question).fill('How ready do you feel?');
    await host.getByLabel(w.points).selectOption('7');
    await host.getByLabel(w.low).fill('Not at all');
    await host.getByLabel(w.high).fill('Fully ready');
    await healthy(host, shot('edit-scale'));
    await press(host, w.done);
    await press(host, w.cloud);
    await host.getByLabel(w.question).fill('One word for this year?');
    await press(host, w.done);
    await expect(host.locator('ol > li')).toHaveCount(2);
    await healthy(host, shot('list'));
    await press(host, w.open);

    const code: string = await (await desk.request.get(`/host/events/${id}/state`)).json().then((x) => x.state.code);
    const join = async () => {
      const page = await (await browser.newContext({ locale, colorScheme, viewport: { width: 320, height: 640 }, hasTouch: true })).newPage();
      watch(page);
      await page.goto(`/${code}`);
      return page;
    };
    const phones = [await join(), await join(), await join()] as const;
    const screen = await (await browser.newContext({ locale, viewport: { width: 1280, height: 720 }, storageState: await desk.storageState() })).newPage();
    watch(screen);
    await screen.goto(`/screen/${id}`);

    await next(w.start, () => expect(phones[0].locator('.point')).toHaveCount(7, { timeout: 1000 }));
    await healthy(screen, shot('screen-scale'));
    for (const [i, page] of phones.entries()) {
      await page.locator('.point').nth(4 + i).click();
      await expect(page.getByText(w.saved)).toBeVisible();
    }
    await healthy(phones[0], shot('phone-scale'));
    await next(w.show, () => expect(phones[0].getByText(`${w.average}: 6`, { exact: true })).toBeVisible({ timeout: 1500 }));
    await screen.waitForFunction(() => document.getAnimations().every((x) => x.playState === 'finished'));
    await healthy(screen, shot('screen-scale-results'));
    await healthy(phones[0], shot('phone-scale-results'));

    await next(w.start, () => expect(phones[0].getByLabel(w.word)).toBeVisible({ timeout: 1000 }));
    for (const [page, word] of [[phones[0], 'Busy'], [phones[1], 'busy!'], [phones[2], 'idiot']] as const) {
      await page.getByLabel(w.word).fill(word);
      await press(page, w.send);
      await expect(page.getByText(w.saved)).toBeVisible();
    }
    await healthy(phones[0], shot('phone-cloud'));
    await expect(host.getByText(w.review)).toBeVisible();
    // The word filter hides it by itself; the host could still show it.
    await expect(host.getByRole('button', { name: w.hidden, exact: true })).toBeVisible();
    await expect(host.locator('.review .gone')).toHaveCount(1);
    await healthy(host, shot('host-review'));
    await next(w.showWords, () => expect(screen.locator('ul li')).toHaveCount(1, { timeout: 1500 }));
    await expect(screen.getByText('idiot')).toHaveCount(0);
    await expect(phones[2].locator('ul li')).toHaveCount(1);
    await screen.waitForFunction(() => document.getAnimations().every((x) => x.playState === 'finished'));
    await healthy(screen, shot('screen-cloud'));
    await healthy(phones[1], shot('phone-cloud-shown'));

    await press(host, w.end);
    await next(w.sure, () => expect(host.locator('section ul li')).toHaveCount(1, { timeout: 1500 }));
    await host.waitForFunction(() => document.getAnimations().every((x) => x.playState === 'finished'));
    await healthy(host, shot('host-results'));
    expect(problems).toEqual([]);
  });
}
