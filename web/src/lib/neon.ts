import { createClient, defaultDeriveNeonUrls } from '@neon/neon-js';
import type { Backend } from './backend';
import { postgrestBackend, rows } from './postgrest';

// A token is replaced this long before it expires.
const TOKEN_REFRESH_MARGIN_MS = 60_000;

// anonymousTokens returns the Data API's token provider: an anonymous token from Neon Auth,
// fetched once and reused until shortly before it expires. The site has no sign-in, so this
// replaces the Neon client's session check before every request.
function anonymousTokens(authUrl: string): () => Promise<string> {
  let cached: Promise<{ token: string; expiresAt: number }> | null = null;

  async function fetchToken() {
    const response = await fetch(`${authUrl}/token/anonymous`);
    if (!response.ok) throw new Error(`Neon Auth anonymous token: HTTP ${response.status}`);
    const { token } = (await response.json()) as { token: string };
    const claims = JSON.parse(atob(token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/'))) as { exp: number };
    return { token, expiresAt: claims.exp * 1000 };
  }

  return async () => {
    const current = cached && (await cached.catch(() => null));
    if (current && current.expiresAt - TOKEN_REFRESH_MARGIN_MS > Date.now()) return current.token;
    cached = fetchToken();
    return (await cached).token;
  };
}

// The backend on Neon: the database functions through the Data API, as the anonymous role,
// and the snapshot in the public snapshots bucket declared in neon/neon.ts.
export function createNeonBackend(): Backend {
  // https://<endpoint>.<region>.aws.neon.tech/<database>; the Data API and Neon Auth URLs are
  // derived from it.
  const urls = defaultDeriveNeonUrls(import.meta.env.VITE_NEON_DATABASE_URL);
  // AWS_ENDPOINT_URL_S3 in neon/.env.
  const storageUrl = import.meta.env.VITE_NEON_STORAGE_URL;
  const neon = createClient({ dataApi: { url: urls.dataApi, getToken: anonymousTokens(urls.auth) } });
  return postgrestBackend(
    {
      rpc: <T,>(fn: string, args?: object) => rows<T>(neon.rpc(fn, args)),
      select: <T,>(table: string, columns: string, column: string, value: unknown) =>
        rows<T>(neon.from(table).select(columns).eq(column, value)),
    },
    `${storageUrl}/snapshots/snapshot.json.gz`,
  );
}
