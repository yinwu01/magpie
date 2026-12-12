// Shared by the label guard (label-ink.test.cjs): each line of words on a
// page whose glyphs a box around it cuts off, above or below. A box clips
// up and down when its overflow-y isn't visible; the nearest such boxes up
// to the page's scroller make the band the words are drawn in. The ink is
// the canvas's measure of the same words in the same font: the line's box
// starts at the font's ascent over its baseline, and the glyphs reach
// actualBoundingBoxAscent above it and actualBoundingBoxDescent below.
//
// Returns [{ where, by, words, lost, size }]: lost in CSS px, how far the
// ink passes the band (0 or less: all of it shows); where, the element the
// words are in; by, the box that cuts them; size, the font size.
function inkClips(root) {
  const out = [];
  const ctx = document.createElement("canvas").getContext("2d");
  const name = (e) => e.id ? "#" + e.id : e.tagName.toLowerCase() + (e.classList.length ? "." + [...e.classList].join(".") : "");
  for (const el of root.querySelectorAll("*")) {
    const texts = [...el.childNodes].filter((n) => n.nodeType === 3 && n.data.trim());
    if (!texts.length) continue;
    const cs = getComputedStyle(el);
    if (cs.visibility !== "visible" || cs.clipPath !== "none") continue;
    const r = el.getBoundingClientRect();
    if (r.width < 4 || r.height < 4) continue;
    // the band: the nearest boxes that clip up and down, to the scroller
    let band = null, hidden = false;
    for (let a = el; a && a !== document.body; a = a.parentElement) {
      const s = getComputedStyle(a);
      // hidden on purpose (sr-only, a fold shut): not a label anyone reads
      if (s.clipPath !== "none" || s.display === "none") { hidden = true; break; }
      // cut to N lines (line-clamp): its clip hides line N+1, so it can't
      // clip at its sides only; clampClips measures it
      if (s.webkitLineClamp && s.webkitLineClamp !== "none") { hidden = true; break; }
      if (s.overflowY === "auto" || s.overflowY === "scroll") break;
      if (s.overflowY === "visible") continue;
      if (a.clientHeight < 4) { hidden = true; break; }
      const top = a.getBoundingClientRect().top + parseFloat(s.borderTopWidth), bottom = top + a.clientHeight;
      if (!band || top > band.top) band = { ...band, top, by: a };
      if (band.bottom == null || bottom < band.bottom) band.bottom = bottom;
    }
    if (!band || hidden) continue;
    ctx.font = `${cs.fontStyle} ${cs.fontWeight} ${cs.fontSize} ${cs.fontFamily}`;
    for (const t of texts) {
      const range = document.createRange();
      range.selectNodeContents(t);
      const rects = [...range.getClientRects()].filter((x) => x.width > 0);
      if (rects.length !== 1) continue; // one line of words
      const words = t.data.trim();
      const m = ctx.measureText(words);
      const base = rects[0].top + m.fontBoundingBoxAscent;
      const lost = Math.max(band.top - (base - m.actualBoundingBoxAscent), base + m.actualBoundingBoxDescent - band.bottom);
      out.push({ where: name(el), by: name(band.by), words: words.slice(0, 32), lost, size: parseFloat(cs.fontSize) });
    }
  }
  return out;
}

// The boxes cut to N lines with line-clamp (#9891): their clip has to hide
// line N+1, so it can't clip at the sides only. Their words are split into
// the lines they are laid out in, a character at a time. Returns
// [{ where, clip, top, past }]: clip, the box's own overflow-y; top, how
// far line 1's ink passes above the band (as inkClips' lost); past, how far
// the band reaches below line N into line N+1's box, null when the words
// make N lines or fewer.
function clampClips(root) {
  const out = [];
  const ctx = document.createElement("canvas").getContext("2d");
  const name = (e) => e.id ? "#" + e.id : e.tagName.toLowerCase() + (e.classList.length ? "." + [...e.classList].join(".") : "");
  for (const el of root.querySelectorAll("*")) {
    const cs = getComputedStyle(el);
    const clamp = parseInt(cs.getPropertyValue("-webkit-line-clamp"), 10);
    // Chromium reads display: -webkit-box with a clamp as flow-root
    if (!(clamp > 0) || !/-webkit-box|flow-root/.test(cs.display) || cs.visibility !== "visible") continue;
    let band = null;
    for (let a = el; a && a !== document.body; a = a.parentElement) {
      const s = getComputedStyle(a);
      if (a !== el && (s.overflowY === "auto" || s.overflowY === "scroll")) break;
      if (s.overflowY === "visible") continue;
      const top = a.getBoundingClientRect().top + parseFloat(s.borderTopWidth), bottom = top + a.clientHeight;
      band = { top: Math.max(top, band ? band.top : -Infinity), bottom: Math.min(bottom, band ? band.bottom : Infinity) };
    }
    const lines = [];
    const walk = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
    for (let t = walk.nextNode(); t; t = walk.nextNode()) {
      const ts = getComputedStyle(t.parentElement);
      const range = document.createRange();
      for (let i = 0; i < t.data.length; i++) {
        range.setStart(t, i);
        range.setEnd(t, i + 1);
        const x = [...range.getClientRects()].find((x) => x.width > 0);
        if (!x) continue;
        let line = lines.find((l) => Math.abs(l.top - x.top) < 1);
        if (!line) lines.push(line = { top: x.top, text: "", font: `${ts.fontStyle} ${ts.fontWeight} ${ts.fontSize} ${ts.fontFamily}` });
        line.text += t.data[i];
      }
    }
    lines.sort((a, b) => a.top - b.top);
    if (!lines.length || !band) { if (lines.length) out.push({ where: name(el), clip: cs.overflowY, top: -Infinity, past: lines.length > clamp ? Infinity : null }); continue; }
    const inkTop = (l) => {
      ctx.font = l.font;
      const m = ctx.measureText(l.text.trim() || "x");
      return l.top + m.fontBoundingBoxAscent - m.actualBoundingBoxAscent;
    };
    const r = el.getBoundingClientRect();
    const boxTop = r.top + parseFloat(cs.borderTopWidth) + parseFloat(cs.paddingTop);
    const n = lines[clamp];
    out.push({
      where: name(el), clip: cs.overflowY, top: band.top - inkTop(lines[0]),
      past: n ? band.bottom - (boxTop + n.top - lines[0].top) : null,
    });
  }
  return out;
}
module.exports = { inkClips, clampClips };
