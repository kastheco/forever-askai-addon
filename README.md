<p align="center">
  <img src="docs/assets/banner.webp" alt="ask ai. a giant owl with round glasses leans down from a mossy arch and whispers directions to a small traveller with a lantern." width="100%">
</p>

<h3 align="center">ask a question inside World of Warcraft: Forever, get an answer that knows where you're standing</h3>

<p align="center">
  <a href="#-start">start</a> ·
  <a href="#-ask">ask</a> ·
  <a href="#-your-other-addons">your other addons</a> ·
  <a href="#-before-you-use-it">before you use it</a> ·
  <a href="docs/guide.md">guide</a>
  <br><br>
  <img src="https://img.shields.io/badge/wow_forever-1.60.1-d63e28?style=flat-square&amp;labelColor=131737" alt="made for wow forever 1.60.1">
  <img src="https://img.shields.io/badge/builds_for-linux_·_windows_·_mac-d63e28?style=flat-square&amp;labelColor=131737" alt="builds for linux, windows and mac">
  <a href="docs/guide.md#pick-a-model"><img src="https://img.shields.io/badge/thinks_with-gpt--6.1_terra-7c5fb0?style=flat-square&amp;labelColor=131737" alt="thinks with gpt-6.1 terra"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-mit-7c5fb0?style=flat-square&amp;labelColor=131737" alt="mit license"></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-reduced-motion: reduce)" srcset="docs/assets/demo-still.webp">
    <img src="docs/assets/demo.webp" alt="someone asks how much leather it takes to get from 93 to 150. the answer lists the steps, two places and six items with prices, 6g 61s in total. they save the shopping list, set a waypoint and add a second stop." width="100%">
  </picture>
</p>

<table>
  <tr>
    <td width="33%" align="center" valign="top">
      <img src="docs/assets/where.webp" alt="the owl leans over a map and points at the spot where the traveller stands" width="100%"><br>
      <strong>it knows your spot</strong><br>
      your faction, level, professions and quests go along, so "closest" means closest to you.
    </td>
    <td width="33%" align="center" valign="top">
      <img src="docs/assets/prices.webp" alt="the owl counts coins on an abacus behind a market stall with leather, thread and vials" width="100%"><br>
      <strong>it shops at your prices</strong><br>
      every item with its amount and what it costs on your own auction house.
    </td>
    <td width="33%" align="center" valign="top">
      <img src="docs/assets/route.webp" alt="the traveller follows a glowing arrow along a road from flag to flag, the owl flies ahead" width="100%"><br>
      <strong>it walks you there</strong><br>
      one click points the arrow. add more stops, and it moves on when you arrive.
    </td>
  </tr>
</table>

- **quick when it can be.** a repair, a bank or a vendor takes 2 to 3 seconds, straight from the game's data. what needs the web takes about 7 to 14.
- **it checks itself.** a position it didn't look up never gets a waypoint button, and it tells you when it isn't sure.
- **close it and keep playing.** the answer comes anyway, and the last 30 stay a click away.
- **or just say it.** a second key [starts your dictation app](docs/guide.md#say-it-instead).

<p align="center"><img src="docs/assets/road.svg" alt="" width="100%"></p>

## <img src="docs/assets/wink.webp" alt="" width="34" align="top"> start

addons can't reach the internet, so there are two halves: the addon, and a small helper that runs next to the game. you need [omp](https://omp.sh), which talks to the ai, and [go](https://go.dev/dl/) 1.25 or newer to build the helper.

```bash
omp login
git clone https://github.com/kastheco/forever-askai-addon
cd forever-askai-addon
go build -o askai .
./askai -wow "/path/to/World of Warcraft"
```

it installs the addon and remembers the folder, so from then on it's just `./askai`.

now **restart the game**, all the way, so it sees the new files. keep the helper open while you play.

**so far it's only been played on linux.** it builds for windows and mac too, but nobody has tried it there. on windows, name it `askai.exe`.

<p align="center"><img src="docs/assets/road.svg" alt="" width="100%"></p>

## <img src="docs/assets/wow.webp" alt="" width="34" align="top"> ask

press **ctrl+shift+a**, or type `/ask` and your question.

> where's the closest place to buy empty vials?
>
> how do i get to booty bay?
>
> my leatherworking is 93. what do i buy to get to 150 the cheapest way?
>
> where do i go to train past 150?

`set waypoint` goes there now. `+` adds a place as the next stop, also from an older answer. hover an item for its tooltip, shift-click to link it in chat. [everything it can do](docs/guide.md#the-overlay)

## <img src="docs/assets/grin.webp" alt="" width="34" align="top"> your other addons

none of these are needed, and each one makes it better:

| | |
| --- | --- |
| [Forever Enhanced](https://www.curseforge.com/wow/addons/forever-enhanced) | what every npc sells, teaches and repairs, where things drop, and what recipes take. **get this one,** it's where the 2-second answers come from. |
| [Auctionator](https://www.curseforge.com/wow/addons/auctionator) | your prices, and a button that saves the items as a shopping list. scan now and then, old prices are marked. |
| [TomTom](https://www.curseforge.com/wow/addons/tomtom) | the arrow. without it, you get the game's own map pin. |

## <img src="docs/assets/sleepy.webp" alt="" width="34" align="top"> before you use it

Blizzard hasn't approved this kind of tool. it never presses a key for you and never touches the game's memory, but **use it at your own risk**.

your question goes to the ai with your character's level, class, place, money, professions and quests. never its name. [the whole list](docs/guide.md#what-it-sends)

<br>

<p align="center">
  <sub>presented by <a href="https://kasthe.co">kas</a> · <a href="LICENSE">mit</a> · a fan project, not made or endorsed by Blizzard</sub>
</p>
