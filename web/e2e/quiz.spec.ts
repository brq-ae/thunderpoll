import { expect, test, type Page } from '@playwright/test';
import { healthy, press, signIn } from './help';

test.afterEach(async ({ browser }) => {
  await Promise.all(browser.contexts().map((c) => c.close()));
});

const words = {
  'en-GB': { quiz: '+ Add a quiz question', typed: '+ Add a typed quiz question', board: '+ Leaderboard', question: /^Question \d/, answer: (n: number) => new RegExp(`^Answer ${n}`), right: 'This is the right answer', accepted: /^Accepted answer 1/, done: 'Done', podium: 'Podium', open: 'Open the event', start: /^Start question/, now: 'Let people answer now', soon: 'The answers appear in a moment.', answersIn: /^Answers in \d/, change: 'Change name', name: 'Name for the quiz', save: 'Save', saved: '✓ Saved. You can change it.', more: 'More time', moreOn: 'More time is on. Take the time you need.', show: 'Show the correct answer', early: 'Show it now? Someone may still be answering.', anyway: 'Show it anyway', yes: '✓ Correct', no: 'Not this time', missed: 'You missed this one', yours: 'Your answer', send: 'Send', fix: 'Fix the answer', accept: /^Accept:/, names: 'Only you see these names for now', replace: 'Replace name: Sara', showBoard: 'Show the leaderboard', showPodium: 'Show the podium', end: 'End the event', sure: 'Press again to end it for everyone', winners: 'Quiz winners', score: 'Your quiz score' },
  'ar-AE': { quiz: '+ إضافة سؤال مسابقة', typed: '+ إضافة سؤال مسابقة كتابي', board: '+ لوحة الصدارة', question: /^السؤال \d/, answer: (n: number) => new RegExp(`^الإجابة ${n}`), right: 'هذه هي الإجابة الصحيحة', accepted: /^إجابة مقبولة 1/, done: 'تم', podium: 'منصة التتويج', open: 'افتتاح الفعالية', start: /^بدء السؤال/, now: 'السماح بالإجابة الآن', soon: 'ستظهر الخيارات بعد لحظات.', answersIn: /^الخيارات خلال \d/, change: 'تغيير الاسم', name: 'الاسم في المسابقة', save: 'حفظ', saved: '✓ تم الحفظ. يمكن تغييرها.', more: 'وقت إضافي', moreOn: 'الوقت الإضافي مفعّل. خذ الوقت الذي تحتاج إليه.', show: 'عرض الإجابة الصحيحة', early: 'العرض الآن؟ قد يكون هناك من لا يزال يجيب.', anyway: 'العرض على أي حال', yes: '✓ إجابة صحيحة', no: 'ليس هذه المرة', missed: 'فاتك هذا السؤال', yours: 'إجابتك', send: 'إرسال', fix: 'تصحيح الإجابة', accept: /^قبول:/, names: 'هذه الأسماء تظهر لك فقط الآن', replace: 'استبدال الاسم: Sara', showBoard: 'عرض لوحة الصدارة', showPodium: 'عرض منصة التتويج', end: 'إنهاء الفعالية', sure: 'اضغط مرة أخرى لإنهائها للجميع', winners: 'الفائزون بالمسابقة', score: 'نتيجتك في المسابقة' },
} as const;

for (const [locale, colorScheme] of [['en-GB', 'light'], ['ar-AE', 'dark']] as const) {
  test(`a whole quiz, ${locale}`, async ({ browser }) => {
    test.setTimeout(90_000);
    const w = words[locale];
    const shot = (name: string) => `${locale.slice(0, 2)}-quiz-${name}`;
    const problems: string[] = [];
    const watch = (p: Page) => p.on('pageerror', (e) => problems.push(e.message)).on('console', (m) => m.type() === 'error' && /Content Security Policy/.test(m.text()) && problems.push(m.text()));
    const desk = await browser.newContext({ locale, colorScheme, viewport: { width: 390, height: 844 } });
    const host = await desk.newPage();
    watch(host);
    await signIn(desk.request);
    const { id } = await (await desk.request.post('/host/events', { data: { do: 'empty' }, headers: { 'Accept-Language': locale } })).json();
    await host.goto(`/host/events/${id}`);
    // The host's big button ignores presses just after it changes.
    const next = (name: string | RegExp, done: () => Promise<void>) => expect(async () => {
      const button = host.getByRole('button', { name, exact: true });
      if (await button.isVisible()) await button.click({ timeout: 500 });
      await done();
    }).toPass();

    await press(host, w.quiz);
    await host.getByLabel(w.question).fill('2 + 2 = ?');
    await host.getByLabel(w.answer(1)).fill('3');
    await host.getByLabel(w.answer(2)).fill('4');
    await host.getByLabel(w.right).nth(1).check();
    await host.getByLabel(w.right).nth(1).scrollIntoViewIfNeeded();
    await healthy(host, shot('edit'));
    await press(host, w.done);
    await expect(host.getByText('3 · ✓ 4')).toBeVisible();
    await press(host, w.typed);
    await host.getByLabel(w.question).fill('Cairo?');
    await host.getByLabel(w.accepted).fill('Cairo');
    await press(host, w.done);
    await press(host, w.board);
    await expect(host.locator('ol > li')).toHaveCount(4);
    await expect(host.locator('ol > li').last()).toContainText(w.podium); // always last
    await healthy(host, shot('list'));
    await press(host, w.open);

    const code: string = await (await desk.request.get(`/host/events/${id}/state`)).json().then((x) => x.state.code);
    const join = async () => {
      const page = await (await browser.newContext({ locale, colorScheme, viewport: { width: 320, height: 640 }, hasTouch: true })).newPage();
      watch(page);
      await page.goto(`/${code}`);
      await expect(page.getByRole('button', { name: w.change })).toBeVisible();
      return page;
    };
    const [sara, other] = [await join(), await join()];
    const screen = await (await browser.newContext({ locale, viewport: { width: 1280, height: 720 }, storageState: await desk.storageState() })).newPage();
    watch(screen);
    await screen.goto(`/screen/${id}`);
    await press(sara, w.change);
    await sara.getByLabel(w.name).fill('Sara');
    await healthy(sara, shot('phone-name'));
    await press(sara, w.save);
    await expect(sara.getByText('Sara')).toBeVisible();

    await next(w.start, () => expect(host.getByRole('button', { name: w.now })).toBeVisible({ timeout: 1000 }));
    await expect(sara.getByText(w.soon)).toBeVisible();
    await expect(screen.getByText(w.answersIn)).toBeVisible();
    await next(w.now, () => expect(sara.locator('.option')).toHaveCount(2, { timeout: 1000 }));
    await press(other, w.more);
    await expect(other.getByText(w.moreOn)).toBeVisible();
    await sara.locator('.option').nth(1).click();
    await expect(sara.getByText(w.saved)).toBeVisible();
    await healthy(sara, shot('phone-answering'));
    await healthy(screen, shot('screen-open'));
    await other.locator('.option').nth(0).click();
    await expect(host.locator('.now strong').nth(1)).toHaveText('2');
    await next(w.show, () => expect(sara.getByText(w.yes).first()).toBeVisible({ timeout: 1500 }));
    await expect(other.getByText(w.no)).toBeVisible();
    await healthy(sara, shot('phone-right'));
    await healthy(other, shot('phone-wrong'));
    await screen.waitForFunction(() => document.getAnimations().every((x) => x.playState === 'finished'));
    await healthy(screen, shot('screen-answer'));
    await healthy(host, shot('host-answer'));

    await next(w.start, () => expect(host.getByRole('button', { name: w.now })).toBeVisible({ timeout: 1000 }));
    await next(w.now, () => expect(other.getByLabel(w.yours)).toBeVisible({ timeout: 1000 }));
    await other.getByLabel(w.yours).fill('al qahira');
    await healthy(other, shot('phone-typing'));
    await press(other, w.send);
    await expect(other.getByText(w.saved)).toBeVisible();
    await next(w.show, () => expect(host.getByText(w.early)).toBeVisible({ timeout: 1000 }));
    await next(w.anyway, () => expect(sara.getByText(w.missed)).toBeVisible({ timeout: 1500 }));
    await expect(screen.getByText('Cairo', { exact: true })).toBeVisible();
    await expect(other.getByText(w.no)).toBeVisible();
    await press(host, w.fix);
    await healthy(host, shot('host-fix'));
    await press(host, w.accept);
    await expect(other.getByText(w.yes).first()).toBeVisible();
    await healthy(screen, shot('screen-typed'));

    await expect(host.getByText(w.names)).toBeVisible();
    await healthy(host, shot('host-names'));
    await press(host, w.replace);
    await expect(host.getByText('Sara', { exact: true })).toHaveCount(0);
    await next(w.showBoard, () => expect(screen.locator('ol li')).toHaveCount(2, { timeout: 1000 }));
    await expect(sara.getByText('Sara', { exact: true })).toHaveCount(0);
    await screen.waitForFunction(() => document.getAnimations().every((x) => x.playState === 'finished'));
    await healthy(screen, shot('screen-board'));
    await next(w.showPodium, () => expect(screen.locator('main.dark')).toBeVisible({ timeout: 1000 }));
    for (const page of [screen, sara]) await page.waitForFunction(() => document.getAnimations().every((x) => x.playState === 'finished'));
    await healthy(screen, shot('screen-podium'));
    await healthy(sara, shot('phone-podium'));

    await press(host, w.end);
    await next(w.sure, () => expect(host.getByRole('heading', { name: w.winners })).toBeVisible({ timeout: 1500 }));
    await expect(sara.getByText(w.score)).toBeVisible();
    await host.waitForFunction(() => document.getAnimations().every((x) => x.playState === 'finished'));
    await healthy(host, shot('host-results'));
    expect(problems).toEqual([]);
  });
}
