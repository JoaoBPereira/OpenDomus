export const EMPTY = '\u2014';

// ── Session ───────────────────────────────────────────────────────────────
// "Keep me signed in" stores the token in localStorage, otherwise in sessionStorage.
export function getJwt(): string | null {
  return localStorage.getItem('jwt') ?? sessionStorage.getItem('jwt');
}

export function clearJwt(): void {
  localStorage.removeItem('jwt');
  sessionStorage.removeItem('jwt');
}

/** undefined when the token cannot be read */
export function jwtPayload(token: string | null): { exp?: number; username?: string } | undefined {
  try {
    // The payload is base64url and holds UTF-8; atob takes base64 and answers bytes.
    const base64 = token!.split('.')[1].replace(/-/g, '+').replace(/_/g, '/');
    return JSON.parse(new TextDecoder().decode(Uint8Array.from(atob(base64), (char) => char.charCodeAt(0))));
  } catch {
    return undefined;
  }
}

export function isJwtExpired(token: string): boolean {
  // exp is in seconds since epoch
  return (jwtPayload(token)?.exp ?? 0) * 1000 < Date.now();
}

// ── Dates ─────────────────────────────────────────────────────────────────
// Everything is shown in the time of the house, wherever the browser is.
export const TIME_ZONE = 'Europe/Lisbon';

// Site-wide display format: dd-mm-yyyy (pt-PT gives dd/mm/yyyy).
export const formatDate = (d: Date) => d.toLocaleDateString('pt-PT', { timeZone: TIME_ZONE }).replace(/\//g, '-');
export const formatDateTime = (d: Date) => d.toLocaleString('pt-PT', { timeZone: TIME_ZONE }).replace(/\//g, '-');
/** hh:mm */
export const formatTime = (d: Date) => d.toLocaleTimeString('en-GB', { timeZone: TIME_ZONE, hour: '2-digit', minute: '2-digit' });
export const hourOf = (d: Date) => Number(d.toLocaleTimeString('en-GB', { timeZone: TIME_ZONE, hour: '2-digit' }));

/** The day of the house as yyyy-mm-dd */
export const dayKey = (d: Date) => d.toLocaleDateString('en-CA', { timeZone: TIME_ZONE });

export function addDays(day: string, count: number) {
  const date = new Date(day);
  date.setUTCDate(date.getUTCDate() + count);
  return date.toISOString().slice(0, 10);
}

/** Midnight of a yyyy-mm-dd day at the house */
export function startOfDay(day: string) {
  const utc = Date.parse(day);
  // The Swedish locale formats dates as ISO, so this reads the house clock as if it were UTC.
  const houseClock = Date.parse(`${new Date(utc).toLocaleString('sv-SE', { timeZone: TIME_ZONE }).replace(' ', 'T')}Z`);
  return new Date(utc - (houseClock - utc));
}
