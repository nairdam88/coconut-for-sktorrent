"use strict";
const $ = (id) => document.getElementById(id);
const texts = {
  sk: {
    create: "Vytvoriť odkaz", save: "Uložiť zmeny", saved: "Uložené", saving: "Ukladá sa…", any: "Bez obmedzenia", own: "Vlastná", up: "Vyššie", down: "Nižšie",
    ok: "Adresa funguje.", bad: "Z tohto zariadenia sa na adresu nedá dostať.", http: "Adresa nemá https, Stremio ani Nuvio ju neprijmú.", wait: "Overuje sa…", other: "Na tejto adrese odpovedá iný server.", local: "Túto adresu vidí len samotný server. Zadaj jeho IP adresu v sieti.", wrong: "Zadaj IP adresu alebo doménu.",
    lan: "Domáca sieť", here: "Táto stránka", adviceIp: (p) => `Skontroluj IP adresu. Ak je správna, port ${p} môže blokovať firewall, alebo router blokuje mená, ktoré vedú na domáce adresy (DNS rebind).`, adviceTail: "Na tomto zariadení musí byť zapnutý Tailscale.", adviceDomain: (p) => `Skontroluj doménu, jej https certifikát a či proxy posiela na tento server, port ${p}.`, copied: "Skopírované", copy: "Kopírovať odkaz", dirty: "Zmeny ešte nie sú uložené.",
    err: { noKey: "V kroku 1 chýba kľúč.", noLogin: "V kroku 2 chýba meno alebo heslo.", torbox: "TorBox tento kľúč neprijal.", realdebrid: "Real-Debrid tento kľúč neprijal.", tmdb: "TMDB tento kľúč neprijalo.", tvdb: "TVDB tento kľúč neprijalo.", login: "SKTorrent neprijal meno alebo heslo.", sktorrent: "SKTorrent teraz neodpovedá, skús to o minútu.", link: "Tento odkaz server nepozná.", any: "Nepodarilo sa uložiť." },
    lang: { sk: ["Slovenčina", ""], cz: ["Čeština", ""], en: ["Angličtina", "Aj torrenty bez uvedeného jazyka."], multi: ["Viac jazykov", "Prednosť má torrent s viacerými jazykmi, napríklad CZ/EN."] },
    sort: { ready: ["Pripravené (cached)", "Čo sa prehrá hneď, je hore."], quality: ["Rozlíšenie", "Od 4K nadol."], lang: ["Jazyk", "Podľa tvojho poradia jazykov."], seeds: ["Seederi", "Čo zdieľa viac ľudí, stiahne sa skôr."], size: ["Veľkosť", "Od najväčšieho."] },
    res: { "2160p": "4K", "1080p": "1080p", "720p": "720p", sd: "SD a neuvedené" },
    why: { words: "zakázané slovo", lang: "jazyk", res: "rozlíšenie", size: "veľkosť", seeds: "málo seederov", ready: "nie je cached", perres: "nad počet v rozlíšení", most: "nad počet" }, nothing: "Nič by sa neukázalo.",
    catalogs: { skt_movies_trending: ["Populárne filmy", "Práve teraz ich zdieľa najviac ľudí."], skt_movies_new: ["Nové filmy", "Naposledy pridané."], skt_movies_popular: ["Najsťahovanejšie filmy", "Najviac stiahnutí za celý čas."], skt_series_trending: ["Populárne seriály", "Práve teraz ich zdieľa najviac ľudí."], skt_series_new: ["Nové seriály", "Naposledy pridané."], skt_series_popular: ["Najsťahovanejšie seriály", "Najviac stiahnutí za celý čas."], skt_docs_trending: ["Populárne dokumenty", "Práve teraz ich zdieľa najviac ľudí."], skt_docs: ["Nové dokumenty", "Naposledy pridané."], skt_docs_popular: ["Najsťahovanejšie dokumenty", "Najviac stiahnutí za celý čas."], skt_kids: ["Rozprávky", "Práve teraz ich zdieľa najviac ľudí."], skt_kids_series: ["Detské seriály", "Animované, naposledy pridané."], skt_sport: ["Šport", "Naposledy pridaný."], tmdb_czsk: ["CZ/SK filmy", "České a slovenské filmy zo zoznamu na TMDB, dajú sa zoradiť. Potrebuje kľúč TMDB."] },
    listRowsLabel: "Riadky na úvode", listAgeLabel: "Vekové obmedzenie", listAge: { "": "všetky filmy", 12: "najviac 12+", 15: "najviac 15+" }, listAgeHint: "Filmy bez známeho veku sa ukážu aj pri obmedzení. Platí pre tento zoznam, nie pre vyhľadávanie.", listRows: { best: "Najlepšie", new: "Najnovšie", old: "Najstaršie", votes: "Najviac hlasov", popular: "Populárne" },
    listRowsHint: { best: "Najlepšie hodnotené na TMDB. Počíta sa aj počet hlasov, takže film s pár hlasmi sa nedostane hore.", new: "Od najnovšej premiéry. Filmy bez dátumu sú na konci.", old: "Od najstaršej premiéry. Filmy bez dátumu sú na konci.", votes: "Filmy, ktoré na TMDB hodnotilo najviac ľudí.", popular: "O tieto filmy je na TMDB práve teraz najväčší záujem." },
    service: { torbox: ["TorBox", "TorBox torrenty stiahne a prehrá za teba. Je to platená služba. Odporúčame ho, lebo spoľahlivo ukáže, čo je už pripravené (cached) a prehrá sa hneď.", "odporúčané"], realdebrid: ["Real-Debrid", "Real-Debrid torrenty stiahne a prehrá za teba. Je to platená služba."], p2p: ["P2P", "Bez platenej služby. Stremio sťahuje priamo od ľudí a tí vidia tvoju IP adresu."] },
    hours: (n) => `Každých ${n} hodín`, home: "Úvod a Discover", discover: "Len Discover",
    imported: "Nastavenia zo súboru sú na stránke. Skontroluj ich a ulož.", notOurs: "Toto nie je súbor s nastaveniami Coconutu.", importFailed: "Súbor sa nepodarilo načítať, nič sa nezmenilo.", keysFailed: "Kľúče sa nepodarilo získať, súbor sa neuložil.", keysNone: "Žiadne kľúče ani prihlásenie ešte nie sú uložené, súbor je bez nich.",
    check: { hint: "Podrž a skontroluje sa nová verzia", none: "Je najnovšia ✓", failed: "GitHub neodpovedá" },
    beta: { found: (v) => `Je tu verzia ${v}. Nainštaluješ ju hore na stránke.`, none: "Novšia beta teraz nie je.", failed: "Nepodarilo sa to zmeniť." },
    update: { sure: "Neuložené zmeny na tejto stránke sa stratia. Pokračovať?", loading: "Sťahuje sa nová verzia…", restart: "Coconut sa spúšťa znova…", busy: "Aktualizácia už beží.", none: "Novšia verzia už nie je. Obnov stránku.",
      write: "Coconut nemôže zapisovať do svojho priečinka. Stiahni si novú verziu z GitHubu.", download: "Novú verziu sa nepodarilo stiahnuť. Skús to neskôr.", sum: "Stiahnutý súbor je poškodený, nič sa nezmenilo. Skús to znova.",
      start: "Nová verzia sa na tomto systéme nespustí. Ostáva tá, ktorú máš.", gone: "Coconut sa neozýva. Spusti ho znova. Ak to nepomôže, predošlá verzia je vedľa neho, súbor s koncovkou .old.", any: "Aktualizácia sa nepodarila, nič sa nezmenilo." },
  },
  en: {
    create: "Create link", save: "Save changes", saved: "Saved", saving: "Saving…", any: "No limit", own: "Own", up: "Up", down: "Down",
    ok: "The address works.", bad: "This device cannot reach the address.", http: "The address has no https, Stremio and Nuvio do not accept it.", wait: "Checking…", other: "A different server answers at this address.", local: "Only the server itself can see this address. Enter its IP address in your network.", wrong: "Enter an IP address or a domain.",
    lan: "Home network", here: "This page", adviceIp: (p) => `Check the IP address. If it is right, a firewall may block port ${p}, or the router blocks names that lead to home addresses (DNS rebind).`, adviceTail: "Tailscale must be on on this device.", adviceDomain: (p) => `Check the domain, its https certificate, and that the proxy points to this server, port ${p}.`, copied: "Copied", copy: "Copy link", dirty: "The changes are not saved yet.",
    err: { noKey: "The key is missing in step 1.", noLogin: "The name or password is missing in step 2.", torbox: "TorBox does not accept this key.", realdebrid: "Real-Debrid does not accept this key.", tmdb: "TMDB does not accept this key.", tvdb: "TVDB does not accept this key.", login: "SKTorrent does not accept this name or password.", sktorrent: "SKTorrent is not answering, try in a minute.", link: "The server does not know this link.", any: "Could not save." },
    lang: { sk: ["Slovak", ""], cz: ["Czech", ""], en: ["English", "Also torrents that name no language."], multi: ["More languages", "Prefers a torrent with more languages, such as CZ/EN."] },
    sort: { ready: ["Ready (cached)", "What plays at once is on top."], quality: ["Resolution", "From 4K down."], lang: ["Language", "By your order of languages."], seeds: ["Seeders", "More people sharing means a faster download."], size: ["Size", "From the largest."] },
    res: { "2160p": "4K", "1080p": "1080p", "720p": "720p", sd: "SD and unknown" },
    why: { words: "blocked word", lang: "language", res: "resolution", size: "size", seeds: "few seeders", ready: "not cached", perres: "over the limit of its resolution", most: "over the limit" }, nothing: "Nothing would be shown.",
    catalogs: { skt_movies_trending: ["Popular films", "Shared by the most people right now."], skt_movies_new: ["New films", "Added most recently."], skt_movies_popular: ["Most downloaded films", "Most downloads of all time."], skt_series_trending: ["Popular shows", "Shared by the most people right now."], skt_series_new: ["New shows", "Added most recently."], skt_series_popular: ["Most downloaded shows", "Most downloads of all time."], skt_docs_trending: ["Popular documentaries", "Shared by the most people right now."], skt_docs: ["New documentaries", "Added most recently."], skt_docs_popular: ["Most downloaded documentaries", "Most downloads of all time."], skt_kids: ["Fairy tales", "Shared by the most people right now."], skt_kids_series: ["Kids' shows", "Animated, added most recently."], skt_sport: ["Sport", "Added most recently."], tmdb_czsk: ["CZ/SK films", "Czech and Slovak films from a list on TMDB, you can sort them. Needs the TMDB key."] },
    listRowsLabel: "Rows on the home page", listAgeLabel: "Age limit", listAge: { "": "all films", 12: "up to 12+", 15: "up to 15+" }, listAgeHint: "Films of unknown age are shown also with a limit. It holds for this list, not for the search.", listRows: { best: "Best", new: "Newest", old: "Oldest", votes: "Most votes", popular: "Popular" },
    listRowsHint: { best: "Best rated on TMDB. The number of votes counts too, so a film with only a few does not get to the top.", new: "By release date, newest first. Films without a date are at the end.", old: "By release date, oldest first. Films without a date are at the end.", votes: "The films most people have rated on TMDB.", popular: "The films with the most interest on TMDB right now." },
    service: { torbox: ["TorBox", "TorBox downloads the torrents and plays them for you. It is a paid service. Recommended, because it reliably shows what is ready (cached) and plays at once.", "recommended"], realdebrid: ["Real-Debrid", "Real-Debrid downloads the torrents and plays them for you. It is a paid service."], p2p: ["P2P", "No paid service. Stremio downloads straight from people and they see your IP address."] },
    hours: (n) => `Every ${n} hours`, home: "Home and Discover", discover: "Only Discover",
    imported: "The settings from the file are on the page. Check them and save.", notOurs: "This is not a file with Coconut settings.", importFailed: "The file could not be read, nothing was changed.", keysFailed: "The keys could not be read, the file was not saved.", keysNone: "No keys or login are saved yet, the file is without them.",
    check: { hint: "Hold to check for a new version", none: "Up to date ✓", failed: "No answer" },
    beta: { found: (v) => `Version ${v} is here. Install it at the top of the page.`, none: "There is no newer beta now.", failed: "It could not be changed." },
    update: { sure: "Unsaved changes on this page will be lost. Continue?", loading: "Downloading the new version…", restart: "Coconut is starting again…", busy: "An update is already running.", none: "There is no newer version any more. Reload the page.",
      write: "Coconut cannot write to its own folder. Download the new version from GitHub.", download: "The new version could not be downloaded. Try again later.", sum: "The downloaded file is damaged, nothing was changed. Try again.",
      start: "The new version does not start on this system. The one you have stays.", gone: "Coconut does not answer. Start it again. If that does not help, the previous version is beside it, the file ending with .old.", any: "The update failed, nothing was changed." },
  },
};
let suggested = ["CAM", "3D", "HDR", "Dolby Vision", "HEVC", "Remux", "Atmos", "EN"];
const withKey = ["torbox", "realdebrid", "tmdb", "tvdb"];
const switches = ["anonymous", "trackers", "langOnly", "readyOnly", "lastResort", "hideAdult", "nextEpisode", "searchRow"];
const numbers = ["minSeeds", "maxPerRes", "maxResults", "catalogHours"];
let token = (location.pathname.match(/^\/u\/([0-9a-f]{32})\//) || [])[1] || "";
let options, info, keys = {}, account = "", changing = {}, loggingOut = false, dirty = false, message = "", fileAccount = null; // fileAccount: a login from a backup, saved with the rest
const t = () => texts[options.page];

document.querySelectorAll("[data-en]").forEach((e) => { e.dataset.sk = e.textContent; });
document.querySelectorAll("[data-ph-en]").forEach((e) => { e.dataset.phSk = e.placeholder; });

function el(tag, props, ...children) {
  const e = Object.assign(document.createElement(tag), props);
  e.append(...children);
  return e;
}

function touch() { dirty = true; message = ""; $("loginStatus").textContent = ""; status(); preview(); }

// On a phone the button is in the middle of the page. With unsaved changes it stays at the bottom of the screen.
const away = () => document.body.classList.toggle("away", dirty && $("savePlace").getBoundingClientRect().bottom < 0);
addEventListener("scroll", away, { passive: true });

// What a new user still has to do. Returns the field to fill in, if one is missing.
let addressWorks = false;
function missing() {
  const k = options.service, user = $("user").value.trim(), password = $("password").value;
  if (k !== "p2p" && !$(k).value.trim() && (!keys[k] || changing[k])) return [$(k), "noKey"];
  if (!$("login").hidden && !user !== !password) return [user ? $("password") : $("user"), "noLogin"];
}

// A list made from TMDB can be switched on only with a key: a saved one, or a typed one that is checked on save.
function needKey() {
  const box = document.querySelector('#catalogs li[data-id="tmdb_czsk"] input[type=checkbox]');
  if (!box) return;
  const has = !!$("tmdb").value.trim() || (keys.tmdb && !changing.tmdb);
  box.disabled = !has;
  if (!has && box.checked) {
    box.checked = false;
    options.catalogs = options.catalogs.filter((x) => x !== "tmdb_czsk");
    arrows($("catalogs"));
  }
}

// The rows of the TMDB list are chosen only while it is on and on the home page, the age limit while it is on.
function showRows() {
  const box = document.querySelector('#catalogs li[data-id="tmdb_czsk"] input[type=checkbox]');
  if (box && $("listRowsBox")) $("listRowsBox").hidden = !box.checked || options.catalogsHidden.includes("tmdb_czsk");
  if (box && $("listAgeBox")) $("listAgeBox").hidden = !box.checked;
}

function steps() {
  needKey();
  showRows();
  const [, what] = missing() || [];
  $("done1").hidden = what === "noKey";
  $("done2").hidden = !$("login").hidden; // logged in, not only filled in
  $("done3").hidden = !addressWorks;
  $("doneNames").hidden = !(keys.tmdb || keys.tvdb);
}

function status() {
  const s = $("status");
  $("save").textContent = token ? t().save : t().create;
  $("save").disabled = !!token && !dirty;
  s.classList.toggle("bad", !["", "saved"].includes(message));
  s.classList.toggle("plain", !message);
  away();
  steps();
  s.textContent = message === "saved" ? t().saved : message ? t().err[message] || t().err.any : token && dirty ? t().dirty : "";
}

// Where a catalogue is shown. Stremio cannot show it on the home page only.
function placeButton(id, name) {
  const b = el("button", { type: "button", className: "place", onclick: () => {
    const hidden = options.catalogsHidden;
    options.catalogsHidden = hidden.includes(id) ? hidden.filter((x) => x !== id) : [...hidden, id];
    show(); showRows(); touch();
  } });
  const show = () => { b.textContent = options.catalogsHidden.includes(id) ? t().discover : t().home; b.ariaLabel = `${name}: ${b.textContent}`; };
  show();
  return b;
}

// A line of a list that is ordered by dragging and by the arrow buttons, and switched on by the box
function orderItem(id, name, middle, on, changed) {
  const box = el("input", { type: "checkbox", checked: on, ariaLabel: name, onchange: () => { arrows(li.parentElement); changed(); } });
  const move = (by) => el("button", { type: "button", className: by < 0 ? "up" : "down", ariaLabel: `${name}: ${by < 0 ? t().up : t().down}`, onclick: (e) => {
    const other = by < 0 ? li.previousElementSibling : li.nextElementSibling;
    by < 0 ? other.before(li) : other.after(li);
    arrows(li.parentElement); changed();
    (e.target.disabled ? li.querySelector(by < 0 ? ".down" : ".up") : e.target).focus();
  } });
  const grip = el("span", { className: "grip" });
  const li = el("li", {}, grip, middle, move(-1), move(1), box);
  li.dataset.id = id;
  grip.onpointerdown = (e) => {
    e.preventDefault();
    grip.setPointerCapture(e.pointerId);
    li.classList.add("held");
    grip.onpointermove = (m) => {
      const before = li.previousElementSibling, after = li.nextElementSibling;
      if (before && m.clientY < before.getBoundingClientRect().top + before.offsetHeight / 2) before.before(li);
      else if (after && m.clientY > after.getBoundingClientRect().top + after.offsetHeight / 2) after.after(li);
      // moving the element in the page can drop the pointer
      if (!grip.hasPointerCapture(m.pointerId)) grip.setPointerCapture(m.pointerId);
    };
    const end = () => { grip.onpointermove = grip.onpointerup = grip.onpointercancel = null; li.classList.remove("held"); arrows(li.parentElement); changed(); };
    grip.onpointerup = grip.onpointercancel = end;
  };
  return li;
}
const arrows = (list) => [...list.children].forEach((li, i, a) => { li.querySelector(".up").disabled = i === 0; li.querySelector(".down").disabled = i === a.length - 1; li.classList.toggle("off", !li.querySelector("input[type=checkbox]").checked); });

function drawOrder(key) {
  const list = $(key), all = Object.keys(texts.sk[key]), chosen = options[key];
  const read = () => { options[key] = [...list.children].filter((li) => li.querySelector("input").checked).map((li) => li.dataset.id); touch(); };
  list.replaceChildren(...[...chosen, ...all.filter((x) => !chosen.includes(x))].map((id) => {
    const [name, about] = t()[key][id];
    return orderItem(id, name, el("div", {}, el("span", {}, el("b", { textContent: name }), el("p", { textContent: about })), ...(key === "catalogs" ? [placeButton(id, name)] : [])), chosen.includes(id), read);
  }));
  arrows(list);
  const item = key === "catalogs" && list.querySelector('li[data-id="tmdb_czsk"] > div');
  if (item) {
    item.append(el("div", { id: "listRowsBox" }, el("p", { textContent: t().listRowsLabel }), el("div", { id: "listRows", className: "chips" })));
    drawChips("listRows");
    const age = el("select", { id: "listAge", onchange: () => { options.listAge = age.value; touch(); } },
      ...["", "12", "15"].map((v) => el("option", { value: v, textContent: t().listAge[v] })));
    age.value = options.listAge || "";
    item.append(el("div", { id: "listAgeBox" }, el("p", { textContent: t().listAgeLabel }), age, el("p", { textContent: t().listAgeHint })));
    showRows();
  }
}

function choices(select, values, current, label) {
  const all = [...new Set([...values, current])].sort((a, b) => a - b);
  select.replaceChildren(...all.map((v) => el("option", { value: v, textContent: v ? label(v) : t().any })));
  select.value = current;
}

const wordList = () => $("exclude").value.split(",").map((x) => x.trim()).filter(Boolean);
function drawWords() {
  const have = wordList().map((x) => x.toLowerCase());
  $("words").replaceChildren(...suggested.filter((w) => !have.includes(w.toLowerCase())).map((w) => el("button", { type: "button", textContent: `+ ${w}`, onclick: () => { $("exclude").value = [...wordList(), w].join(", "); $("exclude").dispatchEvent(new Event("input", { bubbles: true })); } })));
}

function drawService() {
  const now = options.service;
  $("service").replaceChildren(...Object.entries(t().service).map(([id, [name, , tag]]) => {
    const b = el("button", { type: "button", onclick: () => { options.service = id; drawService(); drawMarks(); $("service").querySelector("[aria-pressed=true]").focus(); touch(); } }, name, ...(tag ? [el("span", { className: "tag", textContent: tag })] : []));
    b.setAttribute("aria-pressed", id === now);
    return b;
  }));
  $("serviceAbout").textContent = t().service[now][1];
  document.querySelectorAll("[data-for]").forEach((e) => { e.hidden = !e.dataset.for.split(" ").includes(now); });
  $("anonymousRow").hidden = now === "p2p" && !options.trackers;
}

function drawAccounts() {
  withKey.forEach((k) => {
    $(`${k}Saved`).hidden = !keys[k] || changing[k];
    $(k).hidden = keys[k] && !changing[k];
  });
  $("accountSaved").hidden = !account || loggingOut;
  $("login").hidden = !!account && !loggingOut;
  $("accountName").textContent = account;
}

// Buttons that switch on and off; at least one stays on
function drawChips(key) {
  $(key).replaceChildren(...Object.entries(t()[key]).map(([id, name]) => {
    const b = el("button", { type: "button", textContent: name, title: t()[key + "Hint"]?.[id] || "", onclick: () => {
      const on = options[key].includes(id);
      if (on && options[key].length === 1) return;
      options[key] = on ? options[key].filter((x) => x !== id) : [...options[key], id];
      b.setAttribute("aria-pressed", !on);
      touch();
    } });
    b.setAttribute("aria-pressed", options[key].includes(id));
    return b;
  }));
}

/* ---- The preview: the server puts made-up torrents through the same rules as real ones ---- */
let previewTimer, previewNumber = 0;
function preview() {
  clearTimeout(previewTimer);
  previewTimer = setTimeout(async () => {
    const mine = ++previewNumber;
    try {
      const r = await fetch("/api/preview", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ options }) });
      const got = await r.json();
      if (mine !== previewNumber || !r.ok) return;
      $("shown").replaceChildren(...(got.shown.length ? got.shown.map((x) => el("li", {}, ...resultParts(x))) : [el("li", { textContent: t().nothing })]));
      $("hiddenList").replaceChildren(...got.hidden.map((x) => el("li", {}, el("span", { textContent: x.text }), el("b", { textContent: t().why[x.why] || x.why }))));
      $("hiddenTitle").hidden = !got.hidden.length;
      drawExample(got);
    } catch { /* it is only a help */ }
  }, 150);
}

/* ---- Simple shows only the steps. Who has already changed something else starts with everything. ---- */
let mode = "";
try { mode = localStorage.getItem("mode") || ""; } catch { /* private window */ }
function drawMode() {
  const rest = ({ page, service, ...x }) => JSON.stringify(Object.entries(x).sort());
  const now = mode || (rest(options) === rest(info.defaults) ? "simple" : "advanced");
  document.body.classList.toggle("simple", now === "simple");
  document.querySelectorAll("[data-mode]").forEach((b) => b.setAttribute("aria-pressed", b.dataset.mode === now));
}
function setMode(x) {
  mode = x;
  try { localStorage.setItem("mode", x); } catch { /* private window */ }
  drawMode();
}
document.querySelectorAll("[data-mode]").forEach((b) => { b.onclick = () => setMode(b.dataset.mode); });

function draw() {
  drawMode();
  const lang = options.page;
  document.documentElement.lang = lang;
  document.querySelectorAll("[data-en]").forEach((e) => { e.textContent = e.dataset[lang]; });
  $("update").title = t().check.hint;
  document.querySelectorAll("[data-ph-en]").forEach((e) => { e.placeholder = lang === "en" ? e.dataset.phEn : e.dataset.phSk; });
  document.querySelectorAll("[data-page]").forEach((b) => b.setAttribute("aria-pressed", b.dataset.page === lang));
  switches.forEach((k) => { $(k).checked = options[k]; });
  drawOrder("lang");
  drawOrder("sort");
  drawOrder("catalogs");
  drawChips("res");
  const step = options.maxSize === 0 || options.maxSize % 10 === 0 && options.maxSize <= 100;
  const size = $("maxSize");
  size.replaceChildren(...[0, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100].map((v) => el("option", { value: v, textContent: v ? `${v} GB` : t().any })), el("option", { value: "own", textContent: t().own }));
  size.value = step ? options.maxSize : "own";
  $("ownSize").hidden = step;
  if (!step) $("ownSize").value = options.maxSize;
  $("minSeeds").value = options.minSeeds;
  choices($("maxPerRes"), [0, 1, 2, 3, 5, 10], options.maxPerRes, String);
  choices($("maxResults"), [0, 1, 2, 3, 4, 5, 10, 20, 50], options.maxResults, String);
  choices($("catalogHours"), [6, 12, 24], options.catalogHours, t().hours);
  $("exclude").value = options.exclude.join(", ");
  drawWords();
  drawService();
  drawLook();
  drawAccounts();
  drawLink();
  status();
  preview();
}

/* ---- The link ---- */
let checking = 0, chosen = false, typing; // chosen: the user picked the address, so it is not changed for a better one
const ipOf = (a) => (a.match(/^https:\/\/(\d+-\d+-\d+-\d+)\./) || [])[1]?.replaceAll("-", ".");
const viaTailscale = (ip) => /^100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\./.test(ip || "");

function drawLink() {
  $("howTo").hidden = $("url").hidden = $("linkButtons").hidden = !token;
  $("medic").hidden = info.domain !== "local-ip.medicmobile.org";
  const select = $("address"), before = select.value;
  const list = [...new Set([...(location.protocol === "https:" ? [location.origin] : []), ...info.addresses, location.origin])];
  const name = (a) => { const ip = info.addresses.includes(a) && ipOf(a); return ip ? `${viaTailscale(ip) ? "Tailscale" : t().lan}: ${ip}` : `${t().here}: ${a.replace("https://", "")}`; };
  select.replaceChildren(...list.map((a) => el("option", { value: a, textContent: name(a) })), el("option", { value: "own", textContent: t().own }));
  let remembered = "";
  try { remembered = localStorage.getItem("address") || ""; } catch { /* private window */ }
  const wanted = before || remembered;
  chosen ||= !!remembered;
  if (list.includes(wanted) || !wanted) select.value = wanted || list[0];
  else { select.value = "own"; if (wanted !== "own") $("ownAddress").value = wanted; }
  showLink();
}

// "10.0.0.5" becomes its https name, "addon.example.com" gets https://
function ownAddress(text) {
  const x = text.trim();
  if (!x) return { why: "wrong" };
  let u;
  try { u = new URL(/^https?:\/\//i.test(x) ? x : `https://${x}`); } catch { return { why: "wrong" }; }
  if (/^(127\.|0\.0\.0\.0$|localhost$)/i.test(u.hostname)) return { why: "local" };
  if (/^\d+(\.\d+){3}$/.test(u.hostname)) return info.domain ? { address: `https://${u.hostname.replaceAll(".", "-")}.${info.domain}:${u.port && u.port !== info.http ? u.port : info.https}` } : { why: "http" };
  return u.hostname.includes(".") ? { address: u.origin } : { why: "wrong" };
}

async function showLink() {
  const select = $("address"), own = select.value === "own", got = own ? ownAddress($("ownAddress").value) : { address: select.value };
  $("ownAddress").hidden = $("ownHint").hidden = !own;
  $("ownAddress").ariaLabel = $("ownHint").textContent;
  const address = got.address || "", url = `${address}/u/${token}/manifest.json`;
  $("url").value = address && url;
  $("copy").disabled = !address;
  if (address) $("install").href = url.replace(/^https?:/, "stremio:"); else $("install").removeAttribute("href");
  $("linkBad").hidden = true;
  const mine = ++checking, check = $("check");
  const show = (key, bad, ...advice) => {
    if (mine !== checking) return;
    check.replaceChildren(el("b", { textContent: t()[key] }), ...(own && address ? [el("span", { textContent: address })] : []), ...advice.map((x) => el("p", { textContent: x })));
    check.classList.toggle("bad", bad);
    $("again").hidden = !bad || !address;
    addressWorks = key === "ok"; steps();
    $("linkBad").hidden = !bad || !token;
    $("linkBad").firstElementChild.textContent = t()[key];
  };
  if (!address) return show(got.why, true);
  if (!address.startsWith("https:")) return show("http", true);
  show("wait", false);
  try {
    const r = await fetch(`${address}/api/info`, { signal: AbortSignal.timeout(8000), cache: "no-store" });
    const id = (await r.json().catch(() => ({}))).id;
    show(id === info.id ? "ok" : "other", id !== info.id);
  } catch {
    if (mine !== checking) return;
    const next = select.options[select.selectedIndex + 1];
    if (!chosen && next && next.value.startsWith("https:")) { select.value = next.value; return showLink(); }
    const ip = ipOf(address), home = ip && info.domain && address.includes(`.${info.domain}`);
    show("bad", true, ...(home && viaTailscale(ip) ? [t().adviceTail] : []), home ? t().adviceIp(new URL(address).port || 443) : t().adviceDomain(info.http || 80));
  }
}
const remember = () => { chosen = true; try { localStorage.setItem("address", $("address").value === "own" ? $("ownAddress").value.trim() : $("address").value); } catch { /* private window */ } };
$("address").onchange = () => { remember(); showLink(); if ($("address").value === "own") $("ownAddress").focus(); };
$("ownAddress").oninput = () => { clearTimeout(typing); typing = setTimeout(() => { remember(); showLink(); }, 600); };
$("again").onclick = showLink;
$("url").onclick = () => $("url").select();
$("copy").onclick = async () => {
  try { await navigator.clipboard.writeText($("url").value); } catch { // clipboard needs https
    const field = el("textarea", { value: $("url").value, readOnly: true, style: "position:fixed;top:0;opacity:0" }); // the link itself is far down, the page would jump
    document.body.append(field);
    field.select();
    document.execCommand("copy");
    field.remove();
    $("copy").focus();
  }
  $("copy").textContent = t().copied;
  setTimeout(() => { $("copy").textContent = t().copy; }, 1500);
};

/* ---- Changes ---- */
switches.forEach((k) => { $(k).onchange = () => { options[k] = $(k).checked; if (k === "trackers") drawService(); touch(); }; });
numbers.forEach((k) => { $(k).oninput = () => { options[k] = Math.max(0, parseInt($(k).value, 10) || 0); touch(); }; });
$("maxSize").onchange = () => { const own = $("maxSize").value === "own"; $("ownSize").hidden = !own; options.maxSize = own ? Number($("ownSize").value) || 0 : Number($("maxSize").value); if (own) $("ownSize").focus(); touch(); };
$("ownSize").oninput = () => { options.maxSize = Number($("ownSize").value) || 0; touch(); };
$("exclude").oninput = () => { options.exclude = wordList(); drawWords(); touch(); };
[...withKey, "user", "password"].forEach((k) => { $(k).oninput = touch; });
withKey.forEach((k) => { $(`${k}Change`).onclick = () => { changing[k] = true; drawAccounts(); $(k).focus(); }; });
// Log in and Log out work at once. They save the page as the main button does, and say what is wrong beside themselves.
let accountClick = false;
function saveAccount() { accountClick = true; $("form").requestSubmit(); accountClick = false; }
$("logout").onclick = () => { loggingOut = true; fileAccount = null; drawAccounts(); touch(); saveAccount(); };
$("signIn").onclick = saveAccount;
document.querySelectorAll("[data-page]").forEach((b) => { b.onclick = () => { if (options.page !== b.dataset.page) { translateLook(options.page, b.dataset.page); options.page = b.dataset.page; try { localStorage.setItem("page", options.page); } catch { /* private window */ } draw(); touch(); } }; });

$("form").onsubmit = async (e) => {
  e.preventDefault();
  const here = accountClick;
  const empty = here && !loggingOut && !($("user").value.trim() && $("password").value) && [$("user").value.trim() ? $("password") : $("user"), "noLogin"];
  const [field, why] = missing() || empty || [];
  if (field) { message = why; status(); if (here && why === "noLogin") $("loginStatus").textContent = $("status").textContent; field.scrollIntoView({ block: "center" }); field.focus({ preventScroll: true }); return; }
  const body = { token, options };
  withKey.forEach((k) => { if ($(k).value.trim() || changing[k] && k.startsWith("t") && k !== "torbox") body[k] = $(k).value.trim(); });
  if (loggingOut) body.logout = true;
  if (fileAccount) body.account = fileAccount;
  if ($("user").value && $("password").value) Object.assign(body, { user: $("user").value, password: $("password").value });
  $("save").disabled = $("signIn").disabled = $("logout").disabled = true;
  $("save").textContent = t().saving;
  $("loginStatus").textContent = "";
  try {
    const r = await fetch("/api/settings", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
    const got = await r.json();
    if (r.ok) {
      take(got);
      history.replaceState(null, "", `/u/${token}/configure`);
      withKey.forEach((k) => { $(k).value = ""; });
      $("user").value = $("password").value = "";
      loggingOut = dirty = false; changing = {}; fileAccount = null;
      message = "saved";
      draw();
    } else message = got.error || "any";
  } catch { message = "any"; }
  $("signIn").disabled = $("logout").disabled = false;
  status();
  if (here) { $("loginStatus").textContent = message === "saved" ? "" : $("status").textContent; return; } // the page stays where it is
  const at = $("status").getBoundingClientRect();
  if (at.top < 0 || at.bottom > innerHeight) $("status").scrollIntoView({ block: "center" });
};

/* ---- Backup: the options as they are on the page now. Keys and logins only when ticked: the server gives them just for that, and only at home. ---- */
const say = (key, bad) => { $("importStatus").textContent = key ? t()[key] : ""; $("importStatus").classList.toggle("bad", !!bad); };
$("withKeys").onchange = () => { const on = $("withKeys").checked; $("withKeysRow").classList.toggle("warned", on); $("noKeys").hidden = on; };
async function backupKeys() {
  let got = {};
  if (token) {
    const r = await fetch("/api/export-keys", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ token }) });
    if (!r.ok) throw new Error(r.status);
    got = await r.json();
  }
  withKey.forEach((k) => { if ($(k).value.trim()) got[k] = $(k).value.trim(); }); // typed, not saved yet
  if (loggingOut) delete got.account;
  if (fileAccount) got.account = fileAccount;
  return got;
}
const addonName = "Coconut for SKTorrent";
$("export").onclick = async () => {
  let secrets = null;
  say("");
  if ($("withKeys").checked) {
    try { secrets = await backupKeys(); } catch { return say("keysFailed", true); }
    if (!Object.keys(secrets).length) { secrets = null; say("keysNone"); }
  }
  const now = new Date(), two = (n) => String(n).padStart(2, "0");
  const time = `${now.getFullYear()}-${two(now.getMonth() + 1)}-${two(now.getDate())}_${two(now.getHours())}-${two(now.getMinutes())}-${two(now.getSeconds())}`; // Windows allows no colons
  const file = new Blob([`${JSON.stringify({ addon: addonName, version: info.version, exported: now.toISOString(), options, ...(secrets && { keys: secrets }) }, null, 2)}\n`], { type: "application/json" });
  const a = el("a", { href: URL.createObjectURL(file), download: `${addonName.toLowerCase().replaceAll(" ", "-")}_${time}${secrets ? "_with-keys" : ""}.json` });
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 10000);
};
$("import").onclick = () => $("importFile").click();
$("importFile").onchange = async () => {
  const [file] = $("importFile").files;
  if (!file) return;
  try {
    let got = null;
    try { got = file.size < 60000 ? JSON.parse(await file.text()) : null; } catch { /* no JSON */ }
    if (got?.addon !== addonName || !got.options || typeof got.options !== "object") return say("notOurs", true);
    const r = await fetch("/api/import", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ options: got.options }) });
    if (!r.ok) return say(r.status === 400 ? "notOurs" : "importFailed", true);
    options = (await r.json()).options;
    const secrets = got.keys && typeof got.keys === "object" ? got.keys : {};
    withKey.forEach((k) => { if (typeof secrets[k] === "string" && secrets[k].trim()) { $(k).value = secrets[k].trim(); changing[k] = true; } });
    if (typeof secrets.account?.uid === "string" && typeof secrets.account.pass === "string") {
      fileAccount = { uid: secrets.account.uid, pass: secrets.account.pass, name: String(secrets.account.name || secrets.account.uid) };
      account = fileAccount.name;
      loggingOut = false;
      $("user").value = $("password").value = "";
    }
    try { localStorage.setItem("page", options.page); } catch { /* private window */ }
    draw();
    touch();
    say("imported", false);
  } catch { say("importFailed", true); } finally { $("importFile").value = ""; } // the same file can be picked again
};

function take(got) { token = got.token; options = got.options; keys = got; account = got.account; }

// The version beside the GitHub icon: a newer one, or that this one is up to date.
const showVersion = ({ mine, version, current, beta }) => {
  $("number").textContent = version || `v${mine}${current ? "," : ""}`;
  $("isNew").hidden = !version;
  $("isCurrent").hidden = !current;
  $("update").classList.toggle("new", !!version);
  $("update").hidden = !mine;
  $("update").href = `https://github.com/nairdam88/coconut-for-sktorrent/releases/${version ? `tag/v${version}` : "latest"}`;
  $("updateNow").hidden = !version;
  $("tests").hidden = beta === undefined;
  $("beta").checked = !!beta;
};
fetch("/api/update").then((r) => r.json()).then(showVersion).catch(() => {});

// A click opens the release on GitHub. Holding the button (or the space key) for a second asks GitHub for a new version.
const holdTime = 1000;
let holding = 0, held = false;
const letGo = () => { clearTimeout(holding); $("update").classList.remove("holding"); setTimeout(() => { held = false; }); }; // the click comes right after
const hold = () => {
  if ($("tests").hidden || $("update").classList.contains("checking") || $("updateNow").disabled) return; // the check is turned off, or something runs
  held = false;
  clearTimeout(holding);
  $("update").classList.add("holding");
  holding = setTimeout(checkNow, holdTime);
};
let telling = 0;
const tell = (words) => { // for a moment, in the place of the version
  clearTimeout(telling);
  $("checked").textContent = words;
  $("update").classList.toggle("told", !!words);
  if (words) telling = setTimeout(tell, 2500, "");
};
async function checkNow() {
  held = true;
  $("update").classList.replace("holding", "checking");
  tell("");
  try {
    const [r] = await Promise.all([fetch("/api/update/check", { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" }), new Promise((next) => setTimeout(next, 600))]); // long enough to be seen
    if (!r.ok) throw r.status;
    const got = await r.json();
    showVersion(got);
    if (!got.version) tell(t().check.none); // a new version is written in the button by itself
  } catch { tell(t().check.failed); }
  $("update").classList.remove("checking");
}
$("update").addEventListener("pointerdown", (e) => { if (e.button === 0) hold(); });
for (const kind of ["pointerup", "pointerleave", "pointercancel"]) $("update").addEventListener(kind, letGo);
$("update").addEventListener("click", (e) => { if (held) e.preventDefault(); });
$("update").addEventListener("contextmenu", (e) => { if (held || $("update").classList.contains("holding")) e.preventDefault(); }); // a phone opens it on a long press
$("update").addEventListener("keydown", (e) => { if (e.key === " ") { e.preventDefault(); if (!e.repeat) hold(); } });
$("update").addEventListener("keyup", (e) => { if (e.key === " ") letGo(); });
$("update").addEventListener("blur", letGo);

// It belongs to the server, so it is not a part of the settings that wait for Save.
for (const kind of ["input", "change"]) $("beta").addEventListener(kind, (e) => e.stopPropagation());
$("beta").addEventListener("change", async () => {
  const on = $("beta").checked;
  $("beta").disabled = true;
  $("betaStatus").textContent = "";
  try {
    const r = await fetch("/api/beta", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ on }) });
    if (!r.ok) throw r.status;
    const got = await r.json();
    showVersion(got);
    if (on) $("betaStatus").textContent = got.version ? t().beta.found(got.version) : t().beta.none;
  } catch { $("beta").checked = !on; $("betaStatus").textContent = t().beta.failed; }
  $("beta").disabled = false;
});

$("updateNow").onclick = async () => {
  if (dirty && !confirm(t().update.sure)) return;
  const say = (key) => {
    $("updateStatus").textContent = t().update[key] || t().update.any;
    $("updateStatus").classList.toggle("error", !["loading", "restart"].includes(key));
  };
  $("updateNow").disabled = true;
  say("loading");
  try {
    const r = await fetch("/api/update", { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" });
    const { version, error } = await r.json();
    if (!r.ok) { $("updateNow").disabled = false; return say(error); }
    say("restart");
    for (let i = 0; i < 60; i++) {
      await new Promise((next) => setTimeout(next, 1000));
      const now = await fetch("/api/info", { cache: "no-store", signal: AbortSignal.timeout(3000) }).then((x) => x.json()).catch(() => ({}));
      if (now.version === version) { location.reload(); return; }
    }
    say("gone");
  } catch { $("updateNow").disabled = false; say("any"); }
};

(async () => {
  info = await (await fetch("/api/info")).json();
  options = info.defaults;
  if (info.suggested?.length) suggested = info.suggested;
  if (matchMedia("(max-width: 960px)").matches) $("preview").open = false;
  $("debug").hidden = $("withKeysRow").hidden = !info.home;
  let chosenPage = ""; // Slovak until somebody chooses English, then their choice in this browser
  try { chosenPage = localStorage.getItem("page") || ""; } catch { /* private window */ }
  if (chosenPage === "en") options.page = "en";
  if (token) {
    const r = await fetch(`/api/settings/${token}`);
    if (r.ok) {
      take(await r.json());
      if (["sk", "en"].includes(chosenPage) && chosenPage !== options.page) { translateLook(options.page, chosenPage); options.page = chosenPage; dirty = true; }
      try { localStorage.setItem("page", options.page); } catch { /* private window */ }
    }
    else { token = ""; message = "link"; }
  }
  draw();
})();
