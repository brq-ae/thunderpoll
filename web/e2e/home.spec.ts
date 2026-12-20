import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';

for (const [locale, dir, title] of [
  ['en-GB', 'ltr', 'Join an event'],
  ['ar-AE', 'rtl', 'الانضمام إلى فعالية'],
] as const) {
  for (const colorScheme of ['light', 'dark'] as const) {
    test.describe(`${locale} ${colorScheme}`, () => {
      test.use({ locale, colorScheme, viewport: { width: 320, height: 640 } });

      test('opens cleanly, fits a small phone and is accessible', async ({ page }) => {
        const problems: string[] = [];
        page.on('console', (m) => m.type() === 'error' && problems.push(m.text()));
        page.on('pageerror', (e) => problems.push(e.message));
        page.on('request', (r) => {
          if (new URL(r.url()).hostname !== 'localhost') problems.push(`outside request: ${r.url()}`);
        });
        await page.goto('/');
        await expect(page.getByRole('heading', { name: title })).toBeVisible();
        await expect(page.locator('html')).toHaveAttribute('dir', dir);
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);
        expect(problems).toEqual([]);
      });
    });
  }
}

test('the language can be changed by keyboard and is remembered', async ({ page }) => {
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'Join an event' })).toBeVisible();
  await page.keyboard.press('Tab');
  await expect(page.getByRole('link', { name: 'العربية' })).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.locator('html')).toHaveAttribute('lang', 'ar');
  await page.reload();
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl');
});
