// Cửa sổ PDF tách riêng
import {Pdf} from './pdf.js'
import {tb, h, client, listen, onPage, bars, ctxMenu, pdfMenu} from './pdfbar.js'
const token = location.hash.slice(1), api = client(token), send = msg => api('bus-send', {who: 'chinh', msg}).catch(() => {})
let cur = null, n = 0
const note = (t, err) => { const e = document.querySelector('#xmsg'); e.textContent = t; e.style.color = err ? '#ff8f86' : '' }
const source = async q => { try { const r = await api('inverse', {pdf: q.src, main: cur.main, page: q.page, x: q.x, y: q.y}); await window.nhuongCuaSo?.(); send({t: 'goto', file: r.file, line: r.line}); note('') } catch (e) { note(e.message, true) } }
const dock = async () => { await send({t: 'closed'}); window.dongCuaSo ? window.dongCuaSo() : window.close() }
const pdf = new Pdf(document.querySelector('#pdf'), {page: n => { onPage(() => pdf)(n); clearTimeout(pdf.pt); pdf.pt = setTimeout(() => send({t: 'page', n}), 250) }, click: source, menu: (x, y, q) => ctxMenu(x, y, pdfMenu(pdf, q && (() => source(q)), [['Build & View', 'F5', () => send({t: 'key', k: 'f5'})], ['External Viewer', '', () => cur && api('shell', {path: cur.pdf})], ['Embedded Viewer', '', dock]]))})
bars(pdf, () => cur && api('shell', {path: cur.pdf}), [tb('dock', 'Embedded Viewer: đưa khung PDF về cửa sổ chính', dock), h('span', {id: 'xmsg'})])
addEventListener('contextmenu', e => e.preventDefault())
addEventListener('keydown', e => { const k = [e.ctrlKey && 'ctrl', e.shiftKey && 'shift', e.key].filter(Boolean).join('+').toLowerCase()
  if (['f5', 'f6', 'f7', 'shift+f6'].includes(k)) { e.preventDefault(); send({t: 'key', k}) } else if (k === 'ctrl+p' || k === 'f12' || k === 'ctrl+r') e.preventDefault()
  else if (e.target.tagName !== 'INPUT') { if (k === 'home') pdf.go(1); else if (k === 'end') pdf.go(pdf.pages.length); else if (k === 'arrowleft') pdf.go(pdf.current() - 1); else if (k === 'arrowright') pdf.go(pdf.current() + 1); else if (k === 'f11') document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen(); else return; e.preventDefault() } }, true)
addEventListener('pagehide', () => fetch('/api/bus-send', {method: 'POST', keepalive: true, headers: {'X-Token': token}, body: JSON.stringify({who: 'chinh', msg: {t: 'closed'}})}))
window._x = {pdf, get cur() { return cur }, source}
send({t: 'ready'})
listen(api, 'xem', async m => {
  if (m.t === 'load') { const g = ++n; cur = m; const name = m.pdf.split(/[\\/]/).pop(); document.title = name; window.datTieuDe?.(name + ' - GeoTex'); try { const fresh = !pdf.pages.length; await pdf.open(token, m.pdf, m.segs); if (fresh && m.go) pdf.go(m.go) } catch (e) { if (g === n) { pdf.clear(); m.quiet || note('Không mở được PDF: ' + e.message, true) } } }
  else if (m.t === 'mark') pdf.mark(m.at)
  else if (m.t === 'clear') pdf.clear()
  else if (m.t === 'close') window.dongCuaSo ? window.dongCuaSo() : window.close()
})
