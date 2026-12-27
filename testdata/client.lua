-- A stand-in for the game client, just enough to run the real addon outside it:
--   lua5.1 client.lua <addon dir> <AddOns dir> <Screenshots dir> <pixels per unit> <question>
-- Prints what the overlay shows. Client methods it doesn't know are listed on stderr.
local addonDir, addonsDir, shotsDir, scale, question, reopen = unpack(arg)
scale = tonumber(scale)
local WIDTH, HEIGHT = 1280, 720
local now, timers, frames, unknown = 0, {}, {}, {}

local methods = {}
local Object = { __index = function(_, key)
    if methods[key] then return methods[key] end
    if type(key) == "string" and key:match("^[A-Z]") and key ~= "Highlight" then
        unknown[key] = true
        return function() end
    end
end }
local function New(parent)
    local o = setmetatable({ parent = parent, shown = true, scripts = {}, events = {}, kids = {} }, Object)
    if parent then parent.kids[#parent.kids + 1] = o end
    frames[#frames + 1] = o
    return o
end
function methods:CreateTexture() return New(self) end
function methods:CreateFontString() return New(self) end
function methods:SetScript(name, fn) self.scripts[name] = fn end
function methods:RegisterEvent(e) self.events[e] = true end
function methods:UnregisterEvent(e) self.events[e] = nil end
function methods:UnregisterAllEvents() self.events = {} end
function methods:IsEventRegistered(e) return self.events[e] == true end
function methods:Show() self.shown = true end
function methods:Hide()
    local was = self.shown
    self.shown = false
    if was and self.scripts.OnHide then self.scripts.OnHide(self) end
end
function methods:SetShown(v) assert(type(v) == "boolean"); self.shown = v end
function methods:SetEnabled(v) assert(type(v) == "boolean"); self.enabled = v end
function methods:IsShown() return self.shown end
function methods:SetText(t) self.text = assert(t); if self.scripts.OnTextChanged then self.scripts.OnTextChanged(self) end end
function methods:GetText() return self.text or "" end
function methods:SetWidth(w) self.w = w end
function methods:SetHeight(h) self.h = h end
function methods:SetSize(w, h) self.w, self.h = w, h end
function methods:GetWidth() return self.w or 0 end
function methods:GetHeight() return self.h or 0 end
function methods:GetVerticalScroll() return 0 end
function methods:GetStringWidth()
    if not self.advance then return 6 * #self.text end
    local width = 0
    for c in self.text:gmatch("[%z\1-\127\194-\244][\128-\191]*") do
        local a, b, d = c:byte(1, 3)
        width = width + self.advance(d and (a - 224) * 4096 + (b - 128) * 64 + d - 128 or a)
    end
    return width
end
function methods:GetStringHeight() return 14 * math.ceil((#self.text + 1) / 70) end
function methods:SetPoint(...) self.point = { ... } end
function methods:SetColorTexture(r, g, b) self.color = { r, g, b } end
function methods:GetParent() return self.parent end

-- Fonts: read from disk once, like the client does, and measured from their own tables.
STANDARD_TEXT_FONT = "Fonts\\FRIZQT__.TTF"
AskAIDB = { font = tonumber(os.getenv("FONT") or "") }
local loaded = {}
local function Load(path)
    local file = io.open(addonsDir .. path:gsub("^Interface\\AddOns", ""):gsub("\\", "/"), "rb")
    if not file or os.getenv("NOFONTS") then return false end
    local data = file:read("*a")
    file:close()
    local function U16(at) local a, b = data:byte(at + 1, at + 2) return a * 256 + b end
    local function U32(at) return U16(at) * 65536 + U16(at + 2) end
    local tables = {}
    for i = 0, U16(4) - 1 do tables[data:sub(13 + i * 16, 16 + i * 16)] = U32(12 + i * 16 + 8) end
    local cmap = tables.cmap + U32(tables.cmap + 8)
    local ranges = U16(cmap + 6) / 2
    return function(code)
        for i = 0, ranges - 1 do
            local last, first = U16(cmap + 14 + 2 * i), U16(cmap + 16 + 2 * (ranges + i))
            if code >= first and code <= last then
                local at = cmap + 16 + 2 * (3 * ranges + i)
                return U16(tables.hmtx + 4 * U16(at + U16(at) + 2 * (code - first))) / U16(tables.head + 18)
            end
        end
        error("no glyph for " .. code)
    end
end
function methods:SetFont(path, size)
    if path == STANDARD_TEXT_FONT then self.advance = nil return true end
    if loaded[path] == nil then loaded[path] = Load(path) end
    if not loaded[path] then error("font not loaded") end
    self.advance = function(code) return loaded[path](code) * size end
    return true
end

local function Visible(o) while o do if not o.shown then return false end o = o.parent end return true end
local function Fire(event)
    for i = 1, #frames do
        local f = frames[i]
        if f.events[event] and f.scripts.OnEvent then f.scripts.OnEvent(f, event) end
    end
end

UIParent = New()
ActionStatus = New(); ActionStatus.events.SCREENSHOT_SUCCEEDED = true
GameTooltip = New()
UISpecialFrames, SlashCmdList, tinsert = {}, {}, table.insert
GameFontHighlight, GameFontNormal, GameFontNormalSmall, GameFontDisableSmall, GameFontHighlightMedium = {}, {}, {}, {}, {}
ITEM_QUALITY_COLORS = { [1] = { hex = "|cffffffff" } }
function CreateFrame(_, name, parent) local f = New(parent); if name then _G[name] = f end return f end
function strtrim(s) return (s:gsub("^%s+", ""):gsub("%s+$", "")) end
function GetTime() return now end
time = os.time
function InCombatLockdown() return false end
function GetPhysicalScreenSize() return WIDTH, HEIGHT end
local cvars = { screenshotFormat = "jpeg" }
function GetCVar(n) return cvars[n] end
function SetCVar(n, v) cvars[n] = v end
local bindings = {}
function GetBindingKey(c) for k, v in pairs(bindings) do if v == c then return k end end end
function GetBindingAction(k) return bindings[k] or "" end
function SetBinding(k, c) bindings[k] = c end
function SaveBindings() end
function GetCurrentBindingSet() return 1 end
C_Timer = {
    After = function(s, fn) timers[#timers + 1] = { at = now + s, fn = fn } end,
    NewTicker = function(s, fn) timers[#timers + 1] = { at = now + s, fn = fn, every = s } end,
}
function UnitLevel() return 32 end
function UnitRace() return "Orc" end
function UnitClass() return "Mage" end
function UnitFactionGroup() return "Horde" end
function GetRealZoneText() return "The Barrens" end
function GetSubZoneText() return "Ratchet" end
function GetInstanceInfo() return "Kalimdor", "none" end
function GetBindLocation() return "The Crossroads" end
function GetMoney() return 123456 end
function GetProfessions() return 1, nil, 2 end
function GetProfessionInfo(i) return i == 1 and "Alchemy" or "Fishing", nil, 150, 225 end
C_Map = {
    GetBestMapForUnit = function() return 1413 end,
    GetPlayerMapPosition = function() return { GetXY = function() return player.x, player.y end } end,
    GetMapWorldSize = function() return 10133, 6756 end,
}
C_QuestLog = {
    GetNumQuestLogEntries = function() return 3 end,
    GetInfo = function(i) return ({
        { title = "The Barrens", isHeader = true },
        { title = "Vial Business", questID = 1, level = 30 },
        { title = "Samophlange", questID = 2, level = 14 },
    })[i] end,
    IsComplete = function() return false end,
    GetQuestObjectives = function(id) return { { text = "objective of " .. id } } end,
}
C_Item = { GetItemIconByID = function(id) return 1000 + id end }
Auctionator = { API = { v1 = {
    ConvertToSearchString = function(_, term)
        assert(term.isExact)
        return ('"%s" x%s'):format(term.searchString, tostring(term.quantity))
    end,
    CreateShoppingList = function(_, name, searches) print("LIST " .. name .. ": " .. table.concat(searches, ", ")) end,
    GetVendorPriceByItemID = function(_, id) return id == 3371 and 4 or nil end,
    GetAuctionPriceByItemID = function(_, id) return id == 2589 and 45 or nil end,
    GetAuctionAgeByItemID = function() return 27 end,
} } }
local placed = {}
player = { x = 0.62, y = 0.385 }
local function Key(w) return w[1] .. "/" .. w[2] .. "/" .. w[3] end
TomTom = {
    AddWaypoint = function(_, map, x, y, o)
        local w = { map, x, y, title = o.title, arrivaldistance = 15 }
        placed[Key(w)] = placed[Key(w)] or w
        return placed[Key(w)]
    end,
    RemoveWaypoint = function(_, w) placed[Key(w)] = nil end,
    IsValidWaypoint = function(_, w) return placed[Key(w)] ~= nil end,
    SetCrazyArrow = function(_, w, dist, title)
        assert(dist == 15 and placed[Key(w)] == w)
        pointedAt = title
        print(("ARROW %d %.3f %.3f %s"):format(w[1], w[2], w[3], title))
    end,
}
function RemoveWaypoint() placed = {} end
function wipe(t) for k in pairs(t) do t[k] = nil end return t end
C_AddOns = { LoadAddOn = function(name)
    local chunk = loadfile(addonsDir .. "/" .. name .. "/Inbox.lua")
    if not chunk then return false, "MISSING" end
    chunk()
    return true
end }

local function LE16(n) return string.char(n % 256, math.floor(n / 256)) end
local shots = 0
function Screenshot()
    assert(cvars.screenshotFormat == "tga")
    assert(not ActionStatus.events.SCREENSHOT_SUCCEEDED)
    local pixels = {}
    for i = 1, WIDTH * HEIGHT do pixels[i] = "\90\120\60" end
    for _, o in ipairs(frames) do
        if o.color and o.point and #o.point == 5 and o.w == 4 and Visible(o) then
            local x, y = o.point[4], -o.point[5]
            local c = string.char(math.floor(o.color[3] * 255 + .5), math.floor(o.color[2] * 255 + .5), math.floor(o.color[1] * 255 + .5))
            for py = math.floor(y * scale + .5), math.floor((y + o.h) * scale + .5) - 1 do
                for px = math.floor(x * scale + .5), math.floor((x + o.w) * scale + .5) - 1 do
                    pixels[(HEIGHT - 1 - py) * WIDTH + px + 1] = c -- bottom row first
                end
            end
        end
    end
    shots = shots + 1
    local f = assert(io.open(("%s/WoWScrnShot_%d.tga"):format(shotsDir, shots), "wb"))
    f:write("\0\0\2", ("\0"):rep(9), LE16(WIDTH), LE16(HEIGHT), "\24\0", table.concat(pixels))
    f:close()
    timers[#timers + 1] = { at = now + 0.2, fn = function() Fire("SCREENSHOT_SUCCEEDED") end }
end

local function LoadAddon()
    local ns = {}
    for line in io.lines(addonDir .. "/AskAI.toc") do
        local file = line:match("^(%w+%.lua)")
        if file then assert(loadfile(addonDir .. "/" .. file))("AskAI", ns) end
    end
end
LoadAddon()

local function Step(delta)
    now = now + delta
    for i = 1, #frames do
        local f = frames[i]
        if f.scripts.OnUpdate and Visible(f) then f.scripts.OnUpdate(f, delta) end
    end
    local due = timers
    timers = {}
    for _, t in ipairs(due) do
        if t.at <= now then
            t.fn()
            if t.every then t.at = now + t.every; timers[#timers + 1] = t end
        else
            timers[#timers + 1] = t
        end
    end
end

Fire("PLAYER_LOGIN")
if reopen then
    -- The typing key never records.
    AskAI_Toggle()
    for _ = 1, 20 do Step(0.1) end
    AskAI_Toggle()
    assert(shots == 0, "the typing key took a screenshot")
    -- Record and close at once, then record in an overlay opened to type.
    AskAI_ToggleVoice()
    Step(0.1)
    AskAI_ToggleVoice()
    for _ = 1, 50 do Step(0.1) end
    AskAI_Toggle()
    Step(0.1)
    AskAI_ToggleVoice()
    for _ = 1, 20 do Step(0.1) end
    print("SHOTS " .. shots)
end
SlashCmdList.ASKAI(question)
local function PrintTexts()
    for _, o in ipairs(frames) do
        if o.text and Visible(o) then print("TEXT " .. o.text:gsub("\n", " / ")) end
    end
end
local last, reloaded
for _ = 1, 2000 do
    Step(0.1)
    local pending = AskAICharDB.pending
    if not pending then break end
    if pending.stage ~= last then last = pending.stage; print("STAGE " .. last) end
    if pending.needsReload then
        PrintTexts()
        print("RELOAD")
        frames, timers, reloaded = { UIParent, ActionStatus, GameTooltip }, {}, true
        LoadAddon()
        Fire("PLAYER_LOGIN")
    end
    os.execute("sleep " .. (os.getenv("STEP") or "0.01"))
end
if reloaded then
    -- Opened with the typing key to read the answer: no screenshot, even with dictation on.
    local before = shots
    AskAI_Toggle()
    for _ = 1, 20 do Step(0.1) end
    assert(shots == before, "reading an answer started dictation")
end
assert(not AskAICharDB.pending, "never answered")
Step(0.1)
assert(cvars.screenshotFormat == "jpeg", "the player's screenshot format wasn't put back")
assert(ActionStatus.events.SCREENSHOT_SUCCEEDED, "the screenshot notice wasn't put back")
assert(bindings["CTRL-SHIFT-A"] == "ASKAI_TOGGLE")
PrintTexts()
for _, o in ipairs(frames) do
    if o.place and Visible(o) then
        o.scripts.OnClick(o)
        o.scripts.OnClick(o)
        print("LABEL " .. o.text)
    end
end
-- Clicks the button that says `text`, or returns false when it can't be clicked.
local function Click(text)
    for _, o in ipairs(frames) do
        if o.text == text and o.scripts.OnClick and Visible(o) and o.enabled ~= false then
            o.scripts.OnClick(o)
            return true
        end
    end
    return false
end
local function Shows(text)
    for _, o in ipairs(frames) do
        if o.text == text and Visible(o) then return true end
    end
    return false
end
if #(AskAICharDB.answers[1].items or {}) > 0 then
    assert(Click("shopping list") and Shows("list saved") and not Shows("shopping list"))
    local installed = Auctionator
    Auctionator = nil
    AskAI_Toggle(); AskAI_Toggle()
    assert(not Shows("list saved") and not Shows("shopping list"), "a shopping list offered without Auctionator")
    Auctionator = installed
end
assert(not Shows("<"), "paging offered with a single answer")
local asked = AskAICharDB.answers[1].question
assert(Click("clear") and not Shows(asked) and not Shows("clear"), "the answer wasn't cleared")
for _, o in ipairs(frames) do
    assert(not (o.place and Visible(o)), "a cleared answer still shows")
end
assert(not Click(">") and Click("<") and Shows(asked), "a cleared answer can't be paged back to")
table.insert(AskAICharDB.answers, 1, { state = "done", question = "older one", summary = "older answer" })
AskAICharDB.viewing = 2
AskAI_Toggle(); AskAI_Toggle()
assert(Shows("2 / 2") and not Click(">") and Click("<"))
assert(Shows("older one") and not Shows(asked) and Shows("1 / 2") and not Click("<"))
assert(not Shows("list saved") and not Shows("shopping list"), "a shopping list offered without items")
assert(Click(">") and Shows(asked) and not Shows("older one"))
print("PAGED")

-- The route.
local function Row(name)
    for _, o in ipairs(frames) do
        if o.place and o.place.name == name and Visible(o) then return o end
    end
end
local function Press(button) assert(Visible(button)); button.scripts.OnClick(button) end
local function Labels(...)
    for i, name in ipairs({ "A", "B", "C" }) do
        local row, want = Row(name), select(i, ...)
        local got = row.text .. (Visible(row.add) and " " .. row.add.text or "")
        assert(got == want, name .. ": " .. got .. ", not " .. want)
    end
end
local function Pointed(name) assert(pointedAt == name, "pointed at " .. tostring(pointedAt) .. ", not " .. name) end
local function RouteThrough()
    player.x, player.y = 0.9, 0.9
    AskAICharDB.answers[2] = { state = "done", question = "route", summary = "", places = {
        { name = "A", zone = "Z", map = 1413, x = 10, y = 10 }, { name = "B", zone = "Z", map = 1413, x = 20, y = 20 },
        { name = "C", zone = "Z", map = 1413, x = 30, y = 30 } } }
    AskAICharDB.route = {}
    AskAI_Toggle(); AskAI_Toggle()
    Labels("set waypoint", "set waypoint", "set waypoint")
    Press(Row("A"))
    Labels("waypoint set", "set waypoint +", "set waypoint +")
    Press(Row("B").add); Press(Row("C").add)
    Labels("waypoint set", "stop 2 -", "stop 3 -")
    Press(Row("B").add)
    Labels("waypoint set", "set waypoint +", "stop 2 -")
    Press(Row("B").add)
    Step(1)
    Pointed("A")
    player.x, player.y = 0.101, 0.1 -- about 10 yards away
    Step(1)
    Pointed("C")
    Labels("set waypoint +", "stop 2 -", "waypoint set")
    Press(Row("B")) -- now, C after it
    Labels("set waypoint +", "waypoint set", "stop 2 -")
    Step(1)
    Pointed("B")
    RemoveWaypoint() -- by hand: skips it
    Step(1)
    Pointed("C")
    player.x, player.y = 0.3, 0.3
    Step(1)
    assert(#AskAICharDB.route == 0)
    Labels("set waypoint", "set waypoint", "set waypoint")
end
RouteThrough()
-- Again with the game's own pin.
TomTom = nil
UiMapPoint = { CreateFromCoordinates = function(map, x, y) return { map, x, y } end }
C_SuperTrack = { SetSuperTrackedUserWaypoint = function() end }
C_Map.CanSetUserWaypointOnMap = function() return true end
C_Map.SetUserWaypoint = function(p) pointedAt = ({ [0.1] = "A", [0.2] = "B", [0.3] = "C" })[p[2]] end
C_Map.HasUserWaypoint = function() return pointedAt ~= nil end
function RemoveWaypoint() pointedAt = nil end
frames, timers = { UIParent, ActionStatus, GameTooltip }, {}
LoadAddon()
Fire("PLAYER_LOGIN")
AskAI_Toggle()
RouteThrough()
print("ROUTED")
local names = {}
for name in pairs(unknown) do names[#names + 1] = name end
table.sort(names)
io.stderr:write("UNSTUBBED " .. table.concat(names, " ") .. "\n")
