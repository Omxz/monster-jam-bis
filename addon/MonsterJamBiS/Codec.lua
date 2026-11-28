-- Parsing and building the strings the addon works with. No WoW API calls here, so the
-- test suite can load this file as is.
local _, ns = ...

ns.BIS_PREFIX = "MJBIS1"
ns.ENTRY_PREFIX = "E1"

-- Game inventory slot ids, the same ids the WoWSims exporter writes.
ns.SLOT_NAMES = {
	[1] = "Head", [2] = "Neck", [3] = "Shoulder", [5] = "Chest", [6] = "Waist",
	[7] = "Legs", [8] = "Feet", [9] = "Wrist", [10] = "Hands", [11] = "Finger 1",
	[12] = "Finger 2", [13] = "Trinket 1", [14] = "Trinket 2", [15] = "Back",
	[16] = "Main Hand", [17] = "Off Hand", [18] = "Ranged",
}
ns.SLOT_ORDER = { 1, 2, 3, 15, 5, 9, 10, 6, 7, 8, 11, 12, 13, 14, 16, 17, 18 }

local function trim(s)
	return (s:gsub("^%s+", ""):gsub("%s+$", ""))
end
ns.trim = trim

function ns.split(s, sep)
	local out, start = {}, 1
	while true do
		local i = s:find(sep, start, true)
		if not i then
			out[#out + 1] = s:sub(start)
			return out
		end
		out[#out + 1] = s:sub(start, i - 1)
		start = i + #sep
	end
end

-- Text that goes inside a field can't hold the separators.
function ns.cleanField(s)
	s = tostring(s or "")
	s = s:gsub("[;:|#=,\t\n\r]", " ")
	return trim(s)
end

local function toInt(s)
	if not s or not s:match("^%d+$") then return nil end
	return tonumber(s)
end

-- MJBIS1;<class>;<spec>;<slot>:<item>:<enchant>:<suffix>;...
-- Returns { class, spec, items = { [slot] = { id, enchant, suffix } } } or nil, error.
function ns.ParseBis(str)
	if type(str) ~= "string" then return nil, "empty string" end
	str = trim(str)
	if str == "" then return nil, "empty string" end
	local fields = ns.split(str, ";")
	if fields[1] ~= ns.BIS_PREFIX then
		return nil, "not a Monster Jam BiS string (it must start with " .. ns.BIS_PREFIX .. ")"
	end
	local class, spec = trim(fields[2] or ""), trim(fields[3] or "")
	if class == "" or spec == "" then return nil, "missing class or spec" end

	local items, count = {}, 0
	for i = 4, #fields do
		local f = trim(fields[i])
		if f ~= "" then
			local parts = ns.split(f, ":")
			local slot, id = toInt(parts[1]), toInt(parts[2])
			local enchant, suffix = toInt(parts[3] or "0"), toInt(parts[4] or "0")
			if not slot or not id or not enchant or not suffix then
				return nil, "bad item field '" .. f .. "'"
			end
			if not ns.SLOT_NAMES[slot] then
				return nil, "unknown slot " .. slot
			end
			if id > 0 then
				items[slot] = { id = id, enchant = enchant, suffix = suffix }
				count = count + 1
			end
		end
	end
	if count == 0 then return nil, "the string holds no items" end
	return { class = class, spec = spec, items = items }
end

function ns.BuildBis(entry)
	local fields = { ns.BIS_PREFIX, ns.cleanField(entry.class), ns.cleanField(entry.spec) }
	for _, slot in ipairs(ns.SLOT_ORDER) do
		local it = entry.items and entry.items[slot]
		if it then
			fields[#fields + 1] = slot .. ":" .. it.id .. ":" .. (it.enchant or 0) .. ":" .. (it.suffix or 0)
		end
	end
	return table.concat(fields, ";")
end

function ns.EntryKey(owner, spec)
	return owner .. "#" .. spec
end

-- An entry on the wire: E1;<owner>;<ts>;<deleted>;<label>;<MJBIS1 string>
-- A deleted entry still carries its class and spec, so the key survives.
function ns.EncodeEntry(e)
	local bis
	if e.deleted then
		bis = ns.BIS_PREFIX .. ";" .. ns.cleanField(e.class) .. ";" .. ns.cleanField(e.spec)
	else
		bis = ns.BuildBis(e)
	end
	return table.concat({
		ns.ENTRY_PREFIX, ns.cleanField(e.owner), tostring(math.floor(e.ts or 0)),
		e.deleted and "1" or "0", ns.cleanField(e.label), bis,
	}, ";")
end

function ns.DecodeEntry(str)
	local f = ns.split(str or "", ";")
	if f[1] ~= ns.ENTRY_PREFIX or #f < 8 then return nil, "bad entry" end
	local owner, ts, deleted, label = f[2], toInt(f[3]), f[4] == "1", f[5]
	if owner == "" or not ts then return nil, "bad entry header" end
	local rest = {}
	for i = 6, #f do rest[#rest + 1] = f[i] end
	local entry
	if deleted then
		if rest[1] ~= ns.BIS_PREFIX or not rest[2] or not rest[3] then return nil, "bad deleted entry" end
		entry = { class = rest[2], spec = rest[3], items = {} }
	else
		local err
		entry, err = ns.ParseBis(table.concat(rest, ";"))
		if not entry then return nil, err end
	end
	entry.owner, entry.ts, entry.deleted, entry.label = owner, ts, deleted, label
	return entry
end

-- The manifest lists what a client holds: <key>=<ts>,<key>=<ts>,...
function ns.EncodeManifest(map)
	local keys = {}
	for k in pairs(map) do keys[#keys + 1] = k end
	table.sort(keys)
	local parts = {}
	for _, k in ipairs(keys) do parts[#parts + 1] = k .. "=" .. map[k] end
	return table.concat(parts, ",")
end

function ns.DecodeManifest(str)
	local map = {}
	if not str or str == "" then return map end
	for _, part in ipairs(ns.split(str, ",")) do
		local k, ts = part:match("^(.+)=(%d+)$")
		if k then map[k] = tonumber(ts) end
	end
	return map
end
