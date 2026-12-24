import { expect, test } from '@playwright/test';
import { healthy, press, signIn } from './help';

test.afterEach(async ({ browser }) => {
  await Promise.all(browser.contexts().map((c) => c.close()));
});

const words = {
  'en-GB': { remove: 'Delete', edit: 'Edit', done: 'Done', question: 'Question 1', undo: 'Undo', redo: 'Redo', deleted: (n: number) => `Question ${n} deleted.`, back: (n: number) => `Question ${n} restored.`, changed: 'Question 1 changed.', undone: 'Change to question 1 undone.', elsewhere: "Can't undo: this question was changed on another device.", nothing: 'Nothing to undo.', cancel: 'Cancel the link', sure: 'Press again to cancel', open: 'Open the event', panel: /^Audience questions/, approveFirst: 'Approve first', makeHelper: 'Create a helper link' },
  'ar-AE': { remove: 'حذف', edit: 'تعديل', done: 'تم', question: 'السؤال 1', undo: 'تراجع', redo: 'إعادة', deleted: (n: number) => `تم حذف السؤال ${n}.`, back: (n: number) => `تمت استعادة السؤال ${n}.`, changed: 'تم تعديل السؤال 1.', undone: 'تم التراجع عن تعديل السؤال 1.', elsewhere: 'لا يمكن التراجع: عُدّل هذا السؤال على جهاز آخر.', nothing: 'لا يوجد ما يمكن التراجع عنه.', cancel: 'إلغاء الرابط', sure: 'اضغط مجددًا للإلغاء', open: 'افتتاح الفعالية', panel: /^أسئلة الجمهور/, approveFirst: 'الموافقة أولًا', makeHelper: 'إنشاء رابط مساعد' },
} as const;

for (const [locale, colorScheme] of [['en-GB', 'light'], ['ar-AE', 'dark']] as const) {
  test(`undo and redo, ${locale}`, async ({ browser }) => {
    test.setTimeout(90_000);
    const w = words[locale];
    const problems: string[] = [];
    const desk = await browser.newContext({ locale, colorScheme, viewport: { width: 1280, height: 900 } });
    const host = await desk.newPage();
    host.on('pageerror', (e) => problems.push(e.message));
    await host.clock.install();
    await signIn(desk.request);
    const { id } = await (await desk.request.post('/host/events', { data: { do: 'sample' }, headers: { 'Accept-Language': locale } })).json();
    const state = async () => (await (await desk.request.get(`/host/events/${id}/state`)).json()).state as { polls: { id: number; question: string; ver: string }[] };
    const first = await state();
    const [one, two] = first.polls;
    const order = async () => (await state()).polls.map((p) => p.id);
    const toast = host.locator('div[role="status"]');
    await host.goto(`/host/events/${id}`);

    // A delete can be undone, and keyboard users stay in the list.
    await press(host, `${w.remove}: ${one!.question}`);
    await expect(toast).toContainText(w.deleted(1));
    await expect(host.locator(`#poll-${two!.id}`)).toBeFocused();
    await healthy(host, `${locale.slice(0, 2)}-undo-toast`);

    // The message waits while the pointer is on its button.
    await toast.getByRole('button', { name: w.undo }).hover();
    await host.clock.fastForward(15_000);
    await expect(toast.getByRole('button', { name: w.undo })).toBeVisible();
    await host.mouse.move(0, 0);
    await host.clock.fastForward(11_000);
    await expect(toast.getByRole('button', { name: w.undo })).toHaveCount(0);

    // Two deletes come back one at a time, the last one first.
    await press(host, `${w.remove}: ${two!.question}`);
    await expect(toast).toContainText(w.deleted(1));
    await host.keyboard.press('ControlOrMeta+z');
    await expect(toast).toContainText(w.back(1));
    await expect(host.locator(`#poll-${two!.id}`)).toBeFocused();
    await expect.poll(order).toEqual(first.polls.map((p) => p.id).filter((p) => p !== one!.id));
    await host.keyboard.press('ControlOrMeta+z');
    await expect(toast).toContainText(w.back(1));
    await expect.poll(order).toEqual(first.polls.map((p) => p.id));

    // Quick presses each count: two deletes, two fast presses, both back.
    await press(host, `${w.remove}: ${one!.question}`);
    await press(host, `${w.remove}: ${two!.question}`);
    await host.keyboard.press('ControlOrMeta+z');
    await host.keyboard.press('ControlOrMeta+z');
    await expect.poll(order).toEqual(first.polls.map((p) => p.id));

    // Redo deletes it again; Undo on the message brings it back.
    await host.keyboard.press('ControlOrMeta+Shift+z');
    await expect(toast).toContainText(w.deleted(1));
    await toast.getByRole('button', { name: w.undo }).click();
    await expect(toast).toContainText(w.back(1));
    await expect(toast.getByRole('button', { name: w.redo })).toBeVisible();
    await expect.poll(order).toEqual(first.polls.map((p) => p.id));

    // An edit goes back to how the question was opened, in one step.
    await press(host, `${w.edit}: ${one!.question}`);
    const box = host.getByLabel(w.question, { exact: true });
    await box.fill('First draft');
    await box.fill('Second draft');
    // While typing, the keys undo the typing, not the list.
    await box.press('ControlOrMeta+z');
    await expect(toast).not.toContainText(w.nothing);
    await box.fill('Second draft');
    await press(host, w.done);
    await expect(toast).toContainText(w.changed);
    await toast.getByRole('button', { name: w.undo }).click();
    await expect(toast).toContainText(w.undone);
    await expect.poll(async () => (await state()).polls[0]!.question).toBe(one!.question);

    // A change made on another device is never overwritten.
    await host.keyboard.press('ControlOrMeta+Shift+z');
    await expect(toast).toContainText(w.changed);
    await desk.request.post(`/host/events/${id}/do`, { data: { do: 'edit', poll: one!.id, question: 'From the other device', options: ['a', 'b'] } });
    await host.keyboard.press('ControlOrMeta+z');
    await expect(toast).toContainText(w.elsewhere);
    await expect.poll(async () => (await state()).polls[0]!.question).toBe('From the other device');

    // Cancelling the helper link asks twice.
    await press(host, w.open);
    await host.getByRole('button', { name: w.panel }).click();
    await press(host, w.approveFirst);
    await press(host, w.makeHelper);
    await press(host, w.cancel);
    await expect(host.getByRole('button', { name: w.sure })).toBeVisible();
    await expect(host.locator('.link')).toBeVisible();
    await press(host, w.sure);
    await expect(host.locator('.link')).toHaveCount(0);
    expect(problems).toEqual([]);
  });
}
