import {EditorView, keymap, lineNumbers, gutter, GutterMarker, highlightActiveLine, highlightActiveLineGutter, drawSelection, Decoration, highlightSpecialChars} from '@codemirror/view'
import {EditorState, Compartment, StateEffect, StateField, RangeSet} from '@codemirror/state'
import {defaultKeymap, history, historyKeymap, indentWithTab, toggleComment, lineComment, lineUncomment, undo, redo, selectAll, selectLine, deleteLine, deleteToLineEnd, moveLineUp, moveLineDown, copyLineDown, indentMore, indentLess} from '@codemirror/commands'
import {syntaxHighlighting, HighlightStyle, bracketMatching, foldGutter, foldKeymap, foldAll, unfoldAll, foldCode, unfoldCode, indentUnit} from '@codemirror/language'
import {search, searchKeymap, openSearchPanel, highlightSelectionMatches, gotoLine, findNext, findPrevious, selectNextOccurrence, selectSelectionMatches} from '@codemirror/search'
import {autocompletion, completionKeymap, closeBrackets, closeBracketsKeymap, snippet, startCompletion, acceptCompletion} from '@codemirror/autocomplete'
import {latex, folding, complete, envs, more, symbols, openEnv, tag, names, setWords, answers} from './tex.js'
import {latexMenu, mathMenu, wizards, bib, panels} from './menus.js'
import {ic, svg} from './icons.js'
import {Pdf} from './pdf.js'
import {h, tb, grip, client, listen, onPage, bars, ctxMenu, pdfMenu} from './pdfbar.js'

const $ = s => document.querySelector(s), token = location.hash.slice(1), B = document.body
const api = client(token)
const base = p => p.split(/[\\/]/).pop(), dirOf = p => p.replace(/[\\/][^\\/]*$/, ''), norm = p => p.replace(/\//g, '\\').toLowerCase(), eq = (a, b) => !!a && !!b && norm(a) === norm(b)
const say = (t, err) => { $('#stMsg').textContent = t; $('#stMsg').style.color = err ? '#ff8f86' : '' }
const tryDo = f => async (...a) => { try { return await f(...a) } catch (e) { say(e.message, true) } }

let cfg = {v: 2, recent: [], open: [], main: '', fixed: false, fs: 13, vars: {}, engine: '', wrap: true, nums: false, follow: false, tach: false}, docs = [], cur = null, main = '', result = null, busy = false, bg = 0, bid = 0, seq = 0, engineOK = true
const saveCfg = () => { clearTimeout(saveCfg.t); saveCfg.t = setTimeout(() => api('config', {...cfg, open: docs.filter(d => d.path).map(d => ({path: d.path, pos: (d === cur ? view.state : d.state).selection.main.head})), cur: cur?.path, main: cfg.fixed ? main : ''}).catch(() => {}), 400) }

// ---------- trình soạn thảo ----------
const setErr = StateEffect.define(), errField = StateField.define({create: () => Decoration.none, update(v, tr) { v = v.map(tr.changes); for (const e of tr.effects) if (e.is(setErr)) v = Decoration.set(e.value.filter(n => n >= 1 && n <= tr.state.doc.lines).sort((a, b) => a - b).map(n => Decoration.line({class: 'cm-errline'}).range(tr.state.doc.line(n).from))); return v }, provide: f => EditorView.decorations.from(f)})
const hl = HighlightStyle.define(names.map(n => ({tag: tag[n], class: 'x-' + n})))
const setBm = StateEffect.define(), bmMark = new class extends GutterMarker { toDOM() { return h('span', {innerHTML: svg('bookmark', 11)}) } }
const bmField = StateField.define({create: () => RangeSet.empty, update(v, tr) { v = v.map(tr.changes); for (const e of tr.effects) if (e.is(setBm)) { const at = e.value; let has = false; v.between(at, at, () => { has = true }); v = v.update(has ? {filter: f => f !== at} : {add: [bmMark.range(at)]}) } return v }})
const numC = new Compartment, nums = () => cfg.nums ? lineNumbers() : []
const wrapC = new Compartment
// Giữ Ctrl và rê chuột vào \input{...}: tên file đổi màu, gạch dưới, bấm vào thì mở
const setLink = StateEffect.define(), linkField = StateField.define({create: () => Decoration.none, update(v, tr) { v = tr.docChanged ? Decoration.none : v; for (const e of tr.effects) if (e.is(setLink)) v = e.value ? Decoration.set([Decoration.mark({class: 'cm-filelink', attributes: {title: 'Ctrl+bấm để mở ' + e.value.name}}).range(e.value.from, e.value.to)]) : Decoration.none; return v }, provide: f => EditorView.decorations.from(f)})
let mouse = null, linkAt = null
const linkUnder = (v, x, y) => { const p = v.posAtCoords({x, y}); if (p == null) return null; const f = inputRange(p); if (!f) return null; const a = v.coordsAtPos(p, 1), b = v.coordsAtPos(p, -1), near = c => c && Math.abs(c.left - x) < 14 && y >= c.top - 2 && y <= c.bottom + 2; return near(a) || near(b) ? f : null }
const hover = on => { const l = on && mouse && cur ? linkUnder(view, mouse.x, mouse.y) : null, k = l ? l.from + '-' + l.to : null; if (k === linkAt) return; linkAt = k; view.dispatch({effects: setLink.of(l)}) }
const exts = () => [bmField, gutter({class: 'cm-bm', markers: v => v.state.field(bmField)}), numC.of(nums()), foldGutter({markerDOM: o => h('span', {innerHTML: svg(o ? 'foldo' : 'foldc', 9, o ? 5 : 9)})}), folding, highlightSpecialChars(), history(), drawSelection(), EditorState.allowMultipleSelections.of(true), indentUnit.of('\t'), EditorState.tabSize.of(cfg.tab || 4), 
  latex, syntaxHighlighting(hl), bracketMatching(), closeBrackets(), autocompletion({override: [complete], icons: false, activateOnTypingDelay: 60, maxRenderedOptions: 80}), highlightActiveLine(), highlightActiveLineGutter(), highlightSelectionMatches(), search({top: false}), errField, linkField, wrapC.of(cfg.wrap ? EditorView.lineWrapping : []),
  keymap.of([{key: 'Tab', run: acceptCompletion}, ...closeBracketsKeymap, ...completionKeymap, ...historyKeymap, ...foldKeymap, ...defaultKeymap, indentWithTab]),
  EditorView.updateListener.of(u => { if (u.selectionSet && !u.docChanged && cfg.follow && !busy) { clearTimeout(pos.f); pos.f = setTimeout(() => toPdf(true), 350) } if (u.docChanged) { bUndo.disabled = false } if (u.docChanged && cur) { if (!cur.dirty) { cur.dirty = true; tabs() } recover() } if (u.selectionSet || u.docChanged) pos() }),
  EditorView.domEventHandlers({mousemove: e => { mouse = {x: e.clientX, y: e.clientY}; hover(e.ctrlKey) }, mouseleave: () => { mouse = null; hover(false) }, mousedown: (e, v) => { if (e.ctrlKey && e.button === 0) { const p = v.posAtCoords({x: e.clientX, y: e.clientY}); if (p != null) { e.preventDefault(); v.dispatch({selection: {anchor: p}}); const f = linkUnder(v, e.clientX, e.clientY)?.name; hover(false); f ? openInput(f) : toPdf(); return true } } }})]
const view = new EditorView({parent: $('#ed')})
function closeEnv(v) { const p = v.state.selection.main.head, o = openEnv(v.state, p); if (!o) return false; v.dispatch(v.state.replaceSelection(`\\end{${o}}`)); return true }
const inputRange = p => { const l = view.state.doc.lineAt(p); for (const m of l.text.matchAll(/(\\(?:input|include)\s*\{\s*)([^}]*[^}\s])\s*\}/g)) { const a = l.from + m.index; if (p >= a && p <= a + m[0].length) return {from: a + m[1].length, to: a + m[1].length + m[2].length, name: m[2]} } return null }
const inputAt = p => inputRange(p)?.name
const openInput = tryDo(async f => { const b = dirOf(main || cur.path), p = b + (b.includes('\\') ? '\\' : '/') + f; try { await open(/\.\w+$/.test(p) ? p : p + '.tex') } catch { await open(p) } })
const pos = () => { const p = cur ? view.state.selection.main.head : 0, l = cur && view.state.doc.lineAt(p); $('#stLine').textContent = cur ? 'Line: ' + l.number : ''; $('#stCol').textContent = cur ? 'Column: ' + (p - l.from) : ''; $('#stIns').hidden = !cur; const e = $('#stEnc'); if (e) e.textContent = cur?.enc === 'latin1' ? 'ISO-8859-1' : 'UTF-8' }
const textOf = d => (d === cur ? view.state : d.state).doc.toString()
const recover = () => { clearTimeout(recover.t); recover.t = setTimeout(pushRecover, 1500) }
const pushRecover = () => api('recover', docs.filter(d => d.dirty).map(d => ({path: d.path, name: d.name, text: textOf(d), enc: d.enc, eol: d.eol, mtime: d.mtime}))).catch(() => {})

function show(d) {
  if (cur) { cur.state = view.state; cur.top = view.scrollDOM.scrollTop }
  linkAt = null; cur = d; $('#ed .welcome')?.remove(); view.dom.hidden = !d
  if (!d) { closeProject(); tabs(); welcome(); pos(); return }
  view.setState(d.state); view.dispatch({effects: [wrapC.reconfigure(cfg.wrap ? EditorView.lineWrapping : []), numC.reconfigure(nums())]}); requestAnimationFrame(() => { if (cur === d) view.scrollDOM.scrollTop = d.top || 0 })
  view.focus(); tabs(); pos(); markErr(); saveCfg(); pickMain()
}
const add = (f, dirty) => { const d = {id: ++seq, path: f.path, name: f.name || base(f.path), enc: f.enc || 'utf8', eol: f.eol || '\n', mtime: f.mtime || 0, dirty: !!dirty, state: EditorState.create({doc: f.text, extensions: exts()})}; docs.push(d); return d }
async function open(p, line) {
  let d = docs.find(d => eq(d.path, p))
  if (!d) { d = add(await api('read', {path: p})); cfg.recent = [d.path, ...cfg.recent.filter(x => !eq(x, d.path))].slice(0, 12) }
  if (d !== cur) show(d)
  if (line) { const n = Math.min(line, view.state.doc.lines), l = view.state.doc.line(n); view.dispatch({selection: {anchor: l.from + /^\s*/.exec(l.text)[0].length}, effects: EditorView.scrollIntoView(l.from, {y: 'center'})}); view.focus() }
}
const newDoc = () => show(add({path: '', name: 'untitled', eol: navigator.platform.startsWith('Win') ? '\r\n' : '\n', text: ''}))
const openDlg = tryDo(async () => { for (const p of (await api('dialog', {kind: 'open', dir: cur?.path ? dirOf(cur.path) : ''})).paths || []) await open(p) })
async function save(d = cur, as) {
  if (!d) return true
  let p = d.path
  if (!p || as) { const r = (await api('dialog', {kind: 'save', dir: d.path ? dirOf(d.path) : '', name: d.path ? base(d.path) : d.name + '.tex'})).paths; if (!r?.length) return false; p = r[0] }
  const text = textOf(d), q = {path: p, text, enc: d.enc, eol: d.eol, mtime: eq(p, d.path) ? d.mtime : 0}
  let r = await api('save', q)
  if (r.conflict) { const c = await ask('File đã bị sửa ở nơi khác', `${base(p)} đã thay đổi trên đĩa kể từ lúc mở. Ghi đè sẽ mất phần sửa ở nơi kia.`, [['Hủy'], ['Lấy bản trên đĩa', 'load'], ['Ghi đè', 'ow']]); if (c === 'load') { await reload(d); return true } if (c !== 'ow') return false; r = await api('save', {...q, force: true}) }
  d.path = p; d.name = base(p); d.mtime = r.mtime; d.dirty = textOf(d) !== text; tabs(); pushRecover(); saveCfg(); if (d === cur) pickMain(); say('Đã lưu ' + d.name); return true
}
const saveAll = async () => { for (const d of docs) if (d.dirty && d.path && !(await save(d))) return false; return true }
async function reload(d) { const f = await api('read', {path: d.path}), s = d === cur ? view.state : d.state; const at = Math.min(s.selection.main.head, f.text.length)
  if (d === cur) view.dispatch({changes: {from: 0, to: s.doc.length, insert: f.text}, selection: {anchor: at}}); else d.state = EditorState.create({doc: f.text, selection: {anchor: at}, extensions: exts()})
  d.mtime = f.mtime; d.enc = f.enc; d.eol = f.eol; d.dirty = false; tabs(); pushRecover() }
async function close(d = cur) {
  if (!d) return
  if (d.dirty && (d.path || textOf(d))) { const c = await ask('GeoTex', `${d.name} có thay đổi chưa lưu.`, [['Cancel'], ['Discard', 'no'], ['Save', 'yes']]); if (!c || c === 'yes' && !(await save(d))) return }
  const i = docs.indexOf(d); docs.splice(i, 1); if (d === cur) { cur = null; show(docs[Math.min(i, docs.length - 1)] || null) } else tabs(); pushRecover(); saveCfg()
}
function tabs() { $('#tabs').replaceChildren(...docs.map(d => { const t = h('div', {title: d.path || d.name, className: d === cur ? 'on' : ''}, h('span', {textContent: d.name + (d.dirty ? '*' : ''), className: d.dirty ? 'dirty' : ''}), h('button', {innerHTML: svg('x', 11), title: 'Close', onclick: e => { e.stopPropagation(); close(d) }})); t.onmousedown = e => { if (e.button === 1) { e.preventDefault(); close(d) } else if (!e.target.closest('button') && d !== cur) { e.preventDefault(); show(d) } }; return t }))
  window.datTieuDe?.((cur ? (cur.path || cur.name) + (cur.dirty ? '*' : '') + ' - ' : '') + 'GeoTex'); document.title = cur ? cur.name : 'GeoTex'; if (typeof bSave !== 'undefined') { bSave.disabled = !cur?.dirty } }
function welcome() {}
// ---------- file chính và cây cấu trúc ----------
// Đóng hết file thì cột bên trái, PDF và thông báo cũng trống, như lúc mới mở
const closeProject = () => { if (busy || bg) api('stop'); bid++; bg = 0; bgSay(''); say(''); main = ''; cfg.fixed = false; result = null; msgs(); $('#msg').replaceChildren(); $('#log').textContent = ''; pdf.clear(); onPage(() => pdf)(''); if (tach) toXem({t: 'clear'}); drawMain(); bar(); setPanel(panel); saveCfg() }
const pickMain = tryDo(async () => { const d = cur; if (!cfg.fixed && d?.path) { const m = (await api('findmain', {path: d.path})).main; if (d !== cur || cfg.fixed) return; if (m) setMain(m) } drawMain(); tree() })
function setMain(m) { if (!eq(m, main)) { main = m; if (!eq(result?.main, m)) { const p = m.replace(/\.[^.\\/]+$/, '.pdf'); result = {main: m, pdf: p, messages: [], segs: []}; showPdf(true); msgs() } } tabs(); drawMain(); getWords() }
const getWords = () => { clearTimeout(getWords.t); getWords.t = setTimeout(() => main && api('words', {path: main}).then(setWords).catch(() => {}), 300) }
const drawMain = () => { const e = $('#stRoot'); if (e) { e.textContent = cfg.fixed ? 'Root: ' + base(main) : 'Automatic'; e.title = main } }
const folded = new Set, opened = new Set; let panel = 'structure'
const row = (lv, icon, text, o = {}) => { const r = h('div', {className: 'row ' + (o.cls || ''), title: o.title || text}, h('span', {className: 'tw', innerHTML: o.tw || ''}), h('span', {className: 'ic', innerHTML: icon ? svg(icon, 17, 16) : ''}), h('span', {className: 't', textContent: text})); r.style.paddingLeft = lv + 'px'; if (o.on) r.onclick = o.on; if (o.fold) r.firstChild.onclick = e => { e.stopPropagation(); o.fold() }; return r }
const tree = tryDo(async () => { if (panel === 'structure' || panel === 'toc') { const m = main || cur?.path; if (!m) return $('#sidebox').replaceChildren(); let quick = tree.of !== m || !$('#sidebox').childElementCount, full = false; const load = api('project', {path: m}); load.catch(() => {}); const paint = t => { if (m !== (main || cur?.path) || panel !== 'structure' && panel !== 'toc') return; tree.of = m; const out = [], toc = panel === 'toc'
  const walk = (n, lv) => { const kids = n.kids || [], k = n.file + '|' + n.kind + '|' + n.title, root = lv === 0, shut = root || toc ? folded.has(k) : n.kind === 'file' ? !opened.has(k) : folded.has(k)
    if (!(toc && n.kind === 'file' && !root)) out.push(row(root ? 1 : 42 + (lv - 1) * 14, n.kind === 'sec' ? 'sec' + Math.min(4, n.level) : root ? 'root' : 'doc', n.title, {cls: (root ? 'root' : '') + (n.miss ? ' miss' : '') + (!root && n.kind === 'file' && eq(n.file, cur?.path) ? ' cur' : ''), title: n.file, tw: kids.length ? svg(shut ? 'right' : 'down', 9) : '', fold: kids.length ? () => { const s = root || toc || n.kind !== 'file' ? folded : opened; s.has(k) ? s.delete(k) : s.add(k); tree() } : null, on: () => tryDo(open)(n.file, n.kind === 'sec' || n.miss ? n.line : 0)}))
    if (!shut) { let b = 9; kids.forEach(c => { if (c.kind === 'sec') b = Math.min(b, c.level) }); kids.forEach(c => walk(c, (toc && n.kind === 'file' && !root ? lv : lv + 1) + (c.kind === 'sec' ? Math.min(3, c.level - b) : 0))) } }
  if (t) walk(t, 0); if (panel !== 'structure' && panel !== 'toc') return; const y = $('#sidebox').scrollTop; $('#sidebox').replaceChildren(...out); $('#sidebox').scrollTop = y }
  if (quick) api('project', {path: m, quick: true}).then(r => { if (!full) paint(r.tree) }).catch(() => {})
  const r = await load; full = true; paint(r.tree) } else if (panel === 'bookmarks') { const out = []; docs.forEach(d => { const st = d === cur ? view.state : d.state, f = st.field(bmField, false); f && f.between(0, st.doc.length, p => { const l = st.doc.lineAt(p); out.push(row(4, 'bookmark', `${d.name}: ${l.text.trim() || l.number}`, {on: () => { show(d); goLine(l.number) }})) }) }); $('#sidebox').replaceChildren(...(out.length ? out : [h('div', {className: 'note', textContent: 'No bookmarks. Ctrl+Shift+B'})])) } })
const goLine = n => { const l = view.state.doc.line(Math.min(n, view.state.doc.lines)); view.dispatch({selection: {anchor: l.from}, effects: EditorView.scrollIntoView(l.from, {y: 'center'})}); view.focus() }

// ---------- biên dịch ----------
const secs = ms => (ms / 1000).toFixed(1).replace('.', ',') + ' giây', bgSay = t => { $('#stBg').textContent = t }
const report = r => { msgs(); $('#log').textContent = r.log; const e = r.messages.filter(m => m.kind === 'error').length
  $('#msg').append(h('span', {className: r.ok && !e ? 'g' : 'e', textContent: r.stopped ? 'Process stopped by user' : r.ok && !e ? 'Process exited normally' : 'Process exited with error(s)'}), '\n'); return e }
const build = tryDo(async (mode, sel) => {
  if (busy) return
  if (!engineOK && !cfg.engine) return say('Thiếu thư mục tex cạnh chương trình, cần cài lại.', true)
  if (cur && !cur.path && !(await save())) return
  if (!(await saveAll())) return
  await pickMain()
  if (!main) return say('Chưa có file chính. Mở file có \\documentclass, hoặc dùng Options > Root Document.', true)
  const id = ++bid, whole = mode === 'full' || mode === 'fast', from = result
  let done = false; const free = () => { if (!done) { done = true; busy = false; clearInterval(tick); bar() } }; busy = true; bg = 0; bgSay(''); bar(); const t0 = Date.now(), tick = setInterval(async () => { const p = await api('poll', {files: {}}).catch(() => 0); if (!done && id === bid && p) say(`Đang dựng ${mode === 'quick' ? 'phần đang soạn' : base(main)}... ${p.pages ? 'trang ' + p.pages + ', ' : ''}${Math.round((Date.now() - t0) / 1000)} giây`) }, 500)
  say('Đang dựng...'); const eng = cfg.engine ? base(cfg.engine) : 'pdflatex.exe', put = (...x) => $('#msg').replaceChildren(...x), run = mode => api('compile', {main, file: cur?.path || main, mode, engine: cfg.engine, sel: sel || ''}); put(`Process started: ${eng} -synctex=1 -interaction=nonstopmode "${base(main).replace(/\.tex$/i, '')}".tex\n\n`)
  try {
    let r = await run(whole ? 'parts' : mode); if (r.skip && id === bid) r = await run('once'); free(); if (id !== bid) return; const old = result; if (mode !== 'preview') result = {...r, segs: r.segs || [], main}
    if (mode === 'preview') { await drawPreview(r); result = old; say(r.ok ? 'Xem thử xong, ' + secs(r.ms) + '.' : 'Đoạn này chưa chạy được: ' + (r.messages[0]?.hint || r.messages[0]?.text || ''), !r.ok); return }
    if (r.parts?.length) $('#msg').append(`Chỉ dựng lại: ${r.parts.join(', ')}\n`)
    const e = report(r)
    if (r.stopped) say('Đã dừng.'); else if (!r.ok) say('Không ra được PDF. Xem khung Thông báo.', true)
    else say(`${e ? 'Đã ra PDF nhưng còn ' + e + ' lỗi' : r.parts?.length ? `Đã cập nhật ${r.parts.length > 3 ? r.parts.length + ' file' : r.parts.join(', ')}` : 'Dựng xong'}, ${secs(r.ms)}${r.runs > 1 ? ', ' + r.runs + ' lượt' : ''}${r.quick ? ', chỉ phần đang soạn' : ''}.` + (r.imported.length ? ' Đã lấy thêm gói: ' + r.imported.join(', ') + '.' : ''), !!e)
    if (e) { B.classList.remove('noout'); outTab('logp') }
    if (r.segs?.length === 0 && !r.ok) result.pdf = from?.pdf || r.pdf
    if (r.ok || r.segs?.length) { B.classList.remove('nopdf'); await showPdf(); toPdf(true) }
    if (whole && r.again && !r.stopped) finish(id)
  } finally { free(); cur && (tree(), getWords()) }
})
// Bản đủ (số trang, mục lục, tham chiếu của cả bài) chạy nền; dựng tiếp thì lượt nền này tự dừng.
async function finish(id) {
  const m = main, t0 = Date.now(); bg = id; bar(); const all = pdf.pages.length, tick = setInterval(async () => { if (bg !== id) return clearInterval(tick); const p = await api('poll', {files: {}}).catch(() => 0); if (bg === id && !busy && p) bgSay(`Đang hoàn thiện cả bài ở nền: trang ${p.pages}${all ? '/' + all : ''}`) }, 700)
  try { const r = await api('compile', {main: m, file: m, mode: 'full', engine: cfg.engine, sel: '', bg: true}); if (bg !== id || !eq(m, main)) return; bg = 0; bgSay('')
    if (r.stopped) return say('Đã dừng lượt chạy nền. PDF lưu trên đĩa vẫn là bản trước.')
    result = {...r, segs: [], main: m}; $('#msg').append(`Bản đủ: ${r.runs} lượt, ${secs(Date.now() - t0)}\n`); const e = report(r); if (!busy) say(e ? `Bản đủ đã xong nhưng còn ${e} lỗi.` : `Bản đủ đã xong, ${secs(Date.now() - t0)}.`, !!e); if (r.ok) await showPdf()
  } catch (e) { if (bg === id) { bg = 0; bgSay(''); say(e.message, true) } } finally { clearInterval(tick); if (bg === id) bg = 0; bar() }
}
const stop = () => (busy || bg) && api('stop')
function msgs() { const m = result?.messages || [], o = {error: 0, warning: 1, box: 2}, name = {error: 'error', warning: 'warning', box: 'bad box'}
  $('#errs').hidden = !m.length; $('#errs').replaceChildren(h('table', {className: 'tb'}, h('tr', {}, ...['File', 'Type', 'Line', 'Message'].map(t => h('th', {textContent: t}))), ...[...m].sort((a, b) => o[a.kind] - o[b.kind]).slice(0, 400).map(x => { const r = h('tr', {className: x.kind}, h('td', {textContent: x.file ? base(x.file) : '', title: x.file}), h('td', {textContent: name[x.kind]}), h('td', {textContent: x.line ? 'line ' + x.line : ''}), h('td', {}, x.text + (x.detail ? '  ' + x.detail : ''), ...(x.hint ? [h('i', {textContent: x.hint})] : []))); r.onclick = () => x.file && !getSelection().toString() && tryDo(open)(x.file, x.line); return r }))); markErr() }
const markErr = () => cur && view.dispatch({effects: setErr.of([...new Set((result?.messages || []).filter(m => m.kind === 'error' && m.line && eq(m.file, cur.path)).map(m => m.line))])})
const jump = (kind, dir) => () => { const e = (result?.messages || []).filter(m => m.kind === kind && m.file && m.line); if (!e.length) return say(kind === 'error' ? 'Không có lỗi nào.' : 'Không có mục nào.'); const k = 'at' + kind; jump[k] = ((jump[k] ?? (dir > 0 ? -1 : 0)) + dir + e.length) % e.length; const m = e[jump[k]]; tryDo(open)(m.file, m.line); say(m.hint || m.text, kind === 'error') }

// ---------- PDF ----------
let tach = false, xpage = 1
const toXem = msg => api('bus-send', {who: 'xem', msg}), goSource = tryDo(async q => { const r = await api('inverse', {pdf: q.src, main: result.main, page: q.page, x: q.x, y: q.y}); await open(r.file, r.line) })
const pdf = new Pdf($('#pdf'), {page: onPage(() => pdf), click: goSource, menu: (x, y, q) => ctxMenu(x, y, pdfMenu(pdf, q && (() => goSource(q)), [['Build & View', 'F5', () => build('full')], ['Windowed Viewer', '', () => detach()], ['External Viewer', '', () => result?.pdf && api('shell', {path: result.pdf})]]))})
const showPdf = async quiet => { const {pdf: p, segs = [], main: m} = result; if (tach) return toXem({t: 'load', pdf: p, segs, main: m, quiet, go: xpage}); try { await pdf.open(token, p, segs) } catch (e) { if (quiet) pdf.clear(); else say('Không mở được PDF: ' + e.message, true) } }
const toPdf = tryDo(async quiet => { if (!cur?.path || !result?.pdf || !tach && !pdf.pages.length) return; const at = view.state.selection.main.head, line = view.state.doc.lineAt(at).number; if (quiet && (at === 0 || eq(cur.path, result.main))) return
  const segs = result.segs || []; let err
  for (const src of [...new Set(segs.map(s => s.pdf)), result.pdf]) { let r; try { r = await api('forward', {pdf: src, main: result.main, file: cur.path, line}) } catch (e) { err = e; continue }
    const inSeg = segs.some(s => s.pdf === src && s.from <= r.page && r.page < s.from + s.n); if (src !== result.pdf && !inSeg || src === result.pdf && segs.some(s => s.a <= r.page && r.page <= s.b)) continue
    const m = {src, page: r.page, x: r.x, y: r.y, w: r.w, h: r.h}; return tach ? toXem({t: 'mark', at: m}) : pdf.mark(m) }
  if (!quiet) throw err || Error('Phần này không có trong bản PDF đang xem.') })
const setTach = on => { tach = on; cfg.tach = on; B.classList.toggle('tach', on); saveCfg(); if (!on && result?.pdf) showPdf(true).then(() => { pdf.layout(); pdf.go(xpage) }) }
const detach = tryDo(async () => { if (tach) return; xpage = pdf.pages.length ? pdf.current() : 1; const {win} = await api('viewer'); if (!win) window.open('xem.html#' + token, 'geotex-xem', 'width=900,height=960'); B.classList.remove('pdfbig'); setTach(true) })
const attach = () => tach && toXem({t: 'close'})
listen(api, 'chinh', async m => { if (m.t === 'ready') { if (tach && result?.pdf) { await showPdf(true); toPdf(true) } } else if (m.t === 'page') xpage = m.n; else if (m.t === 'closed') { if (tach) setTach(false) } else if (m.t === 'goto') { await tryDo(open)(m.file, m.line); api('focus') } else if (m.t === 'key') keys[m.k]?.() })

// ---------- hộp thoại, menu, thanh công cụ ----------
const ask = (title, text, btns) => new Promise(res => { const done = v => { $('#modal').hidden = true; removeEventListener('keydown', k, true); res(v); view.focus() }, k = e => { if (e.key === 'Escape') { e.preventDefault(); done() } }
  const b = btns.map(([t, v], i) => h('button', {textContent: t, className: i === btns.length - 1 ? 'p' : '', onclick: () => done(v)}))
  $('#modal').replaceChildren(h('div', {role: 'dialog'}, h('h3', {textContent: title}), text instanceof Node ? text : h('p', {textContent: text}), h('div', {className: 'b'}, ...b))); $('#modal').hidden = false; addEventListener('keydown', k, true); b.at(-1).focus() })
const cmd = f => () => cur &&  (f(view), view.focus())
const panelCmd = f => () => cur && f(view)
const wrapSel = (a, b) => cmd(v => { const s = v.state.selection.main, t = v.state.sliceDoc(s.from, s.to); v.dispatch({changes: {from: s.from, to: s.to, insert: a + t + b}, selection: {anchor: s.from + a.length, head: s.from + a.length + t.length}}) })
const insert = t => cmd(v => { const s = v.state.selection.main; snippet(t)(v, null, s.from, s.to) })
const symbol = t => cmd(v => { const s = v.state.selection.main, i = t.indexOf('{}'); v.dispatch({changes: {from: s.from, to: s.to, insert: t}, selection: {anchor: s.from + (i < 0 ? t.length : i + 1)}}) })
const toggle = c => () => { B.classList.toggle(c); cfg[c] = B.classList.contains(c); drawTog(); saveCfg() }
const outTab = v => document.querySelectorAll('[data-out]').forEach(b => { const on = b.dataset.out === v; b.classList.toggle('on', on); $('#' + b.dataset.out).hidden = !on })
const font = d => () => { cfg.fs = Math.max(8, Math.min(40, d ? cfg.fs + d : 13)); $('#ed').style.setProperty('--fs', cfg.fs + 'px'); view.requestMeasure(); saveCfg() }
const cleanAux = tryDo(async () => { if (main && await ask('Clean Auxiliary Files', `Xóa các file phụ của ${base(main)} (.aux, .log, .toc, .synctex.gz...). File .tex và PDF giữ nguyên, lần dựng sau sẽ tạo lại file phụ.`, [['Cancel'], ['OK', 'y']])) say(`Đã xóa ${(await api('clean', {path: main})).n} file phụ.`) })
const fixMain = () => { if (!cur?.path) return say('Lưu file trước đã.', true); cfg.fixed = true; setMain(cur.path); tree(); saveCfg(); drawMain() }
const autoMain = () => { cfg.fixed = false; pickMain(); saveCfg(); drawMain() }
const pickEngine = tryDo(async () => { const p = (await api('dialog', {kind: 'exe', dir: '', name: ''})).paths; if (p?.length) { cfg.engine = p[0]; saveCfg() } return cfg.engine })
const table = rows => h('table', {}, ...rows.map(r => h('tr', {}, h('td', {}, h('b', {textContent: r[0]})), h('td', {textContent: r[1]}))))
const keysHelp = () => ask('Phím tắt', table([['F5', 'Build & View: dựng đủ lượt và xem PDF'], ['F6', 'Compile: như F5'], ['F7', 'View: đến đúng chỗ đang soạn trong PDF'], ['Shift+F6', 'Chỉ dựng file đang soạn, hợp với sách và bộ đề dài'], ['Alt+P', 'Xem thử đoạn đang chọn'], ['Ctrl+bấm trong bài', 'Đến PDF; bấm vào \\input{...} thì mở file đó'], ['Bấm chuột phải trong PDF', 'Go to Source: về đúng dòng trong bài (bấm đúp cũng được)'], ['Tab hoặc Enter', 'Nhận lệnh đang gợi ý; Ctrl+Space để gọi gợi ý'], ['Ctrl+Shift+↓ / ↑', 'Lỗi kế tiếp / lỗi trước'], ['Ctrl+T, Ctrl+U', 'Thêm bớt dấu %'], ['Alt+Enter', 'Đóng môi trường đang mở'], ['Esc', 'Dừng dựng']]), [['OK']])
const configure = tryDo(async () => { const c = (k, t) => { const i = h('input', {type: 'checkbox', checked: !!cfg[k]}); i.onchange = () => { cfg[k] = i.checked; apply() }; return h('label', {}, i, t) }
  const n = h('input', {type: 'number', value: cfg.fs, min: 8, max: 40, style: 'width:60px', onchange: e => { cfg.fs = +e.target.value || 13; apply() }}), en = h('span', {textContent: cfg.engine || 'bộ LaTeX đi kèm'})
  const apply = () => { view.dispatch({effects: [wrapC.reconfigure(cfg.wrap ? EditorView.lineWrapping : []), numC.reconfigure(nums())]}); $('#ed').style.setProperty('--fs', cfg.fs + 'px'); view.requestMeasure(); saveCfg() }
  await ask('Configure GeoTex', h('div', {}, c('nums', 'Show Line Numbers'), c('wrap', 'Wrap Lines'), h('label', {}, 'Font Size (px)', n), h('label', {}, 'PdfLaTeX: ', en, h('button', {className: 'pb', textContent: 'Browse...', onclick: async () => { await pickEngine(); en.textContent = cfg.engine || 'bộ LaTeX đi kèm' }}), h('button', {className: 'pb', textContent: 'Default', onclick: () => { cfg.engine = ''; en.textContent = 'bộ LaTeX đi kèm'; saveCfg() }})), h('label', {}, 'Gói thêm (.sty): ', h('button', {className: 'pb', textContent: 'Open Folder', onclick: () => api('shell', {path: 'goi-them'})}))), [['OK']]) })
let fresh = null
const update = tryDo(async loud => { if (loud) say('Đang kiểm tra bản mới...'); fresh = await api('update-check'); $('#stUp').hidden = !fresh.newer; if (!fresh.newer) return loud && (say(''), ask('Check for Updates', `Đang dùng bản mới nhất (${ver}).`, [['OK']])); $('#stUp').textContent = 'Update ' + fresh.version; if (loud) { say(''); installUpdate() } })
const installUpdate = tryDo(async () => { if (!fresh || !await ask('GeoTex ' + fresh.version, h('div', {}, h('p', {textContent: `Đang dùng bản ${ver}. Tải khoảng ${Math.max(1, Math.round(fresh.size / 1048576))} MB, xong GeoTex tự đóng và mở lại; phần chưa lưu được giữ nguyên.`}), h('p', {style: 'white-space:pre-wrap', textContent: fresh.notes})), [['Later'], ['Update', 1]])) return
  await pushRecover(); const t = setInterval(async () => { const p = await api('poll', {files: {}}).catch(() => 0); if (p) say(`Đang tải bản mới... ${Math.round(p.down / fresh.size * 100)}%`) }, 400); try { await api('update'); say('Đang mở lại GeoTex...') } finally { clearInterval(t) } })
const about = () => ask('About GeoTex', `GeoTex ${ver}. Bộ LaTeX đi kèm rút gọn từ TeX Live 2026. Bố cục và màu theo TeXstudio; đây là chương trình riêng, không phải bản của nhóm TeXstudio.`, [['OK']])
const txt = t => cmd(v => { const s = v.state.selection.main, sel = v.state.sliceDoc(s.from, s.to), ind = /^\s*/.exec(v.state.doc.lineAt(s.from).text)[0]; let x = t.replaceAll('↵', '\n' + ind); const i = x.indexOf('|'); x = i < 0 ? x : x.slice(0, i) + sel + x.slice(i + 1); v.dispatch({changes: {from: s.from, to: s.to, insert: x}, selection: {anchor: s.from + (i < 0 ? x.length : i + sel.length)}, scrollIntoView: true}) })
const ins = l => l.map(i => i === 0 ? 0 : Array.isArray(i[1]) ? [i[0], ins(i[1])] : [i[0], i[2] || '', txt(i[1])])
const mapSel = f => cmd(v => { const s = v.state.selection.main; v.dispatch({changes: {from: s.from, to: s.to, insert: f(v.state.sliceDoc(s.from, s.to))}, selection: {anchor: s.from, head: s.to}}) })
const clip = what => tryDo(async () => { if (!cur) return; const s = view.state.selection.main; if (what === 'paste') { const t = await navigator.clipboard.readText(); view.dispatch(view.state.replaceSelection(t.replace(/\r\n/g, '\n'))) } else if (!s.empty) { await navigator.clipboard.writeText(view.state.sliceDoc(s.from, s.to)); if (what === 'cut') view.dispatch(view.state.replaceSelection('')) } view.focus() })
const delWord = v => { const p = v.state.selection.main.head, l = v.state.doc.lineAt(p); for (const m of l.text.matchAll(/\\?[\p{L}\d@]+\*?|\S/gu)) if (l.from + m.index <= p && l.from + m.index + m[0].length >= p) { v.dispatch({changes: {from: l.from + m.index, to: l.from + m.index + m[0].length}}); break } }
const bmToggle = cmd(v => { v.dispatch({effects: setBm.of(v.state.doc.lineAt(v.state.selection.main.head).from)}); if (panel === 'bookmarks') tree() })
const preview = () => { if (!cur) return; let s = view.state.sliceDoc(view.state.selection.main.from, view.state.selection.main.to); if (!s.trim()) { const p = view.state.selection.main.head, d = view.state.doc.toString(), e = openEnv(view.state, p); if (!e || e === 'document') return say('Chọn đoạn cần xem thử trước.', true); const a = d.lastIndexOf(`\\begin{${e}}`, p), b = d.indexOf(`\\end{${e}}`, p); if (a < 0 || b < 0) return; s = d.slice(a, b + e.length + 6) } build('preview', s) }
const drawPreview = async r => { B.classList.remove('noout'); outTab('prev'); const box = $('#prev'); if (!r.ok) return box.replaceChildren(h('div', {className: 'note', textContent: r.messages.map(m => m.hint || m.text)[0] || 'Preview failed.'})); box.replaceChildren(await Pdf.first(await Pdf.fetch(token, r.pdf))) }
const findAll = tryDo(async () => { const s = view.state.selection.main, i = h('input', {type: 'text', value: s.empty ? '' : view.state.sliceDoc(s.from, s.to), style: 'width:340px'}), c = h('input', {type: 'checkbox'}); setTimeout(() => { i.focus(); i.select() }); i.onkeydown = e => { if (e.key === 'Enter') { e.preventDefault(); $('#modal .p').click() } }
  if (!await ask('Find in All Files', h('div', {}, i, h('label', {}, c, 'Match Case')), [['Cancel'], ['Find', 1]]) || !i.value) return; await saveAll(); const {hits} = await api('search', {main: main || cur?.path, query: i.value, case: c.checked})
  B.classList.remove('noout'); outTab('found'); $('#found').replaceChildren(h('table', {className: 'tb'}, h('tr', {}, ...['File', 'Line', 'Text'].map(t => h('th', {textContent: t}))), ...hits.map(x => h('tr', {onclick: () => tryDo(open)(x.file, x.line)}, h('td', {textContent: base(x.file)}), h('td', {textContent: x.line}), h('td', {textContent: x.text})))));say(`Tìm thấy ${hits.length} chỗ.`) })
const closeAll = tryDo(async () => { for (const d of [...docs]) { const n = docs.length; await close(d); if (docs.length === n) return } })
const nextDoc = n => () => docs.length > 1 && show(docs[(docs.indexOf(cur) + n + docs.length) % docs.length])
const full = () => document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen()
const eol = v => () => { if (cur) { cur.eol = v; cur.dirty = true; tabs() } }
const chk = (t, f, on) => [t, '', on, f]
const own = t => cmd(v => { const s = v.state.selection.main, l = v.state.doc.lineAt(s.head), ind = /^\s*/.exec(l.text)[0], blank = !l.text.trim(); v.dispatch(blank ? {changes: {from: l.from + ind.length, to: l.to, insert: t}, selection: {anchor: l.from + ind.length + t.length}} : {changes: {from: l.to, insert: '\n' + ind + t}, selection: {anchor: l.to + 1 + ind.length + t.length}}) })
const moreItems = l => l.map(i => i === 0 ? 0 : Array.isArray(i[1]) ? [i[0], moreItems(i[1])] : [i[0], '', i[2] ? own(i[1]) : insert(i[1])])
const menu = [
  ['File', () => [['New', 'Ctrl+N', newDoc], 0, ['Open...', 'Ctrl+O', openDlg], ['Open Recent', cfg.recent.map(p => [p, '', () => tryDo(open)(p)])], 0, ['Save', 'Ctrl+S', tryDo(() => save())], ['Save As...', 'Ctrl+Alt+S', tryDo(() => save(cur, true))], ['Save All', 'Ctrl+Shift+S', tryDo(saveAll)], 0, ['Revert to saved...', '', tryDo(async () => cur?.path && await ask('Revert to saved', 'Bỏ các thay đổi chưa lưu và nạp lại bản trên đĩa?', [['Cancel'], ['OK', 1]]) && reload(cur))], 0, ['Copy filename to clipboard', '', () => cur && navigator.clipboard.writeText(cur.path)], ['Copy root filename to clipboard', '', () => navigator.clipboard.writeText(main)], ['Open Containing Folder', '', () => cur?.path && api('shell', {path: cur.path})], 0, ['Close', 'Ctrl+W', () => close()], ['Close All', '', closeAll], 0, ['Exit', 'Ctrl+Q', tryDo(async () => { await pushRecover(); window.dongCuaSo ? window.dongCuaSo() : window.close() })]]],
  ['Edit', () => [['Undo', 'Ctrl+Z', cmd(undo)], ['Redo', 'Ctrl+Y', cmd(redo)], 0, ['Cut', 'Ctrl+X', clip('cut')], ['Copy', 'Ctrl+C', clip('copy')], ['Paste', 'Ctrl+V', clip('paste')], ['Selection', [['Select All', 'Ctrl+A', cmd(selectAll)], ['Select All Occurrences', '', cmd(selectSelectionMatches)], ['Expand Selection to Word', 'Ctrl+D', cmd(selectNextOccurrence)], ['Expand Selection to Line', 'Ctrl+L', cmd(selectLine)]]], ['Line Operations', [['Delete Line', 'Ctrl+K', cmd(deleteLine)], ['Delete To End Of Line', 'Ctrl+Delete', cmd(deleteToLineEnd)], ['Move Line Up', 'Alt+ArrowUp', cmd(moveLineUp)], ['Move Line Down', 'Alt+ArrowDown', cmd(moveLineDown)], ['Duplicate Line', '', cmd(copyLineDown)]]], ['Text Operations', [['To Lowercase', '', mapSel(t => t.toLocaleLowerCase('vi'))], ['To Uppercase', '', mapSel(t => t.toLocaleUpperCase('vi'))]]], 0,
    ['Searching', [['Find', 'Ctrl+F', panelCmd(openSearchPanel)], ['Find Next', 'F3', cmd(findNext)], ['Find Prev', 'Shift+F3', cmd(findPrevious)], ['Find in All Files...', 'Ctrl+Alt+Shift+F', findAll], 0, ['Replace', 'Ctrl+R', panelCmd(openSearchPanel)]]], ['Go to', [['Line', 'Ctrl+G', panelCmd(gotoLine)]]], ['Toggle Bookmark', [['Unnamed Bookmark', 'Ctrl+Shift+B', bmToggle]]], 0, ['Line Ending', [chk('DOS/Windows (CR LF)', cur?.eol === '\r\n', eol('\r\n')), chk('Unix (LF)', cur?.eol === '\n', eol('\n'))]]]],
  ['Idefix', () => [['Erase Word/Cmd/Env', 'Alt+Delete', cmd(delWord)], 0, ['Preview Selection/Parentheses', 'Alt+P', preview], ['Clear Inline Preview', '', () => $('#prev').replaceChildren()], 0, ['Toggle Comment', 'Ctrl+T', cmd(toggleComment)], ['Comment', '', cmd(lineComment)], ['Uncomment', 'Ctrl+U', cmd(lineUncomment)], ['Indent', '', cmd(indentMore)], ['Unindent', '', cmd(indentLess)], 0, ['Go to', [['Previous Error', 'Ctrl+Shift+ArrowUp', jump('error', -1)], ['Next Error', 'Ctrl+Shift+ArrowDown', jump('error', 1)], ['Previous Warning', 'Ctrl+Alt+ArrowUp', jump('warning', -1)], ['Next Warning', 'Ctrl+Alt+ArrowDown', jump('warning', 1)], ['Previous Bad Box', 'Alt+Shift+ArrowUp', jump('box', -1)], ['Next Bad Box', 'Alt+Shift+ArrowDown', jump('box', 1)]]], ['Complete', [['Normal', 'Ctrl+Space', panelCmd(startCompletion)], ['Close latest open delimiter or environment', 'Alt+Enter', cmd(closeEnv)]]], 0, ['Refresh Structure', '', () => tree()]]],
  ['Tools', () => [['Build && View'.replace('&&', '&'), 'F5', () => build('full')], ['Compile', 'F6', () => build('fast')], ['View', 'F7', () => toPdf()], ['Compile Current File Only', 'Shift+F6', () => build('quick')], ['Stop Compile', '', stop], 0, ['Commands', [['PDFLaTeX', '', () => build('fast')], ['View PDF', '', () => result?.pdf && api('shell', {path: result.pdf})]]], 0, ['Clean Auxiliary Files...', '', cleanAux], 0, ['View Log', '', () => { B.classList.remove('noout'); outTab('logp'); drawTog() }]]],
  ['LaTeX', () => ins(latexMenu)], ['Math', () => ins(mathMenu)], ['Wizards', () => ins(wizards)], ['Bibliography', () => ins(bib)],
  ['Macros', () => Object.values(envs).map(([n, t], i) => [n, i < 9 ? 'Shift+F' + [1, 2, 4, 5, 7, 8, 9, 10, 11][i] : '', insert(t)]).concat([0, ['Chia cột', moreItems(more.cot)], ['Phương án trả lời', moreItems(more.pa)], ['Ẩn, hiện lời giải và đáp án', moreItems(answers())], ['Bảng', moreItems(more.bang)], ['Công thức', moreItems(more.ct)]])],
  ['View', () => [['Previous Document', 'Ctrl+PageUp', nextDoc(-1)], ['Next Document', 'Ctrl+PageDown', nextDoc(1)], ['Open Documents', docs.map(d => chk(d.name, d === cur, () => show(d)))], ['Focus Editor', 'Ctrl+Alt+ArrowLeft', () => view.focus()], ['Focus Viewer', 'Ctrl+Alt+ArrowRight', () => $('#pdf').focus()], 0, ['Show', [chk('Structure', !cfg.noside, toggle('noside')), chk('Messages / Log File', !cfg.noout, toggle('noout')), chk('PDF Viewer', !cfg.nopdf, toggle('nopdf')), chk('Statusbar', !cfg.nostat, toggle('nostat'))]], 0, [B.classList.contains('pdfbig') ? 'Show embedded PDF small' : 'Show embedded PDF large', '', () => B.classList.toggle('pdfbig')], tach ? ['Embedded Viewer', '', attach] : ['Windowed Viewer', '', () => detach()], ['Close Element', 'Escape', () => {}], 0, ['Collapse', [['Everything', '', cmd(foldAll)], ['Nearest Block', '', cmd(foldCode)]]], ['Expand', [['Everything', '', cmd(unfoldAll)], ['Nearest Block', '', cmd(unfoldCode)]]], 0, ['Editor Zoom', [['Zoom In', 'Ctrl+=', font(1)], ['Zoom Out', 'Ctrl+-', font(-1)], ['Reset Zoom', 'Ctrl+0', font(0)]]], ['Full Screen', 'F11', full]]],
  ['Options', () => [['Configure GeoTex...', '', configure], 0, ['Root Document', [chk('Detect Automatically', !cfg.fixed, autoMain), chk('Set Current Document As Explicit Root', cfg.fixed, fixMain)]]]],
  ['Help', () => [['Keyboard Shortcuts...', 'F1', keysHelp], ['Check for Updates...', '', () => update(true)], ['About GeoTex...', '', about]]],
]
let openMenu = null, ver = ''
const shut = () => { if (openMenu) { openMenu.querySelector('ul').remove(); openMenu.classList.remove('on'); openMenu = null } }
const pretty = k => k.replace('ArrowUp', 'Up').replace('ArrowDown', 'Down').replace('ArrowLeft', 'Left').replace('ArrowRight', 'Right').replace('PageUp', 'PgUp').replace('PageDown', 'PgDown').replace('Enter', 'Return').replace('Escape', 'Esc').replace('Delete', 'Del')
const list = items => { const u = h('ul'); items.forEach(i => { if (!i) return u.append(h('li', {className: 'sep'})); const sub = Array.isArray(i[1]), li = h('li', {className: i[3] ? 'ck' : ''}, h('button', {disabled: sub && !i[1].length}, h('span', {textContent: i[0]}), h('kbd', {textContent: sub ? '›' : pretty(i[1])})))
    li.onmouseenter = () => { u.querySelectorAll(':scope > li.on').forEach(x => { x.classList.remove('on'); x.querySelector('ul')?.remove() }); if (sub && i[1].length) { li.classList.add('on'); const s = list(i[1]); if (i[1].some(x => x && Array.isArray(x[1]))) s.classList.add('sub'); li.append(s); const r = s.getBoundingClientRect(); if (r.bottom > innerHeight - 4) s.style.top = innerHeight - 8 - r.bottom + 'px' } }
    li.firstChild.onclick = () => { if (!sub) { shut(); i[2]() } else li.onmouseenter() }; u.append(li) }); return u }
const drop = (box, f) => { shut(); openMenu = box; box.classList.add('on'); box.append(list(f())) }
$('#menu').append(...menu.map(([n, f]) => { const b = h('div', {}, h('button', {textContent: n})); b.firstChild.onmousedown = e => { e.preventDefault(); openMenu === b ? shut() : drop(b, f) }; b.onmouseenter = () => openMenu && openMenu !== b && drop(b, f); return b }))
addEventListener('mousedown', e => openMenu && !openMenu.contains(e.target) && shut())
const keys = {}, reg = l => l.forEach(i => i && (Array.isArray(i[1]) ? reg(i[1]) : i[1] && (keys[i[1].toLowerCase()] = i[2]))); menu.forEach(([, f]) => reg(f()))
delete keys.escape
addEventListener('keydown', e => { if (!$('#modal').hidden) return; const k = [e.ctrlKey && 'ctrl', e.altKey && 'alt', e.shiftKey && 'shift', e.code.startsWith('Key') ? e.code.slice(3) : e.key].filter(Boolean).join('+').toLowerCase()
  if (k === 'escape') { if (document.querySelector('.cm-tooltip-autocomplete')) return; if (openMenu) { shut(); e.preventDefault() } else if (busy) { stop(); e.preventDefault() } else if (B.classList.contains('pdfbig')) B.classList.remove('pdfbig'); return }
  if (['ctrl+c', 'ctrl+v', 'ctrl+x', 'ctrl+a', 'ctrl+z', 'ctrl+y'].includes(k)) return
  if (k === 'ctrl+tab' || k === 'ctrl+shift+tab') { e.preventDefault(); return nextDoc(e.shiftKey ? -1 : 1)() }
  if (k === 'ctrl+p' || k === 'f12') return e.preventDefault()
  if (keys[k]) { e.preventDefault(); e.stopPropagation(); keys[k]() } }, true)
addEventListener('keydown', e => e.key === 'Control' && hover(true), true); addEventListener('keyup', e => e.key === 'Control' && hover(false), true); addEventListener('blur', () => hover(false))
addEventListener('contextmenu', e => e.preventDefault())
view.dom.addEventListener('contextmenu', e => { if (!cur) return; const p = view.posAtCoords({x: e.clientX, y: e.clientY}), s = view.state.selection.main; if (p != null && (p < s.from || p > s.to)) view.dispatch({selection: {anchor: p}}); const f = p != null && inputAt(p)
  ctxMenu(e.clientX, e.clientY, [f ? ['Open ' + base(f), '', () => openInput(f)] : ['Go to PDF', 'F7', () => toPdf()], 0, ['Cut', 'Ctrl+X', clip('cut')], ['Copy', 'Ctrl+C', clip('copy')], ['Paste', 'Ctrl+V', clip('paste')], ['Select All', 'Ctrl+A', cmd(selectAll)], 0, ['Toggle Comment', 'Ctrl+T', cmd(toggleComment)], ['Preview Selection', 'Alt+P', preview]]) })

const end = () => h('span', {className: 'end'})
function quickBar() { const b = (t, title, f, cls = '') => h('button', {className: 'tx ' + cls, title, textContent: t, onclick: f}), e = k => insert(envs[k][1])
  const dd = (t, title, l) => { const d = h('div', {className: 'dd'}), x = b(t, title, null, 'ar'); x.onmousedown = ev => { ev.preventDefault(); openMenu === d ? shut() : drop(d, () => moreItems(typeof l === 'function' ? l() : l)) }; d.append(x); return d }
  return [grip(), b('ex', 'Câu trắc nghiệm  \\begin{ex}  (Shift+F1)', e('ex')), b('bt', 'Bài tự luận  \\begin{bt}  (Shift+F2)', e('bt')), b('vd', 'Ví dụ  \\begin{vd}  (Shift+F4)', e('vd')), b('Dạng', 'Dạng toán  \\begin{dang}  (Shift+F5)', e('dang')), end(),
    grip(), b('Lí thuyết', 'Tóm tắt lí thuyết  \\begin{tomtat}  (Shift+F7)', e('tomtat')), b('Lưu ý', 'Lưu ý  \\begin{luuy}  (Shift+F8)', e('luuy')), b('Nhận xét', 'Nhận xét  \\begin{nx}  (Shift+F9)', e('nx')), end(),
    grip(), b('a) b)', 'Danh sách a), b), c)  \\begin{enumerate}  (Shift+F10)', e('enumerate')), b('•', 'Danh sách chấm tròn  \\begin{itemize}  (Shift+F11)', e('itemize')), dd('Cột', 'Chia cột', more.cot), end(),
    grip(), dd('Phương án', 'Phương án trả lời', more.pa), b('Lời giải', '\\loigiai{...}', insert(more.loigiai)), b('Chữ | hình', 'Chữ bên trái, hình bên phải  \\immini', insert(more.immini)), dd('Đáp án', 'Ẩn hoặc hiện lời giải, đáp án', answers), end(),
    grip(), b('TikZ', 'Hình TikZ', e('tikzpicture')), dd('Bảng', 'Bảng', more.bang), b('Giữa', 'Canh giữa  \\begin{center}', e('center')), dd('Công thức', 'Hệ, biến đổi, phân số...', more.ct)] }
const bSave = tb('save', 'Save', tryDo(() => save())), bStop = tb('stop', 'Stop Compile', stop), bGo = [tb('build', 'Build & View (F5)', () => build('full')), tb('run', 'Compile (F6)', () => build('fast'))], bUndo = tb('undo', 'Undo', cmd(undo)), bRedo = tb('redo', 'Redo', cmd(redo))
$('#tools').append(grip(), tb('new', 'New', newDoc), tb('open', 'Open...', openDlg), bSave, tb('closef', 'Close', () => close()), end(), grip(), bUndo, bRedo, tb('copy', 'Copy', clip('copy')), tb('cut', 'Cut', clip('cut')), tb('paste', 'Paste', clip('paste')), end(), grip(), ...bGo, bStop, tb('view', 'View (F7)', () => toPdf()), tb('log', 'View Log', () => { B.classList.remove('noout'); outTab('logp'); drawTog() }), end(), ...quickBar())
const bar = () => { bGo.forEach(b => b.disabled = busy); bStop.classList.toggle('act', busy || !!bg); bStop.innerHTML = svg(busy || bg ? 'stopon' : 'stop') }; bar()
const bFollow = tb('follow', 'Cursor follows Scrolling: tự nhảy PDF theo chỗ đang soạn', () => { cfg.follow = !cfg.follow; bFollow.classList.toggle('on', cfg.follow); saveCfg() })
bars(pdf, () => result?.pdf && api('shell', {path: result.pdf}), [tb('big', 'Enlarge Viewer', () => B.classList.toggle('pdfbig')), tb('win', 'Windowed Viewer: tách khung PDF ra cửa sổ riêng', () => detach())], [bFollow, h('i')])
const tg = [['noside', 'pside', 'Show Side Panel'], ['noout', 'pout', 'Show Messages']].map(([c, i, t]) => { const b = h('button', {className: 'tg', title: t, innerHTML: svg(i, 16, 14), onclick: toggle(c)}); b._c = c; return b })
const drawTog = () => tg.forEach(b => b.classList.toggle('on', !B.classList.contains(b._c)))
$('#status').append(tg[0], h('i'), tg[1], h('i'), h('span', {id: 'stMsg'}), h('span', {id: 'stBg'}), h('button', {id: 'stUp', className: 'pb', hidden: true, onclick: () => installUpdate()}), h('span', {className: 'r', id: 'stEnc', textContent: 'UTF-8'}), h('span', {className: 'r', id: 'stRoot', textContent: 'Automatic'}))
// thanh bên trái
const cmdList = k => () => $('#sidebox').replaceChildren(...panels[k][1].map(t => row(4, '', t.replaceAll('↵', ' ').replaceAll('\t', '').replaceAll('|', ''), {title: t.replaceAll('↵', '\n').replace('|', ''), on: txt(t)})))
const side = {structure: ['Structure', tree, 'i:structure'], toc: ['TOC', tree, 'i:toc'], bookmarks: ['Bookmarks', tree, 'i:bookmark'],
  symbols: ['Symbols', () => $('#sidebox').replaceChildren(...symbols.flatMap(([t, l]) => [h('div', {className: 'gh', textContent: t}), h('div', {className: 'grid'}, ...l.map(([c, x]) => h('button', {textContent: c, title: x, onclick: symbol(x)})))])), 'i:pi'],
  files: ['Open Documents', () => $('#sidebox').replaceChildren(...docs.map(d => row(4, 'doc', d.name, {title: d.path, cls: d === cur ? 'cur' : '', on: () => show(d)})), ...(cfg.recent.length ? [h('div', {className: 'gh', textContent: 'Recent'})] : []), ...cfg.recent.map(p => row(4, 'doc', base(p), {title: p, on: () => tryDo(open)(p)}))), 'i:folder'],
  git: ['Git', () => $('#sidebox').replaceChildren(h('div', {className: 'note', textContent: 'Chưa hỗ trợ Git trong GeoTex.'})), 'i:git'], ...Object.fromEntries(Object.entries({brackets: 'i:brackets', ps: 'PS', mp: 'MP', tz: 'TZ', as: 'AS', beamer: 'i:beamer', xy: 'XY'}).map(([k, i]) => [k, [panels[k][0], cmdList(k), i]])),
  macros: ['Macros', () => $('#sidebox').replaceChildren(...Object.values(envs).map(([n, t]) => row(4, 'macro', n, {on: insert(t)}))), 'i:macro']}
const setPanel = k => { panel = k; $('#sidehd').textContent = side[k][0]; document.querySelectorAll('#strip button').forEach(b => b.classList.toggle('on', b.dataset.k === k)); $('#sidebox').replaceChildren(); side[k][1]() }
$('#strip').append(...Object.entries(side).map(([k, [t, , i]]) => { const b = h('button', {title: t, innerHTML: i.startsWith('i:') ? svg(i.slice(2), 16) : `<b>${i}</b>`, onclick: () => { if (B.classList.contains('noside')) toggle('noside')(); setPanel(k) }}); b.dataset.k = k; return b }))
document.querySelectorAll('[data-out]').forEach(b => b.onclick = () => outTab(b.dataset.out)); $('#outx').onclick = toggle('noout')
document.querySelectorAll('.split').forEach(s => s.onpointerdown = e => { s.setPointerCapture(e.pointerId); const v = s.classList.contains('v'), el = {'--side': '#side', '--log': '#out', '--pdf': '#pdfbox'}[s.dataset.var], r = $(el).getBoundingClientRect(), a = v ? r.width : r.height, p = v ? e.clientX : e.clientY
  s.onpointermove = m => { const n = Math.max(70, Math.min((v ? innerWidth : innerHeight) * .75, a + ((v ? m.clientX : m.clientY) - p) * s.dataset.dir)); document.documentElement.style.setProperty(s.dataset.var, n + 'px'); cfg.vars[s.dataset.var] = n + 'px' }; s.onpointerup = () => { s.onpointermove = null; saveCfg() } })

// file bị sửa ở nơi khác, hoặc mở thêm từ Explorer
let asking = false
setInterval(async () => { if (busy || asking) return; const r = await api('poll', {files: Object.fromEntries(docs.filter(d => d.path).map(d => [d.path, d.mtime]))}).catch(() => null); if (!r) return
  for (const p of r.open || []) await tryDo(open)(p)
  for (const p of r.changed || []) { const d = docs.find(d => d.path === p); if (!d) continue; if (!d.dirty) { await tryDo(reload)(d); say(d.name + ' vừa được sửa ở nơi khác, đã nạp lại.') } else if (d.warned !== p + r.changed) { d.warned = p + r.changed; $('#banner').replaceChildren(h('span', {textContent: d.name + ' đã bị sửa ở nơi khác, trong khi ở đây có phần chưa lưu.'}), h('button', {textContent: 'Lấy bản trên đĩa', onclick: () => { $('#banner').hidden = true; tryDo(reload)(d) }}), h('button', {textContent: 'Giữ bản đang soạn', onclick: () => $('#banner').hidden = true})); $('#banner').hidden = false } } }, 1500)

const r = await api('init'); ver = r.version; engineOK = !!r.engine
if (r.config) Object.assign(cfg, r.config)
for (const [k, v] of Object.entries(cfg.vars || {})) document.documentElement.style.setProperty(k, v)
for (const c of ['noside', 'noout', 'nopdf', 'nostat']) B.classList.toggle(c, !!cfg[c])
drawTog(); bFollow.classList.toggle('on', !!cfg.follow); drawMain(); setPanel('structure')
$('#ed').style.setProperty('--fs', cfg.fs + 'px')
if (cfg.fixed && cfg.main) main = '', setMain(cfg.main)
const want = cfg.cur
for (const f of cfg.open || []) { try { const d = add(await api('read', {path: f.path})); d.state = d.state.update({selection: {anchor: Math.min(f.pos || 0, d.state.doc.length)}, scrollIntoView: true}).state } catch {} }
for (const f of r.recover || []) { const d = f.path && docs.find(d => eq(d.path, f.path)); if (d) { d.state = EditorState.create({doc: f.text, extensions: exts()}); d.dirty = true; d.mtime = f.mtime } else add(f, true) }
show(docs.find(d => eq(d.path, want)) || docs[0] || null)
if (cfg.tach && window.dongCuaSo) detach(); else cfg.tach = false
if (!engineOK) say('Thiếu thư mục tex cạnh chương trình, cần cài lại.', true); else say(r.recover?.length ? 'Đã mở lại phần chưa lưu của lần trước.' : 'Sẵn sàng.')
setTimeout(() => api('update-check').then(x => { fresh = x; $('#stUp').hidden = !x.newer; $('#stUp').textContent = 'Update ' + x.version }).catch(() => {}), 3000)
window._t = {view, detach, attach, get bg() { return bg }, get tach() { return tach }, open, build, pdf, get cur() { return cur }, get result() { return result }, get docs() { return docs }}
