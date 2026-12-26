import { defineConfig } from "@playwright/test";
const url = (port: number) => "http://127.0.0.1:" + port;
export default defineConfig({
  testDir: "tests",
  workers: 1,
  use: { launchOptions: { executablePath: process.env.CHROMIUM_PATH } },
  projects: [
    {
      name: "integrated",
      testMatch: /integrated\.spec\.ts/,
      use: { baseURL: url(4191) },
    },
    {
      name: "atlas",
      testMatch: /atlas\.spec\.ts/,
      use: { baseURL: url(4189) },
    },
    {
      name: "phase1.1",
      testIgnore: /(atlas|integrated)\.spec\.ts/,
      use: { baseURL: url(4190) },
    },
  ],
  webServer: [4189, 4190, 4191].map((port) => ({
    command:
      "npx vite preview --host 127.0.0.1 --strictPort --port " +
      port +
      (port === 4190
        ? " --outDir dist/legacy"
        : port === 4189
          ? " --outDir dist/atlas"
          : ""),
    url: url(port),
  })),
});
