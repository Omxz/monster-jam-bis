'use strict';

const token = new URLSearchParams(location.search).get('t') || '';
const $ = id => document.getElementById(id);

const CLASS_COLORS = {
	druid: '#ff7c0a', hunter: '#8fc24a', mage: '#2fb4e6', paladin: '#f48cba', priest: '#a99fb3',
	rogue: '#e8c93a', shaman: '#0070dd', warlock: '#8f7bf0', warrior: '#c69b6d',
};
const SLOT_NAMES = {
	1: 'Head', 2: 'Neck', 3: 'Shoulder', 5: 'Chest', 6: 'Waist', 7: 'Legs', 8: 'Feet', 9: 'Wrist', 10: 'Hands',
	11: 'Ring', 12: 'Ring', 13: 'Trinket', 14: 'Trinket', 15: 'Back', 16: 'Main Hand', 17: 'Off Hand', 18: 'Ranged',
};
const ICON_URL = icon => `https://wow.zamimg.com/images/wow/icons/medium/${encodeURIComponent(icon)}.jpg`;

let state = null;
const items = {}; // id -> { name, icon, quality, source }
const askedItems = new Set();
let view = 'home';
let classFilter = '';

// ---------- small helpers ----------

function h(tag, attrs, ...children) {
	const el = document.createElement(tag);
	for (const [k, v] of Object.entries(attrs || {})) {
		if (v == null || v === false) continue;
		if (k === 'class') el.className = v;
		else if (k === 'style') el.setAttribute('style', v);
		else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
		else el.setAttribute(k, v === true ? '' : v);
	}
	for (const c of children.flat()) {
		if (c == null || c === false) continue;
		el.append(c instanceof Node ? c : document.createTextNode(String(c)));
	}
	return el;
}

async function api(method, path, body) {
	const res = await fetch(path, {
		method,
		headers: { 'Content-Type': 'application/json', 'X-Token': token },
		body: body ? JSON.stringify(body) : undefined,
	});
	const data = await res.json().catch(() => ({ error: 'No answer from Monster Jam' }));
	if (!res.ok) throw new Error(data.error || res.statusText);
	return data;
}

function toast(text, bad) {
	const t = h('div', { class: 'toast' + (bad ? ' bad' : '') }, text);
	$('toasts').append(t);
	setTimeout(() => t.remove(), bad ? 9000 : 5500);
}

const classColor = cls => CLASS_COLORS[(cls || '').toLowerCase().replace(/\s/g, '')] || '#ff8a3d';
const title = s => (s || '').replace(/_/g, ' ').replace(/\b\w/g, c => c.toUpperCase());
const ago = ts => {
	if (!ts) return '';
	const s = Date.now() / 1000 - ts;
	if (s < 90) return 'just now';
	if (s < 3600) return `${Math.round(s / 60)} min ago`;
	if (s < 86400) return `${Math.round(s / 3600)} h ago`;
	return `${Math.round(s / 86400)} days ago`;
};

// ---------- items ----------

async function wantItems(ids) {
	const need = ids.filter(id => id && !items[id] && !askedItems.has(id));
	if (!need.length) return;
	need.forEach(id => askedItems.add(id));
	try {
		const got = await api('POST', '/api/items', { ids: need });
		let any = false;
		for (const [id, info] of Object.entries(got)) {
			items[id] = info;
			any = true;
		}
		// Items the engine doesn't know yet get asked again later.
		need.filter(id => !got[id]).forEach(id => askedItems.delete(id));
		if (any) render();
	} catch {
		need.forEach(id => askedItems.delete(id));
	}
}

function itemIcon(id, noTip) {
	const it = items[id];
	const el = h('span', { class: 'icon q' + (it ? it.quality : 1) });
	if (it && it.icon) el.style.backgroundImage = `url("${ICON_URL(it.icon)}")`;
	if (!noTip) attachTip(el, id);
	return el;
}

function attachTip(el, id) {
	el.addEventListener('mouseenter', () => {
		const it = items[id];
		const tip = $('tip');
		tip.replaceChildren(h('b', { class: it ? 'qt' + it.quality : '' }, it ? it.name : `Item ${id}`), it && it.source ? it.source : 'Source unknown');
		tip.hidden = false;
		const r = el.getBoundingClientRect();
		tip.style.left = Math.min(r.left, innerWidth - 320) + 'px';
		tip.style.top = r.bottom + 8 + 'px';
	});
	el.addEventListener('mouseleave', () => ($('tip').hidden = true));
}

// ---------- rendering ----------

function charCard(c) {
	const color = classColor(c.class);
	return h('div', { class: 'card char', style: `--cc:${color}` },
		h('div', { class: 'char-top' },
			h('div', { class: 'avatar' }, (c.name || '?')[0]),
			h('div', {},
				h('div', { class: 'char-name' }, c.name),
				h('div', { class: 'char-sub' }, `Level ${c.level} ${title(c.spec)} ${title(c.class)}`),
			),
		),
		h('div', { class: 'char-gear' }, (c.gear || []).slice(0, 17).map(itemIcon)),
		h('div', { class: 'card-actions' },
			h('button', { class: 'primary', onclick: () => openSim(c.key), disabled: !c.page }, 'Sim this character'),
			h('span', { class: 'muted' }, ago(c.updated)),
		),
	);
}

function listCard(l, opts = {}) {
	const color = classColor(l.class);
	const q = (opts.highlight || '').toLowerCase();
	return h('div', { class: 'card list', style: `--cc:${color}` },
		h('div', { class: 'list-head' },
			h('span', { class: 'avatar', style: 'width:34px;height:34px;border-radius:11px;font-size:15px' }, (l.name || '?')[0]),
			h('div', {},
				h('div', { class: 'who' }, l.name),
				h('div', { class: 'spec' }, `${l.spec} ${title(l.class)}${l.label ? ' · ' + l.label : ''}`),
			),
			opts.mine ? h('span', { class: 'badge' + (l.pending ? ' wait' : '') }, l.pending ? 'Waiting for login' : 'Shared') : h('span', { class: 'muted', style: 'margin-left:auto;font-size:12px' }, ago(l.updated)),
		),
		h('div', { class: 'slots' },
			(l.items || []).map(it => {
				const info = items[it.id];
				const hit = q && info && info.name.toLowerCase().includes(q);
				const el = h('div', { class: 'slot' + (hit ? ' hit' : '') },
					itemIcon(it.id, true),
					h('span', { class: 'nm' }, h('span', { class: 'sl' }, SLOT_NAMES[it.slot] || ''), h('span', { class: info ? 'qt' + info.quality : '' }, info ? info.name : `Item ${it.id}`)),
				);
				attachTip(el, it.id);
				return el;
			}),
		),
		opts.mine && l.pending ? h('div', { class: 'muted', style: 'margin-top:10px' }, `Log in on ${l.name} or type /reload in game to share it.`) : null,
	);
}

function renderHome() {
	const s = state;
	const me = s.characters[0];
	$('greeting').textContent = me ? `Welcome back, ${me.name}` : 'Welcome to Monster Jam';
	const addon = n => (s.addons || []).find(a => a.name === n);
	const checks = [
		[!!s.flavorPath, s.flavorPath ? 'WoW folder found' : 'WoW folder missing'],
		[addon('MonsterJamBiS')?.installed, 'Guild addon'],
		[addon('WowSimsExporter')?.installed, 'WoWSims Exporter'],
		[s.engine.state === 'ready', s.engine.state === 'ready' ? 'Sim engine ready' : 'Sim engine ' + s.engine.state],
	];
	$('checks').replaceChildren(...checks.map(([ok, text]) => h('span', { class: 'check' + (ok ? '' : ' no') }, (ok ? '✓ ' : '· ') + text)));

	const chars = $('chars');
	if (!s.flavorPath) {
		chars.replaceChildren(h('div', { class: 'empty' }, h('b', {}, "Let's find your game"), 'Pick your WoW Forever folder in Settings.'));
	} else if (!s.characters.length) {
		chars.replaceChildren(h('div', { class: 'empty' }, h('b', {}, 'No characters yet'),
			'Log in to WoW once on each character, then log out or type /reload. WoWSims Exporter saves your gear and talents, and they show up here.'));
	} else {
		chars.replaceChildren(...s.characters.map(charCard));
	}

	const mine = $('mine');
	if (!s.mine.length) {
		mine.replaceChildren(h('div', { class: 'empty' }, h('b', {}, 'No BiS lists yet'), 'Sim a character and press "Save as my BiS".'));
	} else {
		mine.replaceChildren(...s.mine.map(l => listCard(l, { mine: true })));
	}
}

function renderGuild() {
	const s = state;
	const q = $('guildSearch').value.trim().toLowerCase();
	const classes = [...new Set(s.guild.map(g => (g.class || '').toLowerCase()))].filter(Boolean).sort();
	$('classFilter').replaceChildren(
		h('button', { class: 'pill' + (classFilter ? '' : ' on'), onclick: () => { classFilter = ''; render(); } }, `Everyone (${s.guild.length})`),
		...classes.map(c => h('button', { class: 'pill' + (classFilter === c ? ' on' : ''), style: `--cc:${classColor(c)}`, onclick: () => { classFilter = classFilter === c ? '' : c; render(); } }, title(c))),
	);
	const shown = s.guild.filter(g => {
		if (classFilter && (g.class || '').toLowerCase() !== classFilter) return false;
		if (!q) return true;
		if (g.name.toLowerCase().includes(q) || (g.spec || '').toLowerCase().includes(q)) return true;
		return (g.items || []).some(it => items[it.id] && items[it.id].name.toLowerCase().includes(q));
	});
	const grid = $('guild');
	if (!s.guild.length) {
		grid.replaceChildren(h('div', { class: 'empty' }, h('b', {}, 'Nothing from the guild yet'),
			"Lists arrive in game as guildmates with the addon log in. Monster Jam reads them after you log out or /reload."));
	} else if (!shown.length) {
		grid.replaceChildren(h('div', { class: 'empty' }, h('b', {}, 'Nobody matches'), 'Try another item or name.'));
	} else {
		grid.replaceChildren(...shown.map(g => listCard(g, { highlight: q })));
	}
}

function renderSettings() {
	const s = state;
	const sel = $('flavor');
	if (document.activeElement !== sel) {
		sel.replaceChildren(...(s.flavors.length ? [] : [h('option', { value: '' }, 'No WoW install found: paste the folder below')]),
			...s.flavors.map(f => h('option', { value: f.path, selected: f.path === s.flavorPath }, `${f.name}  ·  ${f.path}`)));
		if (s.flavorPath && !s.flavors.some(f => f.path === s.flavorPath)) sel.prepend(h('option', { value: s.flavorPath, selected: true }, s.flavorPath));
	}
	$('addons').replaceChildren(...(s.addons || []).map(a => h('div', { class: 'addon' },
		h('span', {}, a.name === 'WowSimsExporter' ? 'WoWSims Exporter' : 'Monster Jam BiS (guild addon)'),
		h('span', { class: a.installed ? 'qt2' : 'muted' }, a.installed ? `Installed ${a.version || ''}` : 'Not installed'))));
	$('autostart').checked = s.autostart;
	const u = s.update;
	$('appInfo').textContent = `Monster Jam ${s.version} · sim engine ${s.engine.version || 'not installed'}` + (u.latest && u.latest !== s.version ? ` · newest ${u.latest}` : '');
	$('notes').replaceChildren(...(s.notes || []).slice(-5).map(n => h('div', {}, n)), ...(s.problems || []).map(p => h('div', {}, p)));
}

function renderChrome() {
	const s = state;
	const e = s.engine;
	const chip = $('engineChip');
	chip.className = 'chip ' + (e.state === 'ready' ? 'ok' : e.state === 'error' ? 'bad' : 'busy');
	chip.textContent = e.state === 'ready' ? 'Sim engine ready' : e.state === 'error' ? 'Sim engine problem' : e.message || 'Starting sim engine';
	$('ver').textContent = 'v' + s.version;
	const banner = $('banner');
	if (s.update.ready) {
		banner.hidden = false;
		banner.replaceChildren(h('span', {}, h('b', {}, `Monster Jam ${s.update.latest} is ready. `), 'Restart to start using it.'),
			h('button', { class: 'primary', onclick: async () => { await api('POST', '/api/restart').catch(() => {}); document.body.replaceChildren(h('div', { class: 'empty', style: 'margin:60px' }, h('b', {}, 'Restarting Monster Jam...'))); } }, 'Restart now'));
	} else banner.hidden = true;
}

function render() {
	if (!state) return;
	renderChrome();
	if (view === 'home') renderHome();
	if (view === 'guild') renderGuild();
	if (view === 'settings') renderSettings();
	if (view === 'sim') renderSimBar();
	const ids = [];
	state.characters.forEach(c => ids.push(...(c.gear || [])));
	state.guild.forEach(g => (g.items || []).forEach(it => ids.push(it.id)));
	state.mine.forEach(g => (g.items || []).forEach(it => ids.push(it.id)));
	wantItems([...new Set(ids)]);
}

let lastStateText = '';
async function refresh() {
	try {
		const next = await api('GET', '/api/state');
		const text = JSON.stringify(next);
		state = next;
		// Re-render only on a change, so hovering and typing aren't disturbed by the poll.
		if (text !== lastStateText) {
			lastStateText = text;
			render();
		}
	} catch (e) {
		if (String(e.message).includes('out of date')) {
			document.body.replaceChildren(h('div', { class: 'empty', style: 'margin:60px' }, h('b', {}, 'This window is from an old session'), 'Close it and open Monster Jam again.'));
			clearInterval(poller);
		}
	}
}

function show(name) {
	view = name;
	document.querySelectorAll('nav button').forEach(b => b.classList.toggle('active', b.dataset.view === name));
	document.querySelectorAll('.view').forEach(v => v.classList.toggle('active', v.id === 'view-' + name));
	if (name === 'sim' && !sim.key && state && state.characters[0]) openSim(state.characters[0].key);
	render();
}

// ---------- the sim ----------

const sim = { key: '', ready: false, pending: new Map(), nextId: 1, loadedFor: '' };

function simCover(text, busy) {
	const cover = $('simCover');
	if (!text) { cover.hidden = true; return; }
	cover.hidden = false;
	cover.replaceChildren(h('div', {}, busy ? h('div', { class: 'spinner' }) : null, h('div', { class: 'big' }, text.title), h('div', {}, text.body || '')));
}

function renderSimBar() {
	const sel = $('simChar');
	if (document.activeElement !== sel) {
		sel.replaceChildren(...state.characters.map(c => h('option', { value: c.key, selected: c.key === sim.key }, `${c.name} · ${title(c.spec)} ${title(c.class)}`)));
	}
	$('simSave').disabled = !sim.ready || sim.loadedFor !== sim.key;
	const e = state.engine;
	if (!state.characters.length) {
		simCover({ title: 'No characters yet', body: 'Log in on a character with WoWSims Exporter installed, then log out or /reload.' });
	} else if (e.state === 'error') {
		simCover({ title: "The sim engine couldn't start", body: e.message });
	} else if (e.state !== 'ready') {
		simCover({ title: e.message || 'Starting the sim engine', body: 'The first start downloads it, which takes a minute.' }, true);
	} else if (sim.key && !sim.frameFor) {
		loadFrame();
	}
}

function simStatus(text) { $('simStatus').textContent = text; }

function loadFrame() {
	const c = state.characters.find(x => x.key === sim.key);
	if (!c || state.engine.state !== 'ready') return;
	sim.ready = false;
	sim.loadedFor = '';
	sim.frameFor = c.key;
	simCover({ title: `Opening the ${title(c.spec)} sim`, body: `Loading ${c.name}'s gear and talents` }, true);
	simStatus('');
	$('simFrame').src = `${state.simOrigin}/forever/${c.page}/?mj=${encodeURIComponent(state.appOrigin)}`;
	const opened = c.key;
	setTimeout(() => {
		if (sim.frameFor === opened && !sim.ready) {
			simCover(null);
			simStatus("The sim opened but isn't answering Monster Jam. Try Reload gear, or restart the app to update the sim engine.");
		}
	}, 45000);
	render();
}

function openSim(key) {
	if (view !== 'sim') { sim.key = key; show('sim'); return; }
	sim.key = key;
	sim.frameFor = '';
	if (state && state.engine.state === 'ready') loadFrame();
	render();
}

function toSim(message) {
	return new Promise((resolve, reject) => {
		const id = sim.nextId++;
		sim.pending.set(id, { resolve, reject });
		$('simFrame').contentWindow.postMessage({ ...message, id }, state.simOrigin);
		setTimeout(() => { if (sim.pending.delete(id)) reject(new Error('The sim did not answer')); }, 30000);
	});
}

async function importCharacter() {
	const c = state.characters.find(x => x.key === sim.key);
	if (!c) return;
	try {
		simStatus(`Loading ${c.name}...`);
		const data = await api('GET', '/api/character?key=' + encodeURIComponent(c.key));
		await toSim({ type: 'mj-import', json: data.export });
		sim.loadedFor = c.key;
		simCover(null);
		simStatus(`${c.name}'s gear and talents are loaded. Saved in game ${ago(c.updated)}.`);
	} catch (err) {
		simCover(null);
		simStatus('');
		toast(`Couldn't load ${c.name}: ${err.message}`, true);
	}
	render();
}

window.addEventListener('message', event => {
	if (!state || event.origin !== state.simOrigin || event.source !== $('simFrame').contentWindow) return;
	const m = event.data || {};
	if (m.type === 'mj-ready') {
		sim.ready = true;
		importCharacter();
	} else if (m.type === 'mj-result' && sim.pending.has(m.id)) {
		const p = sim.pending.get(m.id);
		sim.pending.delete(m.id);
		m.ok ? p.resolve(m) : p.reject(new Error(m.error || 'The sim refused'));
	}
});

$('simChar').addEventListener('change', e => openSim(e.target.value));
$('simReload').addEventListener('click', () => { if (sim.ready) importCharacter(); else loadFrame(); });
$('simSave').addEventListener('click', async () => {
	const c = state.characters.find(x => x.key === sim.key);
	if (!c) return;
	const btn = $('simSave');
	btn.disabled = true;
	try {
		const res = await toSim({ type: 'mj-get-bis' });
		await api('POST', '/api/bis', { key: c.key, label: $('simLabel').value, bis: res.bis });
		toast(`Saved ${c.name}'s BiS. It reaches the guild next time ${c.name} logs in, or right away after /reload.`);
		await refresh();
	} catch (err) {
		toast("Couldn't save: " + err.message, true);
	}
	btn.disabled = false;
});

// ---------- settings ----------

$('flavor').addEventListener('change', async e => {
	if (!e.target.value) return;
	try { state = await api('POST', '/api/settings', { flavorPath: e.target.value }); render(); toast('Game folder saved.'); }
	catch (err) { toast(err.message, true); }
});
$('useFlavor').addEventListener('click', async () => {
	try { state = await api('POST', '/api/settings', { flavorPath: $('customFlavor').value }); $('customFlavor').value = ''; render(); toast('Game folder saved.'); }
	catch (err) { toast(err.message, true); }
});
$('autostart').addEventListener('change', async e => {
	try { state = await api('POST', '/api/settings', { autostart: e.target.checked }); render(); }
	catch (err) { toast(err.message, true); }
});
$('installAddons').addEventListener('click', async e => {
	e.target.disabled = true;
	try { state = await api('POST', '/api/addons/install'); render(); toast('Addons installed. Restart WoW or /reload to load them.'); }
	catch (err) { toast(err.message, true); }
	e.target.disabled = false;
});
$('quit').addEventListener('click', async () => {
	await api('POST', '/api/quit').catch(() => {});
	document.body.replaceChildren(h('div', { class: 'empty', style: 'margin:60px' }, h('b', {}, 'Monster Jam has stopped'), 'You can close this window.'));
});

$('guildSearch').addEventListener('input', () => render());
document.querySelectorAll('nav button').forEach(b => b.addEventListener('click', () => show(b.dataset.view)));

refresh();
const poller = setInterval(refresh, 4000);
