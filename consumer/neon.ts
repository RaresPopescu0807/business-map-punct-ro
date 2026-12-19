import { defineConfig } from "@neon/config/v1";

// A consumer Neon project, one of three shards "Business Map ANAF n": asks ANAF about the
// companies the pipeline queues there. ANAF_SHARD (1 to 3, set by the Production workflow)
// staggers the shards' hourly runs, at :00, :15 and :30, so only one asks ANAF at a time.
const shard = Number(process.env.ANAF_SHARD);
if (![1, 2, 3].includes(shard)) {
  throw new Error("set ANAF_SHARD to 1, 2 or 3");
}

export default defineConfig({
  functions: {
    askanaf: {
      name: "Ask ANAF",
      source: "./ask-anaf.ts",
      env: { ASK_ANAF_KEY: { value: process.env.ASK_ANAF_KEY, required: true } },
    },
  },
  triggers: {
    // A run works for up to 13 minutes, and stops at once when the queue is empty.
    "ask-anaf": { type: "schedule", function: "askanaf", cron: `${(shard - 1) * 15} * * * *`, enabled: true },
  },
  branch: () => ({}),
});
