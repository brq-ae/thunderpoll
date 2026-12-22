import { expect, test, type Page } from '@playwright/test';
import { healthy, press, signIn } from './help';

test.afterEach(async ({ browser }) => {
  await Promise.all(browser.contexts().map((c) => c.close()));
});

const words = {
  'en-GB': { open: 'Open the event', askNow: 'Ask a quick question', yesNo: 'Yes or no', yes: 'Yes', show: 'Show results', joining: 'Joining: stop or change the code', stop: 'Stop new people joining', stopped: 'This event isn’t taking new people right now. Ask the host.', newCode: 'New join code', end: 'End the event', sure: 'Press again to end it for everyone', download: 'Download the results (spreadsheet)', reset: 'Choose a new password', badReset: 'This link no longer works. Ask for a new one.' },
  'ar-AE': { open: 'افتتاح الفعالية', askNow: 'طرح سؤال سريع', yesNo: 'نعم أو لا', yes: 'نعم', show: 'عرض النتائج', joining: 'الانضمام: إيقافه أو تغيير الرمز', stop: 'إيقاف انضمام أشخاص جدد', stopped: 'لا تقبل هذه الفعالية أشخاصًا جددًا الآن. اسأل المضيف.', newCode: 'رمز انضمام جديد', end: 'إنهاء الفعالية', sure: 'اضغط مرة أخرى لإنهائها للجميع', download: 'تنزيل النتائج (جدول بيانات)', reset: 'اختيار كلمة مرور جديدة', badReset: 'لم يعد هذا الرابط صالحًا. اطلب رابطًا جديدًا.' },
} as const;

for (const [locale, colorScheme] of [['en-GB', 'light'], ['ar-AE', 'dark']] as const) {
  test(`quick question, join code and download, ${locale}`, async ({ browser }) => {
    test.setTimeout(90_000);
    const w = words[locale];
    const shot = (name: string) => `${locale.slice(0, 2)}-running-${name}`;
    const problems: string[] = [];
    const watch = (p: Page) => p.on('pageerror', (e) => problems.push(e.message));
    const desk = await browser.newContext({ locale, colorScheme, viewport: { width: 390, height: 844 }, acceptDownloads: true });
    const host = await desk.newPage();
    watch(host);
    await signIn(desk.request);
    const { id } = await (await desk.request.post('/host/events', { data: { do: 'sample' }, headers: { 'Accept-Language': locale } })).json();
    await host.goto(`/host/events/${id}`);
    await press(host, w.open);
    const code = async (): Promise<string> => (await (await desk.request.get(`/host/events/${id}/state`)).json()).state.code;
    const first = await code();
    const phone = await (await browser.newContext({ locale, colorScheme, viewport: { width: 320, height: 640 }, hasTouch: true })).newPage();
    watch(phone);
    await phone.goto(`/${first}`);

    await press(host, w.askNow);
    await healthy(host, shot('ask-now'));
    await press(host, w.yesNo);
    await phone.locator('.option').first().click();
    await expect(phone.locator('.option').first()).toHaveAttribute('aria-pressed', 'true');
    await expect(phone.getByText(w.yes, { exact: true })).toBeVisible();
    await expect(async () => {
      await press(host, w.show);
      await expect(phone.getByText('100%')).toBeVisible({ timeout: 1000 });
    }).toPass();

    await press(host, w.joining);
    await press(host, w.stop);
    await healthy(host, shot('joining'));
    const late = await (await browser.newContext({ locale, colorScheme, viewport: { width: 320, height: 640 } })).newPage();
    watch(late);
    await late.goto(`/${first}`);
    await expect(late.getByText(w.stopped)).toBeVisible();
    await healthy(late, shot('stopped'));
    await press(host, w.newCode);
    await expect.poll(code).not.toBe(first);
    await late.goto(`/${await code()}`);
    await expect(late.getByText(w.stopped)).toHaveCount(0);

    await press(host, w.end);
    await press(host, w.sure);
    const [file] = await Promise.all([host.waitForEvent('download'), host.getByRole('link', { name: w.download }).click()]);
    const text = await (await file.createReadStream()).toArray().then((parts) => Buffer.concat(parts).toString('utf8'));
    expect(text.startsWith('\ufeff')).toBe(true);
    expect(text).toContain(`${w.yes},1,100`);
    await healthy(host, shot('results'));

    const reset = await (await browser.newContext({ locale, colorScheme, viewport: { width: 390, height: 844 } })).newPage();
    watch(reset);
    await reset.goto('/host#reset-NOTAREALCODE');
    await expect(reset.getByRole('heading', { name: w.reset })).toBeVisible();
    await expect(reset.getByText(w.badReset)).toBeVisible();
    await healthy(reset, shot('reset'));
    expect(problems).toEqual([]);
  });
}

test('another device takes over from a failed laptop', async ({ browser }) => {
  test.setTimeout(60_000);
  const problems: string[] = [];
  const watch = (p: Page) => p.on('pageerror', (e) => problems.push(e.message));
  const laptop = await browser.newContext({ viewport: { width: 1280, height: 800 } });
  await signIn(laptop.request);
  const { id } = await (await laptop.request.post('/host/events', { data: { do: 'sample' } })).json();
  const before = await laptop.newPage();
  watch(before);
  await before.goto(`/host/events/${id}`);
  await press(before, 'Open the event');
  // A press during the update that follows opening can land on the old button.
  const start = (page: Page) => expect(async () => {
    await page.getByRole('button', { name: /^Start question/ }).click({ timeout: 500 });
    await expect(page.getByRole('button', { name: 'Show results', exact: true })).toBeVisible({ timeout: 1000 });
  }).toPass();
  await start(before);
  const code: string = (await (await laptop.request.get(`/host/events/${id}/state`)).json()).state.code;
  const phone = await (await browser.newContext({ viewport: { width: 320, height: 640 }, hasTouch: true })).newPage();
  watch(phone);
  await phone.goto(`/${code}`);
  await phone.locator('.option').first().click();
  await expect(phone.getByText('✓ Saved. You can change it.')).toBeVisible();
  await laptop.close(); // the laptop dies mid-question

  // A phone or tablet signs in on its own and carries on.
  const tablet = await browser.newContext({ viewport: { width: 390, height: 844 } });
  await signIn(tablet.request);
  const after = await tablet.newPage();
  watch(after);
  await after.goto(`/host/events/${id}`);
  await expect(after.getByText('Answered: 1')).toBeVisible();
  await press(after, 'Show results');
  await expect(phone.locator('.bar, [role=img], .results').first()).toBeVisible();
  await start(after);
  await expect(phone.locator('.option').first()).toBeVisible();
  await healthy(after, 'en-running-takeover');
  expect(problems).toEqual([]);
});
