"use strict";
/* ---- The look of a result: a list of details, each with an emoji or a word in front. The lines make themselves. ---- */
const lookTexts = {
  sk: {
    looks: { classic: "S ikonami", plain: "Len text", short: "Krátky", nuvio: "Nuvio" }, badge: { quality: "Len to, na čo Nuvio nemá odznak.", size: "Len odhad, presnú ukáže odznak." }, before: "pred tým", emoji: "Vložiť emoji",
    details: { title: "Názov a rok", episode: "Séria a epizóda", lang: "Jazyk", quality: "Kvalita", size: "Veľkosť", seeds: "Seederi", torrent: "Názov torrentu" },
    marks: { ready: ["Pripravené (cached)", "Prehrá sa hneď."], wait: ["Najprv sa stiahne", "Ešte nie je cached."], refused: ["Služba ho odmieta", "Asi sa neprehrá."], p2p: ["P2P", "Slovo na začiatku výsledku."], name: ["Názov addonu", "Za značkou. Môže byť prázdny."] },
  },
  en: {
    looks: { classic: "With icons", plain: "Only text", short: "Short", nuvio: "Nuvio" }, badge: { quality: "Only what Nuvio has no badge for.", size: "Only a guess, a badge shows the exact one." }, before: "in front", emoji: "Insert an emoji",
    details: { title: "Title and year", episode: "Season and episode", lang: "Language", quality: "Quality", size: "Size", seeds: "Seeders", torrent: "Torrent name" },
    marks: { ready: ["Ready (cached)", "Plays at once."], wait: ["Downloads first", "Not cached yet."], refused: ["The service refuses it", "It will probably not play."], p2p: ["P2P", "The word at the start of a result."], name: ["Addon name", "After the mark. It can be empty."] },
  },
};
const emoji = [..."⚡✅🟢🚀⏳🕐🟡❌🔊💬🎥🎬📺💿💾📦👥🌱📁⭐🔥🥥🌴🐶"];
const marksOf = { torbox: ["ready", "wait"], realdebrid: ["ready", "wait", "refused"], p2p: ["p2p"] };
const lt = () => lookTexts[options.page];
let samples = {}, kinds = {}, tails = {}; // tails: what always follows a detail, the year and the size of the whole pack

const look = () => options.look || info.looks[options.page][0].look;
const copy = (x) => JSON.parse(JSON.stringify(x));
const same = (a, b) => { const k = (l) => JSON.stringify([l.between, l.ready, l.wait, l.refused, l.p2p, [l.name, l.about].map((s) => s.map((line) => line.map((p) => [p.what, p.before || "", p.after || "", !!p.join])))]); return k(a) === k(b); };

function changeLook(change) {
  options.look = copy(look());
  change(options.look);
  drawLooks();
  touch();
}

// Words of the ready-made styles follow the language of the page; what the user wrote stays
function translateLook(from, to) {
  if (!options.look) return;
  const mine = options.look = copy(options.look);
  info.looks[from].forEach(({ look: a }, i) => {
    const b = info.looks[to][i].look, words = b.about.flat();
    for (const k of ["ready", "wait", "refused"]) if (mine[k] === a[k]) mine[k] = b[k];
    a.about.flat().forEach((p, n) => {
      if (p.before && p.before !== words[n].before) mine.about.flat().forEach((x) => { if (x.what === p.what && x.before) x.before = x.before.replace(p.before, words[n].before); });
    });
  });
}

function drawLooks() {
  const now = info.looks[options.page].find((x) => same(x.look, look()));
  $("looks").replaceChildren(...info.looks[options.page].map((x) => {
    const b = el("button", { type: "button", textContent: lt().looks[x.id], onclick: () => { options.look = copy(x.look); drawLook(); touch(); $("looks").querySelector("[aria-pressed=true]").focus(); } });
    b.setAttribute("aria-pressed", x === now);
    return b;
  }));
}

function drawDetails() {
  const parts = look().about.flat(), usual = info.looks[options.page][0].look.about.flat(), find = (what) => parts.find((p) => p.what === what) || usual.find((p) => p.what === what);
  const has = (what) => parts.some((p) => p.what === what);
  kinds = { lang: has("langs") ? "langs" : "flags", quality: has("rest") ? "rest" : "quality", size: has("guess") ? "guess" : "size" };
  const tail = (what, main) => (parts.some((p) => p.what === main) ? parts : usual).find((p) => p.what === what);
  tails = { title: tail("year", "title"), size: tail("pack", kinds.size) };
  const idOf = (what) => ({ langs: "lang", flags: "lang", rest: "quality", guess: "size" })[what] || what, names = lt().details;
  const on = [...new Set(parts.map((p) => idOf(p.what)))].filter((id) => names[id]);
  const list = $("details");
  list.replaceChildren(...[...on, ...Object.keys(names).filter((id) => !on.includes(id))].map((id) => {
    const field = textField((find(kinds[id] || id)?.before || "").trim(), 38, `${names[id]}: ${lt().before}`, readDetails);
    return orderItem(id, names[id], el("div", {}, el("span", {}, el("b", { textContent: names[id] }), el("p")), field), on.includes(id), readDetails);
  }));
  arrows(list);
  drawSamples();
}

// Long details have a line of their own. Small ones share it: the quality with one more, others up to three.
function readDetails() {
  const lines = [];
  let small = null;
  document.querySelectorAll("#details > li[data-id]").forEach((li) => {
    if (!li.querySelector("input[type=checkbox]").checked) return;
    const id = li.dataset.id, before = li.querySelector("input:not([type=checkbox])").value.trim();
    const parts = [{ what: kinds[id] || id, ...(before && { before: `${before} ` }) }, ...(tails[id] ? [tails[id]] : [])];
    if (["title", "episode", "torrent"].includes(id)) { small = null; lines.push(parts); return; }
    const wide = id === "quality" || small?.wide;
    if (small && small.count < (wide ? 2 : 3)) { small.line.push(...parts); small.count++; small.wide = wide; }
    else { small = { line: parts, count: 1, wide: id === "quality" }; lines.push(parts); }
  });
  changeLook((l) => { l.about = lines; });
}

// The addon's name stands right after the mark
function putName(l, text) {
  l.name = l.name.map((line) => line.filter((p) => p.what !== "text"));
  const line = l.name[0], mark = line.findIndex((p) => p.what === "state" || p.what === "icon");
  if (text) line.splice(mark + 1, 0, { what: "text", before: text, join: true });
}

function drawMarks() {
  $("marks").replaceChildren(...[...marksOf[options.service], "name"].map((k) => {
    const [name, about] = lt().marks[k];
    const value = k === "name" ? look().name.flat().find((p) => p.what === "text")?.before || "" : look()[k];
    const input = textField(value, 16, name, () => changeLook((l) => { k === "name" ? putName(l, input.value.trim()) : l[k] = input.value.trim(); }));
    input.id = `mark-${k}`;
    return el("li", {}, el("div", {}, el("span", {}, el("b", { textContent: name }), el("p", { textContent: about })), input));
  }));
}

// A field for an emoji or a word. The emoji to pick from are under the field that is being written in.
function textField(value, most, name, changed) {
  const input = el("input", { value, maxLength: most, ariaLabel: name, autocomplete: "off", spellcheck: false, oninput: changed });
  input.onfocus = () => {
    const row = input.closest("li");
    if (row.querySelector(".emoji")) return;
    document.querySelectorAll(".emoji").forEach((x) => x.remove());
    row.append(emojiRow(input));
  };
  return input;
}

function emojiRow(input) {
  const row = el("div", { className: "emoji" }, ...emoji.map((x) => el("button", { type: "button", textContent: x, onpointerdown: (e) => e.preventDefault(), onclick: () => {
    const from = input.selectionStart, to = input.selectionEnd;
    if (input.value.length - (to - from) + x.length > input.maxLength) return;
    input.setRangeText(x, from, to, "end");
    input.dispatchEvent(new Event("input"));
    input.focus();
  } })));
  row.setAttribute("role", "group");
  row.ariaLabel = lt().emoji;
  return row;
}

function drawLook() { drawLooks(); drawDetails(); drawMarks(); }

function drawSamples() {
  document.querySelectorAll("#details > li[data-id]").forEach((li) => { const id = li.dataset.id, kind = kinds[id] || id;
    li.querySelector("p").textContent = ["rest", "guess"].includes(kind) ? lt().badge[id] : samples[kind] || ""; });
}

// A result as the player shows it, only a long torrent name is cut to one line
function resultParts(c) {
  return [el("b", { textContent: c.name }), el("div", {}, ...c.about.split("\n").map((line) => el("p", { textContent: line, className: line.includes(c.torrent) ? "long" : "" })))];
}

function drawExample(got) {
  $("example").replaceChildren(...resultParts(got.example));
  samples = got.values;
  drawSamples();
}
