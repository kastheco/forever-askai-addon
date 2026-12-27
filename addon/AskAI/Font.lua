-- The way into the game. The client reads a font file from disk when it's first used,
-- and tells addons how wide its characters are: the helper app writes answers as fonts
-- with two characters per byte, each as wide as its half of the byte (fonts.go has the
-- other half).
--
-- Each file is read once until the game restarts, a /reload doesn't change that. So they
-- are used in order, over and over, and what an old one says is for an old question.
local _, ns = ...

local Font = {}
ns.Font = Font

local COUNT = 4096    -- fontCount in fonts.go
local HEADER = 10     -- bytes before a file's text
local PER_FRAME = 150 -- bytes measured per frame
local TIMEOUT = 2     -- seconds a file may take to load
local RETRY = 0.1

local floor = math.floor

local holder = CreateFrame("Frame", nil, UIParent)
holder:SetSize(1, 1)
holder:SetPoint("TOPLEFT")
holder:SetAlpha(0)
holder:SetIgnoreParentScale(true)
local meter = holder:CreateFontString(nil, "OVERLAY")
meter:SetPoint("TOPLEFT")
meter:SetWordWrap(false)

local reading -- the file being read
local failures = 0
local parts = {} -- of a text spread over several files

-- How many files were used so far, for the helper app to know where to write.
function Font.Position()
    return AskAIDB.font or 0
end

local function Width(character)
    meter:SetText(character .. "~")
    return meter:GetStringWidth()
end

-- text: what the helper app wrote, nil when there's nothing whole yet.
local function Finish(text, failed)
    local callback = reading.callback
    reading = nil
    holder:SetScript("OnUpdate", nil)
    failures = failed and failures + 1 or 0
    if failures >= 2 then
        Font.broken = true
    end
    callback(text)
end

local function Adler(text)
    local a, b = 1, 0
    for i = 1, #text do
        a = (a + text:byte(i)) % 65521
        b = (b + a) % 65521
    end
    return b * 65536 + a
end

-- One file is in. Returns the text once all its parts are.
local function Join(bytes)
    local part, count = bytes[5], bytes[6]
    local sum = ((bytes[7] * 256 + bytes[8]) * 256 + bytes[9]) * 256 + bytes[10]
    if parts.sum ~= sum then -- a newer text
        parts = { sum = sum, missing = count }
    end
    if not parts[part] then
        local characters = {}
        for i = HEADER + 1, #bytes do
            characters[i - HEADER] = string.char(bytes[i])
        end
        parts[part] = table.concat(characters)
        parts.missing = parts.missing - 1
    end
    if parts.missing > 0 then
        return nil, true
    end
    local text = table.concat(parts, "", 0, count - 1)
    parts = {}
    return Adler(text) == sum and text or nil
end

local Start

-- Half a byte: 0 to 15, or nil when the character's width isn't one of theirs.
local function Half(file, index)
    local code = 0xE000 + index
    local character = string.char(224 + floor(code / 4096), 128 + floor(code / 64) % 64, 128 + code % 64)
    local value = (Width(character) - file.low) * 15 / file.range
    local half = floor(value + 0.5)
    return half >= 0 and half <= 15 and math.abs(value - half) < 0.3 and half or nil
end

local function Step()
    local file = reading
    if not file.range then
        local now = GetTime()
        if now - file.since > TIMEOUT then
            return Finish(nil, true)
        end
        if now < file.retry then
            return
        end
        file.retry = now + RETRY
        -- It loads in its own time. Until then this fails or measures another font,
        -- whose two characters aren't nearly as far apart.
        pcall(meter.SetFont, meter, file.path, 64, "")
        local ok, low, high = pcall(function() return Width("!"), Width('"') end)
        if not ok or not low or not high or high - low < 80 then -- 120, give or take
            return
        end
        file.low, file.range = low, high - low
    end
    local bytes = file.bytes
    for _ = 1, PER_FRAME do
        local high, low = Half(file, 2 * #bytes), Half(file, 2 * #bytes + 1)
        if not high or not low then
            return Finish(nil, true)
        end
        bytes[#bytes + 1] = high * 16 + low
        if #bytes == HEADER then
            if bytes[1] ~= 65 or bytes[2] ~= 81 then
                return Finish(nil, true)
            end
            file.size = HEADER + bytes[3] * 256 + bytes[4]
            if file.size == HEADER then
                return Finish() -- nothing written to it yet
            end
        elseif #bytes == file.size then
            local text, more = Join(bytes)
            if more then
                return Start(file.callback)
            end
            return Finish(text)
        end
    end
end

function Start(callback)
    local position = Font.Position()
    AskAIDB.font = position + 1
    reading = {
        path = ("Interface\\AddOns\\AskAI\\Fonts\\%04d.ttf"):format(position % COUNT + 1),
        since = GetTime(), retry = 0, bytes = {}, callback = callback,
    }
    meter:SetFont(STANDARD_TEXT_FONT, 12, "") -- so the last file can't pass for this one
    holder:SetScript("OnUpdate", Step)
end

-- Reads the next file; callback(text) when it's done. Does nothing while one is read.
function Font.Read(callback)
    if not reading then
        Start(callback)
    end
end
