package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func ptr[T any](v T) *T { return &v }

// playThrough runs the real addon in testdata/client.lua against the real helper and
// returns what the addon showed and the prompt the ai got.
func playThrough(t *testing.T, scale, question string, r *reply, failure error) (shown, prompt string) {
	t.Helper()
	lua, err := exec.LookPath("lua5.1")
	if err != nil {
		t.Skip("lua5.1 isn't installed")
	}
	addons, shots := t.TempDir(), t.TempDir()
	data := testData(t)
	if _, err := install(addons, false, data); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(shots, "WoWScrnShot_own.png")
	f, _ := os.Create(own)
	png.Encode(f, image.NewNRGBA(image.Rect(0, 0, 800, 600)))
	f.Close()

	h := &helper{addons: addons, data: data}
	h.ask = func(p string, stage func(string)) (*reply, error) {
		prompt = p
		stage(`searching: "vials"`)
		time.Sleep(900 * time.Millisecond) // past the addon's first check
		return r, failure
	}
	go h.watch(shots)
	cmd := exec.Command(lua, "testdata/client.lua", filepath.Join(addons, "AskAI"), addons, shots, scale, question)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v\n%s\n%s", err, out, stderr.String())
	}
	t.Log(stderr.String())
	left, _ := os.ReadDir(shots)
	if len(left) != 1 || left[0].Name() != "WoWScrnShot_own.png" {
		t.Errorf("only the player's own screenshot should be left, got %v", left)
	}
	return string(out), prompt
}

// A text too long for one font, with the files running out and starting over meanwhile.
func TestLongAnswer(t *testing.T) {
	source, _ := os.ReadFile("addon/AskAI/Font.lua")
	if want := fmt.Sprintf("local COUNT = %d ", fontCount); !strings.Contains(string(source), want) {
		t.Fatalf("Font.lua lacks %q", want)
	}
	t.Setenv("FONT", fmt.Sprint(3*fontCount-3))
	long := strings.Repeat("longer é ", 700)
	shown, _ := playThrough(t, "1", "tell me everything", &reply{Summary: long}, nil)
	if !strings.Contains(shown, "TEXT "+long) {
		t.Errorf("got:\n%s", shown)
	}
}

func TestRecentAnswersAreKept(t *testing.T) {
	file := filepath.Join(t.TempDir(), "askai", "recent.json")
	h := &helper{addons: t.TempDir(), recent: file}
	for i := range keepAnswers + 1 {
		h.publish(question{key: fmt.Sprint(i), text: fmt.Sprintf("question %d", i)}, map[string]any{"state": "done", "summary": "yes"})
	}
	h.publish(question{key: "cut off", text: "never answered"}, map[string]any{"state": "working", "stage": "thinking"})
	again := &helper{recent: file}
	again.loadAnswers()
	if n := len(again.answers); n != keepAnswers-1 || again.answers[n-1].Question != fmt.Sprintf("question %d", keepAnswers) {
		t.Errorf("%d answers left: %+v", n, again.answers)
	}
}

// testData is a small copy of the encyclopedia's format.
func testData(t *testing.T) *gameData {
	t.Helper()
	addons := t.TempDir()
	write := func(name, text string) {
		if err := writeFile(filepath.Join(addons, "ForeverEnhancedEncyclopedia", name), []byte("Data = [==[\n"+text+"]==]\n")); err != nil {
			t.Fatal(err)
		}
	}
	write("items.lua", "3371\tEmpty Vial\t1\t\t\t\t1,2,3,4\n2589\tLinen Cloth\t1\t5:20,6:40\n1251\tLinen Bandage\t1\n2581\tHeavy Linen Bandage\t1\n3530\tMoss Bandage\t1\n99\tMystery Moss\t1\n")
	write("spells.lua", strings.Join([]string{
		"3274\t129\t\t\t1\t500\t8:500",
		"3273\t129\t\t\t1\t100\t2:100,3:100",
		"3275\t129\t\t\t1\t100\t7\t\t\t1251:1\t2589:1",
		"9999\t129\t\t\t1\t\t\t\t\t1251\t2589:9",
		"3276\t129\t\t\t1\t300\t7\t\t\t2581:1\t1251:2",
		"3277\t129\t\t\t1\t400\t7\t\t\t3530:1\t99:1",
	}, "\n")+"\n")
	write("npcs.lua", strings.Join([]string{
		"1\tFelika\tTrade Goods\t30\t30\t0\t1454\t1454@60.6,48.9\t\t\t\t3371\t4\tH",
		"2\tRanik\tTrade Supplies\t30\t30\t0\t1413\t1413@61.9,38.7\t\t\t\t3371\t4\tAH",
		"3\tEdna Mullby\tTrade Supplier\t30\t30\t0\t1453\t1453@64.7,71.3\t\t\t\t3371\t4\tA",
		"4\tHula'mahi\tReagents and Herbs\t30\t30\t0\t1413\t1413@51.4,30.2\t\t\t\t3371\t4\tH",
		"5\tDefias Thug\t\t3\t4\t0\t1429\t1429@54.1,47.8",
		"6\tKolkar Wrangler\t\t12\t13\t0\t1413\t1413@45,38;60,40",
		"7\tDevrak\tWind Rider Master\t55\t55\t0\t1413\t1413@51.5,30.3\t\t\t\t\t8\tH",
		"8\tZelena Favorbreeze\tAuctioneer\t10\t10\t\t2521\t2521@57.9,77.1\t\t\t\t\t4096\tAH",
		"9\tAuctioneer Jaxon\t\t50\t50\t0\t1453\t1453@61.2,70.7\t\t\t\t\t4096\tA",
		"10\tMarda Weller\tWeapons Merchant\t30\t30\t0\t1453\t1453@64.1,68.4\t\t\t\t\t16389\tA",
	}, "\n")+"\n")
	write("quests.lua", "9\tSamophlange\t14\t10\tH\tn4\tn2\tBring the manual.\n")
	return loadGameData(addons)
}

func TestQuestionAndAnswerThroughTheGame(t *testing.T) {
	r := &reply{
		Summary: `Buy them from Ranik. |cffff0000"quoted" \ é` + "\n]] end",
		Steps:   []string{"Walk to the docks."},
		Items:   []neededItem{{"empty vial", ptr(300)}, {"linen cloth", nil}, {"Made Up Thing", ptr(5)}},
		Sources: []string{"game data"}, Confidence: "low",
	}
	r.Places = append(r.Places, place{"Ranik", "the barrens", ptr(1.0), ptr(2.0), "sells vials"})
	// 1.0233 is the drift a Proton user measured; the strip has to survive it.
	for _, scale := range []string{"1", "1.0233", "1.5"} {
		shown, prompt := playThrough(t, scale, "where's the closest place to buy empty vials?", r, nil)
		for _, want := range []string{
			`STAGE searching: "vials"`,
			`TEXT Buy them from Ranik. ||cffff0000"quoted" \ é / ]] end`,
			"TEXT Walk to the docks.", "Ranik|r", "(61.9, 38.7)", " yd", "sells vials",
			"|T4371:20:20:0:0:64:64:5:59:5:59|t  300 |cffffffffEmpty Vial|r", "|t  |cffffffffLinen Cloth|r",
			"not sure about this one",
			"ARROW 1413 0.619 0.387 Ranik", // the data's position, not the ai's
			"TEXT set waypoint", "LABEL waypoint set", "PAGED", "ROUTED",
			`LIST Ask AI: "Empty Vial" x300, "Linen Cloth" xnil`,
		} {
			if !strings.Contains(shown, want) {
				t.Errorf("scale %s: the overlay lacks %q:\n%s", scale, want, shown)
			}
		}
		if strings.Contains(shown, "Made Up Thing") {
			t.Error("an item the game doesn't have was shown")
		}
		for _, want := range []string{
			"level 32 Orc Mage, Horde", "The Barrens, Ratchet (62.0, 38.5)", "The Crossroads", "Alchemy 150/225",
			"- Vial Business (level 30): objective of 1", "- Samophlange (level 14)\n",
			"Question: where's the closest place to buy empty vials?",
		} {
			if !strings.Contains(prompt, want) {
				t.Errorf("the prompt lacks %q:\n%s", want, prompt)
			}
		}
	}
}

func TestScreenshotNameUsedAgain(t *testing.T) {
	lua, err := exec.LookPath("lua5.1")
	if err != nil {
		t.Skip("lua5.1 isn't installed")
	}
	addons, shots := t.TempDir(), t.TempDir()
	if _, err := install(addons, false, &gameData{}); err != nil {
		t.Fatal(err)
	}
	h := &helper{addons: addons, data: testData(t)}
	h.ask = func(string, func(string)) (*reply, error) { return &reply{Summary: "fine"}, nil }
	go h.watch(shots)
	for range 2 {
		out, err := exec.Command(lua, "testdata/client.lua", filepath.Join(addons, "AskAI"), addons, shots, "1", "hello there").CombinedOutput()
		if err != nil || !strings.Contains(string(out), "TEXT fine") {
			t.Fatalf("%v\n%s", err, out)
		}
	}
}

func TestDictation(t *testing.T) {
	lua, err := exec.LookPath("lua5.1")
	if err != nil {
		t.Skip("lua5.1 isn't installed")
	}
	for _, on := range []bool{true, false} {
		addons, shots := t.TempDir(), t.TempDir()
		if _, err := install(addons, on, &gameData{}); err != nil {
			t.Fatal(err)
		}
		actions := make(chan string, 10)
		h := &helper{addons: addons, data: testData(t)}
		h.ask = func(string, func(string)) (*reply, error) { return &reply{Summary: "fine"}, nil }
		if on {
			h.dictate = func(action string) { actions <- action }
		}
		go h.watch(shots)
		out, err := exec.Command(lua, "testdata/client.lua", filepath.Join(addons, "AskAI"), addons, shots, "1", "hello there", "reopen").CombinedOutput()
		if err != nil || !strings.Contains(string(out), "TEXT fine") {
			t.Fatalf("%v\n%s", err, out)
		}
		want := "SHOTS 0"
		if on {
			want = "SHOTS 3"
			// Closed without asking, then asked: neither leaves the microphone on.
			for _, action := range []string{"start", "cancel", "start", "cancel"} {
				select {
				case got := <-actions:
					if got != action {
						t.Fatalf("got %s, want %s", got, action)
					}
				case <-time.After(3 * time.Second):
					t.Fatalf("no %s", action)
				}
			}
		}
		if !strings.Contains(string(out), want) || strings.Contains(string(out), "CTRL-SHIFT-S") != on {
			t.Errorf("on=%v, want %s, and the voice key only when on:\n%s", on, want, out)
		}
	}
}

func TestOldDictationDoesNotStart(t *testing.T) {
	h := &helper{dictate: func(action string) { t.Errorf("ran %s", action) }}
	h.receive("dictate"+separator+"start", time.Minute)
	h.receive("dictate"+separator+"cancel", 0)
}

func TestSlotsRunOut(t *testing.T) {
	lua, err := exec.LookPath("lua5.1")
	if err != nil {
		t.Skip("lua5.1 isn't installed")
	}
	addons, shots := t.TempDir(), t.TempDir()
	if _, err := install(addons, true, &gameData{}); err != nil {
		t.Fatal(err)
	}
	core := filepath.Join(addons, "AskAI", "Core.lua")
	source, _ := os.ReadFile(core)
	limit := fmt.Sprintf("local SLOTS = %d ", slotCount)
	if !strings.Contains(string(source), limit) {
		t.Fatalf("Core.lua lacks %q", limit)
	}
	if err := os.WriteFile(core, []byte(strings.Replace(string(source), limit, "local SLOTS = 1 ", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &helper{addons: addons, data: testData(t), dictate: func(string) {}}
	h.ask = func(string, func(string)) (*reply, error) {
		time.Sleep(time.Second) // past the first check
		return &reply{Summary: "fine"}, nil
	}
	go h.watch(shots)
	cmd := exec.Command(lua, "testdata/client.lua", filepath.Join(addons, "AskAI"), addons, shots, "1", "hello there")
	cmd.Env = append(os.Environ(), "NOFONTS=1") // slots are the spare for those
	out, err := cmd.CombinedOutput()
	before, after, reloaded := strings.Cut(string(out), "RELOAD\n")
	if err != nil || !reloaded || !strings.Contains(before, "TEXT reload ui") || !strings.Contains(after, "TEXT fine") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestInstallRemovesExtraSlots(t *testing.T) {
	addons := t.TempDir()
	for i := 1; i <= 200; i++ {
		if err := writeFile(filepath.Join(addons, slotName(i), "Inbox.lua"), []byte("AskAI_Inbox = {}\n")); err != nil {
			t.Fatal(err)
		}
	}
	other := filepath.Join(addons, "AskAI_Something")
	if err := os.Mkdir(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := install(addons, false, &gameData{}); err != nil {
		t.Fatal(err)
	}
	slots, _ := filepath.Glob(filepath.Join(addons, "AskAI_S[0-9]*"))
	if len(slots) != slotCount || !isDir(other) {
		t.Errorf("%d slots left, other addon kept: %v", len(slots), isDir(other))
	}
	if inbox, _ := os.ReadFile(filepath.Join(addons, slotName(1), "Inbox.lua")); string(inbox) != "AskAI_Inbox = {}\n" {
		t.Errorf("an answer waiting in a slot was lost: %q", inbox)
	}
	if changed, err := install(addons, false, &gameData{}); changed != 0 || err != nil {
		t.Errorf("a second install changed %d folders, %v", changed, err)
	}
}

func TestPricesReachTheAI(t *testing.T) {
	r := &reply{Summary: "Make bandages.", Items: []neededItem{{"linen cloth", ptr(200)}, {"empty vial", ptr(300)}}}
	shown, prompt := playThrough(t, "1", "how do i level firstaid?", r, nil)
	for _, want := range []string{
		"- Linen Bandage: 1 Linen Cloth [45c]", "Price of one: Linen Cloth 45c (27 days ago)",
		"- Heavy Linen Bandage: 2 Linen Bandage [90c]", // no price for a bandage: crafted
		"[no price for Mystery Moss]", "Samophlange",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "2589=") {
		t.Errorf("the raw prices reached the ai:\n%s", prompt)
	}
	for _, want := range []string{
		"Linen Cloth|r  |cff90909090s|r", "Empty Vial|r  |cff90909012s|r", // 4c each from a vendor
		"about 1g 2s in total. the oldest price is from 27 days ago",
	} {
		if !strings.Contains(shown, want) {
			t.Errorf("the overlay lacks %q:\n%s", want, shown)
		}
	}
}

func TestFailureIsShown(t *testing.T) {
	shown, _ := playThrough(t, "1", "how do i get to booty bay?", nil, errors.New("the ai said: log in first"))
	if !strings.Contains(shown, "the ai said: log in first") {
		t.Errorf("got:\n%s", shown)
	}
}

func TestFacts(t *testing.T) {
	g := testData(t)
	ratchet := spot{g.zones[1413], 62, 38.5}
	order := func(text, side string, at spot, want ...string) {
		t.Helper()
		facts, pos := g.facts(question{text: text, at: at, side: side}), 0
		for _, w := range want {
			i := strings.Index(facts[pos:], w)
			if i < 0 {
				t.Fatalf("%q: %q missing or out of order in:\n%s", text, w, facts)
			}
			pos += i
		}
	}
	order("Where can I buy Empty Vials?", "H", ratchet, "Ranik", "Hula'mahi", "Felika")
	order("closest flight master", "H", ratchet, "Devrak")
	order("where does linen cloth drop", "H", ratchet, "Kolkar Wrangler", "(60.0, 40.0)", "Defias Thug", "another continent")
	order("where do i turn in samophlange", "H", ratchet, "Hula'mahi", "Ranik")
	order("empty vials", "H", spot{}, "Felika") // inside an instance: no position
	order("how do i level firstaid", "H", ratchet, "First Aid", "Linen Bandage: 1 Linen Cloth")
	stormwind := spot{g.zones[1453], 62, 70}
	order("where do i learn first aid", "A", stormwind, "Apprentice", "Edna", "Ranik", "another continent", "Journeyman", "Zelena")
	order("how much should i buy from the auction house", "A", stormwind, "Auctioneer Jaxon")
	order("where's the closest repair?", "A", stormwind, "Marda Weller")
	if text := g.facts(question{text: "nearest auctioneer", at: stormwind, side: "A"}); strings.Contains(text, "Zelena") {
		t.Errorf("sent to another continent with one around the corner:\n%s", text)
	}
	order("nearest auctioneer", "A", ratchet, "Zelena", "another continent") // none on this one
	if text := g.facts(question{text: "empty vials", at: ratchet, side: "H"}); strings.Contains(text, "Edna") {
		t.Errorf("a horde player was sent to stormwind:\n%s", text)
	}
	if text := g.facts(question{text: "what should i do next", at: ratchet, side: "H"}); text != "" {
		t.Errorf("facts out of nothing:\n%s", text)
	}
}

func TestInventedCoordinatesAreDropped(t *testing.T) {
	h := &helper{data: testData(t)}
	q := question{text: "how do i get to booty bay?", side: "H", at: spot{h.data.zones[1413], 62, 38.5}}
	render := func(name string, x float64, searched bool) map[string]any {
		r := &reply{Confidence: "high", searched: searched, Sources: []string{"game data"}}
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"places":[{"name":%q,"zone":"The Barrens","x":%g,"y":38.5}]}`, name, x)), r); err != nil {
			t.Fatal(err)
		}
		return h.render(q, r)
	}
	for _, c := range []struct {
		name     string
		x        float64
		searched bool
		kept     bool
	}{
		{"Boat Master", 62, true, false},  // the player's own position
		{"Boat Master", 63, false, false}, // from nowhere
		{"Boat Master", 63, true, true},
		{"Ranik", 63, false, true}, // the data knows better
	} {
		_, kept := render(c.name, c.x, c.searched)["places"].([]any)[0].(map[string]any)["x"]
		if kept != c.kept {
			t.Errorf("%+v: kept %v", c, kept)
		}
	}
	if out := render("Boat Master", 63, false); out["confidence"] != "low" {
		t.Errorf("an answer from memory passed as certain: %v", out)
	}
}

func TestDamagedAndPlainPictures(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 900, 200))
	pic := func() *picture {
		return &picture{900, 200, func(x, y int) [3]int { c := img.NRGBAAt(x, y); return [3]int{int(c.R), int(c.G), int(c.B)} }}
	}
	if _, err := decodeStrip(pic()); !errors.Is(err, errNoStrip) {
		t.Errorf("black picture: %v", err)
	}
	for x := range 640 {
		if x/4%2 == 0 {
			for y := range 4 {
				img.SetNRGBA(x, y, color.NRGBA{110, 110, 110, 255})
			}
		}
	}
	if _, err := decodeStrip(pic()); !errors.Is(err, errDamaged) {
		t.Errorf("ruler with no data: %v", err)
	}
	if _, err := decodeTGA(make([]byte, 40)); err == nil {
		t.Error("a half-written tga was accepted")
	}
}

func TestReadStream(t *testing.T) {
	const events = `{"type":"message_end","message":{"role":"assistant","content":[],"errorMessage":"at capacity"}}
{"type":"tool_execution_start","toolName":"web_search","args":{"query":"booty bay"}}
{"type":"tool_execution_end","toolName":"web_search","isError":false,"result":{"content":[],"details":{}}}
{"type":"tool_execution_end","toolName":"yield","isError":true,"result":{"details":{"status":"error"}}}
{"type":"tool_execution_start","toolName":"yield","args":{}}
{"type":"tool_execution_end","toolName":"yield","isError":false,"result":{"details":{"status":"success","data":{"summary":"Take the boat.","places":[{"name":"Ratchet","zone":"The Barrens","x":null,"y":null,"note":""}],"items":[{"name":"Linen Cloth","count":20}]}}}}`
	var stages []string
	r, failure := readStream(bufio.NewReader(strings.NewReader(events)), func(s string) { stages = append(stages, s) })
	if r == nil || r.Summary != "Take the boat." || *r.Items[0].Count != 20 || !r.searched || failure != "" ||
		strings.Join(stages, "|") != "searching: booty bay|writing it up" {
		t.Errorf("%+v %q %q", r, failure, stages)
	}
	first, _, _ := strings.Cut(events, "\n")
	if r, failure = readStream(bufio.NewReader(strings.NewReader(first)), func(string) {}); r != nil || failure != "at capacity" {
		t.Errorf("%+v %q", r, failure)
	}
}
