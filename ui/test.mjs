import { chromium } from "playwright";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { spawn } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
const dir = mkdtempSync(tmpdir() + "/scopegaurd-");
const listen = "127.0.0.1:18791";
const base = "http://" + listen;
const srv = spawn("../scopegaurd", [], {
  env: {
    ...process.env,
    LISTEN: listen,
    DATA_DIR: dir,
    APP_URL: base,
    ADMIN_PASSWORD: "",
  },
});
const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM || "/usr/bin/chromium",
  args: ["--no-sandbox"],
});
try {
  const p = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
  p.setDefaultTimeout(4000);
  const errors = [];
  p.on("pageerror", (e) => errors.push(e.message));
  p.on("console", (m) => {
    if (m.type() === "error") console.log(m.text());
  });
  await p.emulateMedia({ colorScheme: "light" });
  await p.goto(base + "/#inventory");
  await p
    .locator("[name=password]")
    .fill(readFileSync(dir + "/admin.password", "utf8"));
  await p.getByText("Sign in", { exact: true }).click();
  await p.getByText("Test & connect").waitFor();
  await p.evaluate(() => document.fonts.ready);
  assert.equal(
    await p.evaluate(
      () => getComputedStyle(document.documentElement).backgroundColor,
    ),
    "rgb(13, 17, 23)",
  );
  assert.equal(
    await p
      .locator(".connection")
      .evaluate((el) => getComputedStyle(el).backgroundColor),
    "rgb(21, 27, 35)",
  );
  for (const width of [1440, 390]) {
    await p.setViewportSize({ width, height: 1000 });
    await p.screenshot({ path: dir + "/" + width + ".png", fullPage: true });
    if (process.env.SHOTS)
      await p.screenshot({ path: "/tmp/sg" + width + ".png", fullPage: true });
    assert(await p.evaluate(() => document.body.scrollWidth <= innerWidth));
  }
  assert.equal(new URL(p.url()).hash, "#settings");
  // Inspect the outbound manifest locally without creating anything on GitHub.
  await p.route("https://github.com/**", (route) =>
    route.fulfill({ status: 204 }),
  );
  await p.getByText("Create app", { exact: true }).click();
  await p.getByPlaceholder("octocat-labs").fill("test-org");
  const posted = p.waitForRequest("https://github.com/**");
  await p.getByText("Continue to GitHub").click();
  const req = await posted;
  assert.match(
    req.url(),
    /organizations\/test-org\/settings\/apps\/new\?state=./,
  );
  const payload = JSON.parse(
    new URLSearchParams(req.postData()).get("manifest"),
  );
  assert.match(payload.name, /^ScopeGaurd-/);
  assert.equal(payload.url, base);
  assert.equal(Object.hasOwn(payload, "hook_attributes"), false);
  assert.equal(payload.redirect_url, base + "/callback");
  assert.equal(
    payload.default_permissions.organization_personal_access_tokens,
    "read",
  );
  assert(Object.values(payload.default_permissions).every((v) => v === "read"));
  await p.getByPlaceholder("e.g. 1234567").fill("123");
  await p.locator("input[type=file]").setInputFiles({
    name: "bad.pem",
    mimeType: "text/plain",
    buffer: Buffer.from("wrong"),
  });
  await p.getByText("Test & connect").click();
  await p.getByRole("alert").filter({ hasText: "RSA" }).waitFor();
  await p.route("**/api/state", (route) =>
    route.fulfill({
      json: {
        ID: "123",
        Slug: "test",
        Budget: {},
        Data: {
          Items: {
            a: {
              ID: "a",
              Kind: "Token",
              Account: "org",
              Name: "CI",
              Risk: "High",
              Score: 85,
              Note: {},
              Permissions: { contents: "write" },
            },
            b: {
              ID: "b",
              Kind: "Actions",
              Account: "org",
              Name: "org/repo",
              Risk: "Low",
              Score: 10,
              Note: {},
            },
          },
        },
      },
    }),
  );
  await p.setViewportSize({ width: 1366, height: 900 });
  await p.reload();
  await p.locator("nav").getByText("Apps & tokens").click();
  await p.getByText("CI", { exact: true }).click();
  await p.getByText("Governance").waitFor();
  await p.keyboard.press("Escape");
  for (const name of ["Overview", "GitHub Actions", "Drift feed", "Settings"]) {
    await p.locator("nav").getByText(name).click();
    await p.locator("h1").filter({ hasText: name }).first().waitFor();
  }
  assert.deepEqual(errors, []);
  console.log("Browser checks passed");
} finally {
  await browser.close();
  srv.kill();
  rmSync(dir, { recursive: true, force: true });
}
