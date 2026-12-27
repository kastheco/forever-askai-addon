-- The way out of the game. Addons can't reach the network or write files, but the
-- client writes screenshots: the question is drawn as a block of small squares in
-- the top-left corner for a few frames, a screenshot is taken, and the helper app
-- reads the file and deletes it (strip.go has the other half of this format).
local _, ns = ...

local Strip = {}
ns.Strip = Strip

local COLS, CELL = 160, 4 -- cells per row, pixels per cell
local LIT = 110 / 255     -- dim on purpose: TGA is lossless, so it still reads
local FRAMES = 3          -- frames drawn before the screenshot
local TIMEOUT = 5
Strip.MAX = 4000          -- bytes

local floor = math.floor

-- Cell values (0 to 7: red 4, green 2, blue 1), the ruler row first.
function Strip.Encode(payload)
    local n = #payload
    local bytes = { 65, 81, 1, floor(n / 256), n % 256 }
    for i = 1, n do
        bytes[5 + i] = payload:byte(i)
    end
    local a, b = 1, 0 -- Adler-32
    for i = 1, #bytes do
        a = (a + bytes[i]) % 65521
        b = (b + a) % 65521
    end
    for _, half in ipairs({ b, a }) do
        bytes[#bytes + 1] = floor(half / 256)
        bytes[#bytes + 1] = half % 256
    end

    local cells = {}
    for i = 1, COLS do
        cells[i] = i % 2 == 1 and 7 or 0
    end
    local acc, bits = 0, 0
    for i = 1, #bytes do
        acc, bits = acc * 256 + bytes[i], bits + 8
        while bits >= 3 do
            bits = bits - 3
            local power = 2 ^ bits
            cells[#cells + 1] = floor(acc / power)
            acc = acc % power
        end
    end
    if bits > 0 then
        cells[#cells + 1] = acc * 2 ^ (3 - bits)
    end
    return cells
end

local frame
local textures = {}

local function Draw(cells)
    if not frame then
        frame = CreateFrame("Frame", nil, UIParent)
        frame:SetFrameStrata("TOOLTIP")
        frame:SetFrameLevel(9999)
        frame:SetIgnoreParentScale(true)
        frame:SetIgnoreParentAlpha(true)
        frame:SetPoint("TOPLEFT", UIParent, "TOPLEFT")
        frame:Hide()
    end
    -- One unit is one screen pixel at this scale.
    local _, height = GetPhysicalScreenSize()
    frame:SetScale(768 / height)
    frame:SetSize(COLS * CELL, CELL)
    for i = 1, #cells do
        local texture = textures[i]
        if not texture then
            texture = frame:CreateTexture(nil, "OVERLAY")
            texture:SetSize(CELL, CELL)
            texture:SetPoint("TOPLEFT", frame, "TOPLEFT", (i - 1) % COLS * CELL, -floor((i - 1) / COLS) * CELL)
            textures[i] = texture
        end
        local v = cells[i]
        texture:SetColorTexture(v >= 4 and LIT or 0, v % 4 >= 2 and LIT or 0, v % 2 == 1 and LIT or 0, 1)
        texture:Show()
    end
    for i = #cells + 1, #textures do
        textures[i]:Hide()
    end
    frame:Show()
end

-- The player's own screenshot format, put back after ours. Kept in the saved
-- variables meanwhile, so a crash in between can't leave ours behind.
function Strip.RestoreFormat()
    if AskAIDB.screenshotFormat then
        SetCVar("screenshotFormat", AskAIDB.screenshotFormat)
        AskAIDB.screenshotFormat = nil
    end
end

local GAP = 1.1 -- seconds between two screenshots: the client names them by the second

local busy, sending
local waiting = {} -- { payload, callback } of those that have to wait
local events = CreateFrame("Frame")
local Start

local function Finish(ok)
    local callback = sending
    if not callback then
        return
    end
    sending = nil
    frame:SetScript("OnUpdate", nil)
    frame:Hide()
    events:UnregisterAllEvents()
    Strip.RestoreFormat()
    -- The "Screen Captured" notice: hidden for ours only.
    if events.quieted then
        events.quieted = nil
        C_Timer.After(0, function()
            ActionStatus:RegisterEvent("SCREENSHOT_SUCCEEDED")
        end)
    end
    callback(ok)
    C_Timer.After(GAP, function()
        busy = false
        local following = table.remove(waiting, 1)
        if following then
            Start(following[1], following[2])
        end
    end)
end

events:SetScript("OnEvent", function(_, event)
    Finish(event == "SCREENSHOT_SUCCEEDED")
end)

function Start(payload, callback)
    busy, sending = true, callback
    Draw(Strip.Encode(payload))
    AskAIDB.screenshotFormat = AskAIDB.screenshotFormat or GetCVar("screenshotFormat") or "jpeg"
    SetCVar("screenshotFormat", "tga")
    events:RegisterEvent("SCREENSHOT_SUCCEEDED")
    events:RegisterEvent("SCREENSHOT_FAILED")
    if ActionStatus and ActionStatus:IsEventRegistered("SCREENSHOT_SUCCEEDED") then
        ActionStatus:UnregisterEvent("SCREENSHOT_SUCCEEDED")
        events.quieted = true
    end
    local frames = 0
    frame:SetScript("OnUpdate", function(self)
        frames = frames + 1
        if frames >= FRAMES then
            self:SetScript("OnUpdate", nil)
            Screenshot()
        end
    end)
    -- Also covers a hidden UI, where nothing is drawn and OnUpdate never runs.
    C_Timer.After(TIMEOUT, function()
        if sending == callback then
            Finish(false)
        end
    end)
end

-- Sends `payload`, after any already on its way; callback(ok) once the client has
-- taken the screenshot.
function Strip.Send(payload, callback)
    if busy then
        waiting[#waiting + 1] = { payload, callback }
    else
        Start(payload, callback)
    end
end
