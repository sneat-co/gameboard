// @ts-check
import { defineConfig } from "astro/config";
import sitemap from "@astrojs/sitemap";

// https://astro.build/config
export default defineConfig({
  // Custom domain: no repo-name base path needed.
  site: "https://gameboard.live",
  output: "static",
  outDir: "./dist",
  // `features.html` is served at `/features` (200). `/features/` 307s there,
  // which matches the self-canonical URLs in BaseLayout.
  trailingSlash: "never",
  build: {
    format: "file",
  },
  integrations: [
    sitemap({
      filter: (page) => {
        const path = new URL(page).pathname;
        return path !== "/404" && path !== "/404/";
      },
      serialize(item) {
        const path = new URL(item.url).pathname.replace(/\/$/, "") || "/";
        if (path === "/" || path === "/basketball-scoreboard") {
          item.lastmod = "2026-12-21";
        }
        if (path === "/online-scoreboard") {
          item.lastmod = "2027-01-01";
        }
        return item;
      },
    }),
  ],
  vite: {
    server: { fs: { allow: [".."] } },
  },
});
