-- The guild's BiS lists, kept in MonsterJamBiSDB.entries by key (<owner>#<spec>).
-- No WoW API calls here: ns.db is set by Core.lua, or by the tests.
local _, ns = ...

ns.itemIndex = {}

-- Keeps the newer of the two. Returns true when the stored entry changed.
function ns.Upsert(entry)
	local key = ns.EntryKey(entry.owner, entry.spec)
	local old = ns.db.entries[key]
	if old and (old.ts or 0) >= (entry.ts or 0) then return false end
	ns.db.entries[key] = {
		owner = entry.owner, class = entry.class, spec = entry.spec, label = entry.label or "",
		ts = entry.ts, deleted = entry.deleted or nil, items = entry.deleted and {} or entry.items,
	}
	ns.RebuildIndex()
	return true
end

function ns.Manifest()
	local map = {}
	for key, e in pairs(ns.db.entries) do map[key] = e.ts or 0 end
	return map
end

-- itemIndex[itemId] = { { owner, class, spec, slot, label }, ... }, deleted entries left out.
function ns.RebuildIndex()
	local index = {}
	for _, e in pairs(ns.db.entries) do
		if not e.deleted then
			for slot, it in pairs(e.items or {}) do
				local list = index[it.id]
				if not list then
					list = {}
					index[it.id] = list
				end
				list[#list + 1] = { owner = e.owner, class = e.class, spec = e.spec, slot = slot, label = e.label }
			end
		end
	end
	for _, list in pairs(index) do
		table.sort(list, function(a, b)
			if a.owner ~= b.owner then return a.owner < b.owner end
			return a.spec < b.spec
		end)
	end
	ns.itemIndex = index
end

-- The visible entries, sorted by owner then spec.
function ns.SortedEntries()
	local list = {}
	for _, e in pairs(ns.db.entries) do
		if not e.deleted then list[#list + 1] = e end
	end
	table.sort(list, function(a, b)
		if a.owner ~= b.owner then return a.owner < b.owner end
		return a.spec < b.spec
	end)
	return list
end

-- What the sender of a manifest lacks (we send those) and what we lack (we ask for those).
function ns.CompareManifest(theirs)
	local toSend, toRequest = {}, {}
	for key, e in pairs(ns.db.entries) do
		local ts = theirs[key]
		if not ts or ts < (e.ts or 0) then toSend[#toSend + 1] = key end
	end
	for key, ts in pairs(theirs) do
		local mine = ns.db.entries[key]
		if not mine or (mine.ts or 0) < ts then toRequest[#toRequest + 1] = key end
	end
	table.sort(toSend)
	table.sort(toRequest)
	return toSend, toRequest
end

-- Entries older than the cutoff, deleted ones included, are dropped so the list doesn't grow
-- forever with people who left the guild.
function ns.Prune(cutoffTs)
	local removed = 0
	for key, e in pairs(ns.db.entries) do
		if (e.ts or 0) < cutoffTs then
			ns.db.entries[key] = nil
			removed = removed + 1
		end
	end
	if removed > 0 then ns.RebuildIndex() end
	return removed
end
