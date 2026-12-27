-- The overlay: a text box near the top of the screen, progress under it while a
-- question is out, then the answer.
local _, ns = ...

local Overlay = {}
ns.Overlay = Overlay

local WIDTH, PADDING, INPUT_HEIGHT, MAX_BODY = 560, 14, 32, 420
local TEXT_WIDTH = WIDTH - 2 * PADDING - 8

local frame, input, status, elapsed, track, sweep, scroll, body, footer, reload, clear
local older, page, newer, shopping
local height = 0
local texts, items, waypoints = {}, {}, {}
local usedTexts, usedItems, usedWaypoints
local WAYPOINT_WIDTH, WAYPOINT_HEIGHT = 124, 28

-- Model and web text is shown as it is: no colours, links or textures of its own.
local function Plain(text)
    return (tostring(text or ""):gsub("|", "||"))
end

-- Body ------------------------------------------------------------------------

local function Text(font, text, gap, indent, right)
    usedTexts = usedTexts + 1
    local line = texts[usedTexts]
    if not line then
        line = body:CreateFontString(nil, "ARTWORK")
        line:SetJustifyH("LEFT")
        line:SetSpacing(3)
        texts[usedTexts] = line
    end
    height = height + gap
    line:SetFontObject(font)
    line:SetWidth(TEXT_WIDTH - (indent or 0) - (right or 0))
    line:ClearAllPoints()
    line:SetPoint("TOPLEFT", indent or 0, -height)
    line:SetText(text)
    line:Show()
    local top = height
    height = height + line:GetStringHeight()
    return line, top
end

local function OnEnter(self)
    self.Highlight:Show()
    GameTooltip:SetOwner(self, "ANCHOR_RIGHT")
    GameTooltip:SetHyperlink("item:" .. self.item)
    GameTooltip:Show()
end

local function OnLeave(self)
    self.Highlight:Hide()
    GameTooltip:Hide()
end

-- The route: AskAICharDB.route lists the places to go to, the one the arrow points at
-- first. Its saved places are copies, so they're compared by what they say.
local ARRIVED = 15 -- yards
local pointed -- whether the arrow has been set since the ui loaded
local waypoint -- TomTom's, for the first place

local function Stop(place)
    for i, stop in ipairs(AskAICharDB.route) do
        if stop.map == place.map and stop.x == place.x and stop.y == place.y and stop.name == place.name then
            return i
        end
    end
end

-- Points the player at a place, and pins it on the maps. True when it worked.
local function Point(place)
    if TomTom and TomTom.AddWaypoint then
        local old = waypoint
        waypoint = TomTom:AddWaypoint(place.map, place.x / 100, place.y / 100, { title = place.name, from = "Ask AI" })
        if old and old ~= waypoint then
            TomTom:RemoveWaypoint(old)
        end
        -- A waypoint that was already there, or a player who turned off TomTom's
        -- automatic arrow, would otherwise leave the arrow where it was.
        TomTom:SetCrazyArrow(waypoint, waypoint.arrivaldistance, place.name)
    elseif C_Map.CanSetUserWaypointOnMap(place.map) then
        C_Map.SetUserWaypoint(UiMapPoint.CreateFromCoordinates(place.map, place.x / 100, place.y / 100))
        C_SuperTrack.SetSuperTrackedUserWaypoint(true)
    else
        print("|cff7fd5ffask ai:|r the game doesn't allow a waypoint on that map.")
        return false
    end
    pointed = true
    return true
end

local function Say(what, place)
    print(("|cff7fd5ffask ai:|r %s: %s (%.1f, %.1f)"):format(what, Plain(place.name), place.x, place.y))
end

local function LabelWaypoints()
    local route = AskAICharDB.route
    for _, button in ipairs(waypoints) do
        local stop = Stop(button.place)
        button:SetText(stop == 1 and "waypoint set" or stop and "stop " .. stop or "set waypoint")
        button.add:SetShown(#route > 0 and stop ~= 1)
        button.add:SetText(stop and "-" or "+")
    end
end

-- Goes to a place now: a later stop moves to the front, any other starts a new route.
local function GoTo(self)
    local place, route = self.place, AskAICharDB.route
    if Point(place) then
        local stop = Stop(place)
        if stop then
            table.remove(route, stop)
        else
            wipe(route)
        end
        table.insert(route, 1, place)
        Say("waypoint set", place)
        LabelWaypoints()
    end
end

-- Adds a place to the end of the route, or takes it out again.
local function ToggleStop(self)
    local place, route = self:GetParent().place, AskAICharDB.route
    local stop = Stop(place)
    if stop then
        table.remove(route, stop)
    else
        route[#route + 1] = place
        Say("stop " .. #route, place)
    end
    LabelWaypoints()
end

-- Moves on to the next stop once the player gets to one, or removes its waypoint.
function Overlay.FollowRoute()
    local route = AskAICharDB.route
    local place = route[1]
    if not place or not pointed then
        return
    end
    local gone
    if waypoint then
        gone = not TomTom:IsValidWaypoint(waypoint)
    else
        gone = not C_Map.HasUserWaypoint()
    end
    if not gone then
        local position = C_Map.GetPlayerMapPosition(place.map, "player")
        if not position then
            return -- elsewhere
        end
        local x, y = position:GetXY()
        local width, length = C_Map.GetMapWorldSize(place.map)
        x, y = (x - place.x / 100) * width, (y - place.y / 100) * length
        if x * x + y * y > ARRIVED * ARRIVED then
            return
        end
    end
    table.remove(route, 1)
    if route[1] and Point(route[1]) then
        Say("next stop", route[1])
    end
    LabelWaypoints()
end

-- Sets the arrow again after a reload.
function Overlay.ResumeRoute()
    if AskAICharDB.route[1] then
        Point(AskAICharDB.route[1])
    end
end

-- A place, with its waypoint button at the right and a small one that adds it to the
-- route.
local function PlaceRow(text, place)
    usedWaypoints = usedWaypoints + 1
    local button = waypoints[usedWaypoints]
    if not button then
        button = CreateFrame("Button", nil, body, "UIPanelButtonTemplate")
        button:SetSize(WAYPOINT_WIDTH, WAYPOINT_HEIGHT)
        button:SetScript("OnClick", GoTo)
        button.add = CreateFrame("Button", nil, button, "UIPanelButtonTemplate")
        button.add:SetSize(WAYPOINT_HEIGHT, WAYPOINT_HEIGHT)
        button.add:SetPoint("RIGHT", button, "LEFT", -4, 0)
        button.add:SetScript("OnClick", ToggleStop)
        waypoints[usedWaypoints] = button
    end
    button.place = place
    local _, top = Text(GameFontHighlight, text, 9, 10, WAYPOINT_WIDTH + WAYPOINT_HEIGHT + 14)
    height = math.max(height, top + WAYPOINT_HEIGHT)
    button:ClearAllPoints()
    button:SetPoint("TOPRIGHT", 0, -top)
    button:Show()
end

-- An item, with its tooltip. Shift-click links it in chat.
local function ItemRow(text, item)
    usedItems = usedItems + 1
    local button = items[usedItems]
    if not button then
        button = CreateFrame("Button", nil, body)
        button.Highlight = button:CreateTexture(nil, "BACKGROUND")
        button.Highlight:SetAllPoints()
        button.Highlight:SetColorTexture(1, 1, 1, 0.08)
        button.Highlight:Hide()
        button:SetScript("OnEnter", OnEnter)
        button:SetScript("OnLeave", OnLeave)
        button:SetScript("OnClick", function(self)
            local _, link = C_Item.GetItemInfo(self.item)
            if link and IsModifiedClick() then
                HandleModifiedItemClick(link)
            end
        end)
        items[usedItems] = button
    end
    button.item = item
    local line, top = Text(GameFontHighlight, text, 7, 10)
    button:ClearAllPoints()
    button:SetPoint("TOPLEFT", 0, -(top - 3))
    button:SetSize(TEXT_WIDTH, line:GetStringHeight() + 6)
    button:Show()
end

local function Heading(text)
    return Text(GameFontNormalSmall, text, 14)
end

local listed -- the answer whose items were put in Auctionator last

-- Puts the items in Auctionator's "Ask AI" shopping list, replacing what was there.
local function SaveShoppingList(self)
    local auctionator, searches = Auctionator.API.v1, {}
    for i, item in ipairs(self.answer.items) do
        searches[i] = auctionator.ConvertToSearchString("Ask AI", {
            searchString = item.name, isExact = true, quantity = item.count,
        })
    end
    auctionator.CreateShoppingList("Ask AI", "Ask AI", searches)
    listed = self.answer
    self:SetText("list saved")
    print("|cff7fd5ffask ai:|r saved as \"Ask AI\" in Auctionator's shopping tab.")
end

local function Distance(yards)
    if yards >= 1000 then
        return ("%.1fk yd"):format(yards / 1000)
    end
    return ("%d yd"):format(math.floor(yards + 0.5))
end

local function Money(copper)
    copper = math.floor(copper + 0.5)
    local gold, silver, rest = math.floor(copper / 10000), math.floor(copper / 100) % 100, copper % 100
    local parts = {}
    if gold > 0 then parts[#parts + 1] = gold .. "g" end
    if silver > 0 then parts[#parts + 1] = silver .. "s" end
    if gold == 0 and rest > 0 then parts[#parts + 1] = rest .. "c" end
    return table.concat(parts, " ")
end

local function DrawAnswer(answer)
    Text(GameFontDisableSmall, Plain(answer.question), 0)
    if answer.state == "error" then
        Text(GameFontHighlight, "|cffff8080" .. Plain(answer.summary) .. "|r", 8)
        return
    end
    Text(GameFontHighlightMedium or GameFontHighlight, Plain(answer.summary), 8)
    if answer.steps and #answer.steps > 0 then
        Heading("steps")
        for i, step in ipairs(answer.steps) do
            local _, top = Text(GameFontHighlight, Plain(step), 6, 26)
            local after = height
            height = top
            Text(GameFontNormal, i .. ".", 0, 8)
            height = after
        end
    end
    if answer.places and #answer.places > 0 then
        Heading("places")
        for _, place in ipairs(answer.places) do
            local text = "|cff7fd5ff" .. Plain(place.name) .. "|r  |cffb0b0b0" .. Plain(place.zone)
            if place.x then
                text = text .. (" (%.1f, %.1f)"):format(place.x, place.y)
            end
            if place.yards then
                text = text .. "  " .. Distance(place.yards)
            end
            text = text .. "|r"
            if place.note and place.note ~= "" then
                text = text .. "\n" .. Plain(place.note)
            end
            if place.x and place.map then
                PlaceRow(text, place)
            else
                Text(GameFontHighlight, text, 7, 10)
            end
        end
        LabelWaypoints()
    end
    if answer.items and #answer.items > 0 then
        local _, top = Heading("items")
        if Auctionator and Auctionator.API then
            shopping.answer = answer
            shopping:SetText(answer == listed and "list saved" or "shopping list")
            shopping:ClearAllPoints()
            shopping:SetPoint("TOPRIGHT", 0, -(top - 8))
            shopping:Show()
        end
        local total, oldest, unpriced = 0, 0, {}
        for _, item in ipairs(answer.items) do
            local color = ITEM_QUALITY_COLORS[item.quality or 1]
            local icon = C_Item.GetItemIconByID(item.id)
            local text = icon and ("|T%d:20:20:0:0:64:64:5:59:5:59|t  "):format(icon) or ""
            if item.count then
                text = text .. item.count .. " "
            end
            text = text .. (color and color.hex or "|cffffffff") .. Plain(item.name) .. "|r"
            local each, days = ns.Price(item.id)
            if each then
                text = text .. "  |cff909090" .. Money(each * (item.count or 1)) .. (item.count and "" or " each") .. "|r"
                total = total + each * (item.count or 0)
                oldest = math.max(oldest, days or 0)
            elseif item.count then
                unpriced[#unpriced + 1] = Plain(item.name)
            end
            ItemRow(text, item.id)
        end
        local costs = {}
        if total > 0 then
            costs[1] = "about " .. Money(total) .. " in total"
                .. (#unpriced > 0 and ", without " .. table.concat(unpriced, ", ") or "") .. "."
        end
        if oldest > 1 then
            costs[#costs + 1] = ("the oldest price is from %d days ago, scan the auction house for new ones."):format(oldest)
        end
        if #costs > 0 then
            Text(GameFontDisableSmall, table.concat(costs, " "), 8, 10)
        end
    end
    local notes = {}
    if answer.confidence == "low" then
        notes[#notes + 1] = "|cffffc060not sure about this one, double-check it.|r"
    end
    if answer.sources and #answer.sources > 0 then
        notes[#notes + 1] = "from " .. Plain(table.concat(answer.sources, ", "))
    end
    if #notes > 0 then
        Text(GameFontDisableSmall, table.concat(notes, "\n"), 14)
    end
end

-- Frame -----------------------------------------------------------------------

local function OnUpdate(_, delta)
    local pending = AskAICharDB.pending
    if not pending then
        return
    end
    elapsed:SetText(("%ds"):format(math.max(0, time() - pending.askedAt)))
    frame.phase = ((frame.phase or 0) + delta / 1.6) % 1
    local room = track:GetWidth() - sweep:GetWidth()
    -- Back and forth, slowing at both ends.
    sweep:SetPoint("LEFT", track, "LEFT", room * (0.5 - 0.5 * math.cos(frame.phase * 2 * math.pi)), 0)
end

local function Create()
    frame = CreateFrame("Frame", "AskAIOverlay", UIParent, "TooltipBackdropTemplate")
    frame:Hide()
    frame:SetWidth(WIDTH)
    frame:SetPoint("TOP", UIParent, "TOP", 0, -160)
    frame:SetFrameStrata("DIALOG")
    frame:SetToplevel(true)
    frame:SetClampedToScreen(true)
    frame:EnableMouse(true)
    frame:SetScript("OnUpdate", OnUpdate)
    frame:SetScript("OnHide", function(self)
        if not self:IsShown() then -- closed, not just the whole ui hidden
            ns.CancelDictation()
        end
    end)
    -- Escape closes it once the text box has let go of the keyboard.
    tinsert(UISpecialFrames, "AskAIOverlay")

    input = CreateFrame("EditBox", nil, frame)
    input:SetHeight(INPUT_HEIGHT)
    input:SetPoint("TOPLEFT", PADDING, -8)
    input:SetPoint("TOPRIGHT", -PADDING, -8)
    input:SetFontObject(GameFontHighlightMedium or GameFontHighlight)
    input:SetAutoFocus(false)
    input:SetMaxLetters(400)
    local placeholder = input:CreateFontString(nil, "OVERLAY", "GameFontDisable")
    placeholder:SetPoint("LEFT", 2, 0)
    placeholder:SetText("ask anything, like \"where's the closest place to buy empty vials?\"")
    input:SetScript("OnTextChanged", function(self)
        placeholder:SetShown(self:GetText() == "")
    end)
    input:SetScript("OnEscapePressed", Overlay.Close)
    input:SetScript("OnEnterPressed", function(self)
        if strtrim(self:GetText()) == "" or AskAICharDB.pending then
            return
        end
        ns.Ask(self:GetText())
        self:SetText("")
        -- The keyboard goes back to the game while the question is out.
        self:ClearFocus()
    end)

    status = frame:CreateFontString(nil, "ARTWORK", "GameFontHighlight")
    status:SetPoint("TOPLEFT", PADDING + 2, -(INPUT_HEIGHT + 18))
    status:SetWidth(TEXT_WIDTH - 50)
    status:SetJustifyH("LEFT")
    status:SetWordWrap(false)
    elapsed = frame:CreateFontString(nil, "ARTWORK", "GameFontDisable")
    elapsed:SetPoint("TOPRIGHT", -PADDING, -(INPUT_HEIGHT + 18))
    track = frame:CreateTexture(nil, "ARTWORK")
    track:SetColorTexture(1, 1, 1, 0.1)
    track:SetPoint("TOPLEFT", PADDING, -(INPUT_HEIGHT + 40))
    track:SetSize(WIDTH - 2 * PADDING, 2)
    sweep = frame:CreateTexture(nil, "OVERLAY")
    sweep:SetColorTexture(0.5, 0.84, 1, 0.9)
    sweep:SetSize(110, 2)

    scroll = CreateFrame("ScrollFrame", nil, frame)
    scroll:SetPoint("TOPLEFT", PADDING, -(INPUT_HEIGHT + 18))
    scroll:SetWidth(WIDTH - 2 * PADDING)
    scroll:EnableMouseWheel(true)
    scroll:SetScript("OnMouseWheel", function(self, delta)
        local range = math.max(0, height - self:GetHeight())
        self:SetVerticalScroll(math.min(range, math.max(0, self:GetVerticalScroll() - delta * 40)))
    end)
    body = CreateFrame("Frame", nil, scroll)
    body:SetSize(WIDTH - 2 * PADDING, 1)
    scroll:SetScrollChild(body)

    shopping = CreateFrame("Button", nil, body, "UIPanelButtonTemplate")
    shopping:SetSize(WAYPOINT_WIDTH, 22)
    shopping:SetScript("OnClick", SaveShoppingList)

    footer = frame:CreateFontString(nil, "ARTWORK", "GameFontDisableSmall")
    footer:SetPoint("BOTTOMLEFT", PADDING, 9)

    reload = CreateFrame("Button", nil, frame, "UIPanelButtonTemplate")
    reload:SetSize(110, 22)
    reload:SetPoint("BOTTOMRIGHT", -PADDING, 8)
    reload:SetText("reload ui")
    reload:SetScript("OnClick", ReloadUI)

    -- Empties the view; the answer stays among the earlier ones. In the same corner:
    -- there's never an answer to clear while one is on its way.
    clear = CreateFrame("Button", nil, frame, "UIPanelButtonTemplate")
    clear:SetSize(80, 22)
    clear:SetPoint("BOTTOMRIGHT", -PADDING, 8)
    clear:SetText("clear")
    clear:SetScript("OnClick", function()
        AskAICharDB.viewing = nil
        Overlay.Refresh()
        if not InCombatLockdown() then
            input:SetFocus()
        end
    end)

    -- Paging: older, "3 / 7", newer.
    newer = CreateFrame("Button", nil, frame, "UIPanelButtonTemplate")
    newer:SetSize(28, 22)
    newer:SetPoint("BOTTOMRIGHT", -(PADDING + 90), 8)
    newer:SetText(">")
    newer:SetScript("OnClick", function()
        AskAICharDB.viewing = AskAICharDB.viewing + 1
        Overlay.Refresh()
    end)
    page = frame:CreateFontString(nil, "ARTWORK", "GameFontDisableSmall")
    page:SetSize(56, 22)
    page:SetPoint("RIGHT", newer, "LEFT")
    older = CreateFrame("Button", nil, frame, "UIPanelButtonTemplate")
    older:SetSize(28, 22)
    older:SetPoint("RIGHT", page, "LEFT")
    older:SetText("<")
    older:SetScript("OnClick", function()
        AskAICharDB.viewing = (AskAICharDB.viewing or #AskAICharDB.answers + 1) - 1
        Overlay.Refresh()
    end)

    -- In a fight the keys belong to the game.
    frame:RegisterEvent("PLAYER_REGEN_DISABLED")
    frame:SetScript("OnEvent", function()
        input:ClearFocus()
    end)
end

-- Draws whatever is true now: a question out, an answer, or neither.
function Overlay.Refresh()
    if not frame then
        return
    end
    local pending, answers, viewing = AskAICharDB.pending, AskAICharDB.answers, AskAICharDB.viewing
    local answer = answers[viewing]
    -- Only when there's another answer to go to.
    local paging = pending == nil and #answers > (answer and 1 or 0)
    older:SetShown(paging)
    page:SetShown(paging)
    newer:SetShown(paging)
    if paging then
        older:SetEnabled(viewing ~= 1)
        newer:SetEnabled(viewing ~= nil and viewing < #answers)
        page:SetText(("%s / %d"):format(viewing or "-", #answers))
    end
    status:SetShown(pending ~= nil)
    elapsed:SetShown(pending ~= nil)
    track:SetShown(pending ~= nil)
    sweep:SetShown(pending ~= nil)
    reload:SetShown(pending ~= nil and pending.needsReload == true)
    scroll:SetShown(pending == nil and answer ~= nil)
    clear:SetShown(pending == nil and answer ~= nil)

    height, usedTexts, usedItems, usedWaypoints = 0, 0, 0, 0
    shopping:Hide()
    if pending then
        status:SetText(pending.needsReload and "out of answer slots: reload the ui to get this answer"
            or Plain(pending.stage))
        footer:SetText("esc to close, your answer keeps coming")
        frame:SetHeight(INPUT_HEIGHT + 76)
    elseif answer then
        DrawAnswer(answer)
        local shown = math.min(height, MAX_BODY)
        body:SetHeight(math.max(1, height))
        scroll:SetHeight(shown)
        scroll:SetVerticalScroll(0)
        footer:SetText(height > MAX_BODY and "scroll for more, esc to close" or "esc to close")
        frame:SetHeight(INPUT_HEIGHT + 18 + shown + 34)
    else
        footer:SetText("enter to ask, esc to close")
        frame:SetHeight(INPUT_HEIGHT + 40)
    end
    for i = usedTexts + 1, #texts do
        texts[i]:Hide()
    end
    for i = usedItems + 1, #items do
        items[i]:Hide()
    end
    for i = usedWaypoints + 1, #waypoints do
        waypoints[i]:Hide()
    end
end

function Overlay.IsShown()
    return frame ~= nil and frame:IsShown()
end

function Overlay.Open(dictate)
    if not frame then
        Create()
    end
    frame:Show()
    Overlay.Refresh()
    -- On the next frame, or the key that opened it would be typed into the box.
    C_Timer.After(0, function()
        if frame:IsShown() and not AskAICharDB.pending and not InCombatLockdown() then
            input:SetFocus()
            if dictate then
                ns.StartDictation()
            end
        end
    end)
end

function Overlay.Close()
    input:ClearFocus()
    frame:Hide()
end

function Overlay.Toggle()
    if Overlay.IsShown() then
        Overlay.Close()
    else
        Overlay.Open()
    end
end

-- Also starts dictation in an overlay that's already open.
function Overlay.ToggleVoice()
    if Overlay.IsShown() and ns.IsDictating() then
        Overlay.Close()
    else
        Overlay.Open(true)
    end
end
