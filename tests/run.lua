-- Test suite for the addon's logic. Run from the repo root: lua5.1 tests/run.lua
-- Each simulated player loads the addon files into their own namespace, with fake game
-- API and a fake guild channel that carries the addon messages between them.
local ADDON_DIR = "addon/MonsterJamBiS/"

local passed, failed = 0, 0
local function test(name, fn)
	local ok, err = pcall(fn)
	if ok then
		passed = passed + 1
		print("  ok   " .. name)
	else
		failed = failed + 1
		print("  FAIL " .. name .. "\n       " .. tostring(err))
	end
end
local function eq(a, b, msg)
	if a ~= b then error((msg or "") .. " expected " .. tostring(b) .. ", got " .. tostring(a), 2) end
end
local function truthy(v, msg) if not v then error(msg or "expected a true value", 2) end end

-- Fake world ---------------------------------------------------------------
local world = { time = 1000, server = 1700000000, timers = {}, players = {}, sent = 0 }

local function schedule(delay, fn)
	world.timers[#world.timers + 1] = { at = world.time + delay, fn = fn }
end

local function runTimers()
	local due, keep = {}, {}
	for _, t in ipairs(world.timers) do
		if t.at <= world.time then due[#due + 1] = t else keep[#keep + 1] = t end
	end
	world.timers = keep
	for _, t in ipairs(due) do t.fn() end
end

-- Stubs Core.lua needs at load time. Globals are shared, so each player's Core
-- registers into the same SlashCmdList; tests call functions on ns directly.
local function frameStub()
	local f = { scripts = {} }
	function f:RegisterEvent() end
	function f:SetScript(name, fn) self.scripts[name] = fn end
	return f
end
local lastFrame
CreateFrame = function() lastFrame = frameStub() return lastFrame end
DEFAULT_CHAT_FRAME = { AddMessage = function(_, msg) world.lastPrint = msg end }
SlashCmdList = {}
Enum = { SendAddonMessageResult = { Success = 0 } }
C_AddOns = { GetAddOnMetadata = function() return "test" end }
RAID_CLASS_COLORS = { WARLOCK = { r = 0.53, g = 0.53, b = 0.93 }, MAGE = { r = 0.25, g = 0.78, b = 0.92 } }

local function newPlayer(name, inGuild)
	local ns = {}
	local p = { name = name, ns = ns, online = true, inGuild = inGuild ~= false }
	for _, file in ipairs({ "Codec.lua", "Store.lua", "Comm.lua", "Core.lua", "Tooltip.lua" }) do
		-- Core.lua reads these globals when it loads and when its functions run.
		UnitName = function() return name end
		assert(loadfile(ADDON_DIR .. file))("MonsterJamBiS", ns)
		if file == "Core.lua" then p.frame = lastFrame end
	end
	ns.api = {
		send = function(prefix, text, channel, target)
			world.sent = world.sent + 1
			assert(#prefix + #text <= 255, "addon message too long: " .. #text)
			for _, other in ipairs(world.players) do
				if other ~= p and other.online then
					local deliver = (channel == "GUILD" and other.inGuild and p.inGuild) or (channel == "WHISPER" and other.name .. "-Realm" == target)
					if deliver then
						other.inbox[#other.inbox + 1] = { prefix, text, channel, name }
					end
				end
			end
			return true
		end,
		now = function() return world.time end,
		after = schedule,
		random = function() return (#p.name % 5) / 5 end,
		inGuild = function() return p.inGuild end,
		me = function() return name .. "-Realm" end,
		fullName = function(n) if not n:find("-", 1, true) then n = n .. "-Realm" end return n end,
		serverTime = function() return world.server end,
	}
	MonsterJamBiSDB = nil
	p.frame.scripts.OnEvent(p.frame, "ADDON_LOADED", "MonsterJamBiS")
	ns.db = MonsterJamBiSDB
	p.db = MonsterJamBiSDB
	p.inbox = {}
	world.players[#world.players + 1] = p
	return p
end

-- Advances the fake clock, draining queues and delivering messages.
local function run(seconds)
	local steps = math.floor(seconds / 0.25)
	for _ = 1, steps do
		world.time = world.time + 0.25
		runTimers()
		for _, p in ipairs(world.players) do
			if p.online then
				UnitName = function() return p.name end
				p.ns.Comm_Tick()
			end
		end
		for _, p in ipairs(world.players) do
			local inbox = p.inbox
			p.inbox = {}
			for _, m in ipairs(inbox) do
				UnitName = function() return p.name end
				p.ns.OnAddonMessage(m[1], m[2], m[3], m[4])
			end
		end
	end
end

local function reset()
	world.players, world.timers, world.time, world.sent = {}, {}, 1000, 0
end

local AFF = "MJBIS1;Warlock;Affliction;1:16929:2588:0;2:18814:0:0;11:19147:0:1200;16:17103:2504:0;18:13396:0:0"
local FIRE = "MJBIS1;Mage;Fire;1:16914:2588:0;16:17103:2504:0;13:19379:0:0"

-- Codec ------------------------------------------------------------------
print("Codec")
local C = newPlayer("Codec").ns

test("parses a WoWSims export", function()
	local e = assert(C.ParseBis(AFF))
	eq(e.class, "Warlock"); eq(e.spec, "Affliction")
	eq(e.items[1].id, 16929); eq(e.items[1].enchant, 2588); eq(e.items[11].suffix, 1200)
	eq(e.items[3], nil)
end)

test("ignores surrounding whitespace and a trailing separator", function()
	local e = assert(C.ParseBis("  \n" .. AFF .. ";\n "))
	eq(e.items[18].id, 13396)
end)

test("accepts an item without enchant and suffix fields", function()
	local e = assert(C.ParseBis("MJBIS1;Mage;Fire;1:16914"))
	eq(e.items[1].enchant, 0); eq(e.items[1].suffix, 0)
end)

test("rejects other strings with a reason", function()
	local e, err = C.ParseBis("hello")
	eq(e, nil); truthy(err:find("MJBIS1"), err)
	e, err = C.ParseBis("MJBIS1;Mage;Fire;99:1:0:0")
	eq(e, nil); truthy(err:find("slot"), err)
	e, err = C.ParseBis("MJBIS1;Mage;Fire;1:abc:0:0")
	eq(e, nil); truthy(err:find("bad item"), err)
	e, err = C.ParseBis("MJBIS1;Mage;Fire")
	eq(e, nil); truthy(err:find("no items"), err)
	e, err = C.ParseBis(nil)
	eq(e, nil)
end)

test("BuildBis round-trips in slot order", function()
	local e = assert(C.ParseBis(AFF))
	local again = assert(C.ParseBis(C.BuildBis(e)))
	for slot, it in pairs(e.items) do
		eq(again.items[slot].id, it.id); eq(again.items[slot].enchant, it.enchant); eq(again.items[slot].suffix, it.suffix)
	end
end)

test("entries round-trip, labels with separators are cleaned", function()
	local e = assert(C.ParseBis(AFF))
	e.owner, e.ts, e.label = "Seb-Realm", 1700000123, "P1; raid: #1=best,"
	local d = assert(C.DecodeEntry(C.EncodeEntry(e)))
	eq(d.owner, "Seb-Realm"); eq(d.ts, 1700000123); eq(d.deleted, false)
	eq(d.label, "P1  raid   1 best"); eq(d.items[16].enchant, 2504)
end)

test("deleted entries round-trip with no items", function()
	local d = assert(C.DecodeEntry(C.EncodeEntry({ owner = "Seb-Realm", class = "Warlock", spec = "Affliction", ts = 5, deleted = true, label = "" })))
	eq(d.deleted, true); eq(d.spec, "Affliction"); eq(next(d.items), nil)
end)

test("manifest round-trips", function()
	local m = C.DecodeManifest(C.EncodeManifest({ ["A-R#Fire"] = 10, ["B-R#Feral (Cat)"] = 20 }))
	eq(m["A-R#Fire"], 10); eq(m["B-R#Feral (Cat)"], 20)
end)

-- Store ------------------------------------------------------------------
print("Store")
test("newer timestamps win, older and equal ones are ignored", function()
	local e = assert(C.ParseBis(AFF)); e.owner, e.ts = "X-Realm", 10
	truthy(C.Upsert(e))
	local older = assert(C.ParseBis(FIRE)); older.spec = "Affliction"; older.owner, older.ts = "X-Realm", 9
	eq(C.Upsert(older), false)
	older.ts = 10
	eq(C.Upsert(older), false)
	older.ts = 11
	truthy(C.Upsert(older))
	eq(C.db.entries["X-Realm#Affliction"].items[2], nil)
end)

test("the item index lists who wants an item and skips deleted lists", function()
	C.db.entries = {}
	local a = assert(C.ParseBis(AFF)); a.owner, a.ts = "A-Realm", 1; C.Upsert(a)
	local b = assert(C.ParseBis(FIRE)); b.owner, b.ts = "B-Realm", 1; C.Upsert(b)
	eq(#C.itemIndex[17103], 2)
	eq(C.itemIndex[17103][1].owner, "A-Realm")
	C.Upsert({ owner = "A-Realm", class = "Warlock", spec = "Affliction", ts = 2, deleted = true, items = {} })
	eq(#C.itemIndex[17103], 1)
	eq(#C.SortedEntries(), 1)
end)

test("CompareManifest finds what each side lacks", function()
	C.db.entries = {}
	local a = assert(C.ParseBis(AFF)); a.owner, a.ts = "A-Realm", 5; C.Upsert(a)
	local b = assert(C.ParseBis(FIRE)); b.owner, b.ts = "B-Realm", 5; C.Upsert(b)
	local send, req = C.CompareManifest({ ["A-Realm#Affliction"] = 5, ["B-Realm#Fire"] = 3, ["C-Realm#Arms"] = 7 })
	eq(#send, 1); eq(send[1], "B-Realm#Fire")
	eq(#req, 1); eq(req[1], "C-Realm#Arms")
end)

test("Prune drops old entries", function()
	eq(C.Prune(6), 2)
	eq(next(C.db.entries), nil)
end)

-- Tooltip ----------------------------------------------------------------
print("Tooltip")
test("tooltip lines put your own BiS first and cap the rest", function()
	reset()
	local p = newPlayer("Seb")
	UnitName = function() return "Seb" end
	p.ns.db.settings.tooltipMax = 2
	for i, who in ipairs({ "Seb", "Anna", "Bo", "Cy" }) do
		local e = assert(p.ns.ParseBis(FIRE)); e.owner, e.ts = who .. "-Realm", i; p.ns.Upsert(e)
	end
	local lines = p.ns.TooltipLines(17103)
	truthy(lines[1]:find("Your BiS"), lines[1])
	truthy(lines[2]:find("Anna"), lines[2])
	truthy(lines[3]:find("Bo"), lines[3])
	truthy(lines[4]:find("%+1 more"), lines[4])
	eq(p.ns.TooltipLines(1), nil)
end)

-- Import and inbox -------------------------------------------------------
print("Import")
test("ImportMine stores the list under the current character", function()
	reset()
	local p = newPlayer("Seb")
	UnitName = function() return "Seb" end
	local e = assert(p.ns.ImportMine(AFF, "Phase 1"))
	eq(e.owner, "Seb-Realm")
	eq(p.db.entries["Seb-Realm#Affliction"].label, "Phase 1")
	-- A re-import in the same second still moves the timestamp forward.
	local again = assert(p.ns.ImportMine(AFF, "Phase 1b"))
	truthy(again.ts > e.ts)
end)

test("ImportMine reports a bad string", function()
	local e, err = world.players[1].ns.ImportMine("nope")
	eq(e, nil); truthy(err)
end)

test("the inbox imports entries for this character once", function()
	reset()
	local p = newPlayer("Seb")
	UnitName = function() return "Seb" end
	MonsterJamBiS_Inbox = { entries = {
		{ id = "1", char = "seb", label = "P1", bis = AFF },
		{ id = "2", char = "Anna", label = "", bis = FIRE },
		{ id = "3", char = "Seb-Realm", label = "", bis = "garbage" },
	} }
	eq(p.ns.ProcessInbox(), 1)
	truthy(p.db.entries["Seb-Realm#Affliction"])
	eq(p.db.entries["Anna-Realm#Fire"], nil)
	truthy(p.db.processedInbox["3"], "a bad entry is marked done so it isn't retried every login")
	eq(p.ns.ProcessInbox(), 0)
end)

test("DeleteMine leaves a newer deleted marker", function()
	local p = world.players[1]
	UnitName = function() return "Seb" end
	truthy(p.ns.DeleteMine("Affliction"))
	truthy(p.db.entries["Seb-Realm#Affliction"].deleted)
	eq(p.ns.DeleteMine("Affliction"), false)
	eq(p.ns.DeleteMine("Nothing"), false)
end)

-- Sync -------------------------------------------------------------------
print("Sync")
test("an import reaches online guildmates", function()
	reset()
	local seb, anna = newPlayer("Seb"), newPlayer("Anna")
	UnitName = function() return "Seb" end
	seb.ns.ImportMine(AFF, "P1")
	run(3)
	local got = anna.db.entries["Seb-Realm#Affliction"]
	truthy(got, "Anna has Seb's list")
	eq(got.items[16].id, 17103); eq(got.label, "P1")
	eq(#anna.ns.itemIndex[17103], 1)
end)

test("a member who was offline gets lists at login, relayed when the owner is offline too", function()
	reset()
	local seb, anna, bo = newPlayer("Seb"), newPlayer("Anna"), newPlayer("Bo")
	bo.online = false
	UnitName = function() return "Seb" end
	seb.ns.ImportMine(AFF)
	run(3)
	seb.online = false
	bo.online = true
	UnitName = function() return "Bo" end
	bo.ns.BroadcastManifest()
	run(10)
	truthy(bo.db.entries["Seb-Realm#Affliction"], "Anna relayed Seb's list to Bo")
end)

test("a member's offline update reaches the others through the manifest request", function()
	reset()
	local seb, anna = newPlayer("Seb"), newPlayer("Anna")
	anna.online = false
	UnitName = function() return "Anna" end
	anna.ns.ImportMine(FIRE) -- not in a guild channel while offline: nothing is sent
	run(2)
	eq(seb.db.entries["Anna-Realm#Fire"], nil)
	anna.online = true
	UnitName = function() return "Seb" end
	seb.ns.BroadcastManifest()
	run(5)
	truthy(seb.db.entries["Anna-Realm#Fire"], "Seb got Anna's list")
end)

test("only one member relays a list when several could", function()
	reset()
	local seb = newPlayer("Seb")
	local helpers = { newPlayer("Anna"), newPlayer("Bob"), newPlayer("Carla"), newPlayer("Dmitri") }
	local newbie = newPlayer("Eve")
	newbie.online = false
	UnitName = function() return "Seb" end
	seb.ns.ImportMine(AFF)
	run(3)
	seb.online = false
	newbie.online = true
	local before = world.sent
	UnitName = function() return "Eve" end
	newbie.ns.BroadcastManifest()
	run(12)
	truthy(newbie.db.entries["Seb-Realm#Affliction"])
	-- 1 manifest + 1 relay; the other helpers see the relay and stay quiet.
	eq(world.sent - before, 2, "messages sent:")
end)

test("deletions spread like updates", function()
	reset()
	local seb, anna = newPlayer("Seb"), newPlayer("Anna")
	UnitName = function() return "Seb" end
	seb.ns.ImportMine(AFF)
	run(3)
	world.server = world.server + 60
	UnitName = function() return "Seb" end
	seb.ns.DeleteMine("Affliction")
	run(3)
	truthy(anna.db.entries["Seb-Realm#Affliction"].deleted)
	eq(anna.ns.itemIndex[17103], nil)
end)

test("a payload bigger than one message arrives whole", function()
	reset()
	local seb, anna = newPlayer("Seb"), newPlayer("Anna")
	UnitName = function() return "Seb" end
	-- A manifest from a guild with 40 lists is several messages long.
	for i = 1, 40 do
		local e = assert(seb.ns.ParseBis(FIRE)); e.owner, e.ts = "Member" .. i .. "-Realm", i; seb.ns.Upsert(e)
	end
	UnitName = function() return "Seb" end
	seb.ns.BroadcastManifest()
	truthy(seb.ns.QueueLength() > 1, "manifest is chunked")
	run(40)
	local n = 0
	for _ in pairs(anna.db.entries) do n = n + 1 end
	eq(n, 40, "Anna's lists:")
end)

test("the send queue holds back a burst", function()
	reset()
	local seb = newPlayer("Seb")
	newPlayer("Anna")
	for _ = 1, 30 do seb.ns.Enqueue(string.rep("x", 10), "GUILD") end
	local before = world.sent
	UnitName = function() return "Seb" end
	run(0.25)
	truthy(world.sent - before <= 9, "burst limited, sent " .. (world.sent - before))
	run(15)
	eq(seb.ns.QueueLength(), 0)
end)

test("chunks from different senders don't mix", function()
	reset()
	local anna = newPlayer("Anna")
	UnitName = function() return "Anna" end
	local got = {}
	anna.ns.Dispatch = function(sender, payload) got[#got + 1] = sender .. "=" .. payload end
	anna.ns.OnAddonMessage("MJBIS", "1\t1\t2\tAB", "GUILD", "Seb")
	anna.ns.OnAddonMessage("MJBIS", "1\t1\t2\tXY", "GUILD", "Bo")
	anna.ns.OnAddonMessage("MJBIS", "1\t2\t2\tCD", "GUILD", "Seb")
	anna.ns.OnAddonMessage("MJBIS", "1\t2\t2\tZ", "GUILD", "Bo")
	anna.ns.OnAddonMessage("OTHER", "1\t1\t1\tQ", "GUILD", "Bo")
	eq(#got, 2); eq(got[1], "Seb-Realm=ABCD"); eq(got[2], "Bo-Realm=XYZ")
end)

print(string.format("\n%d passed, %d failed", passed, failed))
os.exit(failed == 0 and 0 or 1)
