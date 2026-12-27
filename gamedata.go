package main

import (
	_ "embed"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// zones.csv: map id, name, continent, then the zone's world bounds (min x, min y,
// max x, max y), from the client's UiMap and UiMapAssignment tables.
//
//go:embed zones.csv
var zonesCSV string

type zone struct {
	id                     int
	name                   string
	continent              string
	minX, minY, maxX, maxY float64
}

type spot struct {
	zone *zone
	x, y float64 // 0 to 100
}

// yards is the straight-line distance, or -1 when there is no telling (another
// continent, an unknown position).
func (a spot) yards(b spot) float64 {
	if a.zone == nil || b.zone == nil || a.zone.continent != b.zone.continent {
		return -1
	}
	ax, ay := a.world()
	bx, by := b.world()
	return math.Hypot(ax-bx, ay-by)
}

func (s spot) world() (x, y float64) {
	z := s.zone
	return z.maxX - s.y/100*(z.maxX-z.minX), z.maxY - s.x/100*(z.maxY-z.minY)
}

type npc struct {
	name, title, friendly string
	spots                 []spot
}

type item struct {
	id, quality int
	name        string
	soldBy      []int
	droppedBy   string // "npc:chance,...", or "*"
}

type quest struct {
	name, side, startedBy, endedBy, objectives string
}

type gameData struct {
	zones       map[int]*zone
	zoneByName  map[string]*zone
	npcs        map[int]*npc
	npcByName   map[string][]*npc
	npcByTitle  map[string][]*npc
	npcByRole   map[int][]*npc // by npc flag
	items       map[string]*item
	quests      map[string][]*quest
	professions map[string]*profession
}

// What players call a service, and the npc flag of those who offer it. Titles don't
// tell: most auctioneers have none, and any kind of merchant may repair.
var roles = map[string]int{
	"repair": 16384, "repairing": 16384, "repair vendor": 16384,
	"flight master": 8, "flight path": 8, "flight point": 8,
	"inn": 128, "innkeeper": 128,
	"bank": 256, "banker": 256,
	"auction house": 4096, "auctioneer": 4096, "ah": 4096,
	"stable": 8192, "stable master": 8192,
}

// Skill line ids of the professions trainers teach.
var professionNames = map[int]string{
	129: "First Aid", 164: "Blacksmithing", 165: "Leatherworking", 171: "Alchemy", 182: "Herbalism", 185: "Cooking",
	186: "Mining", 197: "Tailoring", 202: "Engineering", 333: "Enchanting", 393: "Skinning",
}

// What trainers teach of a profession. Both lists are sorted by what it costs to learn,
// which rises with the skill needed.
type profession struct {
	recipes []recipe
	ranks   []rank // apprentice first
}

type recipe struct {
	fee          int
	makes, count int // item id, and how many one craft gives
	name         string
	needs        []need
}

type need struct {
	id, count int
	name      string
}

type rank struct {
	fee      int
	trainers []*npc // their titles don't tell what they teach
}

// price is what one of an item costs the player, in copper.
type price struct {
	each   float64
	days   int // since they last scanned it at the auction house
	vendor bool
}

func (p price) String() string {
	switch {
	case p.vendor:
		return money(p.each) + " (vendor)"
	case p.days == 0:
		return money(p.each) + " (today)"
	}
	return fmt.Sprintf("%s (%d days ago)", money(p.each), p.days)
}

func money(copper float64) string {
	c := int(math.Round(copper))
	if c < 100 {
		return fmt.Sprintf("%dc", c)
	}
	if c < 10000 {
		return fmt.Sprintf("%ds %dc", c/100, c%100)
	}
	return fmt.Sprintf("%dg %ds", c/10000, c/100%100)
}

// costOf is what the materials for one craft cost, crafting those without a price of
// their own. missing names the first one there's no price for either way.
func (p *profession) costOf(r recipe, prices map[int]price, depth int) (copper float64, missing string) {
	for _, n := range r.needs {
		each := prices[n.id].each
		if each == 0 {
			i := slices.IndexFunc(p.recipes, func(o recipe) bool { return o.makes == n.id })
			if i < 0 || depth == 0 {
				return 0, n.name
			}
			cost, missing := p.costOf(p.recipes[i], prices, depth-1)
			if missing != "" {
				return 0, missing
			}
			each = cost / float64(p.recipes[i].count)
		}
		copper += each * float64(n.count)
	}
	return copper, ""
}

// materials lists the item ids each profession's recipes need, for the addon to look up
// prices of. The names are how the addon finds them in a question: letters only.
func (g *gameData) materials() map[string]any {
	out := map[string]any{}
	for name, p := range g.professions {
		ids := []any{}
		for _, r := range p.recipes {
			for _, n := range r.needs {
				if !slices.Contains(ids, any(n.id)) {
					ids = append(ids, n.id)
				}
			}
		}
		if len(ids) > 0 {
			out[joined(name)] = ids
		}
	}
	return out
}

// joined drops the spaces too: dictation likes to write "leather working".
func joined(s string) string { return strings.ReplaceAll(fold(s), " ", "") }

var rankNames = []string{"Apprentice (skill up to 75)", "Journeyman (skill up to 150)", "Expert (skill up to 225)", "Artisan (skill up to 300)"}

// loadGameData reads the zones and, when the ForeverEnhanced addon is installed, the
// item, npc and quest data it keeps on disk. Without it the ai relies on the web.
func loadGameData(addons string) *gameData {
	g := &gameData{
		zones: map[int]*zone{}, zoneByName: map[string]*zone{}, npcs: map[int]*npc{},
		npcByName: map[string][]*npc{}, npcByTitle: map[string][]*npc{}, npcByRole: map[int][]*npc{},
		items: map[string]*item{}, quests: map[string][]*quest{}, professions: map[string]*profession{},
	}
	for line := range strings.Lines(zonesCSV) {
		f := strings.Split(strings.TrimSpace(line), ",")
		z := &zone{id: atoi(f[0]), name: f[1], continent: f[2], minX: atof(f[3]), minY: atof(f[4]), maxX: atof(f[5]), maxY: atof(f[6])}
		g.zones[z.id] = z
		g.zoneByName[fold(z.name)] = z
	}
	dir := filepath.Join(addons, "ForeverEnhancedEncyclopedia")
	records(filepath.Join(dir, "npcs.lua"), func(f []string) {
		n := &npc{name: f[1], title: f[2], friendly: f[13], spots: g.spots(f[7])}
		g.npcs[atoi(f[0])] = n
		g.npcByName[fold(n.name)] = append(g.npcByName[fold(n.name)], n)
		if n.title != "" {
			g.npcByTitle[fold(n.title)] = append(g.npcByTitle[fold(n.title)], n)
		}
		flags := atoi(f[12])
		for _, role := range []int{8, 128, 256, 4096, 8192, 16384} {
			if flags&role != 0 {
				g.npcByRole[role] = append(g.npcByRole[role], n)
			}
		}
	})
	itemNames := map[string]string{}
	records(filepath.Join(dir, "items.lua"), func(f []string) {
		itemNames[f[0]] = f[1]
		i := &item{id: atoi(f[0]), name: f[1], quality: atoi(f[2]), droppedBy: f[3]}
		for id := range strings.SplitSeq(f[6], ",") {
			if id != "" {
				i.soldBy = append(i.soldBy, atoi(id))
			}
		}
		// Several items can share a name: keep the one with something to say.
		if old := g.items[fold(i.name)]; old == nil || (len(old.soldBy) == 0 && old.droppedBy == "") {
			g.items[fold(i.name)] = i
		}
	})
	records(filepath.Join(dir, "quests.lua"), func(f []string) {
		q := &quest{name: f[1], side: f[4], startedBy: f[5], endedBy: f[6], objectives: strings.ReplaceAll(f[7], `\n`, " ")}
		g.quests[fold(q.name)] = append(g.quests[fold(q.name)], q)
	})
	records(filepath.Join(dir, "spells.lua"), func(f []string) {
		name, trainers := professionNames[atoi(f[1])], f[6]
		if name == "" || trainers == "" {
			return
		}
		p := g.professions[name]
		if p == nil {
			p = &profession{}
			g.professions[name] = p
		}
		made, count, _ := strings.Cut(f[9], ":")
		if made == "" && f[10] == "" {
			r := rank{fee: atoi(f[5])}
			for trainer := range strings.SplitSeq(trainers, ",") {
				id, _, _ := strings.Cut(trainer, ":")
				r.trainers = append(r.trainers, g.npcs[atoi(id)])
			}
			p.ranks = append(p.ranks, r)
			return
		}
		if itemNames[made] == "" || f[10] == "" {
			return
		}
		r := recipe{fee: atoi(f[5]), makes: atoi(made), count: max(1, atoi(count)), name: itemNames[made]}
		for reagent := range strings.SplitSeq(f[10], ",") {
			id, count, _ := strings.Cut(reagent, ":")
			r.needs = append(r.needs, need{atoi(id), atoi(count), itemNames[id]})
		}
		p.recipes = append(p.recipes, r)
	})
	for _, p := range g.professions {
		slices.SortStableFunc(p.recipes, func(a, b recipe) int { return a.fee - b.fee })
		slices.SortStableFunc(p.ranks, func(a, b rank) int { return a.fee - b.fee })
	}
	return g
}

// records calls fn with the tab-separated fields of every record in a data file.
// Trailing empty fields are left out of the file and added back here.
func records(path string, fn func(f []string)) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for line := range strings.Lines(string(data)) {
		if line[0] < '0' || line[0] > '9' {
			continue
		}
		f := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
		for len(f) < 14 {
			f = append(f, "")
		}
		fn(f)
	}
}

// spots reads "<map>@x,y;x,y/<map>@x,y".
func (g *gameData) spots(field string) []spot {
	var out []spot
	for part := range strings.SplitSeq(field, "/") {
		id, points, ok := strings.Cut(part, "@")
		z := g.zones[atoi(id)]
		if !ok || z == nil {
			continue
		}
		for point := range strings.SplitSeq(points, ";") {
			if x, y, ok := strings.Cut(point, ","); ok {
				out = append(out, spot{z, atof(x), atof(y)})
			}
		}
	}
	return out
}

// sighting is one npc at its spot nearest to the player.
type sighting struct {
	npc   *npc
	at    spot
	yards float64
}

func (s sighting) String() string {
	text := s.npc.name
	if s.npc.title != "" {
		text += " <" + s.npc.title + ">"
	}
	text += fmt.Sprintf(", %s (%.1f, %.1f)", s.at.zone.name, s.at.x, s.at.y)
	if s.yards >= 0 {
		return text + fmt.Sprintf(", %.0f yards away", s.yards)
	}
	return text + ", another continent or unknown distance"
}

func nearestSpot(n *npc, from spot) sighting {
	best := sighting{npc: n, yards: -1}
	for i, s := range n.spots {
		d := from.yards(s)
		if i == 0 || (d >= 0 && (best.yards < 0 || d < best.yards)) {
			best.at, best.yards = s, d
		}
	}
	return best
}

// nearest lists the npcs closest to the player, those on another continent only when
// this one has none. side: only npcs friendly to it ("A" or "H"), when given.
func nearest(npcs []*npc, from spot, side string, limit int) []sighting {
	out := byDistance(npcs, from, side)
	if far := slices.IndexFunc(out, func(s sighting) bool { return s.yards < 0 }); far > 0 {
		out = out[:far]
	}
	return out[:min(limit, len(out))]
}

// byDistance sorts the npcs by how far they are, those on another continent last.
func byDistance(npcs []*npc, from spot, side string) []sighting {
	var out []sighting
	for _, n := range npcs {
		if n != nil && len(n.spots) > 0 && strings.Contains(n.friendly, side) {
			out = append(out, nearestSpot(n, from))
		}
	}
	slices.SortStableFunc(out, func(a, b sighting) int {
		switch {
		case (a.yards < 0) != (b.yards < 0):
			if a.yards < 0 {
				return 1
			}
			return -1
		case a.yards < b.yards:
			return -1
		case a.yards > b.yards:
			return 1
		}
		return 0
	})
	return out
}

// facts lists what the data says about the things the question names.
func (g *gameData) facts(q question) string {
	from, side := q.at, q.side
	var out []string
	list := func(title string, found []sighting) {
		if len(found) == 0 {
			return
		}
		out = append(out, title)
		for _, s := range found {
			out = append(out, "- "+s.String())
		}
	}
	for _, phrase := range g.named(q.text) {
		if i := g.items[phrase]; i != nil {
			var sellers []*npc
			for _, id := range i.soldBy {
				sellers = append(sellers, g.npcs[id])
			}
			list(i.name+" is sold by (nearest first, your faction only):", nearest(sellers, from, side, 5))
			if i.droppedBy == "*" {
				out = append(out, i.name+" is a world drop.")
			} else if i.droppedBy != "" {
				list(i.name+" drops from (best chance first):", g.droppers(i, from))
			}
		}
		providers := g.npcByTitle[phrase]
		if role := roles[phrase]; role != 0 {
			providers = g.npcByRole[role]
		}
		list("nearest \""+phrase+"\" for your faction:", nearest(providers, from, side, 5))
		list("npcs named \""+phrase+"\":", nearest(g.npcByName[phrase], from, "", 3))
		for _, q := range g.quests[phrase] {
			if !strings.Contains(q.side, side) {
				continue
			}
			out = append(out, fmt.Sprintf("quest %q: %s", q.name, q.objectives))
			list("starts at:", nearest(g.references(q.startedBy), from, "", 2))
			list("turn in at:", nearest(g.references(q.endedBy), from, "", 2))
		}
	}
	text := joined(q.text)
	for name, p := range g.professions {
		if !strings.Contains(text, joined(name)) {
			continue
		}
		for i, r := range p.ranks[:min(len(p.ranks), len(rankNames))] {
			trainers := byDistance(r.trainers, from, side)
			list(name+" "+rankNames[i]+" is taught by, nearest first:", trainers[:min(3, len(trainers))])
		}
		if len(p.recipes) == 0 {
			continue
		}
		out = append(out, name+" recipes trainers teach, with the materials for one craft, roughly from low to high skill. "+
			"The skill each one needs, and when it stops giving points, isn't in this data: search for a leveling guide.")
		if len(q.prices) > 0 {
			out = append(out, "In brackets is what the materials for one craft cost this player, from their own auction house scans and vendors.")
		}
		var priced []string
		listed := map[int]bool{}
		for _, r := range p.recipes {
			var needs []string
			for _, n := range r.needs {
				needs = append(needs, fmt.Sprintf("%d %s", n.count, n.name))
				if each, ok := q.prices[n.id]; ok && !listed[n.id] {
					listed[n.id] = true
					priced = append(priced, n.name+" "+each.String())
				}
			}
			line := "- " + r.name + ": " + strings.Join(needs, ", ")
			if len(q.prices) > 0 {
				if cost, missing := p.costOf(r, q.prices, 3); missing != "" {
					line += " [no price for " + missing + "]"
				} else {
					line += " [" + money(cost) + "]"
				}
			}
			out = append(out, line)
		}
		if len(priced) > 0 {
			out = append(out, "Price of one: "+strings.Join(priced, ", "))
		}
	}
	return strings.Join(out, "\n")
}

func (g *gameData) droppers(i *item, from spot) []sighting {
	type drop struct {
		npc    *npc
		chance float64
	}
	var drops []drop
	for part := range strings.SplitSeq(i.droppedBy, ",") {
		id, chance, _ := strings.Cut(part, ":")
		if n := g.npcs[atoi(id)]; n != nil && len(n.spots) > 0 {
			drops = append(drops, drop{n, atof(chance)})
		}
	}
	slices.SortStableFunc(drops, func(a, b drop) int {
		if a.chance > b.chance {
			return -1
		} else if a.chance < b.chance {
			return 1
		}
		return 0
	})
	var out []sighting
	for _, d := range drops[:min(5, len(drops))] {
		out = append(out, nearestSpot(d.npc, from))
	}
	return out
}

// references reads the npcs of "n12,o34".
func (g *gameData) references(field string) []*npc {
	var out []*npc
	for ref := range strings.SplitSeq(field, ",") {
		if strings.HasPrefix(ref, "n") {
			out = append(out, g.npcs[atoi(ref[1:])])
		}
	}
	return out
}

// named finds the longest runs of words in the question that name something.
func (g *gameData) named(question string) []string {
	words := strings.Fields(fold(question))
	var out []string
	for i := 0; i < len(words) && len(out) < 4; i++ {
		for n := min(8, len(words)-i); n > 0; n-- {
			phrase := g.known(strings.Join(words[i:i+n], " "))
			if phrase == "" || (n == 1 && len(phrase) < 4 && roles[phrase] == 0) {
				continue
			}
			if !slices.Contains(out, phrase) {
				out = append(out, phrase)
			}
			i += n - 1
			break
		}
	}
	return out
}

// known returns the name `phrase` stands for, a plural taken as its singular.
func (g *gameData) known(phrase string) string {
	for _, p := range []string{phrase, strings.TrimSuffix(phrase, "s"), strings.TrimSuffix(phrase, "es")} {
		if g.items[p] != nil || g.npcByName[p] != nil || g.npcByTitle[p] != nil || g.quests[p] != nil || roles[p] != 0 {
			return p
		}
	}
	return ""
}

// fold lowercases and drops punctuation, so names compare however they're typed.
func fold(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\'' || r == '’':
			return -1
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			return unicode.ToLower(r)
		}
		return ' '
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func atof(s string) float64 {
	n, _ := strconv.ParseFloat(s, 64)
	return n
}
