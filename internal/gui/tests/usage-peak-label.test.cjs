// Run with Node's test runner and Playwright on the module path; see README.md.
// #6517: the number at the top right of the Usage page's charts is the
// bars' scale, the busiest bucket, and read as a total when bare (as
// jasonchia58 read the Library's RTK chart). It says which bucket: the
// Overview's busiest hour, day or week after its bucket, the Sessions
// chart's busiest day, or week past a year, on a draw for a new metric
// too; a metric with nothing counted (no cost) shows none, not its floor.
// Every language, at 420px, the label inside the chart. The API is faked
// here.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const iso = (d) => [d.getFullYear(), d.getMonth() + 1, d.getDate()].map((n) => String(n).padStart(2, "0")).join("-");
const back = (i) => { const d = new Date(); d.setDate(d.getDate() - i); return iso(d); };
const use = (n) => n ? [{ agent: "claude", cwd: "/work/alpha", model: "claude-opus-4", input: n, output: n / 10, cache_read: 0, cache_write: 0, cost: 0, priced: true }] : [];

function serve(lang, st) {
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/usage/quotas") return json([]);
    if (url.pathname === "/api/usage") {
      return json({ calls: 900, errors: 0, input: 1e9, output: 5e8, cache_read: 0, cache_write: 0, reasoning: 0, unpriced: 0, cost: 1, bucket: st.bucket,
        series: [{ label: "9", calls: 600, input: 6e7, output: 2e7, cost: 0.5 }, { label: "10", calls: 300, input: 9.4e8, output: 4.8e8, cost: 0.5 }], agents: [], models: [] });
    }
    if (url.pathname === "/api/sessions/progress") return json({ indexing: false });
    if (url.pathname === "/api/sessions") return json({ sessions: [], dirs: ["/test/sessions"] });
    // 30 days, 2M in and 200K out each and no cost, or 400 with one busy
    // day a week (bars by the week past a year)
    const n = st.sess === "year" ? 400 : 30;
    const days = Array.from({ length: n }, (_, i) => ({ date: back(n - 1 - i), active: [],
      usage: use(st.sess === "year" ? (i % 7 ? 0 : 3e6) : 2e6) }));
    if (url.pathname === "/api/sessions/stats") return json({ from: days[0].date, to: days.at(-1).date, days, agents: { claude: "Claude Code" } });
    if (url.pathname === "/api/sessions/overview") return json({ count: 3, median: 1000, p90: 2000, days: days.map(() => 1), messages: days.map(() => 10), output: days.map(() => 0), top: { tokens: [], cost: [], active: [] } });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    const body = await fs.readFile(file).catch(() => null);
    await (body ? route.fulfill({ body, contentType }) : route.fulfill({ status: 404, body: "" }));
  };
}

const words = {
  en: { hour: "busiest hour", day: "busiest day", week: "busiest week" },
  zh: { hour: "单小时最高", day: "单日最高", week: "单周最高" },
  "zh-TW": { hour: "單小時最高", day: "單日最高", week: "單週最高" },
  ja: { hour: "1時間の最大", day: "1日の最大", week: "1週の最大" },
  de: { hour: "Stärkste Stunde", day: "Stärkster Tag", week: "Stärkste Woche" },
};
// the label then a count, inside its chart
async function peakOf(p, chart) {
  const sel = chart + " .peak";
  await p.locator(sel).waitFor({ state: "attached" });
  return p.locator(sel).evaluate((e) => {
    const b = e.getBoundingClientRect(), c = e.closest(".chart").getBoundingClientRect();
    return { text: e.textContent.trim(), inside: !e.textContent.trim() || (b.left >= c.left - 0.5 && b.right <= c.right + 0.5) };
  });
}
const says = (got, label, what) => {
  assert.match(got.text, new RegExp(`^${label} \\d`), what);
  assert(got.inside, `${what}: "${got.text}" runs out of its chart`);
};

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const lang of (process.env.LANGS || "en,zh,zh-TW,ja,de").split(",")) {
    test(`${engine} ${lang}: the charts' top number names its bucket`, async (t) => {
      const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
      t.after(() => browser.close());
      const page = await (await browser.newContext({ viewport: { width: 420, height: 800 }, reducedMotion: "reduce" })).newPage();
      page.setDefaultTimeout(8000);
      page.setDefaultNavigationTimeout(60000);
      const errors = [], st = { bucket: "hour", sess: "month" }, w = words[lang];
      page.on("pageerror", (e) => errors.push(e.message));
      await page.route("**/*", serve(lang, st));
      const open = async (tab) => {
        await page.addInitScript((k) => { localStorage.setItem("magpie.usageTab", k); localStorage.setItem("magpie.sessRange", "all"); localStorage.setItem("magpie.sessMetric", "tokens"); }, tab);
        await page.goto("http://magpie.test/?view=usage");
      };

      await t.test("the Overview: the busiest hour, day or week", async () => {
        for (const bucket of ["hour", "day", "week"]) {
          st.bucket = bucket;
          await open("usage");
          await page.locator("#chart .bar").first().waitFor();
          says(await peakOf(page, "#chart"), w[bucket], bucket);
        }
      });

      await t.test("the Sessions chart: the busiest day, for a metric picked too", async () => {
        st.sess = "month";
        await open("sessions");
        await page.waitForFunction(() => document.querySelectorAll("#sessChart .bars > .bar").length === 30);
        says(await peakOf(page, "#sessChart"), w.day, "tokens");
        await page.locator("#sessChart .segs .opt").nth(2).click(); // Messages
        await page.waitForFunction(() => document.querySelector("#sessChart .bars > .bar i.in") === null);
        const got = await peakOf(page, "#sessChart");
        assert.equal(got.text, `${w.day} 10`, "messages");
        // nothing in the range cost anything: no number, not a made-up floor
        await page.locator("#sessChart .segs .opt").nth(4).click(); // Cost
        await page.waitForFunction(() => [...document.querySelectorAll("#sessChart .segs .opt")].findIndex((e) => e.classList.contains("on")) === 4);
        assert.equal((await peakOf(page, "#sessChart")).text, "", "cost");
      });

      await t.test("past a year, the busiest week", async () => {
        st.sess = "year";
        await open("sessions");
        await page.waitForFunction(() => document.querySelectorAll("#sessChart .bars > .bar").length > 50);
        says(await peakOf(page, "#sessChart"), w.week, "weeks");
      });

      assert.deepEqual(errors, []);
    });
  }
}
