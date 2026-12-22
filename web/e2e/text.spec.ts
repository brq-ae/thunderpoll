import { expect, test, type Page } from '@playwright/test';
import { healthy, press, signIn } from './help';

test.afterEach(async ({ browser }) => {
  await Promise.all(browser.contexts().map((c) => c.close()));
});

const words = {
  'en-GB': { add: '+ Add open text', question: /^Question \d/, done: 'Done', open: 'Open the event', start: /^Start question/, show: 'Show the answers', answer: 'Your answer', send: 'Send', saved: '✓ Saved. You can change it.', review: 'Answers so far. Only you see this list, and hidden answers never reach the screen.', held: 'hidden by the word filter', showAgain: 'Show again: You idiot, this is boring', end: 'End the event', sure: 'Press again to end it for everyone', waiting: 'Write your answer on your phone' },
  'ar-AE': { add: '+ إضافة سؤال بإجابة مكتوبة', question: /^السؤال \d/, done: 'تم', open: 'افتتاح الفعالية', start: /^بدء السؤال/, show: 'عرض الإجابات', answer: 'إجابتك', send: 'إرسال', saved: '✓ تم الحفظ. يمكن تغييرها.', review: 'الإجابات حتى الآن. لا يرى هذه القائمة غيرك، والإجابات المخفية لا تظهر على الشاشة أبدًا.', held: 'أخفاها فلتر الكلمات', showAgain: 'إظهار مجددًا: You idiot, this is boring', end: 'إنهاء الفعالية', sure: 'اضغط مرة أخرى لإنهائها للجميع', waiting: 'اكتب إجابتك على هاتفك' },
} as const;

const sent: [string, string, string] = ['Never click links in unexpected emails, even when they look real.', 'استخدم كلمة مرور مختلفة لكل حساب، وفعّل التحقق بخطوتين.', 'You idiot, this is boring'];

for (const [locale, colorScheme] of [['en-GB', 'light'], ['ar-AE', 'dark']] as const) {
  test(`open text, ${locale}`, async ({ browser }) => {
    test.setTimeout(90_000);
    const w = words[locale];
    const shot = (name: string) => `${locale.slice(0, 2)}-text-${name}`;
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

    await press(host, w.add);
    await host.getByLabel(w.question).fill('What will you do differently after today?');
    await healthy(host, shot('edit'));
    await press(host, w.done);
    await press(host, w.open);

    const code: string = await (await desk.request.get(`/host/events/${id}/state`)).json().then((x) => x.state.code);
    const join = async () => {
      const page = await (await browser.newContext({ locale, colorScheme, viewport: { width: 320, height: 640 }, hasTouch: true })).newPage();
      watch(page);
      await page.goto(`/${code}`);
      return page;
    };
    const phones = [await join(), await join(), await join()] as const;
    const screen = await (await browser.newContext({ locale, colorScheme, viewport: { width: 1280, height: 720 }, storageState: await desk.storageState() })).newPage();
    watch(screen);
    await screen.goto(`/screen/${id}`);

    await next(w.start, () => expect(phones[0].getByLabel(w.answer)).toBeVisible({ timeout: 1000 }));
    await expect(screen.getByText(w.waiting)).toBeVisible();
    for (const [i, page] of phones.entries()) {
      await page.getByLabel(w.answer).fill(sent[i] ?? '');
      await press(page, w.send);
      await expect(page.getByText(w.saved)).toBeVisible();
    }
    await healthy(phones[1], shot('phone'));
    if (locale === 'en-GB') {
      // More than a screen holds: the pages turn by themselves.
      for (const n of [1, 2, 3, 4, 5]) {
        const page = await join();
        await page.getByLabel(w.answer).fill(`Answer number ${n}, a little longer so it wraps onto a second line on the big screen.`);
        await press(page, w.send);
        await expect(page.getByText(w.saved)).toBeVisible();
      }
    }
    await expect(screen.getByText(sent[0])).toHaveCount(0);
    await expect(host.getByText(w.review)).toBeVisible();
    await expect(host.locator('.review li')).toHaveCount(locale === 'en-GB' ? 8 : 3);
    await expect(host.locator('.review .gone')).toHaveCount(1);
    await expect(host.locator('.review .gone')).toContainText(w.held);
    await healthy(host, shot('host-review'));

    const many = locale === 'en-GB';
    await next(w.show, () => expect(screen.locator('.answers li')).toHaveCount(many ? 6 : 2, { timeout: 1500 }));
    if (many) await expect(screen.getByText('1 / 2')).toBeVisible();
    await expect(screen.getByText(sent[2])).toHaveCount(0);
    await expect(phones[2].locator('.answers li')).toHaveCount(many ? 7 : 2);
    await screen.waitForFunction(() => document.getAnimations().every((x) => x.playState === 'finished'));
    await healthy(screen, shot('screen'));
    await healthy(phones[0], shot('phone-shown'));

    await press(host, w.showAgain);
    await expect(screen.locator('.answers li')).toHaveCount(many ? 6 : 3);
    await healthy(screen, shot('screen-three'));

    await press(host, w.end);
    await next(w.sure, () => expect(host.locator('.answers li')).toHaveCount(many ? 8 : 3, { timeout: 1500 }));
    await host.waitForFunction(() => document.getAnimations().every((x) => x.playState === 'finished'));
    await healthy(host, shot('host-results'));
    expect(problems).toEqual([]);
  });
}
