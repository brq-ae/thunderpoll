import { expect, test } from '@playwright/test';
import { healthy, password, press, setupCode, signIn, username } from './help';

// Runs first, while the server has no account yet.
test('signing up, in and out, and changing the password', async ({ browser }) => {
  const arabic = await browser.newContext({ locale: 'ar-AE', viewport: { width: 320, height: 800 } });
  const ar = await arabic.newPage();
  await ar.goto('/host');
  await expect(ar.getByRole('heading', { name: 'إنشاء حسابك' })).toBeVisible();
  await healthy(ar, 'ar-sign-up');
  await arabic.close();

  const context = await browser.newContext({ locale: 'en-GB', viewport: { width: 390, height: 844 } });
  let page = await context.newPage();
  await page.goto('/host');
  await page.getByLabel('Setup code').fill('wrong');
  await page.getByLabel('Username').fill('two words');
  await page.getByLabel('Password', { exact: true }).fill('short');
  await press(page, 'Create account');
  await expect(page.getByRole('alert')).toContainText('That code is not right.');
  await page.close();

  // The link from the log fills in the code.
  page = await context.newPage();
  await page.goto(`/host#${setupCode}`);
  await expect(page.getByLabel('Setup code')).toHaveCount(0);
  await page.getByLabel('Username').fill('two words');
  await page.getByLabel('Password', { exact: true }).fill('short');
  await press(page, 'Create account');
  await expect(page.getByRole('alert')).toContainText('Use 3 to 30 letters');
  await page.getByLabel('Username').fill(username);
  await press(page, 'Create account');
  await expect(page.getByRole('alert')).toContainText('at least 10 characters');
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Show password' }).click();
  await expect(page.getByLabel('Password', { exact: true })).toHaveAttribute('type', 'text');
  await healthy(page, 'en-sign-up');
  await page.getByLabel('Password', { exact: true }).press('Enter');
  await expect(page.getByRole('heading', { name: 'Create your first event' })).toBeVisible();
  await healthy(page, 'en-first-event');
  expect(page.url()).not.toContain(setupCode);

  await page.getByRole('tab', { name: 'Account' }).click();
  await expect(page.getByText(`Account: ${username}`)).toBeVisible();
  await healthy(page, 'en-account');
  await press(page, 'Sign out');
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible();
  const enter = async (word: string) => {
    await page.getByLabel('Username').fill(username.toLowerCase());
    await page.getByLabel('Password', { exact: true }).fill(word);
    await press(page, 'Sign in');
  };
  await enter('not the password');
  await expect(page.getByRole('alert')).toHaveText('The username or password is not right.');
  await healthy(page, 'en-sign-in');
  await enter(password);
  await expect(page.getByRole('heading', { name: 'Your events' })).toBeVisible();

  const change = async (from: string, to: string) => {
    await page.getByLabel('Current password').fill(from);
    await page.getByLabel('New password').fill(to);
    await press(page, 'Change password');
  };
  await page.getByRole('tab', { name: 'Account' }).click();
  await expect(page.getByText(`Account: ${username}`)).toBeVisible();
  await change('not the password', 'another good password');
  await expect(page.getByText('The current password is not right.')).toBeVisible();
  await change(password, 'another good password');
  await expect(page.getByText('Password changed.')).toBeVisible();
  await change('another good password', password);
  await expect(page.getByLabel('Current password')).toHaveValue('');
  await context.close();
});

for (const locale of ['en-GB', 'ar-AE'] as const) {
  test(`inviting a host and removing them, ${locale}`, async ({ browser }) => {
    const l = {
      'en-GB': { hosts: 'Hosts', invite: '+ Invite a host', link: 'Send this link to the new host', title: 'Create your account', user: 'Username', pass: 'Password', create: 'Create account', first: 'Create your first event', remove: 'Remove: Mona.en', sure: 'Yes, remove: Mona.en', dead: 'This invitation no longer works. Ask for a new one.', signIn: 'Sign in' },
      'ar-AE': { hosts: 'المضيفون', invite: '+ دعوة مضيف', link: 'أرسل هذا الرابط إلى المضيف الجديد', title: 'إنشاء حسابك', user: 'اسم المستخدم', pass: 'كلمة المرور', create: 'إنشاء الحساب', first: 'إنشاء أول فعالية', remove: 'إزالة: Mona.ar', sure: 'نعم، إزالة: Mona.ar', dead: 'لم تعد هذه الدعوة صالحة. يرجى طلب دعوة جديدة.', signIn: 'تسجيل الدخول' },
    }[locale];
    const lang = locale.slice(0, 2);
    const open = () => browser.newContext({ locale, viewport: { width: 360, height: 800 } });
    const [desk, other] = [await open(), await open()];
    await signIn(desk.request);
    const admin = await desk.newPage();
    await admin.goto('/host');
    await admin.getByRole('tab', { name: l.hosts }).click();
    await press(admin, l.invite);
    const link = await admin.getByLabel(l.link).inputValue();
    await admin.getByLabel(l.link).scrollIntoViewIfNeeded();
    await healthy(admin, `${lang}-hosts-invite`);

    const mona = await other.newPage();
    await mona.goto('/host');
    await expect(mona.getByRole('heading', { name: l.signIn })).toBeVisible();
    await mona.goto(link); // the same page, with only the part after # new
    await expect(mona.getByRole('heading', { name: l.title })).toBeVisible();
    await healthy(mona, `${lang}-join-as-host`);
    // Changing the language must not lose the invitation.
    for (const [to, title] of locale === 'en-GB' ? [['العربية', 'إنشاء حسابك'], ['English', l.title]] : [['English', 'Create your account'], ['العربية', l.title]]) {
      await mona.getByRole('link', { name: to }).click();
      await expect(mona.getByRole('heading', { name: title })).toBeVisible();
    }
    await mona.getByLabel(l.user).fill(`Mona.${lang}`);
    await mona.getByLabel(l.pass, { exact: true }).fill(password);
    await press(mona, l.create);
    await expect(mona.getByRole('heading', { name: l.first })).toBeVisible();
    await expect(mona.getByRole('tab', { name: l.hosts })).toHaveCount(0);

    await admin.reload();
    await admin.getByRole('tab', { name: l.hosts }).click();
    await press(admin, l.remove);
    await admin.getByRole('button', { name: l.sure }).scrollIntoViewIfNeeded();
    await healthy(admin, `${lang}-hosts-remove`);
    await press(admin, l.sure);
    await expect(admin.getByText(`Mona.${lang}`)).toHaveCount(0);
    await mona.reload();
    await mona.goto(link);
    await expect(mona.getByRole('alert')).toHaveText(l.dead);
    await expect(mona.getByRole('heading', { name: l.signIn })).toBeVisible();
    await healthy(mona, `${lang}-invite-used`);
    await desk.close();
    await other.close();
  });
}

for (const locale of ['en-GB', 'ar-AE'] as const) {
  test(`the admin fills in the privacy page, ${locale}`, async ({ browser }) => {
    const l = {
      'en-GB': { form: 'Privacy', who: 'Who runs this site', contact: 'Email or web address for questions', cloud: 'This site goes through Cloudflare', save: 'Save', saved: '✓ Saved', link: 'Privacy', runs: 'This site is run by Example Person.' },
      'ar-AE': { form: 'الخصوصية', who: 'من يدير هذا الموقع', contact: 'بريد إلكتروني أو موقع للاستفسارات', cloud: 'يمر هذا الموقع عبر Cloudflare', save: 'حفظ', saved: '✓ تم الحفظ', link: 'الخصوصية', runs: 'يدير هذا الموقع Example Person.' },
    }[locale];
    const lang = locale.slice(0, 2);
    const desk = await browser.newContext({ locale, viewport: { width: 360, height: 800 } });
    await signIn(desk.request);
    const admin = await desk.newPage();
    await admin.goto('/host');
    await admin.getByRole('tab', { name: l.form }).click();
    await admin.getByLabel(l.who).fill('Example Person');
    await admin.getByLabel(l.contact).fill('hello@example.com');
    await admin.getByLabel(l.cloud).check();
    await press(admin, l.save);
    await expect(admin.getByText(l.saved)).toBeVisible();
    await admin.getByLabel(l.who).scrollIntoViewIfNeeded();
    await healthy(admin, `${lang}-privacy-form`);
    await desk.close();

    for (const colorScheme of ['light', 'dark'] as const) {
      const context = await browser.newContext({ locale, colorScheme, viewport: { width: 320, height: 640 } });
      const page = await context.newPage();
      await page.goto('/');
      await page.getByRole('link', { name: l.link, exact: true }).click();
      await expect(page.getByText(l.runs)).toBeVisible();
      await expect(page.getByRole('link', { name: 'hello@example.com' })).toHaveAttribute('href', 'mailto:hello@example.com');
      await expect(page.getByText('Cloudflare')).toBeVisible();
      await healthy(page, `${lang}-privacy-${colorScheme}`);
      await context.close();
    }
  });
}
