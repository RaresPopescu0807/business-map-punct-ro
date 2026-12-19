import { defineConfig } from "@neon/config/v1";

// The companies Neon project "Business Map Companies": the search bar and the popup's details,
// which the web app calls through the Data API as the anonymous role of Neon Auth.
export default defineConfig({
  auth: true,
  dataApi: true,
  branch: () => ({}),
});
