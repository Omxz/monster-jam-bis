-- Start-up, saved data, the game API the other files use, importing and slash commands.
local ADDON, ns = ...

ns.version = C_AddOns and C_AddOns.GetAddOnMetadata and C_AddOns.GetAddOnMetadata(ADDON, "Version")
	or (GetAddOnMetadata and GetAddOnMetadata(ADDON, "Version")) or "dev"

function ns.Print(msg)
	DEFAULT_CHAT_FRAME:AddMessage("|cffff7f00Monster Jam BiS:|r " .. tostring(msg))
end

local function realm()
	local r = GetNormalizedRealmName and GetNormalizedRealmName()
	if not r or r == "" then r = (GetRealmName() or ""):gsub("[%s%-]", "") end
	return r
end

local function fullName(name)
	if not name or name == "" then return "" end
	if not name:find("-", 1, true) then name = name .. "-" .. realm() end
	return name
end

local SEND_OK = Enum and Enum.SendAddonMessageResult and Enum.SendAddonMessageResult.Success or 0

ns.api = {
	send = function(prefix, text, channel, target)
		local r = C_ChatInfo.SendAddonMessage(prefix, text, channel, target)
		if type(r) == "number" then return r == SEND_OK end
		return r ~= false
	end,
	now = GetTime,
	after = function(delay, fn) C_Timer.After(delay, fn) end,
	random = math.random,
	inGuild = function() return IsInGuild() end,
	me = function() return fullName(UnitName("player")) end,
	fullName = fullName,
	serverTime = function() return GetServerTime() end,
}

-- A short name for display: no realm when it is our own.
function ns.DisplayName(owner)
	if Ambiguate then return Ambiguate(owner, "guild") end
	return (owner:gsub("%-.*$", ""))
end

function ns.ClassColor(className)
	local token = (className or ""):upper():gsub("%s", "")
	local c = RAID_CLASS_COLORS and RAID_CLASS_COLORS[token]
	if c then return string.format("ff%02x%02x%02x", c.r * 255, c.g * 255, c.b * 255) end
	return "ffffffff"
end

-- Stores a list as the current character's and posts it to the guild.
function ns.ImportMine(str, label)
	local parsed, err = ns.ParseBis(str)
	if not parsed then return nil, err end
	local me = ns.api.me()
	local key = ns.EntryKey(me, parsed.spec)
	local old = ns.db.entries[key]
	local ts = ns.api.serverTime()
	if old and (old.ts or 0) >= ts then ts = old.ts + 1 end
	parsed.owner, parsed.ts, parsed.label = me, ts, ns.cleanField(label)
	ns.Upsert(parsed)
	if ns.api.inGuild() then ns.SendEntry(key) end
	if ns.OnDataChanged then ns.OnDataChanged() end
	return parsed
end

-- Deleting leaves a marker with a newer timestamp, so the deletion spreads like an update.
function ns.DeleteMine(spec)
	local key = ns.EntryKey(ns.api.me(), spec)
	local old = ns.db.entries[key]
	if not old or old.deleted then return false end
	local ts = math.max(ns.api.serverTime(), (old.ts or 0) + 1)
	ns.Upsert({ owner = old.owner, class = old.class, spec = old.spec, label = "", ts = ts, deleted = true, items = {} })
	if ns.api.inGuild() then ns.SendEntry(key) end
	if ns.OnDataChanged then ns.OnDataChanged() end
	return true
end

-- The companion app writes MonsterJamBiS_Inbox (Inbox.lua). Each entry is imported once,
-- by the character it names.
function ns.ProcessInbox()
	local inbox = MonsterJamBiS_Inbox
	if type(inbox) ~= "table" or type(inbox.entries) ~= "table" then return 0 end
	local myShort = (UnitName("player") or ""):lower()
	local myFull = ns.api.me():lower()
	local imported = 0
	for _, item in ipairs(inbox.entries) do
		local id = tostring(item.id or "")
		local who = ns.trim(tostring(item.char or "")):lower()
		if id ~= "" and not ns.db.processedInbox[id] and (who == myShort or who == myFull) then
			local entry, err = ns.ImportMine(item.bis, item.label)
			ns.db.processedInbox[id] = true
			if entry then
				imported = imported + 1
				ns.Print("imported your " .. entry.spec .. " BiS from the companion app.")
			else
				ns.Print("could not import a list from the companion app: " .. tostring(err))
			end
		end
	end
	return imported
end

local function onLogin()
	C_ChatInfo.RegisterAddonMessagePrefix(ns.PREFIX)
	ns.RebuildIndex()
	ns.ProcessInbox()
	C_Timer.NewTicker(0.25, ns.Comm_Tick)
	-- The guild roster isn't ready at login, so the first sync waits a little.
	C_Timer.After(10, function() ns.BroadcastManifest() end)
	if ns.SetupTooltips then ns.SetupTooltips() end
end

local frame = CreateFrame("Frame")
frame:RegisterEvent("ADDON_LOADED")
frame:RegisterEvent("PLAYER_LOGIN")
frame:RegisterEvent("CHAT_MSG_ADDON")
frame:RegisterEvent("GET_ITEM_INFO_RECEIVED")
frame:SetScript("OnEvent", function(_, event, ...)
	if event == "ADDON_LOADED" then
		if ... ~= ADDON then return end
		MonsterJamBiSDB = MonsterJamBiSDB or {}
		local db = MonsterJamBiSDB
		db.entries = db.entries or {}
		db.processedInbox = db.processedInbox or {}
		db.settings = db.settings or { tooltip = true, tooltipMax = 8 }
		ns.db = db
	elseif event == "PLAYER_LOGIN" then
		onLogin()
	elseif event == "CHAT_MSG_ADDON" then
		local prefix, text, channel, sender = ...
		ns.OnAddonMessage(prefix, text, channel, sender)
	elseif event == "GET_ITEM_INFO_RECEIVED" then
		if ns.RefreshUI then ns.RefreshUI() end
	end
end)

ns.OnDataChanged = function()
	if ns.RefreshUI then ns.RefreshUI() end
end

local HELP = {
	"/mjbis - open the window",
	"/mjbis import <string> [label] - import your BiS string from WoWSims",
	"/mjbis delete <spec> - delete your list for a spec",
	"/mjbis sync - ask the guild for lists you're missing",
	"/mjbis tooltip - turn the tooltip lines on or off",
	"/mjbis status - sync status",
}

SLASH_MONSTERJAMBIS1 = "/mjbis"
SLASH_MONSTERJAMBIS2 = "/monsterjam"
SlashCmdList.MONSTERJAMBIS = function(msg)
	msg = ns.trim(msg or "")
	local cmd, rest = msg:match("^(%S+)%s*(.*)$")
	cmd = (cmd or ""):lower()
	if cmd == "" then
		if ns.ToggleUI then ns.ToggleUI() end
	elseif cmd == "import" then
		local str, label = rest:match("^(%S+)%s*(.*)$")
		local entry, err = ns.ImportMine(str or "", label)
		if entry then ns.Print("saved your " .. entry.spec .. " BiS and shared it with the guild.")
		else ns.Print("import failed: " .. tostring(err)) end
	elseif cmd == "delete" then
		if ns.DeleteMine(rest) then ns.Print("deleted your " .. rest .. " list.")
		else ns.Print("you have no list for '" .. rest .. "'. Spec names are as WoWSims writes them, e.g. Affliction.") end
	elseif cmd == "sync" then
		if ns.BroadcastManifest() then ns.Print("asking the guild for lists...")
		else ns.Print("you're not in a guild.") end
	elseif cmd == "tooltip" then
		ns.db.settings.tooltip = not ns.db.settings.tooltip
		ns.Print("tooltip lines " .. (ns.db.settings.tooltip and "on" or "off") .. ".")
	elseif cmd == "status" then
		local n = #ns.SortedEntries()
		ns.Print(string.format("v%s, %d lists, %d messages sent, %d received, %d queued.",
			ns.version, n, ns.commStats.sent, ns.commStats.received, ns.QueueLength()))
	else
		for _, line in ipairs(HELP) do ns.Print(line) end
	end
end
