// Run with Node's test runner and Playwright on the module path; see README.md.
// A routing group's member that is a video model was struck through in the
// editor and the picker didn't offer it (#8422): the editor's index knew the
// providers' image models, not their video ones.
// - The member's row is not struck and says it is a video model; it offers
//   no reasoning, as a video model takes none.
// - The picker offers the video model, said as one, and a click adds it.
// In English and Chinese, Chromium and WebKit. Not one <select>.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const models = [{ id: "a/one", name: "one", providerName: "A", icon: "generic" }];
const videomakers = [{ id: "a/veo-3", name: "veo-3", providerName: "A", icon: "generic" }];

const words = {
  en: { edit: "Edit", save: "Save", add: "Add another model", video: "Video model" },
  zh: { edit: "编辑", save: "保存", add: "再添加一个模型", video: "视频模型" },
};

function serve(lang, posts) {
  const groups = () => ({
    models, videomakers, pools: [],
    groups: [{ id: "g", name: "G", members: ["a/veo-3"], off: [], routing: "order", ready: true, memberInfo: [{ id: "a/veo-3", ready: true }] }],
  });
  const state = { agents: [{ id: "codex", name: "Codex", path: "/test/codex", fields: [] }], profiles: [], settings: { lang, theme: "light" } };
  return async (r) => {
    const url = new URL(r.request().url());
    const json = (data) => r.fulfill({ json: data });
    if (url.pathname === "/boot.js") return r.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return r.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json(state);
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/gateway/trace") {
      if (url.searchParams.get("wait")) return new Promise(() => {}); // nothing more comes
      return json({ mine: true, now: new Date().toISOString(), seq: 1, totals: { requests: 0, rerouted: 0, errors: 0 }, routes: [] });
    }
    if (url.pathname === "/api/gateway/history") return json({ cut: false, days: [], routes: [] });
    if (url.pathname === "/api/groups") return json(groups());
    if (url.pathname.startsWith("/api/groups/")) {
      posts.push({ path: url.pathname, body: JSON.parse(r.request().postData() || "{}") });
      return json(groups());
    }
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true, url: "http://127.0.0.1:3999" } });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await r.fulfill({ body: await fs.readFile(file), contentType });
  };
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const lang of ["en", "zh"]) {
    const w = words[lang];
    test(`${engine} ${lang}: a group's member that is a video model is not struck`, async (t) => {
      const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
      const page = await (await browser.newContext({ viewport: { width: 1100, height: 1400 }, reducedMotion: "reduce" })).newPage();
      t.after(() => browser.close());
      page.setDefaultTimeout(5000);
      page.setDefaultNavigationTimeout(60000);
      const errors = [], posts = [];
      page.on("pageerror", (e) => errors.push(e.message));
      await page.route("**/*", serve(lang, posts));
      await page.goto("http://magpie.test/?view=groups");
      const card = page.locator('.rt-group[data-id="g"]');
      await card.waitFor();
      await card.locator("button", { hasText: w.edit }).click();
      const ed = page.locator(".rt-gedit");
      const rows = ed.locator(".fbl").first().locator(".fbrow");
      assert.equal(await rows.count(), 1);
      const row = rows.nth(0);
      const struck = await row.locator(".n").evaluate((n) => getComputedStyle(n).textDecorationLine);
      assert(!/line-through/.test(struck), `the video model is struck through: ${struck}`);
      assert((await row.locator("small").first().textContent()).includes(w.video), "its row doesn't say it is a video model");
      assert.equal(await row.locator(".rt-fixed").count(), 0, "a video model offered a reasoning level");

      await ed.locator("button.rt-gadd", { hasText: w.add }).click();
      const pop = page.locator("#pop");
      const opt = (name) => pop.locator("li", { has: page.locator(".v", { hasText: new RegExp(`^${name}$`) }) }).first();
      await opt("veo-3").waitFor();
      assert((await opt("veo-3").locator(".n").textContent()).includes(`A · ${w.video}`), "the picker doesn't say it is a video model");
      assert.equal(await page.locator("select").count(), 0, "a native select");
      assert.deepEqual(errors, []);
    });
  }
}
