import { createClient } from '@supabase/supabase-js';
import type { Backend } from './backend';
import { postgrestBackend, rows } from './postgrest';

// The backend on Supabase: the database functions through its API, the snapshot in Storage.
export function createSupabaseBackend(): Backend {
  const supabaseUrl = import.meta.env.VITE_SUPABASE_URL || 'https://ngngkeazvgepusvjdawt.supabase.co';
  const supabaseAnonKey = import.meta.env.VITE_SUPABASE_ANON_KEY || '';
  const supabase = createClient(supabaseUrl, supabaseAnonKey);
  return postgrestBackend(
    {
      rpc: <T,>(fn: string, args?: object) => rows<T>(supabase.rpc(fn, args)),
      select: <T,>(table: string, columns: string, column: string, value: unknown) =>
        rows<T>(supabase.from(table).select(columns).eq(column, value)),
    },
    supabase.storage.from('snapshots').getPublicUrl('snapshot.json.gz').data.publicUrl,
  );
}
