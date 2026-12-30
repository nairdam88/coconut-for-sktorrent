"use strict";
const $ = (id) => document.getElementById(id);
const all = {
  sk: {
    bar: {
      unknown: () => "zatiaľ nevieme, od štartu servera sa nič nepýtalo.",
      ok: (x) => `odpovedá normálne, naposledy o ${x.at}.`,
      limited: (x) => x.left ? `odmieta od ${x.since}. Coconut sa môže znova spýtať o ${x.left}. Skutočný koniec nie je známy.` : `naposledy odmietol o ${x.at}. Či ešte odmieta, sa nevie, stlač Skontrolovať.`,
      refused: (x) => `o ${x.at} odmietol prístup. Ako dlho to potrvá, nepovedal.`,
    },
    checkTitle: "Odmieta ma teraz SKTorrent?", checkAbout: "Opýta sa len po stlačení, jednou malou otázkou. Kým SKTorrent odmieta, neposiela nič.", check: "Skontrolovať", checking: "Kontroluje sa...", again: (x) => `Skús to znova po ${x}.`,
    guest: "Bez prihlásenia", login: (n) => (n ? `Prihlásenie ${n}` : "S prihlásením"),
    health: {
      ok: ["Nie, SKTorrent odpovedá normálne."],
      limited: ["Áno, SKTorrent teraz odmieta: priveľa požiadaviek.", "Coconut čaká a nič neposiela."],
      used: ["Nekontrolovalo sa. Coconut už minul svoje hľadania na túto minútu.", "Neznamená to, že SKTorrent odmieta."],
      refused: ["Áno, SKTorrent odmieta prístup.", "Môže to byť blokovanie. Otvor SKTorrent v prehliadači a pozri, čo píše."],
      broken: ["SKTorrent má poruchu.", "Nie je to blokovanie, skús to neskôr."],
      odd: ["SKTorrent odpovedal, ale bez torrentov.", "Otvor SKTorrent v prehliadači a pozri, čo píše. Môže to byť blokovanie alebo údržba."],
      slow: ["SKTorrent neodpovedal včas.", "Skús to neskôr."],
      down: ["K SKTorrentu sa nedá pripojiť.", "Skontroluj internet, alebo je SKTorrent vypnutý."],
    },
    asked: { title: "Dotazy na SKTorrent", lately: (n) => `za poslednú minútu: ${n}`, why: { play: "prehrávanie", typing: "písanie do hľadania", page: "stránka titulu", picture: "obrázky vo výsledkoch", list: "zoznam na úvode", check: "tlačidlo Skontrolovať" } },
    about: "Posledné hľadania a prečo sa niečo nenašlo. Sú len v pamäti, po reštarte servera zmiznú.", onlyBad: "Len neúspešné", keep: "Koľko si pamätať", off: "Vypnuté", back: "Nastavenia",
    down: "Server neodpovedá.", empty: "Zatiaľ nič. Otvor film alebo epizódu v Stremiu.", noBad: "Žiadne neúspešné hľadanie.", isOff: "Zapisovanie je vypnuté.",
    shown: (n) => `Ukázané: ${n}`, none: "Nič sa nenašlo", play: "Prehrávanie", next: "Ďalšia epizóda", more: "Priebeh",
    known: ["SKTorrent ho nepozná, nehľadalo sa", "SKTorrent ho pozná, hľadá sa"],
    why: { limit: "Hľadanie zastavil limit SKTorrentu. Skús to o minútu znova.", names: "Wikidata neodpovedá, takže chýbajú české a slovenské názvy. Skús to neskôr.", noname: "Názov tohto titulu sa nepodarilo zistiť.", error: "Hľadanie sa nedokončilo. Skús to o minútu znova.", nothing: "Na SKTorrente nič také nie je.", title: "Našli sa len torrenty iných titulov.", episode: "Titul tam je, ale táto epizóda nie.", inside: "V nájdených balíkoch táto epizóda nie je.", files: "Našli sa len balíky, ktoré ešte nie sú prečítané. Skús to o minútu; treba aj prihlásenie na SKTorrent.", settings: "Torrenty sa našli, ale tvoje nastavenia ich všetky skryli." },
    err: { busy: "vyčerpaný počet hľadaní za minútu", limited: "SKTorrent hlási priveľa požiadaviek", slow: "neodpovedal včas", down: "nedá sa pripojiť", later: "ostatné sa ešte čítajú", login: "treba prihlásenie na SKTorrent" },
    step: { lastresort: "Posledná možnosť: menej seederov alebo iné rozlíšenie", wikidata: "Wikidata", tmdb: "TMDB", tvdb: "TVDB", realdebrid: "Real-Debrid", names: "Názvy", search: "Hľadanie", othername: "Iný názov", title: "Sedí názov", film: "Je to film", year: "Sedí rok", picture: "Rozlíšenie z MediaInfo", episode: "Sedí epizóda", torbox: "TorBox", files: "Prečítané balíky", inside: "Epizóda je v balíku", words: "Zakázané slová", adult: "Skryť 18+", lang: "Len tieto jazyky", res: "Rozlíšenie", size: "Najväčšia veľkosť", seeds: "Najmenej seederov", ready: "Len pripravené (cached)", all: "Našlo sa", order: "Zoradené", perres: "Najviac na rozlíšenie", most: "Najviac spolu" },
    flow: { gone: "Vyradené", left: "Zostáva", none: "Nič sa nevyradilo.", result: "Výsledok", empty: "Nezostalo nič." }, sort: { ready: "cached", quality: "rozlíšenie", lang: "jazyk", seeds: "seederi", size: "veľkosť" },
    of: (n, of) => `${n} z ${of}`, found: (n) => `${n} torrentov`,
    state: { link: "Hrá sa.", rad: "Čaká v rade, lebo TorBox má plno. Spustí sa samo, keď sa miesto uvoľní.", nove: "Je pridaný, hľadá sa zdroj.", subor: "Zdroj sa nenašiel. Prihlás sa v nastaveniach na SKTorrent.", hlada: "Nenašiel sa nikto, kto torrent zdieľa.", pridany: "Je pridaný.", busy: "Sťahuje sa.", nofile: "V torrente nie je s istotou tento film alebo epizóda.", refused: "Real-Debrid tento torrent odmieta.", failed: "Nepodarilo sa." },
    helps: "Čo pomôže: ", limitTitle: "Limit", times: (n) => `${n}-krát za posledné minúty`, wait: (n) => `Čaká sa ${n < 90 ? `${n} s` : `${Math.round(n / 60)} min`}.`,
    limit: {
      guest: [(n) => `Bez prihlásenia sa dá hľadať len ${n}-krát za minútu a už je to vyčerpané.`, "Prihlás sa v nastaveniach na SKTorrent, potom sa dá hľadať častejšie. Alebo počkaj minútu."],
      account: [(n) => `Hľadať sa dá ${n}-krát za minútu a už je to vyčerpané.`, "Počkaj minútu. Ak používa Coconut viac ľudí, nech má každý vlastné prihlásenie na SKTorrent."],
      own: [(n) => `Tento server dovolí ${n} hľadaní za minútu a už sú vyčerpané.`, "Počkaj minútu. Limit určuje SEARCH_LIMIT na serveri."],
      guest429: ["SKTorrent odmietol, priveľa požiadaviek bez prihlásenia.", "Prihlás sa v nastaveniach na SKTorrent. Neprihlásení majú spoločný limit, aj s inými addonmi na tomto serveri."],
      account429: ["SKTorrent odmietol, priveľa požiadaviek z tohto prihlásenia.", "Stačí počkať, Coconut potom pokračuje sám. Ak sa to opakuje, nepoužívaj to isté prihlásenie naraz aj v inom addone."],
      own429: ["SKTorrent odmietol, priveľa požiadaviek.", "Na serveri je nastavený SEARCH_LIMIT. Zníž ho alebo ho odstráň."],
      login: ["Priveľa pokusov o prihlásenie na SKTorrent.", "Počkaj 10 minút a skontroluj meno a heslo."],
      list: ["Zoznam sa ešte nenačítal, lebo hľadania na SKTorrente sú vyčerpané.", "Otvor ho o minútu znova. S prihlásením na SKTorrent to ide rýchlejšie."],
      tbrate: ["TorBox odmietol, priveľa požiadaviek.", "Počkaj pár minút. Ak sa to opakuje, vypni Pripraviť ďalšiu epizódu. Počítajú sa aj iné aplikácie s tým istým kľúčom."],
      tbmonth: ["Mesačný limit tvojho programu TorBox je vyčerpaný.", "Počkaj na ďalší mesiac alebo si zvoľ vyšší program."],
      tbcool: ["TorBox ťa nechá pridať ďalší torrent až po prestávke.", "Skús to neskôr. Ako dlho ešte, to ukáže tvoj účet TorBox."],
      tbactive: ["Všetky miesta na sťahovanie v TorBoxe sú obsadené.", "Počkaj, kým sa niečo dokončí, alebo niečo v TorBoxe zmaž."],
      tbsize: ["Torrent je väčší, než dovoľuje tvoj program TorBox.", "Vyber menší, alebo nastav najväčšiu veľkosť v nastaveniach."],
      rdrate: ["Real-Debrid odmietol, priveľa požiadaviek.", "Počkaj pár minút. Počítajú sa aj iné aplikácie s tým istým kľúčom."],
      rdactive: ["V Real-Debride sa sťahuje priveľa torrentov naraz.", "Počkaj, kým sa niečo dokončí, alebo niečo v Real-Debride zmaž."],
      rdtraffic: ["Dáta v Real-Debride sú vyčerpané.", "Skontroluj svoj účet Real-Debrid. Dovtedy skús iný torrent."],
      rdfair: ["Real-Debrid ťa obmedzil pre priveľké používanie.", "Skontroluj svoj účet Real-Debrid a skús to neskôr."],
      names: ["Wikidata odmietla, priveľa požiadaviek. Niektoré české a slovenské názvy môžu chýbať.", "Stačí počkať. Pomôže aj vlastný kľúč TMDB v nastaveniach, názvy sú aj tam."],
      other: ["Server odmietol, priveľa požiadaviek.", "Počkaj pár minút. Coconut zatiaľ pokračuje bez neho."],
    },
  },
  en: {
    bar: {
      unknown: () => "not known yet, nothing was asked since the server started.",
      ok: (x) => `answers normally, last time at ${x.at}.`,
      limited: (x) => x.left ? `refuses since ${x.since}. Coconut may ask again in ${x.left}. The real end is not known.` : `last refused at ${x.at}. If it still does is not known, press Check now.`,
      refused: (x) => `refused access at ${x.at}. It did not say for how long.`,
    },
    checkTitle: "Is SKTorrent refusing me now?", checkAbout: "It asks only when you press it, with one small request. While SKTorrent refuses, it sends nothing.", check: "Check now", checking: "Checking...", again: (x) => `Try again after ${x}.`,
    guest: "Without a login", login: (n) => (n ? `Login ${n}` : "With your login"),
    health: {
      ok: ["No, SKTorrent answers normally."],
      limited: ["Yes, SKTorrent refuses now: too many requests.", "Coconut waits and sends nothing."],
      used: ["Not checked. Coconut has used its own searches for this minute.", "It does not mean that SKTorrent refuses."],
      refused: ["Yes, SKTorrent refuses access.", "It can be a ban. Open SKTorrent in a browser and see what it says."],
      broken: ["SKTorrent has a problem.", "It is not a ban, try later."],
      odd: ["SKTorrent answered, but without torrents.", "Open SKTorrent in a browser and see what it says. It can be a ban or maintenance."],
      slow: ["SKTorrent did not answer in time.", "Try later."],
      down: ["Cannot connect to SKTorrent.", "Check your internet, or SKTorrent is down."],
    },
    asked: { title: "Requests to SKTorrent", lately: (n) => `in the last minute: ${n}`, why: { play: "playback", typing: "typing in search", page: "page of a title", picture: "pictures in results", list: "home screen list", check: "Check now button" } },
    about: "The latest searches and why something was not found. They are only in memory and go away when the server restarts.", onlyBad: "Only failed", keep: "How many to keep", off: "Off", back: "Settings",
    down: "The server is not answering.", empty: "Nothing yet. Open a film or an episode in Stremio.", noBad: "No failed search.", isOff: "Recording is off.",
    shown: (n) => `Shown: ${n}`, none: "Nothing found", play: "Playing", next: "Next episode", more: "Steps",
    known: ["SKTorrent does not know it, not searched", "SKTorrent knows it, searched"],
    why: { limit: "SKTorrent's limit stopped the search. Try again in a minute.", names: "Wikidata is not answering, so the Czech and Slovak names are missing. Try later.", noname: "The name of this title could not be found.", error: "The search did not finish. Try again in a minute.", nothing: "SKTorrent has nothing like this.", title: "Only torrents of other titles were found.", episode: "The title is there, but not this episode.", inside: "This episode is not in the packs that were found.", files: "Only packs that are not read yet were found. Try in a minute; the SKTorrent login is needed too.", settings: "Torrents were found, but your settings hid all of them." },
    err: { busy: "no searches left this minute", limited: "SKTorrent says too many requests", slow: "no answer in time", down: "cannot connect", later: "the rest is still being read", login: "needs the SKTorrent login" },
    step: { lastresort: "Last resort: fewer seeders or another resolution", wikidata: "Wikidata", tmdb: "TMDB", tvdb: "TVDB", realdebrid: "Real-Debrid", names: "Names", search: "Search", othername: "Another name", title: "Name fits", film: "It is a film", year: "Year fits", picture: "Resolution from MediaInfo", episode: "Episode fits", torbox: "TorBox", files: "Packs read", inside: "Episode is in the pack", words: "Blocked words", adult: "Hide 18+", lang: "Only these languages", res: "Resolution", size: "Largest size", seeds: "Fewest seeders", ready: "Only ready (cached)", all: "Found", order: "Sorted", perres: "Most per resolution", most: "Most in total" },
    flow: { gone: "Left out", left: "Remaining", none: "Nothing was left out.", result: "Result", empty: "Nothing remained." }, sort: { ready: "cached", quality: "resolution", lang: "language", seeds: "seeders", size: "size" },
    of: (n, of) => `${n} of ${of}`, found: (n) => `${n} torrents`,
    state: { link: "It plays.", rad: "It waits in the queue because TorBox is full. It starts by itself when a place is free.", nove: "It is added, looking for a source.", subor: "No source was found. Log in to SKTorrent in the settings.", hlada: "Nobody who shares this torrent was found.", pridany: "It is added.", busy: "It is downloading.", nofile: "It is not certain that this film or episode is in the torrent.", refused: "Real-Debrid refuses this torrent.", failed: "It failed." },
    helps: "What helps: ", limitTitle: "Limit", times: (n) => `${n} times in the last minutes`, wait: (n) => `Waiting ${n < 90 ? `${n} s` : `${Math.round(n / 60)} min`}.`,
    limit: {
      guest: [(n) => `Without a login only ${n} searches a minute are possible, and they are used up.`, "Log in to SKTorrent in the settings, then more searches are possible. Or wait a minute."],
      account: [(n) => `${n} searches a minute are possible, and they are used up.`, "Wait a minute. If more people use Coconut, each should have their own SKTorrent login."],
      own: [(n) => `This server allows ${n} searches a minute, and they are used up.`, "Wait a minute. SEARCH_LIMIT on the server sets this limit."],
      guest429: ["SKTorrent refused, too many requests without a login.", "Log in to SKTorrent in the settings. People without a login share one limit, also with other addons on this server."],
      account429: ["SKTorrent refused, too many requests from this login.", "Just wait, Coconut then goes on by itself. If it happens again, do not use the same login in another addon at the same time."],
      own429: ["SKTorrent refused, too many requests.", "SEARCH_LIMIT is set on the server. Lower it or remove it."],
      login: ["Too many attempts to log in to SKTorrent.", "Wait 10 minutes and check the name and password."],
      list: ["A list is not loaded yet, because the searches on SKTorrent are used up.", "Open it again in a minute. It is faster with an SKTorrent login."],
      tbrate: ["TorBox refused, too many requests.", "Wait a few minutes. If it happens again, turn off Prepare the next episode. Other apps with the same key count too."],
      tbmonth: ["The monthly limit of your TorBox plan is used up.", "Wait for the next month or choose a higher plan."],
      tbcool: ["TorBox lets you add another torrent only after a break.", "Try later. Your TorBox account shows how long it takes."],
      tbactive: ["All download places in TorBox are taken.", "Wait until something finishes, or delete something in TorBox."],
      tbsize: ["The torrent is bigger than your TorBox plan allows.", "Choose a smaller one, or set the largest size in the settings."],
      rdrate: ["Real-Debrid refused, too many requests.", "Wait a few minutes. Other apps with the same key count too."],
      rdactive: ["Too many torrents are downloading in Real-Debrid at once.", "Wait until something finishes, or delete something in Real-Debrid."],
      rdtraffic: ["Your Real-Debrid traffic is used up.", "Check your Real-Debrid account. Until then try another torrent."],
      rdfair: ["Real-Debrid limited you because of heavy use.", "Check your Real-Debrid account and try later."],
      names: ["Wikidata refused, too many requests. Some Czech and Slovak names may be missing.", "Just wait. Your own TMDB key in the settings helps too, it also has the names."],
      other: ["The server refused, too many requests.", "Wait a few minutes. Coconut goes on without it for now."],
    },
  },
};
// Slovak, or English when it was chosen on the settings page
let lang = "sk";
try { if (localStorage.getItem("page") === "en") lang = "en"; } catch { /* private window */ }
const t = all[lang];
let data = null, version = "", drawn = "";
const open = new Set();

function el(tag, props, ...children) {
  const e = Object.assign(document.createElement(tag), props);
  e.append(...children);
  return e;
}
const reason = (e) => t.err[e] || e;

// A left out torrent with what it has: "Name · 👥 0".
const withValues = (s) => (s.names || []).map((n, i) => (s.values?.[i] ? `${n} · ${s.values[i]}` : n));

function stepLine(s) {
  const name = t.step[s.what] || s.what;
  let text = s.text || "";
  if (s.what === "files") text = `${t.of(s.n, s.of)}, ${reason(s.error)}`;
  else if (s.error) text += `${text ? ": " : ""}${reason(s.error)}`;
  else if (s.what === "search") text += `: ${t.found(s.n)}`;
  else if (s.what === "othername") text += `: ${t.known[s.n]}`;
  else if (s.what !== "names") text += `${text ? ": " : ""}${t.of(s.n, s.of)}`;
  const li = el("li", {}, el("b", { textContent: name }), el("span", { textContent: text }));
  if (s.names?.length) li.append(el("ul", {}, ...withValues(s).map((n) => el("li", { textContent: n }))));
  return li;
}

// The way from everything that was found to the result: what each step left out and what remained.
function flow(steps) {
  const from = steps.findIndex((s) => s.what === "all");
  if (from < 0) return steps.map(stepLine);
  let now = steps[from].names || [], n = 0;
  const list = (tag, names, className) => el(tag, { className }, ...names.map((x) => el("li", { textContent: x })));
  const row = (title, count, ...parts) => el("li", { className: "flow" }, el("h3", {}, el("span", { textContent: title }), el("span", { textContent: count })), ...parts);
  const out = steps.slice(0, from).map(stepLine);
  for (const s of steps.slice(from)) {
    const names = s.names || [], title = `${++n}. ${t.step[s.what] || s.what}`;
    if (s.what === "all") { out.push(row(title, names.length, list("ol", now, "left"))); continue; }
    if (s.what === "order") {
      now = names;
      out.push(row(`${title}: ${s.text.split(", ").map((x) => t.sort[x] || x).join(", ")}`, now.length, list("ol", now, "left")));
      continue;
    }
    if (s.what === "picture" || (s.error && !names.length)) { n--; out.push(stepLine(s)); continue; }
    const gone = [...names], before = now.length;
    now = now.filter((x) => { const i = gone.indexOf(x); if (i >= 0) gone.splice(i, 1); return i < 0; });
    const head = `${title}${s.text ? `: ${s.text}` : ""}${s.error ? ` (${reason(s.error)})` : ""}`;
    if (!names.length) { out.push(row(head, now.length, el("p", { textContent: t.flow.none }))); continue; }
    out.push(row(head, `${before} → ${now.length}`, el("b", { textContent: `${t.flow.gone}: ${names.length}` }), list("ul", withValues(s), "gone"), el("b", { textContent: `${t.flow.left}: ${now.length}` }), list("ol", now, "left")));
  }
  out.push(row(t.flow.result, now.length, now.length ? list("ol", now, "left") : el("p", { textContent: t.flow.empty })));
  out.at(-1).classList.add("result");
  return out;
}

// A limit: who refused, why, and what helps.
function limitCard(x) {
  const [what, help] = t.limit[x.why] || t.limit.other;
  const small = [x.count > 1 ? t.times(x.count) : "", x.wait ? t.wait(x.wait) : ""].filter(Boolean).join(". ");
  const body = el("div", {}, el("h2", { textContent: `${t.limitTitle}: ${x.title}` }), el("p", { className: "why", textContent: typeof what === "function" ? what(x.most) : what }), el("p", { className: "help" }, el("b", { textContent: t.helps }), help));
  if (small) body.append(el("p", { className: "result", textContent: small }));
  return el("article", { className: "yellow" }, clock(x), body);
}

const clock = (x) => el("time", { textContent: new Date(x.time).toLocaleTimeString(lang === "en" ? "en-GB" : lang) });
const bad = (x) => x.kind === "limit" || (x.kind === "search" ? !x.shown : !!x.error);

function card(x) {
  if (x.kind === "limit") return limitCard(x);
  const failed = bad(x);
  const text = x.kind === "search" ? (x.shown ? t.shown(x.shown) : t.none) : x.kind === "next" ? t.next : t.play;
  const body = el("div", {}, el("h2", { textContent: x.title }), el("p", { className: "result", textContent: `${text}${x.seconds >= 0.1 ? `, ${x.seconds.toFixed(1)} s` : ""}` }));
  const why = x.kind === "search" ? t.why[x.why] : t.state[x.why];
  if (why) body.append(el("p", { className: "why", textContent: why }));
  if (x.error) body.append(el("p", { textContent: reason(x.error) }));
  if (x.steps.length) {
    const d = el("details", { open: failed !== open.has(x.id) }, el("summary", { textContent: t.more }), el("ul", { className: "steps" }, ...flow(x.steps)));
    d.querySelector("summary").onclick = () => { open.has(x.id) ? open.delete(x.id) : open.add(x.id); };
    body.append(d);
  }
  return el("article", { className: failed ? "pink" : "green" }, clock(x), body);
}

// What counted in the limit of searches and what it was for. The minute is counted by the clock of the server.
function askedCard(list) {
  const lately = list.filter((x) => x.error !== "busy" && x.time > Date.now() + ahead - 60000).length;
  const rows = list.map((x) => el("li", {}, el("b", { textContent: `${hour(x.time)} ${t.asked.why[x.why] || x.why}` }),
    el("span", { textContent: [x.what, x.error ? reason(x.error) : x.found >= 0 ? t.found(x.found) : ""].filter(Boolean).join(" · ") })));
  const d = el("details", { open: open.has("asked") }, el("summary", { textContent: `${t.asked.title}: ${list.length}, ${t.asked.lately(lately)}` }), el("ul", { className: "steps" }, ...rows));
  d.querySelector("summary").onclick = () => { open.has("asked") ? open.delete("asked") : open.add("asked"); };
  return el("article", { className: "yellow" }, clock(list[0]), el("div", {}, d));
}

function draw() {
  const only = $("onlyBad").checked, list = data.list.filter((x) => !only || bad(x));
  const asked = data.asked || [];
  const key = only + "|" + data.keep + "|" + list.map((x) => x.id).join() + "|" + asked.length + "|" + asked[0]?.time;
  if (key === drawn) return; // do not disturb selected text
  drawn = key;
  $("keep").replaceChildren(...data.choices.map((n) => el("option", { value: n, textContent: n || t.off })));
  $("keep").value = data.keep;
  $("list").replaceChildren(...(asked.length ? [askedCard(asked)] : []), ...(list.length ? list.map(card) : [el("p", { className: "empty", textContent: !data.keep ? t.isOff : data.list.length ? t.noBad : t.empty })]));
}

async function load() {
  if (document.hidden) return;
  try {
    const r = await fetch(`/debug/data?version=${encodeURIComponent(version)}`, { cache: "no-store" });
    if (!r.ok) throw new Error(r.status);
    $("state").textContent = "";
    if (r.status === 204) return;
    data = await r.json();
    version = data.version;
    draw();
  } catch { $("state").textContent = t.down; }
}

const hour = (x) => new Date(x).toLocaleTimeString(lang === "en" ? "en-GB" : lang, { hour: "2-digit", minute: "2-digit", second: "2-digit" });
const colour = { ok: "green", limited: "pink", refused: "pink" };

// Does SKTorrent refuse us right now? Only when somebody presses the button.
$("check").onclick = async () => {
  $("check").disabled = true; $("check").textContent = t.checking;
  try {
    const r = await fetch("/debug/check", { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" });
    if (!r.ok) throw new Error(r.status);
    const list = await r.json(), many = list.length > 1;
    $("checked").replaceChildren(...list.map((x) => {
      const [what, more] = t.health[x.state], who = x.login ? t.login(many ? x.login : 0) : t.guest;
      const small = [more, x.until ? t.again(hour(x.until)) : "", x.code ? `HTTP ${x.code}.` : ""].filter(Boolean).join(" ");
      return el("li", { className: colour[x.state] || "yellow" }, el("b", { textContent: `${who}: ` }), `${what} ${small} (${hour(x.time)})`.replace("  ", " "));
    }));
  } catch { $("checked").replaceChildren(el("li", { className: "pink", textContent: t.down })); }
  $("check").disabled = false; $("check").textContent = t.check;
  load(); loadKnown();
};

// The line at the bottom, only when something is wrong: what Coconut already knows about SKTorrent. It asks only our own server.
let known = null, ahead = 0; // ahead: how much the clock of the server differs from ours
function drawKnown() {
  if (!known) return;
  const now = Date.now() + ahead, many = known.length > 1;
  const wrong = known.filter((x) => !["ok", "unknown"].includes(x.state) && !(x.state === "limited" && x.until <= now));
  $("known").replaceChildren(...wrong.map((x) => {
    const s = Math.ceil((x.until - now) / 1000), left = s > 0 ? `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}` : "";
    const say = t.bar[x.state], who = many ? t.login(x.login) : "", y = { left, at: hour(x.time), since: hour(x.since) };
    const colour = { ok: "green", limited: left ? "pink" : "yellow", refused: "pink", unknown: "" }[x.state] ?? "yellow";
    return el("p", { className: colour }, el("b", { textContent: say ? `SKTorrent${who && `, ${who}`}: ` : who && `${who}: ` }), say ? say(y) : `${t.health[x.state][0]} (${y.at})`);
  }));
}
async function loadKnown() {
  if (document.hidden) return;
  try {
    const r = await fetch("/debug/known", { cache: "no-store" });
    if (!r.ok) return;
    const x = await r.json();
    known = x.list; ahead = x.now - Date.now();
    drawKnown();
  } catch { /* load() says that the server is down */ }
}

document.documentElement.lang = lang;
for (const k of ["checkTitle", "checkAbout", "check"]) $(k).textContent = t[k];
$("about").textContent = t.about; $("onlyBadText").textContent = t.onlyBad; $("keepText").textContent = t.keep; $("back").textContent = t.back;
$("onlyBad").onchange = () => data && draw();
$("keep").onchange = async () => {
  await fetch("/debug/keep", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ keep: Number($("keep").value) }) }).catch(() => {});
  load();
};
document.addEventListener("visibilitychange", () => { load(); loadKnown(); });
load(); loadKnown();
setInterval(() => { load(); loadKnown(); }, 3000);
setInterval(drawKnown, 1000);
