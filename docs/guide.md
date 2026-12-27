# the guide

everything the [front page](../README.md) leaves out.

**set it up:** [the helper](#the-helper) · [pick a model](#pick-a-model) · [updates](#updates)<br>
**use it:** [the overlay](#the-overlay) · [routes](#routes) · [prices and shopping](#prices-and-shopping) · [say it instead](#say-it-instead)<br>
**good to know:** [what it sends](#what-it-sends) · [how it works](#how-it-works) · [when nothing comes back](#when-nothing-comes-back) · [work on it](#work-on-it)

<p align="center"><img src="assets/road.svg" alt="" width="100%"></p>

## the helper

one program, no setup file to write. what you pass once is remembered:

| | |
| --- | --- |
| `-wow` | your World of Warcraft folder. a wine prefix works too. it's found by itself in the usual places. |
| `-model` | [which ai](#pick-a-model) |
| `-dictate` | [your dictation app](#say-it-instead) |
| `-install` | install or update the addon, then stop |

the settings are in `askai/config.json` in your system's settings folder: `~/.config` on linux, `%AppData%` on windows, `~/Library/Application Support` on a mac. next to it, `recent.json` has the last 20 answers, for a desktop widget to show.

run one copy. two would both answer every question.

## pick a model

it asks gpt-6.1 terra on medium effort. any other model [omp](https://omp.sh) has works too:

```bash
./askai -model openai-codex/gpt-6-luna:medium
```

the part after the colon is the effort. leave terra off low: it scores below no reasoning at all on [Artificial Analysis](https://artificialanalysis.ai/models/gpt-6-1-terra). when terra has no room, luna is set to answer instead.

omp uses whatever you're logged in to, so that's also who you pay.

## updates

```bash
git pull && go build -o askai . && ./askai
```

then restart the game. a `/reload` is enough when no files were added.

<p align="center"><img src="assets/road.svg" alt="" width="100%"></p>

## the overlay

| | |
| --- | --- |
| **ctrl+shift+a** | opens it. change the key in options, keybindings, addons. it's only taken if nothing else uses it. |
| `/ask` | the same. with a question behind it, it asks right away. |
| **esc** | closes it. an answer that's still on its way keeps coming. |
| `<` `>` | page through the last 30 answers, kept per character |
| **clear** | empties the view. the answer stays, page back to see it. |

in a fight, the text box lets go of the keyboard, so your keys work.

## routes

**set waypoint** goes there now. if the place is already a later stop, it moves to the front. any other place starts a new route.

`+` shows up once a waypoint is set, and adds a place to the end. `-` takes it out. stops can come from different answers.

the arrow moves on when you get within 15 yards of a stop. to skip one, remove its waypoint. the route survives a `/reload`.

## prices and shopping

prices come from Auctionator while you play, so a scan counts right away. where you've seen a vendor sell something, it's the vendor's price.

for a question about a profession, the helper works out what each craft costs you before the ai picks a route. the materials per craft are exact. the skill each recipe needs isn't in the game's data, so that part comes from guides, and skill-ups are luck. treat the amounts as a good estimate and buy in two rounds.

the total uses the cheapest listing of each item. buying hundreds costs a bit more, because the cheap ones run out.

**shopping list** saves the items with their amounts as "Ask AI" in Auctionator's shopping tab. the next one replaces it, your other lists stay as they are.

## say it instead

off by default. this adds a second key, **ctrl+shift+s**, that opens the overlay and starts [hyprwhspr](https://github.com/goodroot/hyprwhspr):

```bash
./askai -dictate "hyprwhspr record"
```

stop it with your usual key, it pastes into the text box, and enter asks. closing the overlay or typing instead cancels the recording. ctrl+shift+a never records, and nothing records in combat.

any program works if it takes `start` and `cancel` as its last word and pastes with ctrl+v, or cmd+v on a mac. `-dictate ""` turns it off. restart the helper and `/reload` after a change.

**it types a `v` instead of pasting?** then the game is a native wayland window under Hyprland, and wine doesn't see the ctrl key Hyprland sends. set `"hyprland_paste_backend": "ydotool"` in hyprwhspr's config and restart it.

<p align="center"><img src="assets/road.svg" alt="" width="100%"></p>

## what it sends

| to the ai | |
| --- | --- |
| **your character** | level, race, class, faction, money, professions |
| **where you are** | zone, position, hearthstone, known flight paths |
| **your quests** | their titles, and the objectives of those you ask about |
| **your prices** | only for a profession's materials, and only when you ask about that profession |

your character's name isn't in it. flight paths are known once you've opened a flight map.

the ai can search the web with exa, and nothing else: no files, no commands, none of your omp extensions or memory.

## how it works

- **out of the game:** the addon draws your question as a small block of squares in the top-left corner for a few frames, and takes a screenshot. the helper reads it and deletes it. your own screenshots are left alone, and your screenshot format is put back.
- **the answer:** the helper looks up what you named in Forever Enhanced's data and measures the distances itself. then it asks the ai, and checks what comes back: where the data knows a place, its position is used, not the ai's.
- **back into the game:** the answer is written as a font. the addon reads one twice a second while it waits, by measuring how wide its characters are. the game reads each font file once until it's restarted, so there are 4096 of them, enough for about 34 minutes of waiting.

if the fonts don't load, it falls back to 20 small addons, listed under Ask AI in your addon list. those are checked less often and need a `/reload` once they run out.

## when nothing comes back

| it says | do this |
| --- | --- |
| no sign of the helper app yet | start the helper. if it runs, close it and start it again, it may be older than the addon. |
| the answer slots aren't installed | run the helper, then restart the game, all the way |
| out of answer slots | press **reload ui**, your answer is there afterwards. it means the fonts didn't load, and a restart of the game usually brings them back. |
| omp isn't installed | install [omp](https://omp.sh) and start the helper again |
| the ai said: … | that's from omp. often it's a login that ran out: `omp login`. |

## work on it

```bash
go test ./...    # the real addon in a stand-in game. needs lua5.1
./build.sh       # the helper for every system, into dist/
```

`prompt.txt` is what the ai is told, and `schema.json` is what it has to answer with. `docs/demo.html` is the moving picture on the front page, and `scripts/film-demo.py` films it.

`zones.csv` comes from the client's UiMap and UiMapAssignment tables, build 1.60.1.71619.

[wow-ai](https://github.com/chelinho139/wow-ai) and its contributors worked out the screenshot route and the slot addons. [wow-forever-codex](https://github.com/0xInuarashi/wow-forever-codex) found that fonts can carry answers, and measured when the game reads them. [forever-ai-companion](https://github.com/lucasmenares/forever-ai-companion) showed which client calls give useful context.
