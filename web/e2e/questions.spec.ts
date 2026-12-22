import { expect, test, type Page } from '@playwright/test';
import { healthy, press, signIn } from './help';

test.afterEach(async ({ browser }) => {
  await Promise.all(browser.contexts().map((c) => c.close()));
});

const words = {
  'en-GB': { open: 'Open the event', approveFirst: 'Approve first', panel: 'Audience questions', yours: 'Your question', addName: 'Add my name', name: 'Your name', send: 'Send', waits: '✓ Sent. It appears once it is approved.', held: 'held by the word filter', makeHelper: 'Create a helper link', approve: 'Approve: When is the break?', like: /Like: When is the break\?$/, onScreen: 'Show on screen: When is the break?', end: 'End the event', sure: 'Press again to end it for everyone' },
  'ar-AE': { open: 'افتتاح الفعالية', approveFirst: 'الموافقة أولًا', panel: 'أسئلة الجمهور', yours: 'سؤالك', addName: 'إضافة اسمي', name: 'اسمك', send: 'إرسال', waits: '✓ تم الإرسال. سيظهر بعد الموافقة عليه.', held: 'أوقفه مرشح الكلمات', makeHelper: 'إنشاء رابط مساعد', approve: 'موافقة: When is the break?', like: /إعجاب: When is the break\?$/, onScreen: 'عرض على الشاشة: When is the break?', end: 'إنهاء الفعالية', sure: 'اضغط مرة أخرى لإنهائها للجميع' },
} as const;

for (const [locale, colorScheme] of [['en-GB', 'light'], ['ar-AE', 'dark']] as const) {
  test(`audience questions with a helper, ${locale}`, async ({ browser }) => {
    test.setTimeout(90_000);
    const w = words[locale];
    const shot = (name: string) => `${locale.slice(0, 2)}-questions-${name}`;
    const problems: string[] = [];
    const watch = (p: Page) => p.on('pageerror', (e) => problems.push(e.message));
    const desk = await browser.newContext({ locale, colorScheme, viewport: { width: 390, height: 844 } });
    const host = await desk.newPage();
    watch(host);
    await signIn(desk.request);
    const { id } = await (await desk.request.post('/host/events', { data: { do: 'sample' }, headers: { 'Accept-Language': locale } })).json();
    await host.goto(`/host/events/${id}`);
    await press(host, w.open);
    await host.getByRole('button', { name: new RegExp(`^${w.panel}`) }).click();
    await press(host, w.approveFirst);
    await healthy(host, shot('host-closed'));

    const code: string = await (await desk.request.get(`/host/events/${id}/state`)).json().then((x) => x.state.code);
    const join = async () => {
      const page = await (await browser.newContext({ locale, colorScheme, viewport: { width: 320, height: 640 }, hasTouch: true })).newPage();
      watch(page);
      await page.goto(`/${code}`);
      return page;
    };
    const [sara, rude] = [await join(), await join()];
    const screen = await (await browser.newContext({ locale, viewport: { width: 1280, height: 720 }, storageState: await desk.storageState() })).newPage();
    watch(screen);
    await screen.goto(`/screen/${id}`);

    await sara.getByLabel(w.yours).fill('When is the break?');
    await sara.getByLabel(w.addName).check();
    await sara.getByLabel(w.name, { exact: true }).fill('Sara');
    await healthy(sara, shot('phone-asking'));
    await press(sara, w.send);
    await expect(sara.getByText(w.waits)).toBeVisible();
    await rude.getByLabel(w.yours).fill('You are all idiots');
    await press(rude, w.send);
    await expect(host.getByText(w.held)).toBeVisible();

    await press(host, w.makeHelper);
    const link = (await host.locator('.link').textContent())!;
    const helper = await (await browser.newContext({ locale, colorScheme, viewport: { width: 390, height: 844 } })).newPage();
    watch(helper);
    await helper.goto(link.replace(/^https?:\/\/[^/]+/, ''));
    await expect(helper.getByText('You are all idiots')).toBeVisible();
    await healthy(helper, shot('helper'));
    await press(helper, w.approve);
    await expect(sara.getByText('When is the break?')).toBeVisible();
    await expect(rude.getByText('idiots')).toHaveCount(0);

    await rude.getByRole('button', { name: w.like }).click();
    await expect(sara.getByRole('button', { name: w.like })).toContainText('1');
    await healthy(sara, shot('phone-list'));
    await press(host, w.onScreen);
    await expect(screen.getByText('When is the break?')).toBeVisible();
    await healthy(screen, shot('screen-spotlight'));
    await healthy(host, shot('host-desk'));

    await press(host, w.end);
    await press(host, w.sure);
    await expect(host.getByRole('heading', { name: w.panel })).toBeVisible();
    await expect(host.getByText('idiots')).toHaveCount(0);
    await healthy(host, shot('host-results'));
    await helper.reload();
    expect(problems.filter((p) => !/404/.test(p))).toEqual([]);
  });
}
