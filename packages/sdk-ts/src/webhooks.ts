/** The header Fusion Stack signs webhooks with: `t=<timestamp>,v1=<hex HMAC-SHA256>`. */
export const WEBHOOK_SIGNATURE_HEADER = 'Webhook-Signature';

export interface VerifyOptions {
  /** How many seconds the timestamp may differ from now. Default 300. */
  tolerance?: number;
  /** Now, in Unix seconds. For tests. */
  now?: number;
}

/**
 * Whether a webhook's signature header is valid for the raw request body and the endpoint's
 * secret (`whsec_...`), and was made within the tolerance. Pass the body exactly as received:
 * parsing and re-serialising JSON changes it. Uses Web Crypto, so it runs in Node 20+, edge
 * runtimes and browsers.
 *
 *     const valid = await verifyWebhook(await request.text(), request.headers.get('Webhook-Signature'), secret);
 */
export async function verifyWebhook(body: string, header: string | null | undefined, secret: string, options: VerifyOptions = {}): Promise<boolean> {
  let timestamp: number | null = null;
  const signatures: string[] = [];

  for (const part of (header ?? '').split(',')) {
    const at = part.indexOf('=');
    const key = part.slice(0, at).trim();
    const value = part.slice(at + 1).trim();

    if (at < 0) continue;
    if (key === 't' && /^\d+$/.test(value)) timestamp = Number(value);
    else if (key === 'v1' && value !== '') signatures.push(value);
  }

  const now = options.now ?? Math.floor(Date.now() / 1000);

  if (timestamp === null || Math.abs(now - timestamp) > (options.tolerance ?? 300)) {
    return false;
  }

  const expected = await hmac(`${timestamp}.${body}`, secret);

  // Check every signature, so the time taken does not reveal which one matched.
  return signatures.map((signature) => equal(signature, expected)).includes(true);
}

/** The signature header for a body, as the API sends it. For testing your receiver. */
export async function signWebhook(body: string, secret: string, timestamp: number = Math.floor(Date.now() / 1000)): Promise<string> {
  return `t=${timestamp},v1=${await hmac(`${timestamp}.${body}`, secret)}`;
}

async function hmac(message: string, secret: string): Promise<string> {
  const encoder = new TextEncoder();
  const key = await crypto.subtle.importKey('raw', encoder.encode(secret), { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']);
  const signature = new Uint8Array(await crypto.subtle.sign('HMAC', key, encoder.encode(message)));

  return Array.from(signature, (byte) => byte.toString(16).padStart(2, '0')).join('');
}

/** Constant-time string comparison. */
function equal(a: string, b: string): boolean {
  let difference = a.length ^ b.length;

  for (let i = 0; i < b.length; i++) {
    difference |= (a.charCodeAt(i) || 0) ^ b.charCodeAt(i);
  }

  return difference === 0;
}
