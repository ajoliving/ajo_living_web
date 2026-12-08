// Save guest access inside this tab without placing the key in a URL.
const guestTokens = new Map<string, string>();
const guestTokenPattern = /^[a-f0-9]{64}$/;
const prefix = 'ajo.shop.guest.';

export function newGuestToken(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(32)), (byte) => byte.toString(16).padStart(2, '0')).join('');
}

export function validGuestToken(token: string): boolean {
  return guestTokenPattern.test(token);
}

export function rememberGuestOrder(id: string, token: string) {
  if (!validGuestToken(token)) return;
  guestTokens.set(id, token);
  try {
    sessionStorage.setItem(prefix + id, token);
  } catch {
    // The key remains available until the current page reloads.
  }
}

export function guestOrderToken(id: string): string {
  if (guestTokens.has(id)) return guestTokens.get(id)!;
  try {
    const token = sessionStorage.getItem(prefix + id) ?? '';
    return validGuestToken(token) ? token : '';
  } catch {
    return '';
  }
}
