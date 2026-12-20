import { expect, test } from '@playwright/test';
import { healthy, password, press, setupCode, username } from './help';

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

  await page.getByText(`Account: ${username}`).click();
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
  await page.getByText(`Account: ${username}`).click();
  await change('not the password', 'another good password');
  await expect(page.getByText('The current password is not right.')).toBeVisible();
  await change(password, 'another good password');
  await expect(page.getByText('Password changed.')).toBeVisible();
  await change('another good password', password);
  await expect(page.getByLabel('Current password')).toHaveValue('');
  await context.close();
});
