import { defineConfig } from "@neon/config/v1";

// A consumer Neon project, one of three shards "Business Map ANAF": asks ANAF about the
// companies the pipeline queues there. The function runs only when started by hand
// (make anaf-ask SHARD=n), with the key ASK_ANAF_KEY.
export default defineConfig({
  functions: {
    askanaf: {
      name: "Ask ANAF",
      source: "./ask-anaf.ts",
      env: { ASK_ANAF_KEY: { value: process.env.ASK_ANAF_KEY, required: true } },
    },
  },
  triggers: {
    // The former 15-minute schedule, kept only to switch it off where it exists: a deploy
    // leaves alone a trigger neon.ts does not name.
    "ask-anaf": { type: "schedule", function: "askanaf", cron: "*/15 * * * *", enabled: false },
  },
  branch: () => ({}),
});
