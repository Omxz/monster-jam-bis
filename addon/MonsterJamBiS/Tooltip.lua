-- Adds "Monster Jam BiS" lines to item tooltips.
local _, ns = ...

local HEADER = "|cffff7f00Monster Jam BiS:|r"

-- The lines for an item, as plain strings; Tooltip and tests both use this.
function ns.TooltipLines(itemId)
	local list = ns.itemIndex[itemId]
	if not list or #list == 0 then return nil end
	local me = ns.api.me()
	local max = (ns.db.settings and ns.db.settings.tooltipMax) or 8
	local lines = {}
	local mine = {}
	for _, ref in ipairs(list) do
		if ref.owner == me then mine[#mine + 1] = ref end
	end
	for _, ref in ipairs(mine) do
		lines[#lines + 1] = "|cff00ff00Your BiS|r - " .. ref.spec .. " (" .. (ns.SLOT_NAMES[ref.slot] or "?") .. ")"
	end
	local shown = 0
	for _, ref in ipairs(list) do
		if ref.owner ~= me then
			if shown >= max then
				lines[#lines + 1] = "|cff999999+" .. (#list - #mine - shown) .. " more|r"
				break
			end
			lines[#lines + 1] = "|c" .. ns.ClassColor(ref.class) .. ns.DisplayName(ref.owner) .. "|r - " .. ref.spec
			shown = shown + 1
		end
	end
	return lines
end

local function addLines(tooltip, itemId)
	if not itemId or not ns.db or not ns.db.settings.tooltip then return end
	-- A tooltip can be built twice for one item; add the lines once.
	if tooltip.mjbisItem == itemId then return end
	local lines = ns.TooltipLines(itemId)
	if not lines then return end
	tooltip.mjbisItem = itemId
	tooltip:AddLine(" ")
	tooltip:AddLine(HEADER)
	for _, line in ipairs(lines) do tooltip:AddLine(line, 1, 1, 1) end
	tooltip:Show()
end

local function itemIdFromLink(link)
	local id = link and link:match("item:(%d+)")
	return id and tonumber(id)
end

function ns.SetupTooltips()
	if TooltipDataProcessor and Enum and Enum.TooltipDataType and Enum.TooltipDataType.Item then
		TooltipDataProcessor.AddTooltipPostCall(Enum.TooltipDataType.Item, function(tooltip, data)
			if data and data.id then addLines(tooltip, data.id) end
		end)
	else
		for _, name in ipairs({ "GameTooltip", "ItemRefTooltip", "ShoppingTooltip1", "ShoppingTooltip2" }) do
			local tt = _G[name]
			if tt and tt.HookScript then
				tt:HookScript("OnTooltipSetItem", function(self)
					local _, link = self:GetItem()
					addLines(self, itemIdFromLink(link))
				end)
			end
		end
	end
	for _, name in ipairs({ "GameTooltip", "ItemRefTooltip", "ShoppingTooltip1", "ShoppingTooltip2" }) do
		local tt = _G[name]
		if tt and tt.HookScript then
			tt:HookScript("OnTooltipCleared", function(self) self.mjbisItem = nil end)
		end
	end
end
