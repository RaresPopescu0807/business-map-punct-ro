// Asks ANAF's taxpayer service about the queued CUIs (anaf.queue, filled by `pipeline anaf`),
// 100 a request and 1.1 s apart since ANAF allows one a second, and keeps the answers in
// anaf.taxpayers. Run every hour by the ask-anaf schedule in neon.ts, the shards 15 minutes
// apart, or by hand (make anaf-ask SHARD=n); each run works for up to 13 minutes. A failed
// batch is asked again 5 minutes later, at most five times (see the migrations).
import pg from "pg";

const pool = new pg.Pool({ connectionString: process.env.DATABASE_URL, max: 2 });

const workFor = 13 * 60_000; // a function must answer within 15 minutes
const requestGap = 1_100;

export default async function askAnaf(request: Request): Promise<Response> {
  // The function's URL is public: only Neon's trigger (Neon strips this header from any other
  // caller) or a caller with the key set in neon.ts may start a run.
  const byTrigger = request.headers.get("x-neon-trigger-invocation-id");
  const byKey = process.env.ASK_ANAF_KEY && request.headers.get("authorization") === `Bearer ${process.env.ASK_ANAF_KEY}`;
  if (!byTrigger && !byKey) {
    return Response.json({ error: "unauthorized" }, { status: 401 });
  }
  const { rows } = await pool.query("select anaf.take_turn($1) as taken", [Math.ceil(workFor / 1000) + 60]);
  if (!rows[0].taken) {
    console.log("ask-anaf: another run is asking ANAF");
    return Response.json({ busy: true });
  }
  try {
    const result = await askUntil(Date.now() + workFor);
    console.log(`ask-anaf: ${result.answers} answers about ${result.cuis} CUIs${result.failure ? `, stopped: ${result.failure}` : ""}`);
    return Response.json(result);
  } finally {
    await pool.query("select anaf.give_turn()");
  }
}

async function askUntil(deadline: number) {
  const result = { answers: 0, cuis: 0, failure: "" };
  while (Date.now() < deadline) {
    const { rows } = await pool.query("select anaf.next_batch() as cuis");
    const cuis: string[] | null = rows[0].cuis;
    if (!cuis) break;

    const started = Date.now();
    result.failure = await ask(cuis);
    if (result.failure) break;
    result.answers++;
    result.cuis += cuis.length;
    await sleep(started + requestGap - Date.now());
  }
  return result;
}

// Asks ANAF about cuis and keeps its answer; returns why it failed, or "" when it did not.
async function ask(cuis: string[]): Promise<string> {
  const today = new Intl.DateTimeFormat("sv-SE", { timeZone: "Europe/Bucharest" }).format(new Date());
  let status = 0;
  let text = "";
  try {
    const response = await fetch("https://webservicesp.anaf.ro/api/PlatitorTvaRest/v9/tva", {
      method: "POST",
      headers: { "Content-Type": "application/json", "User-Agent": "taxpayer-status-client/1.0" },
      body: JSON.stringify(cuis.map((cui) => ({ cui: Number(cui), data: today }))),
      signal: AbortSignal.timeout(30_000),
    });
    status = response.status;
    text = await response.text();
    // ANAF answers 404 when it knows none of the CUIs, and sometimes an HTML page from its firewall.
    if (status === 200 || status === 404) {
      const answer = JSON.parse(text);
      const { rows } = await pool.query("select anaf.save_answer($1, $2) as saved", [cuis, answer]);
      if (rows[0].saved) return "";
    }
  } catch (error) {
    return `ANAF: ${error}`;
  }
  return `ANAF answered HTTP ${status}: ${text.slice(0, 200)}`;
}

function sleep(ms: number) {
  return new Promise((resolve) => setTimeout(resolve, Math.max(0, ms)));
}
