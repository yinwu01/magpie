// Run with Node's test runner and Playwright on the module path; see README.md.
// A label's words keep their tops and feet (CattenLinger on X, KDE:
// 「用戶介面的文字標籤都向上漂移」). There the words sat high in their lines,
// and every label cut short with … lost its top strokes: overflow: hidden
// clips up and down, and its line-height left the glyphs no room. The
// labels now clip only at their sides (--line-clip, app.css).
//
// fixtures/line-mid.otf is Noto Sans CJK TC's Latin (SIL OFL 1.1) with its
// ascent and descent made equal, which puts the baseline at the line's
// middle as the screenshot has it; CJK words fall back to the system's
// glyphs on the same baseline. Each page and Settings tab, both navigation
// layouts, at 100% and 110%, every language, Chromium and WebKit: no line
// of words loses more than ALLOWED of its ink to a box around it
// (ink-clip.cjs). A box cut to N lines with line-clamp clips up and down to
// hide line N+1, so it keeps room above line 1 inside its clip instead
// (#9891): each such rule, drawn with long words, keeps line 1's ink and
// still ends its clip at line N+1. The last tests read the style sheets.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");
const { inkClips, clampClips } = require("./ink-clip.cjs");
const { server, visitPages } = require("./app-pages.cjs");

const ALLOWED = 0.5; // CSS px
const FONT = fs.readFileSync(path.join(__dirname, "fixtures", "line-mid.otf"));
const LANGS = process.env.LANGS ? process.env.LANGS.split(",") : ["en", "zh", "zh-TW", "ja", "de"];
// every rule that cuts words at N lines, in the markup it is written for
const CLAMPED = {
  ".pm-sum": '<p class="pm-sum">W</p>',
  ".pm-hsum": '<p class="pm-hsum">W</p>',
  ".mk-desc": '<p class="mk-desc">W</p>',
  ".lib-skill .sub": '<div class="row lib-skill"><div class="sub">W</div></div>',
  ".lib-pick .sub": '<div class="lib-pick"><div class="sub">W</div></div>',
  ".lib-memstats .ms-read .ms-about": '<div class="lib-memstats"><div class="ms-read"><span class="ms-about">W</span></div></div>',
  ".lib-mems .lib-mem > .who .name": '<div class="lib-mems"><div class="lib-mem"><div class="who"><span class="name">W</span></div></div></div>',
  ".lib-rule .lib-ruledesc": '<div class="lib-rule"><div class="lib-ruledesc">W</div></div>',
  ".rt-gal-card .hd b": '<div class="rt-gal-card"><div class="hd"><b>W</b></div></div>',
  ".rt-gal-card .about": '<div class="rt-gal-card"><div class="about">W</div></div>',
  ".rt-gal-card .mem": '<div class="rt-gal-card"><div class="mem">W</div></div>',
  ".sess-steps > .cx-part.brief:not(.full) .cx-t": '<div class="sess-steps"><div class="cx-part brief"><div class="cx-t">W</div></div></div>',
  ".pq-sub.err": '<span class="pq-sub err">W</span>',
  ".pq-sub.err.pq-line > .pq-say": '<span class="pq-sub err pq-line"><span class="pq-say">W</span></span>',
};
const WORDS = [
  "Reads the repository and writes a short summary of what changed, then asks before it pushes anything to the remote branch",
  "讀取儲存庫並寫下變更摘要，推送任何內容到遠端分支之前都會先詢問你，確認無誤後再繼續處理下一個步驟與檔案",
];

async function open(browser, lang, nav, scale) {
  const ctx = await browser.newContext({ viewport: { width: 1180, height: 900 }, deviceScaleFactor: scale, reducedMotion: "reduce" });
  const page = await ctx.newPage();
  page.setDefaultTimeout(8000);
  page.setDefaultNavigationTimeout(60000);
  const srv = server(lang);
  await page.route("**/*", (route) => new URL(route.request().url()).pathname === "/line-mid.otf"
    ? route.fulfill({ body: FONT, contentType: "font/otf" }) : srv(route));
  await page.addInitScript((nav) => {
    localStorage.setItem("magpie.navLayout", nav);
    document.addEventListener("DOMContentLoaded", () => {
      const s = document.createElement("style");
      s.textContent = '@font-face { font-family: "Line Mid"; src: url(/line-mid.otf); } :root { --font: "Line Mid" !important; }';
      document.head.append(s);
    });
  }, nav);
  return { ctx, page };
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": every label keeps its glyphs whole", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    // the font does what the test is about: words in a box that clips up
    // and down lose their tops, as they did on KDE
    await t.test("the font puts the baseline at the line's middle", async () => {
      const { ctx, page } = await open(browser, "en", "top", 1);
      try {
        await page.goto("http://magpie.test/");
        await page.locator("#nav").first().waitFor();
        await page.evaluate(() => document.fonts.load('13px "Line Mid"'));
        const lost = await page.evaluate(`(() => {
          const b = document.createElement("span");
          b.style.cssText = "display: inline-block; overflow: hidden; line-height: 1.2; font-size: 13px; position: fixed; top: 100px; left: 10px";
          b.textContent = "Library";
          document.body.append(b);
          const r = (${inkClips.toString()})(document.body).find((x) => x.words === "Library" && x.by === "span");
          b.remove();
          return r ? r.lost : null;
        })()`);
        assert.ok(lost > 1, `a 1.2 line in the test font loses ${lost}px of its ink, not more than 1px`);
      } finally { await ctx.close(); }
    });
    // the boxes cut to N lines: line 1 keeps its tops inside the clip,
    // and the clip still ends where line N+1 starts
    await t.test("a box cut to N lines keeps line 1's ink and hides line N+1", async () => {
      const { ctx, page } = await open(browser, "en", "side", 1.1);
      try {
        await visitPages(page, async () => {}); // each page's style sheet
        await page.evaluate(({ boxes, words }) => {
          const g = document.createElement("div");
          g.id = "clamped";
          g.style.cssText = "position: fixed; inset: 0; z-index: 99999; background: #fff; display: grid; grid-template-columns: repeat(5, 170px); align-items: start; gap: 24px; padding: 20px";
          g.innerHTML = words.map((w) => boxes.map((b) => b.replace(">W<", ">" + w + "<")).join("")).join("");
          document.body.append(g);
        }, { boxes: Object.values(CLAMPED), words: WORDS });
        await page.evaluate(() => document.fonts.ready);
        const got = await page.evaluate(`(${clampClips.toString()})(document.getElementById("clamped"))`);
        assert.equal(got.length, Object.keys(CLAMPED).length * WORDS.length, "a box was not drawn cut to N lines");
        // a step's brief box (.cx-t) keeps its 7px padding under line N,
        // where the top of line N+1 shows in any font; not this cut
        const bad = got.filter((b) => !(b.top <= ALLOWED && b.past != null && (b.past <= ALLOWED || b.where === "div.cx-t")))
          .map((b) => `${b.where} (overflow-y ${b.clip}): line 1 loses ${b.top.toFixed(2)}px, the clip runs ${b.past == null ? "?" : b.past.toFixed(2)}px into line N+1's box`);
        assert.deepEqual(bad, [], `${bad.length} boxes cut to N lines lose line 1's tops or show line N+1`);
      } finally { await ctx.close(); }
    });
    for (const lang of LANGS) {
      await t.test(lang, async () => {
        const bad = new Map();
        let count = 0;
        for (const nav of ["top", "side"]) {
          for (const scale of [1, 1.1]) {
            const { ctx, page } = await open(browser, lang, nav, scale);
            try {
              const errors = [];
              page.on("pageerror", (e) => errors.push(e.message));
              const look = async (view) => {
                await page.evaluate(() => document.fonts.ready);
                for (const l of await page.evaluate(`(${inkClips.toString()})(document.body)`)) {
                  count++;
                  if (process.env.INK_LOG) console.log(engine, lang, nav, scale, view, l.lost.toFixed(2), l.where, "by", l.by, JSON.stringify(l.words));
                  if (l.lost > ALLOWED) bad.set(`${view}: ${l.where} ${JSON.stringify(l.words)}`, `${nav} ${scale}x: cut by ${l.by}, ${l.lost.toFixed(2)}px lost`);
                }
              };
              await visitPages(page, async (view) => {
                await look(view);
                if (view !== "settings") return;
                const tabs = page.locator(":is(#setTabs [role=tab], .nav-sub > button):visible");
                const n = await tabs.count();
                assert.ok(n >= 5, `only ${n} Settings tabs (${nav})`);
                for (let i = 1; i < n; i++) {
                  await tabs.nth(i).click();
                  await page.mouse.move(0, 0);
                  await page.waitForTimeout(50);
                  await look("settings " + i);
                }
              });
              assert.deepEqual(errors, []);
            } finally { await ctx.close(); }
          }
        }
        assert.ok(count >= 400, `only ${count} lines of words were measured`);
        assert.deepEqual([...bad].map(([k, v]) => `${k}: ${v}`), [], `${bad.size} lines of words lose more than ${ALLOWED}px of their glyphs`);
      });
    }
  });
}

// and in every rule: one that cuts a line of words short (text-overflow:
// ellipsis, or white-space: nowrap) with overflow: hidden of its own clips
// their tops and feet again, on a page this doesn't visit too. A box with its own height, or lines cut by
// line-clamp, is let be: it holds whole lines, not one (the next test).
test("no rule cuts words short with an overflow that clips up and down", () => {
  const dir = path.resolve(__dirname, process.env.MAGPIE_ASSETS || "../assets");
  const sheets = [];
  const walk = (d) => { for (const f of fs.readdirSync(d, { withFileTypes: true })) { const p = path.join(d, f.name); if (f.isDirectory()) walk(p); else if (f.name.endsWith(".css")) sheets.push(p); } };
  walk(dir);
  const bad = [];
  let cut = 0;
  for (const f of sheets) {
    const css = fs.readFileSync(f, "utf8").replace(/\/\*[\s\S]*?\*\//g, (c) => c.replace(/[^\n]/g, " "));
    for (const m of css.matchAll(/([^{}@;]+)\{([^{}]*)\}/g)) {
      const body = m[2];
      const ellipsis = /text-overflow:\s*ellipsis/.test(body);
      if (ellipsis) cut++;
      else if (!/white-space:\s*nowrap/.test(body)) continue;
      if (/line-clamp|clip-path|(^|[;\s])(max-)?height:/.test(body)) continue;
      const of = /(^|[;\s])overflow:\s*([^;!]+)/.exec(body);
      if (of && /^(hidden|clip)\s*$/.test(of[2].trim())) bad.push(`${path.relative(dir, f)}:${css.slice(0, m.index).split("\n").length + m[1].split("\n").length - 1}: ${m[1].trim()}`);
    }
  }
  assert.ok(cut > 300, `only ${cut} rules with text-overflow: ellipsis were found`);
  assert.deepEqual(bad, [], "these rules clip their words' tops: use overflow: var(--line-clip, hidden) and min-width: 0");
});

// every rule that cuts words at N lines is one the test above draws
test("every rule that cuts words at N lines is measured", () => {
  const dir = path.resolve(__dirname, process.env.MAGPIE_ASSETS || "../assets");
  const sheets = [];
  const walk = (d) => { for (const f of fs.readdirSync(d, { withFileTypes: true })) { const p = path.join(d, f.name); if (f.isDirectory()) walk(p); else if (f.name.endsWith(".css")) sheets.push(p); } };
  walk(dir);
  const found = [];
  for (const f of sheets) {
    const css = fs.readFileSync(f, "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
    for (const m of css.matchAll(/([^{}@;]+)\{([^{}]*)\}/g)) {
      if (/display:\s*-webkit-box/.test(m[2]) && /-webkit-line-clamp:\s*\d/.test(m[2])) found.push(m[1].trim());
    }
  }
  assert.ok(found.length >= 10, `only ${found.length} rules cut words at N lines`);
  assert.deepEqual(found.filter((s) => !CLAMPED[s]), [], "add these rules to CLAMPED in label-ink.test.cjs");
});
