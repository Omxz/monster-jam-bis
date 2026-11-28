-- Guild sync over addon messages.
--
-- An addon message holds at most 255 bytes, so each payload goes out in chunks:
--   <msgId>\t<seq>\t<total>\t<data>
-- Payloads:
--   V<manifest>  what I hold; sent at login and on /mjbis sync
--   P<entry>     one entry (Codec EncodeEntry)
--   R<k1,k2>     please send me these keys
--
-- The game throttles addon messages, so sends go through a queue drained by Comm_Tick
-- (a token bucket: a burst of BURST messages, then RATE per second).
--
-- The API the comm needs (send, timers, names) comes through ns.api, which Core.lua
-- fills from the game and the tests fill with fakes.
local _, ns = ...

ns.PREFIX = "MJBIS"
local CHUNK = 230
local BURST, RATE = 8, 2
local RELAY_MIN, RELAY_MAX = 2, 6
local REPLY_COOLDOWN = 15

local queue = {}
local tokens = BURST
local lastTick
local nextMsgId = 0
local buffers = {}
local recentlySeen = {} -- key -> { ts, at }: the newest P seen for a key and when, so relays don't repeat it
local recentlySent = {} -- key -> time we last sent it
ns.commStats = { sent = 0, received = 0 }

function ns.ResetComm()
	queue, tokens, lastTick, nextMsgId, buffers, recentlySeen, recentlySent = {}, BURST, nil, 0, {}, {}, {}
	ns.commStats = { sent = 0, received = 0 }
end

local function noteSeen(key, ts)
	local seen = recentlySeen[key]
	if not seen or seen.ts <= ts then recentlySeen[key] = { ts = ts, at = ns.api.now() } end
end

local function enqueue(payload, channel, target)
	nextMsgId = (nextMsgId % 9999) + 1
	local total = math.max(1, math.ceil(#payload / CHUNK))
	for seq = 1, total do
		local data = payload:sub((seq - 1) * CHUNK + 1, seq * CHUNK)
		queue[#queue + 1] = { text = nextMsgId .. "\t" .. seq .. "\t" .. total .. "\t" .. data, channel = channel, target = target }
	end
end
ns.Enqueue = enqueue

function ns.QueueLength() return #queue end

-- Called on a short ticker; sends what the bucket allows.
function ns.Comm_Tick()
	local now = ns.api.now()
	if lastTick then tokens = math.min(BURST, tokens + (now - lastTick) * RATE) end
	lastTick = now
	while #queue > 0 and tokens >= 1 do
		local msg = table.remove(queue, 1)
		local ok = ns.api.send(ns.PREFIX, msg.text, msg.channel, msg.target)
		if ok == false then
			-- Throttled by the game: put it back and wait for the next tick.
			table.insert(queue, 1, msg)
			tokens = 0
			return
		end
		tokens = tokens - 1
		ns.commStats.sent = ns.commStats.sent + 1
	end
end

function ns.SendEntry(key, channel, target)
	local e = ns.db.entries[key]
	if not e then return end
	recentlySent[key] = ns.api.now()
	noteSeen(key, e.ts or 0)
	enqueue("P" .. ns.EncodeEntry(e), channel or "GUILD", target)
end

function ns.BroadcastManifest()
	if not ns.api.inGuild() then return false end
	enqueue("V" .. ns.EncodeManifest(ns.Manifest()), "GUILD")
	return true
end

local function isMine(key)
	local e = ns.db.entries[key]
	return e and e.owner == ns.api.me()
end

local function onManifest(sender, body)
	local toSend, toRequest = ns.CompareManifest(ns.DecodeManifest(body))
	for _, key in ipairs(toSend) do
		local e = ns.db.entries[key]
		local sentAt = recentlySent[key]
		if sentAt and ns.api.now() - sentAt < REPLY_COOLDOWN then
			-- Sent it a moment ago; the sender will have it.
		elseif isMine(key) then
			ns.SendEntry(key)
		else
			-- Someone else's list: wait a random moment so only one online member relays it.
			local ts, scheduledAt = e.ts or 0, ns.api.now()
			ns.api.after(RELAY_MIN + ns.api.random() * (RELAY_MAX - RELAY_MIN), function()
				local seen = recentlySeen[key]
				if seen and seen.ts >= ts and seen.at > scheduledAt then return end
				ns.SendEntry(key)
			end)
		end
	end
	if #toRequest > 0 then
		enqueue("R" .. table.concat(toRequest, ","), "WHISPER", sender)
	end
end

local function onEntry(sender, body)
	local entry = ns.DecodeEntry(body)
	if not entry then return end
	local key = ns.EntryKey(entry.owner, entry.spec)
	noteSeen(key, entry.ts)
	-- Anyone may relay a list, which is how lists reach members who were offline when the
	-- owner posted. The newest timestamp wins. A guildmate could forge a relay; this is a
	-- guild tool that trusts the guild, and the owner fixes it by importing again.
	if ns.Upsert(entry) and ns.OnDataChanged then ns.OnDataChanged() end
end

local function onRequest(sender, body)
	for _, key in ipairs(ns.split(body, ",")) do
		local sentAt = recentlySent[key]
		if ns.db.entries[key] and not (sentAt and ns.api.now() - sentAt < REPLY_COOLDOWN) then
			ns.SendEntry(key)
		end
	end
end

function ns.Dispatch(sender, payload)
	ns.commStats.received = ns.commStats.received + 1
	local kind, body = payload:sub(1, 1), payload:sub(2)
	if kind == "V" then onManifest(sender, body)
	elseif kind == "P" then onEntry(sender, body)
	elseif kind == "R" then onRequest(sender, body)
	end
end

-- One chunk in. Calls Dispatch when a payload is complete.
function ns.OnAddonMessage(prefix, text, channel, sender)
	if prefix ~= ns.PREFIX then return end
	sender = ns.api.fullName(sender)
	if sender == ns.api.me() then return end
	local id, seq, total, data = text:match("^(%d+)\t(%d+)\t(%d+)\t(.*)$")
	if not id then return end
	seq, total = tonumber(seq), tonumber(total)
	if total == 1 then
		ns.Dispatch(sender, data)
		return
	end
	local bufKey = sender .. ":" .. id
	local buf = buffers[bufKey]
	if not buf or buf.total ~= total then
		buf = { total = total, parts = {}, count = 0, started = ns.api.now() }
		buffers[bufKey] = buf
	end
	if not buf.parts[seq] then
		buf.parts[seq] = data
		buf.count = buf.count + 1
	end
	if buf.count == total then
		buffers[bufKey] = nil
		ns.Dispatch(sender, table.concat(buf.parts))
	end
	-- Drop half-received payloads that stalled.
	for k, b in pairs(buffers) do
		if ns.api.now() - b.started > 120 then buffers[k] = nil end
	end
end
