import { expect, test, type Page } from '@playwright/test';
import { healthy, press, signIn } from './help';

test.afterEach(async ({ browser }) => {
  await Promise.all(browser.contexts().map((c) => c.close()));
});

const words = {
  'en-GB': { open: 'Create with AI', copy: 'Copy the instructions', paste: 'Paste the AI’s whole answer here', create: 'Create the event', add: 'Add questions with AI', copyEvent: 'Copy for AI', addButton: 'Add the new questions', fix: 'This can’t be used yet:', noCorrect: 'Question 2: "correct" must be the exact text of one of the answers.', known: 'already in this event, left as it is' },
  'ar-AE': { open: 'إنشاء بالذكاء الاصطناعي', copy: 'نسخ التعليمات', paste: 'الصق رد الذكاء الاصطناعي كاملًا هنا', create: 'إنشاء الفعالية', add: 'إضافة أسئلة بالذكاء الاصطناعي', copyEvent: 'نسخ للذكاء الاصطناعي', addButton: 'إضافة الأسئلة الجديدة', fix: 'لا يمكن استخدام هذا بعد:', noCorrect: 'السؤال 2: يجب أن تكون "correct" نص إحدى الإجابات حرفيًا.', known: 'موجود في الفعالية، ويبقى كما هو' },
} as const;

const event = (lang: string, extra = '') => `{
  "thunderpoll": 1,
  "title": "${lang === 'ar' ? 'الأمن السيبراني' : 'Cyber security basics'}",
  "language": "${lang}",
  "questions": [
    {"type": "poll", "question": "${lang === 'ar' ? 'كم مرة تغيّر كلمة المرور؟' : 'How often do you change passwords?'}", "answers": ["1", "2", "3"]},
    {"type": "quiz", "question": "${lang === 'ar' ? 'ما أقوى كلمة مرور؟' : 'Strongest password?'}", "answers": ["qwerty", "correct horse battery staple"], "correct": "correct horse battery staple", "seconds": 20},
    {"type": "scale", "question": "${lang === 'ar' ? 'ما مدى ثقتك؟' : 'How confident are you?'}", "points": 5, "low": "0", "high": "100"},
    {"type": "podium"}${extra}
  ]
}`;

for (const [locale, colorScheme] of [['en-GB', 'light'], ['ar-AE', 'dark']] as const) {
  test(`create and add with AI, ${locale}`, async ({ browser }) => {
    test.setTimeout(90_000);
    const w = words[locale];
    const lang = locale.slice(0, 2);
    const shot = (name: string) => `${lang}-ai-${name}`;
    const problems: string[] = [];
    const watch = (p: Page) => p.on('pageerror', (e) => problems.push(e.message));
    const desk = await browser.newContext({ locale, colorScheme, viewport: { width: 390, height: 844 }, permissions: ['clipboard-read', 'clipboard-write'] });
    const host = await desk.newPage();
    watch(host);
    await signIn(desk.request);
    await desk.request.post('/host/events', { data: { do: 'empty' } }); // so the list shows its buttons
    await host.goto('/host');
    await press(host, w.open);
    await press(host, w.copy);
    const clip = () => host.evaluate(() => navigator.clipboard.readText());
    await expect.poll(clip).toContain('HOW TO WORK WITH ME');

    // A mistake first: the AI's right answer is not one of its answers.
    const paste = host.getByLabel(w.paste);
    await paste.fill(event(lang).replace('"correct": "correct horse battery staple"', '"correct": "staple"'));
    await expect(host.getByText(w.fix)).toBeVisible();
    await expect(host.getByText(w.noCorrect)).toBeVisible();
    await healthy(host, shot('problem'));
    await expect(host.getByRole('button', { name: w.create })).toHaveCount(0);

    await paste.fill(`Here is your event:\n\`\`\`json\n${event(lang)}\n\`\`\`\nIt is ready to paste into Thunderpoll.`);
    await expect(host.locator('.preview li')).toHaveCount(4);
    await expect(host.locator('.preview')).toContainText('✓ correct horse battery staple');
    await healthy(host, shot('preview'));
    await press(host, w.create);
    await host.waitForURL(/\/host\/events\/\d+$/);
    await expect(host.locator('ol > li')).toHaveCount(4);
    await healthy(host, shot('created'));

    // Copy it out, and paste back the AI's whole event with one more question.
    await press(host, w.add);
    await press(host, w.copyEvent);
    await expect.poll(clip).toContain('MY CURRENT EVENT');
    expect(await clip()).toContain('correct horse battery staple');
    await host.getByLabel(w.paste).fill(event(lang, ',\n    {"type": "opentext", "question": "?!"}'));
    await expect(host.locator('.preview .known')).toHaveCount(4);
    await expect(host.getByText(w.known).first()).toBeVisible();
    await healthy(host, shot('adding'));
    await press(host, w.addButton);
    await expect(host.locator('ol > li')).toHaveCount(5);
    await expect(host.getByLabel(w.paste)).toHaveCount(0);
    expect(problems).toEqual([]);
  });
}
