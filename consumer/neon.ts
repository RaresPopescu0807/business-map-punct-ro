import { defineConfig } from "@neon/config/v1";

// A consumer Neon project, one of three shards "Business Map ANAF n": asks ANAF about the
// companies the pipeline queues there.
export default defineConfig({
  functions: {
    askanaf: {
      name: "Ask ANAF",
      source: "./ask-anaf.ts",
      env: { ASK_ANAF_KEY: { value: process.env.ASK_ANAF_KEY, required: true } },
    },
  },
  triggers: {
    // Every 15 minutes; a run works for up to 13 minutes, and stops at once when the queue is empty.
    "ask-anaf": { type: "schedule", function: "askanaf", cron: "*/15 * * * *", enabled: true },
  },
  branch: () => ({}),
});
