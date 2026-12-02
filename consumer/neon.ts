import { defineConfig } from "@neon/config/v1";

// The consumer Neon project "Business Map ANAF": asks ANAF about the companies the pipeline queues.
export default defineConfig({
  functions: {
    askanaf: { name: "Ask ANAF", source: "./ask-anaf.ts" },
  },
  triggers: {
    // Every 15 minutes; a run works for up to 13 minutes, and the compute sleeps once the queue is empty.
    "ask-anaf": { type: "schedule", function: "askanaf", cron: "*/15 * * * *" },
  },
  branch: () => ({}),
});
