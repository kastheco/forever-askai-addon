-- Sends a question and waits for its answer.
--
-- The way back in is Font.lua, with these as a spare for when the client won't load its
-- fonts: the helper app also writes answers into the AskAI_S001... addons. A
-- load-on-demand addon's file is read from disk the moment it loads, so loading the next
-- one reads the newest answers. Each loads once per session; a /reload makes them all
-- usable again.
local _, ns = ...

local SLOTS = 20 -- slotCount in main.go
-- Seconds after sending at which the next slot is loaded. Each one is an entry in the
-- player's addon list, so they're closest together where most answers arrive.
local CHECKS = { 4, 7, 10, 13, 17, 22, 30, 42, 60, 85, 120, 175 }
local FIRST_READ = 1.5 -- seconds after sending; from then on Font.lua is asked every tick
local GIVE_UP = 180
local HELPER_LATE = 8 -- without a sign of the helper by then, say so
local SEPARATOR = "\31"
local KEEP = 30 -- answers to page back through

-- Whether the voice shortcut has a dictation app to start. The helper app writes true
-- here when its -dictate setting is on.
ns.dictates = false

-- This session's wait: { since, check, read }. The question itself is in
-- AskAICharDB.pending, so it survives a /reload.
local wait
local nextSlot = 1

local function Changed()
    ns.Overlay.Refresh()
end

local function Finish(answer)
    local pending = AskAICharDB.pending
    AskAICharDB.pending, wait = nil, nil
    answer.question = pending.question
    local answers = AskAICharDB.answers
    -- A failure is only worth keeping until the next one.
    if answers[#answers] and answers[#answers].state == "error" then
        answers[#answers] = nil
    end
    answers[#answers + 1] = answer
    if #answers > KEEP then
        table.remove(answers, 1)
    end
    AskAICharDB.viewing = #answers
    Changed()
    if not ns.Overlay.IsShown() then
        print("|cff7fd5ffask ai:|r your answer is ready. open the overlay or type |cffffffff/ask|r to read it.")
    end
end

local function Fail(message)
    Finish({ state = "error", summary = message })
end

-- Takes in what the helper app's answers say about the question.
local function Take()
    local pending = AskAICharDB.pending
    local answer = pending and type(AskAI_Inbox) == "table" and AskAI_Inbox[pending.key]
    AskAI_Inbox = nil
    if not answer then
        return
    end
    pending.heard = true
    if answer.state ~= "working" then
        Finish(answer)
    elseif answer.stage ~= pending.stage then
        pending.stage = answer.stage
        Changed()
    end
end

local function TakeFont(text)
    local run = text and loadstring(text)
    if run then
        run()
        Take()
    end
end

-- Loads the next slot.
local function Check()
    local pending = AskAICharDB.pending
    if nextSlot > SLOTS then
        pending.needsReload = true
        return Changed()
    end
    local loaded = C_AddOns.LoadAddOn(("AskAI_S%03d"):format(nextSlot))
    nextSlot = nextSlot + 1
    if not loaded then
        return Fail("the answer slots aren't installed, or the game hasn't seen them yet. run the helper app, then fully restart the game.")
    end
    Take()
end

local function Tick()
    if not wait or not AskAICharDB.pending then
        return
    end
    local pending = AskAICharDB.pending
    local waited = GetTime() - wait.since
    if pending.needsReload then
        return
    end
    if waited > GIVE_UP then
        return Fail(pending.heard and "that took too long, so i gave up. try asking again."
            or "the helper app never picked this up. check that it's running, then ask again.")
    end
    if ns.Font and not ns.Font.broken then
        if waited >= wait.read then
            wait.read = waited + (waited < 60 and 0 or 1)
            ns.Font.Read(TakeFont)
        end
    elseif CHECKS[wait.check] and waited >= CHECKS[wait.check] then
        wait.check = wait.check + 1
        Check()
        pending = AskAICharDB.pending
    end
    if pending and not pending.heard and waited > HELPER_LATE and not pending.late then
        pending.late = true
        pending.stage = "no sign of the helper app yet. is it running?"
        Changed()
    end
end

local function StartWaiting()
    wait = { since = GetTime(), check = 1, read = FIRST_READ }
end

-- Dictation started by the overlay and not yet used or called off.
local dictating = false

function ns.IsDictating()
    return dictating
end

function ns.StartDictation()
    if not ns.dictates then
        print("|cff7fd5ffask ai:|r dictation is off. start the helper app with |cffffffff-dictate|r to turn it on.")
    elseif not dictating then
        dictating = true
        ns.Strip.Send("dictate" .. SEPARATOR .. "start", function() end)
    end
end

function ns.CancelDictation()
    if dictating then
        dictating = false
        ns.Strip.Send("dictate" .. SEPARATOR .. "cancel", function() end)
    end
end

function ns.Ask(question)
    question = strtrim(question or "")
    if question == "" or AskAICharDB.pending then
        return
    end
    local map, x, y = ns.Context.Position()
    local key = ("%x%06x"):format(time(), math.random(0, 0xffffff))
    local head = table.concat({
        ns.Font and ns.Font.Position() or 0,
        key,
        map or "",
        x and ("%.2f"):format(x) or "",
        y and ("%.2f"):format(y) or "",
        (UnitFactionGroup("player")) or "",
        (question:gsub("%c", " ")),
        "",
    }, SEPARATOR)
    dictating = false -- the helper app ends it when the question arrives
    AskAICharDB.pending = { key = key, question = question, stage = "sending", askedAt = time() }
    AskAICharDB.viewing = nil
    StartWaiting()
    Changed()
    ns.Strip.Send(head .. ns.Context.Text(question, ns.Strip.MAX - #head), function(ok)
        local pending = AskAICharDB.pending
        if not pending or pending.key ~= key then
            return
        end
        if not ok then
            return Fail("the game couldn't take the screenshot that carries your question.")
        end
        if not pending.heard then
            pending.stage = "waiting for the helper app"
            Changed()
        end
    end)
end

function AskAI_Toggle()
    ns.Overlay.Toggle()
end

function AskAI_ToggleVoice()
    ns.Overlay.ToggleVoice()
end

BINDING_HEADER_ASKAI = "Ask AI"
BINDING_NAME_ASKAI_TOGGLE = "type a question"
BINDING_NAME_ASKAI_VOICE = "say a question"

SLASH_ASKAI1, SLASH_ASKAI2 = "/ask", "/askai"
SlashCmdList.ASKAI = function(text)
    ns.Overlay.Open()
    ns.Ask(text)
end

-- Sets a default key, once and only if it's free. `offered` remembers that.
local function OfferKey(offered, key, command, what)
    if AskAIDB[offered] or InCombatLockdown() then
        return
    end
    AskAIDB[offered] = true
    if not GetBindingKey(command) and GetBindingAction(key) == "" then
        SetBinding(key, command)
        SaveBindings(GetCurrentBindingSet())
    end
    print(("|cff7fd5ffask ai:|r press |cffffffff%s|r to %s."):format(
        GetBindingKey(command) or "a key you set in options", what))
end

local events = CreateFrame("Frame")
events:RegisterEvent("PLAYER_LOGIN")
events:RegisterEvent("TAXIMAP_OPENED")
events:SetScript("OnEvent", function(_, event)
    if event == "TAXIMAP_OPENED" then
        ns.Context.RememberFlightPaths()
        return
    end
    AskAIDB = AskAIDB or {}
    AskAICharDB = AskAICharDB or {}
    AskAICharDB.answers = AskAICharDB.answers or {}
    ns.Strip.RestoreFormat()
    OfferKey("keyOffered", "CTRL-SHIFT-A", "ASKAI_TOGGLE", "type a question")
    if ns.dictates then
        OfferKey("voiceKeyOffered", "CTRL-SHIFT-S", "ASKAI_VOICE", "say one")
    end
    local pending = AskAICharDB.pending
    if pending then
        if time() - pending.askedAt > 600 then
            AskAICharDB.pending = nil
        else
            pending.needsReload = nil
            StartWaiting()
        end
    end
    AskAICharDB.route = AskAICharDB.route or {}
    C_Timer.After(1, ns.Overlay.ResumeRoute) -- once TomTom is ready
    C_Timer.NewTicker(0.5, ns.Overlay.FollowRoute)
    C_Timer.NewTicker(0.5, Tick)
end)
