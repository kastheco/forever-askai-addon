-- What the ai is told about the player. Every line is gathered on its own: an API
-- that is missing, fails or returns a protected value only drops its line.
local _, ns = ...

local Context = {}
ns.Context = Context

local function Clean(text)
    text = tostring(text):gsub("|c%x%x%x%x%x%x%x%x", ""):gsub("|cn[%w_]*:", ""):gsub("|r", "")
    text = text:gsub("|H.-|h(.-)|h", "%1"):gsub("|T.-|t", ""):gsub("|A.-|a", ""):gsub("|n", " ")
    return (text:gsub("[%c]+", " "))
end

-- The player's map and position (0 to 100), both nil where the game hides them
-- (inside instances).
function Context.Position()
    local map = C_Map.GetBestMapForUnit("player")
    local position = map and C_Map.GetPlayerMapPosition(map, "player")
    if not position then
        return map
    end
    local x, y = position:GetXY()
    return map, x * 100, y * 100
end

local LINES = {}

function LINES.character()
    return ("character: level %d %s %s, %s"):format(UnitLevel("player"), (UnitRace("player")),
        (UnitClass("player")), (UnitFactionGroup("player")))
end

function LINES.location()
    local zone, subzone = GetRealZoneText(), GetSubZoneText()
    local text = "location: " .. zone
    if subzone and subzone ~= "" and subzone ~= zone then
        text = text .. ", " .. subzone
    end
    local _, x, y = Context.Position()
    if x then
        text = text .. (" (%.1f, %.1f)"):format(x, y)
    end
    local name, kind = GetInstanceInfo()
    if kind and kind ~= "none" then
        text = text .. (", inside the %s %s"):format(kind, name)
    end
    return text
end

function LINES.hearth()
    return "hearthstone set to: " .. GetBindLocation()
end

function LINES.gold()
    local copper = GetMoney()
    return ("money: %dg %ds"):format(math.floor(copper / 10000), math.floor(copper / 100) % 100)
end

function LINES.professions()
    local list = {}
    for _, index in pairs({ GetProfessions() }) do
        local name, _, rank, max = GetProfessionInfo(index)
        list[#list + 1] = ("%s %d/%d"):format(name, rank, max)
    end
    return #list > 0 and "professions: " .. table.concat(list, ", ") or nil
end

-- Item ids of what each profession's recipes need. The helper app fills this in when it
-- installs the addon.
ns.materials = {}

-- What one of an item costs, in copper, from Auctionator: a vendor's price where the
-- player has seen one, or their last scan's lowest with its age in days. Nil without.
function ns.Price(item)
    if not (Auctionator and Auctionator.API) then
        return
    end
    local auctionator = Auctionator.API.v1
    local vendor = auctionator.GetVendorPriceByItemID("Ask AI", item)
    if vendor then
        return vendor
    end
    local each = auctionator.GetAuctionPriceByItemID("Ask AI", item)
    if each then
        return each, auctionator.GetAuctionAgeByItemID("Ask AI", item) or 99
    end
end

function LINES.prices(question)
    local text, list = question:lower():gsub("[^%a]", ""), {}
    for profession, ids in pairs(ns.materials) do
        if text:find(profession, 1, true) then
            for _, id in ipairs(ids) do
                local each, days = ns.Price(id)
                if each then
                    list[#list + 1] = (("%d=%.1f/%s"):format(id, each, days or "v"):gsub("%.0/", "/"))
                end
            end
        end
    end
    return #list > 0 and "prices: " .. table.concat(list, ",") or nil
end

-- Whether the question is about this quest: it asks about quests in general, or
-- shares a word of the title.
local COMMON = { with = true, from = true, that = true, this = true, where = true, what = true, find = true,
    have = true, into = true, your = true, need = true, when = true, does = true, closest = true, best = true }

local function IsReferenced(title, question)
    if question:find("quest", 1, true) then
        return true
    end
    for word in title:lower():gmatch("[%a']+") do
        if #word >= 4 and not COMMON[word] and question:find(word, 1, true) then
            return true
        end
    end
    return false
end

function LINES.quests(question)
    question = question:lower()
    local lines = {}
    for i = 1, C_QuestLog.GetNumQuestLogEntries() do
        local info = C_QuestLog.GetInfo(i)
        if info and not info.isHeader and not info.isHidden then
            local text = ("- %s (level %d)"):format(Clean(info.title), info.level or 0)
            if C_QuestLog.IsComplete(info.questID) then
                text = text .. ", ready to turn in"
            elseif IsReferenced(info.title, question) then
                local objectives = {}
                for _, objective in ipairs(C_QuestLog.GetQuestObjectives(info.questID) or {}) do
                    if objective.text and objective.text ~= "" then
                        objectives[#objectives + 1] = Clean(objective.text)
                    end
                end
                if #objectives > 0 then
                    text = text .. ": " .. table.concat(objectives, "; ")
                end
            end
            lines[#lines + 1] = text
        end
    end
    return #lines > 0 and "active quests:\n" .. table.concat(lines, "\n") or nil
end

-- Known flight paths can only be read at a flight master: remembered from there.
function Context.RememberFlightPaths()
    local known = AskAICharDB.flightPaths or {}
    AskAICharDB.flightPaths = known
    local map = GetTaxiMapID and GetTaxiMapID() or C_Map.GetBestMapForUnit("player")
    for _, node in ipairs(map and C_TaxiMap.GetAllTaxiNodes(map) or {}) do
        if node.name and node.state ~= Enum.FlightPathState.Unreachable then
            known[node.name] = true
        end
    end
end

function LINES.flights()
    local names = {}
    for name in pairs(AskAICharDB.flightPaths or {}) do
        names[#names + 1] = name
    end
    table.sort(names)
    return #names > 0 and "known flight paths: " .. table.concat(names, "; ")
        or "known flight paths: not recorded yet"
end

local ORDER = { "character", "location", "hearth", "gold", "professions", "flights", "prices", "quests" }

-- The context as text, at most `limit` bytes (whole lines, the quests cut first).
function Context.Text(question, limit)
    local out, size = {}, 0
    for _, name in ipairs(ORDER) do
        local ok, text = pcall(LINES[name], question)
        if ok and text and not (issecretvalue and issecretvalue(text)) then
            for line in text:gmatch("[^\n]+") do
                if size + #line + 1 > limit then
                    return table.concat(out, "\n")
                end
                out[#out + 1] = line
                size = size + #line + 1
            end
        end
    end
    return table.concat(out, "\n")
end
