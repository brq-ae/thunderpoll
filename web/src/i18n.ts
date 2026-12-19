const en = {
  tagline: 'Live polls, quizzes and questions',
  running: 'Thunderpoll is running.',
  soon: 'Events are coming in the next stage.',
  otherLanguage: 'العربية',
  poweredBy: 'Powered by Thunderpoll · by',
};

export type Text = keyof typeof en;
type Language = 'en' | 'ar';

// Typed by the English list, so a missing Arabic line stops the build.
const ar: Record<Text, string> = {
  tagline: 'تصويت ومسابقات وأسئلة مباشرة',
  running: 'تطبيق Thunderpoll يعمل.',
  soon: 'ستتوفر الفعاليات في المرحلة القادمة.',
  otherLanguage: 'English',
  poweredBy: 'بدعم من Thunderpoll · من',
};

// The server already chose the language and wrote it on the page.
export const language: Language = document.documentElement.lang === 'ar' ? 'ar' : 'en';
export const other: Language = language === 'ar' ? 'en' : 'ar';

const words = language === 'ar' ? ar : en;
export const t = (key: Text): string => words[key];
