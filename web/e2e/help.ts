import AxeBuilder from '@axe-core/playwright';
import { expect, type APIRequestContext, type Page } from '@playwright/test';

export const username = 'Samir';
export const password = 'correct horse battery';
export const setupCode = 'DEVE-LOPM-ENT2';

// Signs a browser in, making the first account if a single test runs alone.
export async function signIn(request: APIRequestContext) {
  await request.post('/host/signup', { form: { code: setupCode, username, password } });
  expect((await request.post('/host/enter', { form: { username, password } })).status()).toBe(204);
}

export async function healthy(page: Page, name: string) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), `${name} is too wide`).toBeLessThanOrEqual(0);
  expect((await new AxeBuilder({ page }).analyze()).violations, name).toEqual([]);
  await page.screenshot({ path: `test-results/shots/${name}.png` });
}

export const press = (page: Page, name: string | RegExp) => page.getByRole('button', { name, exact: true }).click();
