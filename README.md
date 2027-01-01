![Coconut for SKTorrent](logo/header.png)

Nový addon pre Stremio a Nuvio, ktorý hľadá filmy a seriály na SKTorrente. [English below](#english)

Vychádza z addonu [Cz-SkTorrent-Stremio-Addon](https://github.com/ZASAonSK/Cz-SkTorrent-Stremio-Addon) od ZASAonSK, konkrétne z [verzie od Judzima](https://github.com/Judzim/Cz-SkTorrent-Stremio-Addon), ale je celý prepísaný do Go a pribudlo veľa nových funkcií. Tu sú tie najdôležitejšie:

- **TorBox, Real-Debrid alebo P2P.** Na P2P netreba žiadnu platenú službu.
- **Výsledky už od tretieho písmena.** V hľadaní Stremia a Nuvia vidíš filmy a seriály zo SKTorrentu, už kým píšeš. Píš pokojne aj pomaly ovládačom na TV, limit hľadaní ti to neminie. Zapni „Výsledky v hľadaní Stremia“.
- **Otvoriť podľa ID.** Addon nevie nájsť tvoj torrent? Do hľadania napíš `skt-` a ID torrentu, alebo vlož celú adresu zo SKTorrentu. Otvorí sa presne ten. Najprv zapni „Výsledky v hľadaní Stremia“.
- **Nájde aj lokálne veci.** Hľadá podľa ČSFD a podľa slovenských, českých a anglických názvov. Netreba žiadne API kľúče.
- **Správna epizóda z balíka.** Keď si nie je istý, radšej neprehrá nič ako zlú epizódu. Rovnako vyberie správny film z balíka ako „Matrix 1-3“. Keď otvoríš celý balík, ukáže jeho filmy a vyberieš si.
- **Torrent ešte nie je v TorBoxe?** Začne ho sťahovať a vo videu ukáže, koľko je hotovo a koľko ešte zostáva.
- **Zoznamy na domovskej obrazovke.** Nové, populárne a najsťahovanejšie filmy, seriály a dokumenty, k tomu rozprávky a šport. S vlastným kľúčom TMDB si môžeš pridať aj **CZ/SK filmy**: české a slovenské filmy zo zoznamu na TMDB, zoradené podľa hodnotenia, dátumu, hlasov alebo popularity. Pri zozname sa dá nastaviť vekové obmedzenie (filmy bez známeho veku sa ukážu aj vtedy). Tieto filmy majú v Nuviu aj vlastnú kartu filmu (popis, obrázky, herci s fotkami, vekové obmedzenie, ak ho ČSFD alebo TMDB má); ak máš iný doplnok s kartami filmov vyššie v poradí, použije sa ten.
- **Filtre a zoradenie.** Jazyk, kvalita, veľkosť, seederi, slová, ktoré nechceš vidieť.
- **Výsledky podľa teba.** Zmeníš si poradie, text aj emoji.
- **Záloha nastavení.** Uložíš si ich do súboru a načítaš inde. Kľúče a prihlásenie v ňom nie sú, kým ich sám nepridáš.
- **Debug.** Povie, prečo sa niečo nenašlo a čo pomôže. Jedným tlačidlom zistíš, či ťa SKTorrent práve neodmieta.

Prečo Go? Je ľahký na pamäť aj procesor (na mojom serveri asi 15 MB RAM, keď nič nerobí) a je to jeden súbor pre Windows, Linux aj Mac. Nič netreba inštalovať.

## Spustenie

Stiahni si súbor pre svoj systém z [Releases](../../releases/latest):

| Systém | Súbor |
|---|---|
| Windows | `coconut-windows-amd64.zip` |
| Windows na ARM | `coconut-windows-arm64.zip` |
| Linux | `coconut-linux-amd64.tar.gz` |
| Raspberry Pi a iné ARM | `coconut-linux-arm64.tar.gz`, 32-bit: `coconut-linux-armv7.tar.gz` |
| Mac (M1 a novší) | `coconut-macos-arm64.tar.gz` |
| Mac (Intel) | `coconut-macos-amd64.tar.gz` |

Rozbaľ ho, spusti `coconut` a otvor http://localhost:7100/configure. Stránka ťa prevedie zvyškom. Ako vyzerá a čo všetko sa dá nastaviť, uvidíš [na obrázku nižšie](#všetky-nastavenia).

Počítač musí byť zapnutý, kým pozeráš.

**Aktualizácia:** keď vyjde nová verzia, hore na stránke s nastaveniami pribudne tlačidlo „Aktualizovať“. Coconut si ju stiahne, overí a spustí sa znova, nastavenia ostanú. Predošlá verzia ostane vedľa ako `coconut.old`. Kto chce novinky skôr, zapne si na tej stránke „Ponúkať beta verzie“. Keď podržíš tlačidlo s verziou, novú verziu skontroluje hneď. Verziu 0.1.1 a staršie treba ešte raz vymeniť ručne.

Súbory nie sú podpísané, takže systém sa môže prvýkrát sťažovať:

- Windows: Ďalšie informácie, potom Napriek tomu spustiť.
- Mac: `xattr -d com.apple.quarantine coconut`

Ak máš `ffmpeg`, video pri sťahovaní ukazuje priebeh naživo. Bez neho uvidíš jednoduchšie.

<details>
<summary>Možnosti</summary>

Nastavujú sa ako premenné prostredia.

| Názov | Predvolené | |
|---|---|---|
| `PORT` | 7100 | http |
| `HTTPS_PORT` | 7543 | https pre domácu sieť, 0 ho vypne |
| `DATA_DIR` | `coconut` v priečinku s nastaveniami používateľa | nastavenia vrátane kľúčov a prihlásenia na SKTorrent, nikomu ho nedávaj |
| `PUBLIC_URL` | | adresa, ak ho púšťaš aj pre iných |
| `LAN_IP` | nájde si ju sám | adresa v sieti, hodí sa v Dockeri |
| `SEARCH_LIMIT` | 4, s prihlásením od 9 | hľadania na SKTorrente za minútu, 0 je bez limitu. Bez tejto premennej si prihlásený účet hľadá vlastný limit: po minúte bez odmietnutia skúsi o jedno viac (najviac 30), po odmietnutí uberie. Pri priveľa hľadaniach ťa SKTorrent zablokuje |
| `LIVE_VIDEO` | zapnuté | 0 vypne priebeh naživo |
| `UPDATE_CHECK` | zapnuté | 0 vypne zisťovanie novej verzie na GitHube aj tlačidlo „Aktualizovať“ |
| `LOCAL_IP_DOMAIN` | local-ip.medicmobile.org | služba, ktorá dáva domácim adresám https |

</details>

## Kompilácia

Treba Go 1.25 alebo novšie.

    git clone https://github.com/nairdam88/coconut-for-sktorrent
    cd coconut-for-sktorrent
    go build -o coconut .

`./build.sh` ho zostaví pre všetky systémy do priečinka `dist/`. Testy: `go test ./...`

Kód je v priečinku `internal`, každá časť má svoj priečinok, a stránky sú v priečinku `web`.

## Dobré vedieť

- P2P funguje dobre len pri torrentoch, ktoré majú dosť seederov.
- Real-Debrid ešte nie je vyskúšaný so skutočným účtom. Ak ho máš, napíš mi, ako to ide.

## Podpora

Ak sa ti Coconut páči, môžeš ma podporiť na [Ko-fi](https://ko-fi.com/nairdam).

## Dôležité

Coconut neukladá, nehostuje ani nezdieľa žiadne filmy ani seriály a nie sú ani v tomto repozitári. Len pomáha hľadať na SKTorrente. Čo si tam otvoríš, je tvoja voľba a tvoja zodpovednosť. Odporúčam len obsah, ktorý sa smie voľne šíriť.

Je to neoficiálny addon a nemá nič spoločné so SKTorrentom, Stremiom, Nuviom, TorBoxom ani Real-Debridom.

## Licencia

[GNU AGPL v3](LICENSE). Založené na TorrentSK, Copyright (C) 2025 Matej Suchon, v decembri 2026 prepísané do Go. Ak ho zmeníš a púšťaš pre iných, musíš im dať aj svoj zdrojový kód.

Písmo Overpass má [vlastnú licenciu](web/overpass-license.txt).

## Všetky nastavenia

Stačia prvé 4 kroky, všetko pod nimi je voliteľné.

![Celá stránka s nastaveniami](docs/nastavenia.png)

## Počas čakania

Keď torrent ešte nie je v TorBoxe, vo videu vidíš, koľko je už stiahnuté a ako dlho to ešte potrvá.

<img src="docs/cakanie.png" width="600" alt="Pes s kokosom pri televízore, vedľa neho 0,6 %, zostávajúci čas a rýchlosť sťahovania">

## English

Coconut is an addon for Stremio and Nuvio that finds Czech and Slovak films and shows on SKTorrent. It plays them through TorBox, Real-Debrid or P2P.

It is based on [Cz-SkTorrent-Stremio-Addon](https://github.com/ZASAonSK/Cz-SkTorrent-Stremio-Addon) by ZASAonSK, through [Judzim's version](https://github.com/Judzim/Cz-SkTorrent-Stremio-Addon), and rewritten in Go.

Download the file for your system from [Releases](../../releases/latest), run it and open http://localhost:7100/configure. The settings page starts in Slovak, press English at the top. When a new version comes out, "Update now" at the top of that page installs it (not in 0.1.1 and older, replace those by hand once).

Turn on "Results in Stremio search" and SKTorrent's films and shows appear while you type, from the third letter. Typing slowly with a TV remote is fine, it doesn't use up your searches. Can't find a torrent? Search for `skt-` and the torrent ID.

Coconut doesn't store or share any films, it only helps you search. What you open is your choice and your responsibility.
