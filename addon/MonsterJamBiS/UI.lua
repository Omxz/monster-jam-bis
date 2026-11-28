-- The /mjbis window: guild lists on the left, the picked list on the right, and an import box.
local _, ns = ...

local GetItemInfo = (C_Item and C_Item.GetItemInfo) or GetItemInfo
local main, importFrame
local selectedKey
local listButtons, slotRows = {}, {}
local ROW_H = 18

local function itemString(it)
	return string.format("item:%d:%d:0:0:0:0:%d", it.id, it.enchant or 0, it.suffix or 0)
end

local function itemText(it)
	local name, link = GetItemInfo(it.id)
	if link then return link end
	return "|cff999999item " .. it.id .. " (loading...)|r"
end

local function setTitle(f, text)
	if f.TitleText then
		f.TitleText:SetText(text)
	else
		local t = f:CreateFontString(nil, "OVERLAY", "GameFontHighlight")
		t:SetPoint("TOP", 0, -5)
		t:SetText(text)
	end
end

local function makeButton(parent, text, width)
	local b = CreateFrame("Button", nil, parent, "UIPanelButtonTemplate")
	b:SetSize(width or 120, 22)
	b:SetText(text)
	return b
end

local function buildImport()
	local f = CreateFrame("Frame", "MonsterJamBiSImportFrame", UIParent, "BasicFrameTemplateWithInset")
	f:SetSize(460, 240)
	f:SetPoint("CENTER")
	f:SetFrameStrata("DIALOG")
	f:EnableMouse(true)
	f:SetMovable(true)
	f:RegisterForDrag("LeftButton")
	f:SetScript("OnDragStart", f.StartMoving)
	f:SetScript("OnDragStop", f.StopMovingOrSizing)
	tinsert(UISpecialFrames, "MonsterJamBiSImportFrame")
	setTitle(f, "Import your BiS from WoWSims")

	local help = f:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
	help:SetPoint("TOPLEFT", 14, -32)
	help:SetPoint("RIGHT", -14, 0)
	help:SetJustifyH("LEFT")
	help:SetText("In WoWSims: Export > Monster Jam BiS, copy, then paste here (Ctrl+V).")

	local scroll = CreateFrame("ScrollFrame", nil, f, "UIPanelScrollFrameTemplate")
	scroll:SetPoint("TOPLEFT", 14, -52)
	scroll:SetPoint("BOTTOMRIGHT", -34, 74)
	local edit = CreateFrame("EditBox", nil, scroll)
	edit:SetMultiLine(true)
	edit:SetAutoFocus(false)
	edit:SetFontObject(ChatFontNormal)
	edit:SetWidth(400)
	edit:SetScript("OnEscapePressed", edit.ClearFocus)
	scroll:SetScrollChild(edit)
	scroll:SetScript("OnMouseDown", function() edit:SetFocus() end)
	f.edit = edit

	local labelText = f:CreateFontString(nil, "OVERLAY", "GameFontNormalSmall")
	labelText:SetPoint("BOTTOMLEFT", 16, 48)
	labelText:SetText("Label (optional):")
	local label = CreateFrame("EditBox", nil, f, "InputBoxTemplate")
	label:SetSize(220, 20)
	label:SetPoint("LEFT", labelText, "RIGHT", 10, 0)
	label:SetAutoFocus(false)
	label:SetMaxLetters(40)
	f.label = label

	local status = f:CreateFontString(nil, "OVERLAY", "GameFontRedSmall")
	status:SetPoint("BOTTOMLEFT", 16, 18)
	status:SetPoint("RIGHT", -150, 0)
	status:SetJustifyH("LEFT")
	f.status = status

	local ok = makeButton(f, "Import", 110)
	ok:SetPoint("BOTTOMRIGHT", -14, 12)
	ok:SetScript("OnClick", function()
		local entry, err = ns.ImportMine(edit:GetText(), label:GetText())
		if entry then
			selectedKey = ns.EntryKey(entry.owner, entry.spec)
			ns.Print("saved your " .. entry.spec .. " BiS and shared it with the guild.")
			edit:SetText("")
			label:SetText("")
			f:Hide()
			ns.RefreshUI()
		else
			status:SetText(err)
		end
	end)
	f:SetScript("OnShow", function() status:SetText("") edit:SetFocus() end)
	f:Hide()
	return f
end

local function buildMain()
	local f = CreateFrame("Frame", "MonsterJamBiSFrame", UIParent, "BasicFrameTemplateWithInset")
	f:SetSize(640, 470)
	f:SetPoint("CENTER")
	f:EnableMouse(true)
	f:SetMovable(true)
	f:SetClampedToScreen(true)
	f:RegisterForDrag("LeftButton")
	f:SetScript("OnDragStart", f.StartMoving)
	f:SetScript("OnDragStop", f.StopMovingOrSizing)
	tinsert(UISpecialFrames, "MonsterJamBiSFrame")
	setTitle(f, "Monster Jam BiS")

	-- Left: everyone's lists.
	local scroll = CreateFrame("ScrollFrame", nil, f, "UIPanelScrollFrameTemplate")
	scroll:SetPoint("TOPLEFT", 12, -32)
	scroll:SetSize(200, 380)
	local child = CreateFrame("Frame", nil, scroll)
	child:SetSize(200, 10)
	scroll:SetScrollChild(child)
	f.listChild = child

	-- Right: the picked list.
	local header = f:CreateFontString(nil, "OVERLAY", "GameFontNormalLarge")
	header:SetPoint("TOPLEFT", 250, -34)
	header:SetPoint("RIGHT", -16, 0)
	header:SetJustifyH("LEFT")
	f.header = header
	local sub = f:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
	sub:SetPoint("TOPLEFT", header, "BOTTOMLEFT", 0, -4)
	sub:SetPoint("RIGHT", -16, 0)
	sub:SetJustifyH("LEFT")
	f.sub = sub

	for i, slot in ipairs(ns.SLOT_ORDER) do
		local row = CreateFrame("Button", nil, f)
		row:SetSize(370, ROW_H)
		row:SetPoint("TOPLEFT", 250, -70 - (i - 1) * (ROW_H + 2))
		row.slotText = row:CreateFontString(nil, "OVERLAY", "GameFontNormalSmall")
		row.slotText:SetPoint("LEFT")
		row.slotText:SetWidth(75)
		row.slotText:SetJustifyH("LEFT")
		row.slotText:SetText(ns.SLOT_NAMES[slot])
		row.itemText = row:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
		row.itemText:SetPoint("LEFT", 80, 0)
		row.itemText:SetPoint("RIGHT")
		row.itemText:SetJustifyH("LEFT")
		row:SetScript("OnEnter", function(self)
			if not self.item then return end
			GameTooltip:SetOwner(self, "ANCHOR_RIGHT")
			GameTooltip:SetHyperlink(itemString(self.item))
			GameTooltip:Show()
		end)
		row:SetScript("OnLeave", function() GameTooltip:Hide() end)
		row:SetScript("OnClick", function(self)
			if self.item and IsModifiedClick("CHATLINK") then
				local _, link = GetItemInfo(self.item.id)
				if link then ChatEdit_InsertLink(link) end
			end
		end)
		slotRows[slot] = row
	end

	local importBtn = makeButton(f, "Import my BiS", 130)
	importBtn:SetPoint("BOTTOMLEFT", 12, 12)
	importBtn:SetScript("OnClick", function()
		importFrame = importFrame or buildImport()
		importFrame:Show()
	end)

	local syncBtn = makeButton(f, "Sync with guild", 130)
	syncBtn:SetPoint("LEFT", importBtn, "RIGHT", 8, 0)
	syncBtn:SetScript("OnClick", function()
		if ns.BroadcastManifest() then ns.Print("asking the guild for lists...")
		else ns.Print("you're not in a guild.") end
	end)

	local deleteBtn = makeButton(f, "Delete my list", 130)
	deleteBtn:SetPoint("BOTTOMRIGHT", -12, 12)
	deleteBtn:SetScript("OnClick", function()
		local e = selectedKey and ns.db.entries[selectedKey]
		if e and ns.DeleteMine(e.spec) then
			ns.Print("deleted your " .. e.spec .. " list.")
			selectedKey = nil
			ns.RefreshUI()
		end
	end)
	f.deleteBtn = deleteBtn

	f:SetScript("OnShow", function() ns.RefreshUI() end)
	f:Hide()
	return f
end

local function listButton(i)
	local b = listButtons[i]
	if b then return b end
	b = CreateFrame("Button", nil, main.listChild)
	b:SetSize(196, ROW_H)
	b:SetPoint("TOPLEFT", 0, -(i - 1) * ROW_H)
	b:SetHighlightTexture("Interface\\QuestFrame\\UI-QuestTitleHighlight", "ADD")
	b.sel = b:CreateTexture(nil, "BACKGROUND")
	b.sel:SetAllPoints()
	b.sel:SetColorTexture(1, 0.5, 0, 0.25)
	b.text = b:CreateFontString(nil, "OVERLAY", "GameFontHighlightSmall")
	b.text:SetPoint("LEFT", 4, 0)
	b.text:SetPoint("RIGHT", -4, 0)
	b.text:SetJustifyH("LEFT")
	b:SetScript("OnClick", function(self)
		selectedKey = self.key
		ns.RefreshUI()
	end)
	listButtons[i] = b
	return b
end

function ns.RefreshUI()
	if not main or not main:IsShown() then return end
	local entries = ns.SortedEntries()
	local me = ns.api.me()

	if not (selectedKey and ns.db.entries[selectedKey] and not ns.db.entries[selectedKey].deleted) then
		selectedKey = nil
		for _, e in ipairs(entries) do
			if e.owner == me then selectedKey = ns.EntryKey(e.owner, e.spec) break end
		end
		if not selectedKey and entries[1] then selectedKey = ns.EntryKey(entries[1].owner, entries[1].spec) end
	end

	for i, e in ipairs(entries) do
		local b = listButton(i)
		b.key = ns.EntryKey(e.owner, e.spec)
		b.text:SetText("|c" .. ns.ClassColor(e.class) .. ns.DisplayName(e.owner) .. "|r - " .. e.spec)
		b.sel:SetShown(b.key == selectedKey)
		b:Show()
	end
	for i = #entries + 1, #listButtons do listButtons[i]:Hide() end
	main.listChild:SetHeight(math.max(10, #entries * ROW_H))

	local e = selectedKey and ns.db.entries[selectedKey]
	if e then
		main.header:SetText("|c" .. ns.ClassColor(e.class) .. ns.DisplayName(e.owner) .. "|r - " .. e.spec .. " " .. e.class)
		local when = e.ts and date("%Y-%m-%d %H:%M", e.ts) or "?"
		main.sub:SetText(((e.label and e.label ~= "") and (e.label .. "  ·  ") or "") .. "updated " .. when)
	else
		main.header:SetText("No lists yet")
		main.sub:SetText("Import yours with the button below. Guild lists arrive as members log in.")
	end
	for slot, row in pairs(slotRows) do
		local it = e and e.items and e.items[slot]
		row.item = it
		row.itemText:SetText(it and itemText(it) or "|cff666666-|r")
	end
	main.deleteBtn:SetEnabled(e ~= nil and e.owner == me)
end

function ns.ToggleUI()
	main = main or buildMain()
	main:SetShown(not main:IsShown())
end
