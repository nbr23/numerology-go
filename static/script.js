const HISTORY_KEY = "numerology.history.v1";
const HISTORY_CAP = 50;
const MODE_KEY = "numerology.mode.v1";
const ALL_OPS = "+-*/^";
const DEFAULT_MODE = { on: false, ops: "+-*/", parens: false, rearrange: true, letters: false };
const OP_GLYPHS = { "+": "+", "-": "−", "*": "×", "/": "÷", "^": "^" };
const DEFAULT_API_BASE = new URL("api", document.currentScript?.src || new URL("./", location.href)).pathname;

const GROUP_VARS = [
	"g0", "g1", "g2", "g3", "g4", "g5", "g6", "g7",
	"g8", "g9", "g10", "g11", "g12", "g13", "g14", "g15",
];
function groupColor(idx) {
	const k = GROUP_VARS[idx % GROUP_VARS.length];
	return { fg: `var(--${k}-fg)`, bg: `var(--${k}-bg)` };
}

function dedupeHistory(h) {
	const seen = new Set();
	const out = [];
	for (const e of h) {
		const k = `${e.input}|${e.target}|${e.expression}`;
		if (seen.has(k)) continue;
		seen.add(k);
		out.push(e);
	}
	return out;
}
function loadHistory() {
	try {
		const raw = localStorage.getItem(HISTORY_KEY);
		if (!raw) return [];
		const v = JSON.parse(raw);
		return Array.isArray(v) ? dedupeHistory(v) : [];
	} catch (_) { return []; }
}
function saveHistory(h) {
	try { localStorage.setItem(HISTORY_KEY, JSON.stringify(h.slice(0, HISTORY_CAP))); } catch (_) { }
}
function pad2(n) { return String(n).padStart(2, "0"); }
function nowStamp() {
	const d = new Date();
	return `${d.getFullYear()}.${pad2(d.getMonth() + 1)}.${pad2(d.getDate())} ${pad2(d.getHours())}:${pad2(d.getMinutes())}`;
}

// Locale-aware default date string. US → MM/DD/YYYY, else DD/MM/YYYY.
function defaultDateString() {
	try {
		const parts = new Intl.DateTimeFormat(undefined, {
			year: "numeric", month: "2-digit", day: "2-digit",
		}).formatToParts(new Date());
		const map = {};
		for (const p of parts) {
			if (p.type === "year" || p.type === "month" || p.type === "day") map[p.type] = p.value;
		}
		const order = parts
			.filter(p => ["year", "month", "day"].includes(p.type))
			.map(p => p.type);
		const mIdx = order.indexOf("month");
		const dIdx = order.indexOf("day");
		if (mIdx < dIdx) return `${map.month}/${map.day}/${map.year}`;
		return `${map.day}/${map.month}/${map.year}`;
	} catch (_) {
		const d = new Date();
		return `${pad2(d.getDate())}/${pad2(d.getMonth() + 1)}/${d.getFullYear()}`;
	}
}

function stripNonDigits(s) {
	return (s || "").replace(/\D+/g, "");
}

function cleanInput(s, letters) {
	if (!letters) return stripNonDigits(s);
	return (s || "").normalize("NFD").replace(/[^A-Za-z0-9]+/g, "");
}

function canonicalOps(s) {
	return [...ALL_OPS].filter(c => s.includes(c)).join("");
}

function loadMode() {
	try {
		const v = JSON.parse(localStorage.getItem(MODE_KEY));
		return { ...DEFAULT_MODE, ...(v && typeof v === "object" ? v : {}) };
	} catch (_) { return { ...DEFAULT_MODE }; }
}
function saveMode(m) {
	try { localStorage.setItem(MODE_KEY, JSON.stringify(m)); } catch (_) { }
}

function modeFromParams(params, fallback) {
	if (!["ops", "parens", "rearrange", "letters"].some(k => params.has(k))) return fallback;
	const flag = (k, d) => params.has(k) ? ["1", "t", "true"].includes(params.get(k).toLowerCase()) : d;
	return {
		on: true,
		ops: canonicalOps((params.get("ops") || "").replace(/ /g, "+")) || DEFAULT_MODE.ops,
		parens: flag("parens", DEFAULT_MODE.parens),
		rearrange: flag("rearrange", DEFAULT_MODE.rearrange),
		letters: flag("letters", DEFAULT_MODE.letters),
	};
}

function modeQuery(m) {
	const q = new URLSearchParams();
	if (!m.on) return q;
	if (m.ops !== DEFAULT_MODE.ops) q.set("ops", m.ops);
	if (m.parens) q.set("parens", "1");
	if (!m.rearrange) q.set("rearrange", "0");
	if (m.letters) q.set("letters", "1");
	return q;
}

function describeConstraints(m) {
	if (!m.on) return "";
	const parts = [];
	if (m.ops !== DEFAULT_MODE.ops) parts.push(`only ${[...m.ops].map(c => OP_GLYPHS[c]).join(" ")}`);
	if (m.parens) parts.push("parentheses");
	if (!m.rearrange) parts.push("digits in order");
	if (m.letters) parts.push("letters counted");
	return parts.length ? `constraints: ${parts.join(" · ")}` : "";
}

function relaxations(mode) {
	const m = mode.on ? mode : DEFAULT_MODE;
	const out = [];
	const missing = [...ALL_OPS].filter(c => !m.ops.includes(c));
	if (missing.length) out.push({ label: `allowing ${missing.map(c => OP_GLYPHS[c]).join(" ")}`, change: { ops: ALL_OPS } });
	if (!m.parens) out.push({ label: "allowing parentheses", change: { parens: true } });
	if (!m.rearrange) out.push({ label: "rearranging the digits", change: { rearrange: true } });
	return out;
}

function explainFailure(e, mode, rawInput) {
	const tips = relaxations(mode);
	if (e.noDigits && /[A-Za-z]/.test(rawInput) && !(mode.on && mode.letters)) {
		return { title: "NO DIGITS TO CRUNCH.", tips: [{ label: "counting the letters", change: { letters: true } }] };
	}
	if (e.invalid) return { title: "CHECK YOUR INPUT.", message: e.message };
	switch (e.status) {
		case 404:
			return { title: "NO PROOF FOUND FOR THESE DIGITS.", tips: tips.length ? tips : ["different digits", "another target"] };
		case 503:
			return { title: "SEARCH TIMED OUT.", tips: ["fewer digits", ...tips] };
		case 400:
			return { title: "REQUEST REJECTED.", message: e.message };
	}
	return { title: "REQUEST FAILED.", message: e.message || String(e) };
}

function invalidInput(message, extra) {
	return Object.assign(new Error(message), { invalid: true }, extra);
}

function relax(change) {
	if (state.busy) return;
	const base = state.mode.on ? state.mode : DEFAULT_MODE;
	state.mode = { ...base, ...change, on: true };
	applyModeControls(state.mode);
	saveMode(state.mode);
	submit();
}

function readModeControls() {
	return {
		ops: [...document.querySelectorAll("#mode-panel input[data-op]:checked")].map(i => i.dataset.op).join(""),
		parens: $("#opt-parens").checked,
		rearrange: $("#opt-rearrange").checked,
		letters: $("#opt-letters").checked,
	};
}

function applyModeControls(m) {
	$("#mode-toggle").textContent = m.on ? "« Basic mode" : "Advanced mode »";
	$("#mode-toggle").setAttribute("aria-expanded", String(m.on));
	for (const i of document.querySelectorAll("#mode-panel input[data-op]")) i.checked = m.ops.includes(i.dataset.op);
	$("#opt-parens").checked = m.parens;
	$("#opt-rearrange").checked = m.rearrange;
	$("#opt-letters").checked = m.letters;
	$("#mode-panel").hidden = !m.on;
}

function buildShareUrl(r) {
	const url = new URL(location.pathname, location.origin);
	url.searchParams.set("target", r.target);
	url.searchParams.set("digits", r.input);
	for (const [k, v] of modeQuery(r.mode)) url.searchParams.set(k, v);
	return url.toString();
}

async function copyToClipboard(text) {
	if (navigator.clipboard?.writeText) {
		await navigator.clipboard.writeText(text);
		return;
	}
	const ta = document.createElement("textarea");
	ta.value = text;
	ta.style.position = "fixed";
	ta.style.opacity = "0";
	document.body.appendChild(ta);
	ta.select();
	document.execCommand("copy");
	document.body.removeChild(ta);
}

function flashButtonLabel(btn, label, revertTo, duration = 1500) {
	if (btn._flashTimeout) clearTimeout(btn._flashTimeout);
	btn.textContent = label;
	btn._flashTimeout = setTimeout(() => { btn.textContent = revertTo; }, duration);
}

async function copyEquation(r, btn) {
	try {
		await copyToClipboard(`${r.expression} = ${r.value}`);
		flashButtonLabel(btn, "COPIED!", "COPY");
	} catch (_) {
		flashButtonLabel(btn, "COPY FAILED", "COPY");
	}
}

async function shareResult(r, btn) {
	const url = buildShareUrl(r);
	if (navigator.share) {
		try {
			await navigator.share({ title: "Numerology Proof", text: `${r.expression} = ${r.value}`, url });
			return;
		} catch (e) {
			if (e && e.name === "AbortError") return;
		}
	}
	try {
		await copyToClipboard(url);
		flashButtonLabel(btn, "LINK COPIED!", "SHARE");
	} catch (_) {
		flashButtonLabel(btn, "COPY FAILED", "SHARE");
	}
}

async function callNumerology({ baseUrl, target, input, query }) {
	const extra = query.toString();
	const url = `${baseUrl.replace(/\/+$/, "")}/${encodeURIComponent(target)}/${encodeURIComponent(input)}?format=json${extra ? `&${extra}` : ""}`;
	let res;
	try {
		res = await fetch(url, { method: "GET", headers: { Accept: "application/json" } });
	} catch (e) {
		throw new Error(`NETWORK BLACKOUT: ${e.message}`);
	}
	if (!res.ok) {
		let detail = "";
		try { detail = (await res.text()).trim(); } catch (_) { }
		throw Object.assign(new Error(detail || `UNEXPECTED STATUS ${res.status}.`), { status: res.status });
	}
	return await res.json();
}

function tokenizeExpression(expr) {
	if (typeof expr !== "string") return [];
	const out = [];
	const s = expr
		.replace(/×/g, "*")
		.replace(/·/g, "*")
		.replace(/÷/g, "/")
		.replace(/−/g, "-");
	let i = 0;
	while (i < s.length) {
		const c = s[i];
		if (/\s/.test(c)) { i++; continue; }
		if (/[0-9]/.test(c)) {
			let j = i;
			while (j < s.length && /[0-9]/.test(s[j])) j++;
			const raw = s.slice(i, j);
			out.push({ type: "num", value: raw, raw, digits: raw.split("") });
			i = j;
			continue;
		}
		if ("+-*/()".includes(c)) {
			out.push({ type: "op", value: c, raw: c });
			i++;
			continue;
		}
		out.push({ type: "op", value: c, raw: c });
		i++;
	}
	return out;
}

function buildResultColoring(tokens, input) {
	const inputDigits = (input || "").split("").filter(c => /[0-9]/.test(c));
	const used = new Array(inputDigits.length).fill(false);
	let allMatched = true;

	const tagged = tokens.map(t => {
		if (t.type !== "num") return { ...t };
		const digitColors = t.digits.map(d => {
			for (let i = 0; i < inputDigits.length; i++) {
				if (!used[i] && inputDigits[i] === d) {
					used[i] = true;
					return i;
				}
			}
			allMatched = false;
			return null;
		});
		return { ...t, digitColors };
	});

	const aligned = allMatched && used.every(Boolean);
	const perChar = inputDigits.map((_, i) => i);
	return { tokens: tagged, perChar, aligned };
}

const state = {
	history: loadHistory(),
	mode: { ...DEFAULT_MODE },
	result: null,
	error: null,
	busy: false,
	apiBase: DEFAULT_API_BASE,
};

const $ = (sel) => document.querySelector(sel);
function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
function el(tag, attrs, ...children) {
	const n = document.createElement(tag);
	if (attrs) {
		for (const k in attrs) {
			const v = attrs[k];
			if (v == null || v === false) continue;
			if (k === "class") n.className = v;
			else if (k === "style" && typeof v === "object") Object.assign(n.style, v);
			else if (k.startsWith("on") && typeof v === "function") n.addEventListener(k.slice(2), v);
			else if (k in n) n[k] = v;
			else n.setAttribute(k, v);
		}
	}
	for (const c of children) {
		if (c == null || c === false) continue;
		n.appendChild(typeof c === "string" || typeof c === "number" ? document.createTextNode(String(c)) : c);
	}
	return n;
}

function renderError() {
	const slot = $("#error-slot");
	clear(slot);
	if (!state.error) return;
	const { title, message, tips } = state.error;
	const card = el("div", { class: "card error", role: "alert" },
		el("p", { class: "err-title" }, title),
		message ? el("div", { class: "err-msg" }, message) : null,
		tips?.length ? tipLine(tips) : null,
	);
	slot.appendChild(card);
}

function tipLine(tips) {
	const line = el("div", { class: "err-msg" }, "Try ");
	tips.forEach((t, i) => {
		if (i > 0) line.append(i === tips.length - 1 ? " or " : ", ");
		line.append(typeof t === "string" ? t : el("button", { type: "button", class: "linkish", onclick: () => relax(t.change) }, t.label));
	});
	line.append(".");
	return line;
}

function renderResult() {
	const slot = $("#result-slot");
	clear(slot);
	if (!state.result) return;
	const r = state.result;
	const { input, digits, value, tokens, perCharGroup, aligned } = r;

	const inputLine = el("div", { class: "res-line input-line", "aria-label": "input digits, colored" },
		el("span", { class: "lbl" }, "INPUT »"),
	);
	const chars = (input || "").split("");
	for (let i = 0; i < chars.length; i++) {
		const g = perCharGroup ? perCharGroup[i] : i;
		const { fg, bg } = groupColor(g ?? 0);
		const sub = /[A-Za-z]/.test(chars[i]) && digits ? el("sub", null, digits[i]) : null;
		inputLine.appendChild(el("span", { class: "tok", style: { color: fg, background: bg } }, chars[i], sub));
	}

	const exprLine = el("div", { class: "res-line", "aria-label": "expression" },
		el("span", { class: "lbl" }, "PROOF »"),
	);
	for (const t of tokens) {
		if (t.type === "num") {
			for (let i = 0; i < t.digits.length; i++) {
				const idx = t.digitColors ? t.digitColors[i] : null;
				if (idx == null) {
					exprLine.appendChild(el("span", { class: "tok", style: { color: "#000", background: "#eee" } }, t.digits[i]));
				} else {
					const { fg, bg } = groupColor(idx);
					exprLine.appendChild(el("span", { class: "tok", style: { color: fg, background: bg } }, t.digits[i]));
				}
			}
		} else {
			const op = t.value === "*" ? "×" : t.value === "/" ? "÷" : t.value === "-" ? "−" : t.value;
			exprLine.appendChild(el("span", { class: "op" }, op));
		}
	}

	const eqLine = el("div", { class: "res-line" },
		el("span", { class: "equals blink" }, "="),
		el("span", { class: "final blink" }, String(value)),
	);

	const card = el("div", { class: "card evidence", role: "region", "aria-label": "proof result" },
		el("div", { class: "result-headline" }, "◢◤ proof complete ◥◣"),
		inputLine,
		exprLine,
		eqLine,
	);

	const constraints = describeConstraints(r.mode);
	if (constraints) card.appendChild(el("div", { class: "constraints-line" }, constraints));

	if (!aligned) {
		card.appendChild(el("div", { class: "align-warn" }, "(digit alignment imperfect — coloring by position.)"));
	}

	const actionsRow = el("div", { class: "result-actions" },
		el("button", { type: "button", class: "btn-action", onclick: (e) => copyEquation(r, e.currentTarget) }, "COPY"),
		el("button", { type: "button", class: "btn-action", onclick: (e) => shareResult(r, e.currentTarget) }, "SHARE"),
	);
	card.appendChild(actionsRow);

	slot.appendChild(card);
}

function renderBook() {
	const histSlot = $("#history-slot");
	clear(histSlot);
	$("#burn-evidence").style.display = state.history.length > 0 ? "" : "none";

	if (state.history.length === 0) {
		histSlot.appendChild(el("div", { class: "empty-page" },
			el("span", { class: "quill", "aria-hidden": "true" }, "🪶"),
			"no proofs yet.",
		));
		return;
	}

	state.history.forEach((e, i) => {
		histSlot.appendChild(el("div", { class: "ev-row" },
			el("span", { class: "ev-num" }, `#${state.history.length - i}`),
			el("span", { class: "ev-expr" },
				el("span", { class: "ev-input" }, e.input),
				el("span", { class: "arrow" }, "→"),
				el("span", null, e.expression),
				el("span", { class: "arrow" }, "="),
				el("b", null, String(e.target)),
			),
			el("span", { class: "ev-meta" }, e.when),
		));
	});
}

async function submit() {
	const rawInput = $("#digits").value;
	const mode = { ...state.mode };
	const input = cleanInput(rawInput, mode.on && mode.letters);
	const targetRaw = $("#target").value;
	state.error = null;
	state.busy = true;
	$("#btn-reveal").disabled = true;
	$("#btn-reveal").textContent = "COMPUTING…";
	renderError();
	try {
		const trgNum = parseInt(targetRaw, 10);
		if (Number.isNaN(trgNum)) throw invalidInput("TARGET MUST BE AN INTEGER.");
		if (!input || input.length === 0) throw invalidInput("DIGITS FIELD IS EMPTY.", { noDigits: true });
		if (mode.on && !mode.ops) throw invalidInput("PICK AT LEAST ONE OPERATOR.");
		const data = await callNumerology({ baseUrl: state.apiBase, target: trgNum, input, query: modeQuery(mode) });
		const tokens = tokenizeExpression(data.expression || "");
		const digits = data.digits || data.input || input;
		const colored = buildResultColoring(tokens, digits);
		const r = {
			input: data.input || input,
			digits,
			mode,
			target: data.target ?? trgNum,
			expression: data.expression,
			value: data.result,
			tokens: colored.tokens,
			perCharGroup: colored.perChar,
			aligned: colored.aligned,
			when: nowStamp(),
			id: `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
		};
		state.result = r;
		const entry = {
			id: r.id, input: r.input, target: r.target,
			expression: r.expression, value: r.value, when: r.when,
		};
		const dupKey = (e) => `${e.input}|${e.target}|${e.expression}`;
		const key = dupKey(entry);
		state.history = [entry, ...state.history.filter((e) => dupKey(e) !== key)].slice(0, HISTORY_CAP);
		saveHistory(state.history);

		renderResult();
		renderBook();
	} catch (e) {
		state.error = explainFailure(e, mode, rawInput);
		state.result = null;
		renderError();
		renderResult();
	} finally {
		state.busy = false;
		$("#btn-reveal").disabled = false;
		$("#btn-reveal").textContent = "CRUNCH";
	}
}

function clearHistory() {
	if (confirm("Clear all history? This cannot be undone.")) {
		state.history = [];
		saveHistory(state.history);
		renderBook();
	}
}

function renderVisitorCounter() {
	const node = $("#visitor-counter");
	if (!node) return;
	const multiplier = 100 + Math.floor(Math.random() * 49900);
	const count = 23 * multiplier;
	const digits = String(count).padStart(8, "0").split("");
	clear(node);
	for (const d of digits) {
		node.appendChild(el("span", { class: "digit7" }, d));
	}
}

function rand(min, max) { return min + Math.random() * (max - min); }

const DOLPHIN_ROWS = [
	"............kkkk",
	".............kaakk",
	"..............kabckkkkkkk",
	".............kkacccwaaaakk",
	"...........kkawwwwwaaaaaaakk",
	".........kkawwaaaaaaaabbbbbak",
	"........kawaaaaaabbbbbbbebbak",
	".......kaaaaabbbbbbbbbbbbbbbackkk",
	"......kaabbbbbbcccbbccwwccccaaaaak",
	".....kabbcccccbbcccwwwwwwwwwwwwwk",
	"....kabcccwwkcbbckwwwwwwkkkkkkkk",
	"....kbcwwkk.kcbckkkkkkkk",
	"...kbcwkk..kcbck",
	"...kbwk...kccck",
	"..kcbk....kkkk",
	"..kbck",
	".kbbakk",
	"kabkbbakk",
	"kbk.kkbbak",
	"kk....kkkk"
];
const DOLPHIN_EYE_ROW = DOLPHIN_ROWS.findIndex(row => row.includes("e"));
const DOLPHIN_EYE_COL = DOLPHIN_ROWS[DOLPHIN_EYE_ROW].indexOf("e");
const DOLPHIN_PALETTE = { k: "#030944", e: "#030944", c: "#3155ac", b: "#4c91dc", a: "#91deff", w: "#e0ffff" };
const BLAST_COLORS = ["#ffffff", "#fff6a8", "#ffe000", "#ff9a00", "#ff4a00", "#c80000", "#600000"];
const BLAST_RADIUS = 16;
const BLAST_SIZE = 128;
const BLAST_FRAMES = 18;
const liveDolphins = new Set();

function dolphinSprite(scale) {
	const canvas = document.createElement("canvas");
	canvas.width = Math.max(...DOLPHIN_ROWS.map(row => row.length)) * scale;
	canvas.height = DOLPHIN_ROWS.length * scale;
	const ctx = canvas.getContext("2d");
	DOLPHIN_ROWS.forEach((row, y) => [...row].forEach((pixel, x) => {
		if (pixel === ".") return;
		ctx.fillStyle = DOLPHIN_PALETTE[pixel];
		ctx.fillRect(x * scale, y * scale, scale, scale);
	}));
	return canvas;
}

function dolphinMatrix(node) {
	const cx = node.offsetWidth / 2;
	const cy = node.offsetHeight / 2;
	return new DOMMatrix().translate(cx, cy).multiply(new DOMMatrix(getComputedStyle(node).transform)).translate(-cx, -cy);
}

function clipToBox(a, b, width, height) {
	let enter = 0;
	let exit = 1;
	const dx = b.x - a.x;
	const dy = b.y - a.y;
	for (const [p, q] of [[-dx, a.x], [dx, width - a.x], [-dy, a.y], [dy, height - a.y]]) {
		if (p === 0) {
			if (q < 0) return null;
			continue;
		}
		const t = q / p;
		if (p < 0) enter = Math.max(enter, t);
		else exit = Math.min(exit, t);
		if (enter > exit) return null;
	}
	return [enter, exit];
}

function beamHits(target, from, to) {
	const { node, scale } = target;
	const inverse = dolphinMatrix(node).inverse();
	const a = inverse.transformPoint(from);
	const b = inverse.transformPoint(to);
	const span = clipToBox(a, b, node.offsetWidth, node.offsetHeight);
	if (!span) return false;
	const step = scale / 2 / Math.hypot(b.x - a.x, b.y - a.y);
	for (let t = span[0]; t <= span[1]; t += step) {
		const row = DOLPHIN_ROWS[Math.floor((a.y + (b.y - a.y) * t) / scale)];
		const pixel = row?.[Math.floor((a.x + (b.x - a.x) * t) / scale)];
		if (pixel && pixel !== ".") return true;
	}
	return false;
}

function drawBlast(ctx, frame, debris) {
	const heat = frame / BLAST_FRAMES;
	const radius = BLAST_RADIUS * Math.min(1, (frame + 2) / 4);
	const mid = BLAST_SIZE / 2;
	ctx.clearRect(0, 0, BLAST_SIZE, BLAST_SIZE);
	for (let y = -BLAST_RADIUS; y < BLAST_RADIUS; y += 2) {
		for (let x = -BLAST_RADIUS; x < BLAST_RADIUS; x += 2) {
			const reach = Math.hypot(x + 1, y + 1) / radius;
			if (reach > rand(.7, 1) || reach < heat * 1.4 - .3 || Math.random() < heat * .7) continue;
			const color = BLAST_COLORS[Math.floor(reach * 2.5 + heat * 5 + Math.random())];
			if (!color) continue;
			ctx.fillStyle = color;
			ctx.fillRect(mid + x, mid + y, 2, 2);
		}
	}
	for (const bit of debris) {
		if (frame > bit.life) continue;
		bit.x += bit.vx;
		bit.y += bit.vy;
		bit.vx *= .9;
		bit.vy *= .9;
		ctx.fillStyle = frame < 3 ? BLAST_COLORS[frame + 1] : bit.color;
		ctx.fillRect(Math.round(bit.x), Math.round(bit.y), 1, 1);
	}
}

function explode(target) {
	const { node, scale } = target;
	const host = node.parentNode;
	const matrix = dolphinMatrix(node);
	const center = matrix.transformPoint({ x: node.offsetWidth / 2, y: node.offsetHeight / 2 });
	const debris = [];
	DOLPHIN_ROWS.forEach((row, y) => [...row].forEach((pixel, x) => {
		if (pixel === ".") return;
		const at = matrix.transformPoint({ x: (x + .5) * scale, y: (y + .5) * scale });
		const dx = (at.x - center.x) / scale;
		const dy = (at.y - center.y) / scale;
		const speed = rand(1, 4) / (Math.hypot(dx, dy) || 1);
		debris.push({
			x: BLAST_SIZE / 2 + dx, y: BLAST_SIZE / 2 + dy,
			vx: dx * speed + rand(-.5, .5), vy: dy * speed + rand(-.5, .5),
			color: DOLPHIN_PALETTE[pixel], life: rand(6, BLAST_FRAMES)
		});
	}));
	liveDolphins.delete(target);
	target.animation.cancel();
	node.remove();
	const side = BLAST_SIZE * scale;
	const canvas = el("canvas", { class: "explosion", width: BLAST_SIZE, height: BLAST_SIZE, style: {
		left: `${center.x - side / 2}px`, top: `${center.y - side / 2}px`, width: `${side}px`, height: `${side}px`
	} });
	host.appendChild(canvas);
	const ctx = canvas.getContext("2d");
	let frame = 0;
	const tick = () => {
		if (frame === BLAST_FRAMES) {
			clearInterval(timer);
			canvas.remove();
			return;
		}
		drawBlast(ctx, frame++, debris);
	};
	const timer = setInterval(tick, 70);
	tick();
}

function fireLaser(shooter) {
	const { node, scale } = shooter;
	const x = (DOLPHIN_EYE_COL + .5) * scale;
	const y = (DOLPHIN_EYE_ROW + .5) * scale;
	const flareSize = 8 * scale;
	const beam = el("span", { class: "laser", style: { left: `${x}px`, top: `${y - scale}px`, height: `${2 * scale}px` } });
	const flare = el("span", { class: "laser-flare", style: {
		left: `${x - flareSize / 2}px`, top: `${y - flareSize / 2}px`, width: `${flareSize}px`, height: `${flareSize}px`
	} });
	node.append(beam, flare);
	const timing = { duration: 700, easing: "ease-out" };
	beam.animate([
		{ transform: "scale(0, 1)" },
		{ transform: "scale(1, 1)", offset: .15 },
		{ transform: "scale(1, 0)" }
	], timing).onfinish = () => beam.remove();
	flare.animate([
		{ transform: "scale(0)" },
		{ transform: "scale(1)", offset: .15 },
		{ transform: "scale(0)" }
	], timing).onfinish = () => flare.remove();
	const sweep = () => {
		if (!beam.isConnected) return;
		const { a: reach, d: thickness } = new DOMMatrix(getComputedStyle(beam).transform);
		if (thickness > .3) {
			const matrix = dolphinMatrix(node);
			const from = matrix.transformPoint({ x, y });
			const to = matrix.transformPoint({ x: x + beam.offsetWidth * reach, y });
			for (const target of liveDolphins) {
				if (target !== shooter && beamHits(target, from, to)) explode(target);
			}
		}
		requestAnimationFrame(sweep);
	};
	requestAnimationFrame(sweep);
}

function spawnOneDolphin(host, first) {
	const width = host.clientWidth;
	const height = host.clientHeight;
	const scale = width >= 600 && (first || Math.random() < .7) ? 2 : 1;
	const sprite = dolphinSprite(scale);
	const node = el("div", { class: "dolphin" }, sprite);
	const dolphin = { node, scale };
	node.addEventListener("pointerdown", () => fireLaser(dolphin));
	const direction = Math.random() < .5 ? 1 : -1;
	const start = height * (first ? .22 : Math.random());
	const end = first ? start : height * Math.random();
	const peak = first ? 8 : height * Math.random();
	const bend = (start + end) / 2 - peak;
	const distance = width + sprite.width;
	const frames = Array.from({ length: 33 }, (_, i) => {
		const t = i / 32;
		const x = (direction === 1 ? t : 1 - t) * distance - sprite.width;
		const y = start + (end - start) * t - 4 * t * (1 - t) * bend;
		const slope = (end - start + 4 * (2 * t - 1) * bend) / distance;
		const tilt = Math.atan(slope) * .55;
		return { transform: `translate3d(${x}px, ${y}px, 0) scaleX(${direction}) rotate(${tilt}rad)` };
	});
	host.appendChild(node);
	liveDolphins.add(dolphin);
	const duration = Math.max(6000, Math.hypot(distance, end - start, 2 * bend) * 7);
	dolphin.animation = node.animate(frames, { duration, easing: "linear" });
	dolphin.animation.onfinish = () => {
		node.remove();
		liveDolphins.delete(dolphin);
	};
}

const DOLPHIN_CAP = 23;
let dolphinsPerSpawn = 0;

function spawnDolphin() {
	const host = document.getElementById("dolphins");
	if (!host) return;
	dolphinsPerSpawn = Math.min(dolphinsPerSpawn + 1, DOLPHIN_CAP);
	const first = dolphinsPerSpawn === 1;
	for (let i = 0; i < dolphinsPerSpawn; i++) {
		setTimeout(() => spawnOneDolphin(host, first), i * rand(80, 260));
	}
}

function scheduleDolphin() {
	const delay = rand(90, 28000);
	setTimeout(() => {
		if (!document.hidden) spawnDolphin();
		scheduleDolphin();
	}, delay);
}

document.addEventListener("DOMContentLoaded", () => {
	const params = new URLSearchParams(location.search);
	const hasShareParams = params.has("target") || params.has("digits");

	$("#digits").value = params.has("digits") ? params.get("digits") : defaultDateString();
	if (params.has("target")) $("#target").value = params.get("target");

	state.mode = modeFromParams(params, loadMode());
	applyModeControls(state.mode);
	$("#mode-toggle").addEventListener("click", () => {
		state.mode = { ...readModeControls(), on: !state.mode.on };
		applyModeControls(state.mode);
		saveMode(state.mode);
	});
	$("#mode-panel").addEventListener("change", () => {
		state.mode = { ...readModeControls(), on: state.mode.on };
		saveMode(state.mode);
	});

	renderBook();
	renderVisitorCounter();

	let dolphinsStarted = false;
	const startDolphinsOnce = () => {
		if (dolphinsStarted) return;
		if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
		dolphinsStarted = true;
		spawnDolphin();
		scheduleDolphin();
		scheduleDolphin();
	};

	$("#proof-form").addEventListener("submit", (e) => {
		e.preventDefault();
		startDolphinsOnce();
		submit();
	});
	$("#target").addEventListener("input", (e) => {
		e.target.value = e.target.value.replace(/[^0-9-]/g, "");
	});
	$("#burn-evidence").addEventListener("click", (e) => { e.preventDefault(); clearHistory(); });

	if (hasShareParams) {
		startDolphinsOnce();
		submit();
	}
});
