// Run with Node's test runner and Playwright on the module path; see README.md.
// A compaction longer than every model its group's compacting rules name
// (#8080, mikehasa: a 2.58M compaction, the rule's Gemini 1.048M) matches
// those rules, and their models are passed over for room: the request
// goes on in the group's order. The trace has the rule's hit with no model
// (compact, small, no use), and the Routing page said "No rule matches
// turn N", which reads as the rule skipped. It says the compaction, its
// size and the models passed over. A compacting rule's model that had
// room but nobody ready (use, unready) is still told as that, and a group
// in the group says the same of its own rules (nestedWhy). In every
// language, in both engines.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
// a scenario: the group as /api/groups has it, and the route in the trace
const groupOf = (opus, rules) => ({
  models: [
    { id: "a/opus", name: "opus", providerName: "A", icon: "generic", context: opus, ready: true },
    { id: "b/flash", name: "flash", providerName: "B", icon: "generic", context: 1048000, ready: true },
  ],
  groups: [{ id: "main", name: "Main", members: ["b/flash", "a/opus"], routing: "order", ready: true,
    memberInfo: [{ id: "b/flash", ready: true, context: 1048000 }, { id: "a/opus", ready: true, context: opus }], rules }],
  pools: [],
});
const now = Date.now();
const routeOf = (id, tokens, rule, more) => ({
  id, seq: id, time: new Date(now - 2000).toISOString(), agent: "claude", kind: "compact", model: "main", provider: "a", done: true, status: 400, ms: 900, tokens,
  group: { id: "main", name: "Main", members: ["b/flash", "a/opus"] },
  order: [{ id: "a", provider: "a", name: "A", kind: "key", model: "opus", known: true }],
  tries: [{ id: "a", model: "opus", start: new Date(now - 2000).toISOString(), done: true, ms: 800, status: 400 }],
  rule, ...more,
});
// as ruleFor (rules.go) leaves it when no matching rule's model takes the
// compaction: no n, no use, the passed over in small
// (TestRuleCompactEveryModelTooSmall); two compacting rules naming one
// model name it twice there, and it is said once
const small = { groups: groupOf(1000000, [{ use: "b/flash", compact: true }, { use: "b/flash", compact: true }]),
  route: routeOf(7, 2580000, { n: 0, turn: 3, tokens: 2580000, compact: true, small: ["b/flash", "b/flash"] }) };
// the rule's second model had room (2M for 1.2M) but nobody to take it
// (rules.go's Unready)
const unready = { groups: groupOf(2000000, [{ use: "b/flash", more: ["a/opus"], compact: true }]),
  route: routeOf(8, 1200000, { n: 1, use: "a/opus", unready: true, when: ["compacting"], turn: 3, tokens: 1200000, compact: true, small: ["b/flash"] }) };
// the same in a group in the group (rules.go's NestedRule): this group's
// rules don't compact, the inner one's models are all too small
const nested = { groups: groupOf(1000000, []),
  route: routeOf(9, 2580000, { n: 0, turn: 3, tokens: 2580000 }, {
    group: { id: "main", name: "Main", members: ["b/flash", "a/opus"], subs: [{ id: "inner", name: "Inner" }] },
    nested: [{ group: "inner", name: "Inner", rule: { n: 0, turn: 3, tokens: 2580000, compact: true, small: ["b/flash", "b/flash"] } }] }) };

const words = {
  en: { inner: "In Inner, the agent is compacting the conversation (about 2.6M tokens), but no rule that matches it names a model with room for it, so Inner's order stands. Passed over, as the conversation is longer than they take: b/flash.", innerNone: "In Inner, no rule matches.", held: ["Rule 1 matches, but ", " has no account or key that can take this request, so the group's order stands."], said: "The agent is compacting the conversation (about 2.6M tokens), but no rule that matches it names a model with room for it, so the group's order stands. Passed over, as the conversation is longer than they take: b/flash.", none: "No rule matches turn 3" },
  zh: { inner: "在 Inner 中，Agent 正在压缩上下文（约 2.6M tokens），但命中的规则里没有上下文够大的模型，按 Inner 原本的顺序路由。 对话比它们的上下文长，已跳过：b/flash。", innerNone: "在 Inner 中没有命中规则。", held: ["规则 1 命中，但 ", " 没有能接这次请求的账号或 Key，按组原本的顺序路由。"], said: "Agent 正在压缩上下文（约 2.6M tokens），但命中的规则里没有上下文够大的模型，按组原本的顺序路由。 对话比它们的上下文长，已跳过：b/flash。", none: "第 3 轮没有命中规则" },
  "zh-TW": { inner: "在 Inner 中，Agent 正在壓縮上下文（約 2.6M tokens），但命中的規則裡沒有上下文夠大的模型，按 Inner 原本的順序路由。 對話比它們的上下文長，已跳過：b/flash。", innerNone: "在 Inner 中沒有命中規則。", held: ["規則 1 命中，但 ", " 沒有能接這次請求的帳號或 Key，按組原本的順序路由。"], said: "Agent 正在壓縮上下文（約 2.6M tokens），但命中的規則裡沒有上下文夠大的模型，按組原本的順序路由。 對話比它們的上下文長，已跳過：b/flash。", none: "第 3 輪沒有命中規則" },
  ja: { inner: "Inner では、エージェントが会話をコンパクト化しています（約 2.6M トークン）が、一致したルールにはこれを収められるモデルがないため、Inner の順番のままです。 会話がコンテキストより長いためスキップしました：b/flash。", innerNone: "Inner では、一致するルールはありません。", held: ["ルール 1 に一致しましたが、", " にはこのリクエストを受けられるアカウントやキーがないため、グループの順番のままです。"], said: "エージェントが会話をコンパクト化しています（約 2.6M トークン）が、一致したルールにはこれを収められるモデルがないため、グループの順番のままです。 会話がコンテキストより長いためスキップしました：b/flash。", none: "ターン 3 に一致するルールはありません" },
  de: { inner: "In Inner kompaktiert der Agent die Unterhaltung (etwa 2.6M Token), aber keine zutreffende Regel nennt ein Modell mit genug Platz dafür, daher bleibt die Reihenfolge von Inner bestehen. Übergangen, da die Unterhaltung länger ist, als sie fassen: b/flash.", innerNone: "In Inner trifft keine Regel zu.", held: ["Regel 1 trifft zu, aber ", " hat kein Konto und keinen Schlüssel, der diese Anfrage annehmen kann, daher bleibt die Reihenfolge der Gruppe bestehen."], said: "Der Agent kompaktiert die Unterhaltung (etwa 2.6M Token), aber keine zutreffende Regel nennt ein Modell mit genug Platz dafür, daher bleibt die Reihenfolge der Gruppe bestehen. Übergangen, da die Unterhaltung länger ist, als sie fassen: b/flash.", none: "Keine Regel trifft auf Runde 3 zu" },
};

function serve(lang, { groups, route: shown }) {
  const state = { agents: [{ id: "claude", name: "Claude Code", path: "/test/claude", fields: [] }], profiles: [], settings: { lang, theme: "light" } };
  let first = true;
  return async (r) => {
    const url = new URL(r.request().url());
    const json = (data) => r.fulfill({ json: data });
    if (url.pathname === "/boot.js") return r.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return r.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json(state);
    if (url.pathname === "/api/gateway/trace") {
      if (url.searchParams.get("wait")) return new Promise(() => {}); // nothing more comes
      const routes = first ? [shown] : [];
      first = false;
      return json({ mine: true, now: new Date().toISOString(), seq: shown.seq, totals: { requests: 1, rerouted: 0, errors: 1 }, routes });
    }
    if (url.pathname === "/api/gateway/history") return json({ cut: false, days: [], routes: [] });
    if (url.pathname === "/api/groups") return json(groups);
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true, url: "http://127.0.0.1:3999" } });
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    await r.fulfill({ body: await fs.readFile(file), contentType });
  };
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(`${engine}: a compaction longer than every compacting rule's model`, async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    for (const lang of Object.keys(words)) {
      const w = words[lang];
      const open = async (shown) => {
        const page = await (await browser.newContext({ viewport: { width: 1100, height: 1400 }, reducedMotion: "reduce" })).newPage();
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [];
        page.on("pageerror", (e) => errors.push(e.message));
        await page.route("**/*", serve(lang, shown));
        await page.goto("http://magpie.test/?view=routing");
        return { page, errors };
      };
      await t.test(lang, async () => {
        const { page, errors } = await open(small);
        // the route's story is out: in its new words, or in the old ones
        await page.waitForFunction((w) => { const s = document.documentElement.innerText; return s.includes(w.none) || s.includes(w.said.slice(0, 12)); }, w, { timeout: 15000 });
        const said = await page.evaluate(() => document.documentElement.innerText);
        const near = (s) => { const i = s.indexOf(w.none); return i < 0 ? "" : s.slice(i, i + 80); };
        assert(!said.includes(w.none), `told as no rule matching: ${near(said)}`);
        assert(said.includes(w.said), `the compaction, its size and the models passed over are said`);
        assert.deepEqual(errors, []);
        await page.close();
      });
      await t.test(`${lang}: in a group in the group`, async () => {
        const { page, errors } = await open(nested);
        await page.waitForFunction((w) => { const s = document.documentElement.innerText; return s.includes(w.innerNone) || s.includes(w.inner.slice(0, 20)); }, w, { timeout: 15000 });
        const said = await page.evaluate(() => document.documentElement.innerText);
        assert(!said.includes(w.innerNone), `told as no rule matching there: ${w.innerNone}`);
        assert(said.includes(w.inner), "the compaction there, its size and the models passed over are said once");
        assert.deepEqual(errors, []);
        await page.close();
      });
      await t.test(`${lang}: the rule's model unready`, async () => {
        const { page, errors } = await open(unready);
        // the new sentence past its size: this route is 1.2M tokens
        const room = w.said.split("2.6M")[1].slice(0, 40);
        await page.waitForFunction(([a, b]) => { const s = document.documentElement.innerText; return s.includes(a) || s.includes(b); }, [w.held[0], room], { timeout: 15000 });
        const said = await page.evaluate(() => document.documentElement.innerText);
        const near = (s) => { const i = s.indexOf(room); return i < 0 ? "" : s.slice(Math.max(0, i - 60), i + 60); };
        assert(!said.includes(room), `told as no model with room: ${near(said)}`);
        assert(said.includes(w.held[0]) && said.includes(w.held[1]), "told as the rule's model with nobody to take it");
        assert.deepEqual(errors, []);
        await page.close();
      });
    }
  });
}
