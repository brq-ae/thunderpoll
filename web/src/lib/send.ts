import { known, type Text } from '../i18n';

// Sends a form and returns the message to show, or nothing if it worked.
export async function send(path: string, fields: Record<string, string>): Promise<Text | undefined> {
  try {
    const res = await fetch(path, { method: 'POST', body: new URLSearchParams(fields), signal: AbortSignal.timeout(15_000) });
    if (res.ok) return undefined;
    const said = await res.text();
    return known(said) ? said : 'noConnection';
  } catch {
    return 'noConnection';
  }
}
