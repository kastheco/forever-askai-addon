// askai is the half of Ask AI that runs outside the game: it installs the addon,
// reads questions from the screenshots the addon takes, asks an ai through omp, and writes
// the answers where the addon can load them.
package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed addon/AskAI
var addonFiles embed.FS

const (
	slotCount   = 20 // SLOTS in Core.lua
	slotAnswers = 5  // in each slot
	keepAnswers = 20 // in recent.json
	separator   = "\x1f"
	// Questions older than this at start were asked while nobody was listening.
	backlog = 3 * time.Minute
	// How long a screenshot may take to be written before it's left alone.
	settle = 20 * time.Second
	// Dictation asked for longer ago than this doesn't start: the player moved on.
	dictateWithin = 5 * time.Second
)

type config struct {
	Wow     string `json:"wow"`
	Model   string `json:"model"`
	Dictate string `json:"dictate"`
}

func main() {
	log.SetFlags(log.Ltime)
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "askai:", err)
		if runtime.GOOS == "windows" {
			fmt.Fprint(os.Stderr, "press enter to close")
			fmt.Scanln()
		}
		os.Exit(1)
	}
}

func run() error {
	cfg, cfgPath := loadConfig()
	flag.StringVar(&cfg.Wow, "wow", cfg.Wow, "your World of Warcraft folder (remembered)")
	flag.StringVar(&cfg.Model, "model", cfg.Model, "omp model to ask, with its effort after a colon (remembered)")
	flag.StringVar(&cfg.Dictate, "dictate", cfg.Dictate, "dictation command to run when the overlay opens, given \"start\" or \"cancel\" as its last word, like \"hyprwhspr record\". empty turns it off (remembered)")
	installOnly := flag.Bool("install", false, "install or update the addon, then stop")
	flag.Parse()

	client, err := findClient(cfg.Wow)
	if err != nil {
		return err
	}
	cfg.Wow = client
	if err := saveConfig(cfgPath, cfg); err != nil {
		log.Printf("couldn't save the settings: %v", err)
	}
	addons := filepath.Join(client, "Interface", "AddOns")
	data := loadGameData(addons)
	changed, err := install(addons, cfg.Dictate != "", data)
	if err != nil {
		return err
	}
	if changed > 0 {
		log.Printf("addon folders changed in %s. fully restart the game once so it notices.", addons)
	}
	if *installOnly {
		return nil
	}
	h := &helper{addons: addons, data: data}
	if cfgPath != "" {
		h.recent = filepath.Join(filepath.Dir(cfgPath), "recent.json")
		h.loadAnswers()
	}
	h.ask = func(prompt string, stage func(string)) (*reply, error) { return askOmp(cfg.Model, prompt, stage) }
	if cfg.Dictate != "" {
		h.dictate = func(action string) { runDictation(cfg.Dictate, action) }
		log.Printf("dictation: %s", cfg.Dictate)
	}
	log.Printf("game data: %d items, %d npcs. model: %s", len(h.data.items), len(h.data.npcs), cfg.Model)
	log.Print("ready. leave this open while you play.")
	h.watch(filepath.Join(client, "Screenshots"))
	return nil
}

// Setup -----------------------------------------------------------------------

func loadConfig() (config, string) {
	cfg := config{Model: "openai-codex/gpt-6.1-terra:medium"}
	dir, err := os.UserConfigDir()
	if err != nil {
		return cfg, ""
	}
	file := filepath.Join(dir, "askai", "config.json")
	if data, err := os.ReadFile(file); err == nil {
		if err := json.Unmarshal(data, &cfg); err != nil {
			log.Printf("ignoring %s: %v", file, err)
		}
	}
	return cfg, file
}

func saveConfig(file string, cfg config) error {
	if file == "" {
		return errors.New("no settings folder on this system")
	}
	data, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return writeAtomic(file, data)
}

// findClient returns the _forever_ folder in `given`, or in the usual places.
func findClient(given string) (string, error) {
	const inWine = "drive_c/Program Files (x86)/World of Warcraft"
	places := []string{given, filepath.Join(given, filepath.FromSlash(inWine))}
	if given == "" {
		home, _ := os.UserHomeDir()
		places = []string{
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "World of Warcraft"),
			"/Applications/World of Warcraft",
			filepath.Join(os.Getenv("WINEPREFIX"), filepath.FromSlash(inWine)),
			filepath.Join(home, ".wine", filepath.FromSlash(inWine)),
			filepath.Join(home, "Games", "battlenet", filepath.FromSlash(inWine)),
		}
	}
	for _, p := range places {
		for _, dir := range []string{p, filepath.Join(p, "_forever_")} {
			if filepath.Base(dir) == "_forever_" && isDir(filepath.Join(dir, "Interface")) {
				return dir, nil
			}
		}
	}
	return "", errors.New("couldn't find WoW: Forever. run it once with -wow \"path to your World of Warcraft folder\"")
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// install writes the addon and its answer slots, removes slots beyond slotCount, and
// returns how many folders are new or gone: the game has to restart to notice those.
// dictates: opening the overlay starts dictation. data: what the addon looks up prices of.
func install(addons string, dictates bool, data *gameData) (changed int, err error) {
	var materials strings.Builder
	materials.WriteString("\nns.materials = ")
	writeLua(&materials, data.materials())
	materials.WriteString("\n")
	if !isDir(filepath.Join(addons, "AskAI")) {
		changed++
	}
	err = fs.WalkDir(addonFiles, "addon/AskAI", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text, err := addonFiles.ReadFile(p)
		if err != nil {
			return err
		}
		if dictates {
			text = bytes.Replace(text, []byte("\nns.dictates = false\n"), []byte("\nns.dictates = true\n"), 1)
		}
		text = bytes.Replace(text, []byte("\nns.materials = {}\n"), []byte(materials.String()), 1)
		return writeFile(filepath.Join(addons, "AskAI", path.Base(p)), text)
	})
	if err != nil {
		return changed, err
	}
	for i := 1; i <= 999; i++ { // every name slotName makes
		name := slotName(i)
		dir := filepath.Join(addons, name)
		exists := isDir(dir)
		if i > slotCount {
			if exists {
				changed++
				if err := os.RemoveAll(dir); err != nil {
					return changed, err
				}
			}
			continue
		}
		if !exists {
			changed++
			if err := writeFile(filepath.Join(dir, "Inbox.lua"), []byte("AskAI_Inbox = nil\n")); err != nil {
				return changed, err
			}
		}
		toc := fmt.Sprintf("## Interface: 16001\n## Title: Ask AI answer slot %d\n## Notes: Answers for Ask AI arrive through these. Leave them on.\n## Group: AskAI\n## LoadOnDemand: 1\n## Dependencies: AskAI\n\nInbox.lua\n", i)
		if err := writeFile(filepath.Join(dir, name+".toc"), []byte(toc)); err != nil {
			return changed, err
		}
	}
	added, err := installFonts(addons)
	if added > 0 {
		changed++
	}
	return changed, err
}

func slotName(i int) string { return fmt.Sprintf("AskAI_S%03d", i) }

func writeFile(file string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return writeAtomic(file, data)
}

// writeAtomic replaces a file whole, so the game never reads half of one.
func writeAtomic(file string, data []byte) error {
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	err := os.Rename(tmp, file)
	// Windows refuses while the game has the file open, which is brief.
	for range 10 {
		if err == nil {
			return nil
		}
		time.Sleep(20 * time.Millisecond)
		err = os.Rename(tmp, file)
	}
	os.Remove(tmp)
	return err
}

// Questions and answers -------------------------------------------------------

type helper struct {
	addons string
	data   *gameData
	ask    func(prompt string, stage func(string)) (*reply, error)
	// dictate starts or cancels the player's dictation app. nil when that's off.
	dictate   func(action string)
	dictating bool // started from here; only watch touches it

	mu      sync.Mutex
	answers []entry
	recent  string // the file they're saved in, none when empty
}

type entry struct {
	Key      string         `json:"key"`
	Question string         `json:"question"`
	Asked    time.Time      `json:"asked"`
	Seconds  float64        `json:"seconds"` // so far
	Answer   map[string]any `json:"answer"`
}

type question struct {
	key, side, text, context string
	at                       spot
	prices                   map[int]price // by item id: a profession's materials, when it's about one
	font                     int           // how many the addon had read
}

// watch looks for new screenshots, for good. Plain polling works the same on every
// system, and a folder listing costs next to nothing.
func (h *helper) watch(dir string) {
	started := time.Now()
	seen := map[string]bool{}
	for ; ; time.Sleep(200 * time.Millisecond) {
		files, _ := os.ReadDir(dir) // the game makes the folder with its first screenshot
		for _, f := range files {
			name := f.Name()
			ext := strings.ToLower(filepath.Ext(name))
			if seen[name] || (ext != ".tga" && ext != ".png") {
				continue
			}
			info, err := f.Info()
			if err != nil {
				continue
			}
			if info.ModTime().Before(started.Add(-backlog)) {
				seen[name] = true
				continue
			}
			payload, err := readScreenshot(filepath.Join(dir, name))
			switch {
			case err == nil:
				// Gone, its name may come back; still there, it must not be asked twice.
				if err := os.Remove(filepath.Join(dir, name)); err != nil {
					log.Printf("couldn't delete %s: %v", name, err)
					seen[name] = true
				}
				h.receive(payload, time.Since(info.ModTime()))
			case errors.Is(err, errNoStrip): // the player's own
				seen[name] = true
			case time.Since(info.ModTime()) > settle:
				log.Printf("couldn't read %s: %v", name, err)
				seen[name] = true
			}
		}
	}
}

func readScreenshot(file string) (string, error) {
	p, err := loadPicture(file)
	if err != nil {
		return "", err
	}
	return decodeStrip(p)
}

func (h *helper) parse(payload string) (question, error) {
	f := strings.SplitN(payload, separator, 8)
	if len(f) != 8 {
		return question{}, errors.New("this question came from another version of the addon")
	}
	q := question{font: atoi(f[0]), key: f[1], text: f[6]}
	q.context, q.prices = takePrices(f[7])
	if f[5] == "Horde" || f[5] == "Alliance" {
		q.side = f[5][:1]
	}
	if f[3] != "" {
		q.at = spot{h.data.zones[atoi(f[2])], atof(f[3]), atof(f[4])}
	}
	return q, nil
}

// takePrices takes the addon's line of prices out of the context: "2319=113/0" is an item
// id, copper and the days since it was scanned, or "v" for a vendor's price.
func takePrices(context string) (string, map[int]price) {
	before, rest, found := strings.Cut(context, "\nprices: ")
	if !found {
		return context, nil
	}
	line, after, _ := strings.Cut(rest, "\n")
	prices := map[int]price{}
	for p := range strings.SplitSeq(line, ",") {
		id, value, _ := strings.Cut(p, "=")
		each, days, _ := strings.Cut(value, "/")
		prices[atoi(id)] = price{each: atof(each), days: atoi(days), vendor: days == "v"}
	}
	return before + "\n" + after, prices
}

func (h *helper) receive(payload string, age time.Duration) {
	if action, ok := strings.CutPrefix(payload, "dictate"+separator); ok {
		switch {
		case action == "start" && h.dictate != nil && age < dictateWithin:
			h.dictating = true
			h.dictate("start")
		case action == "cancel":
			h.cancelDictation()
		}
		return
	}
	q, err := h.parse(payload)
	if err != nil {
		log.Print(err)
		return
	}
	log.Printf("question: %s", q.text)
	h.publish(q, map[string]any{"state": "working", "stage": "thinking"})
	go h.answer(q)
	// Typed after all: don't leave the microphone on.
	h.cancelDictation()
}

func (h *helper) cancelDictation() {
	if h.dictating {
		h.dictating = false
		h.dictate("cancel")
	}
}

func runDictation(command, action string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	args := append(strings.Fields(command), action)
	out, err := exec.CommandContext(ctx, args[0], args[1:]...).CombinedOutput()
	if err != nil {
		log.Printf("dictation %s failed: %v", action, err)
	}
	log.Printf("dictation %s: %s", action, strings.TrimSpace(string(out)))
}

func (h *helper) answer(q question) {
	start := time.Now()
	r, err := h.ask(h.prompt(q), func(stage string) {
		h.publish(q, map[string]any{"state": "working", "stage": stage})
	})
	if err != nil {
		log.Printf("failed: %v", err)
		h.publish(q, map[string]any{"state": "error", "summary": err.Error()})
		return
	}
	h.publish(q, h.render(q, r))
	log.Printf("answered in %.0fs", time.Since(start).Seconds())
}

func (h *helper) prompt(q question) string {
	facts := h.data.facts(q)
	if facts == "" {
		facts = "nothing for this question, so search the web before answering."
	}
	return "Today is " + time.Now().Format("January 2, 2006") + ".\n\nPlayer:\n" + q.context +
		"\n\nGame data:\n" + facts + "\n\nQuestion: " + q.text
}

// render turns the ai's reply into what the addon draws. Where the game data knows
// a place or an item, its own coordinates and ids are used, not the ai's. Other
// coordinates count only when the ai looked something up, and never when they are
// the player's own position handed back.
func (h *helper) render(q question, r *reply) map[string]any {
	places := []any{}
	for _, p := range r.Places {
		out := map[string]any{"name": p.Name, "zone": p.Zone, "note": p.Note}
		var at spot
		if z := h.data.zoneByName[fold(p.Zone)]; z != nil && p.X != nil && p.Y != nil &&
			*p.X >= 0 && *p.X <= 100 && *p.Y >= 0 && *p.Y <= 100 {
			at = spot{z, *p.X, *p.Y}
			own := z == q.at.zone && math.Abs(at.x-q.at.x) < 0.15 && math.Abs(at.y-q.at.y) < 0.15
			if own || !r.searched {
				at = spot{}
			}
		}
		if found := nearest(h.data.npcByName[fold(p.Name)], q.at, "", 1); len(found) == 1 {
			at = found[0].at
			out["zone"] = at.zone.name
		}
		if at.zone != nil {
			out["map"], out["x"], out["y"] = at.zone.id, at.x, at.y
			if d := q.at.yards(at); d >= 0 {
				out["yards"] = d
			}
		}
		places = append(places, out)
	}
	items := []any{}
	for _, needed := range r.Items {
		if i := h.data.items[fold(needed.Name)]; i != nil {
			out := map[string]any{"id": i.id, "name": i.name, "quality": i.quality}
			if needed.Count != nil && *needed.Count > 0 {
				out["count"] = *needed.Count
			}
			items = append(items, out)
		}
	}
	sources, confidence := r.Sources, r.Confidence
	if !r.searched {
		sources = []string{"game data"}
		if h.data.facts(q) == "" {
			sources, confidence = []string{"the ai's own memory"}, "low"
		}
	}
	return map[string]any{
		"state": "done", "summary": r.Summary, "steps": r.Steps, "places": places,
		"items": items, "sources": sources, "confidence": confidence,
	}
}

// publish sets the answer to a question: in the fonts the addon reads next, and with the
// latest few in every slot, since the game says nothing about which one it loads next.
func (h *helper) publish(q question, body map[string]any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	inbox := func(answers map[string]any) string {
		var b strings.Builder
		b.WriteString("AskAI_Inbox = ")
		writeLua(&b, answers)
		b.WriteString("\n")
		return b.String()
	}
	if err := publishFonts(h.addons, q.font, inbox(map[string]any{q.key: body})); err != nil {
		log.Printf("couldn't write the answer: %v", err)
	}
	i := slices.IndexFunc(h.answers, func(a entry) bool { return a.Key == q.key })
	if i < 0 {
		h.answers = append(h.answers, entry{Key: q.key, Question: q.text, Asked: time.Now()})
		h.answers = h.answers[max(0, len(h.answers)-keepAnswers):]
		i = len(h.answers) - 1
	}
	h.answers[i].Answer = body
	h.answers[i].Seconds = time.Since(h.answers[i].Asked).Seconds()
	if err := h.saveAnswers(); err != nil {
		log.Printf("couldn't save the recent answers: %v", err)
	}
	latest := map[string]any{}
	for _, a := range h.answers[max(0, len(h.answers)-slotAnswers):] {
		latest[a.Key] = a.Answer
	}
	text := []byte(inbox(latest))
	for i := 1; i <= slotCount; i++ {
		if err := writeAtomic(filepath.Join(h.addons, slotName(i), "Inbox.lua"), text); err != nil {
			log.Printf("couldn't write an answer slot: %v", err)
			return
		}
	}
}

// saveAnswers writes the latest answers next to the settings, for a desktop widget.
func (h *helper) saveAnswers() error {
	if h.recent == "" {
		return nil
	}
	data, err := json.Marshal(h.answers)
	if err != nil {
		return err
	}
	return writeFile(h.recent, data)
}

// loadAnswers picks up the answers from before. One that was still being worked on then
// never came.
func (h *helper) loadAnswers() {
	data, err := os.ReadFile(h.recent)
	if err != nil {
		return
	}
	if err := json.Unmarshal(data, &h.answers); err != nil {
		log.Printf("ignoring %s: %v", h.recent, err)
	}
	h.answers = slices.DeleteFunc(h.answers, func(a entry) bool { return a.Answer["state"] == "working" })
	if err := h.saveAnswers(); err != nil {
		log.Printf("couldn't save the recent answers: %v", err)
	}
}

// writeLua writes a value as a Lua literal. The game runs these files, so strings
// are escaped down to plain printable characters: nothing in one can end it early.
func writeLua(b *strings.Builder, v any) {
	switch v := v.(type) {
	case string:
		b.WriteByte('"')
		for _, c := range []byte(v) {
			if c < ' ' || c > '~' || c == '"' || c == '\\' {
				fmt.Fprintf(b, `\%03d`, c)
			} else {
				b.WriteByte(c)
			}
		}
		b.WriteByte('"')
	case int:
		fmt.Fprintf(b, "%d", v)
	case float64:
		fmt.Fprintf(b, "%.2f", v)
	case []string:
		b.WriteByte('{')
		for _, s := range v {
			writeLua(b, s)
			b.WriteByte(',')
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('{')
		for _, e := range v {
			writeLua(b, e)
			b.WriteByte(',')
		}
		b.WriteByte('}')
	case map[string]any:
		b.WriteByte('{')
		for k, e := range v {
			b.WriteByte('[')
			writeLua(b, k)
			b.WriteString("]=")
			writeLua(b, e)
			b.WriteByte(',')
		}
		b.WriteByte('}')
	default:
		b.WriteString("nil")
	}
}
