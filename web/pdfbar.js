// Phần dùng chung của khung PDF trong cửa sổ chính và cửa sổ PDF tách riêng
import {svg} from './icons.js'
export const h = (tag, props = {}, ...kids) => { const e = Object.assign(document.createElement(tag), props); e.append(...kids); return e }
export const tb = (icon, title, f, sz) => h('button', {className: 'ib', title, onclick: f, innerHTML: svg(icon, sz)}), grip = () => h('span', {className: 'grip'})
const $ = s => document.querySelector(s)
export const client = token => async (p, d = {}) => { let r; try { r = await fetch('/api/' + p, {method: 'POST', headers: {'X-Token': token}, body: JSON.stringify(d)}) } catch { throw Error('Mất kết nối với chương trình.') }
  const j = await r.json(); if (j.error) throw Error(j.error); return j }
export async function listen(api, who, f) { for (;;) { try { for (const m of (await api('bus-recv', {who})).msgs) await f(m) } catch { await new Promise(r => setTimeout(r, 1000)) } } }
export const onPage = pdf => n => { const i = $('#pgno'); if (!i) return; if (document.activeElement !== i) i.value = n; $('#pgall').textContent = pdf().pages.length ? 'of ' + pdf().pages.length : ''; $('#pgst').textContent = pdf().pages.length ? `Page ${n} of ${pdf().pages.length}` : ''; $('#zv').textContent = pdf().scale ? Math.round(pdf().scale * 75) + '%' : ''; $('#zr').value = Math.round((pdf().scale || 1) * 75) }
export function bars(pdf, ext, last, first = []) {
  $('#pdfbar').append(grip(), tb('ext', 'External Viewer', ext), tb('first', 'First Page', () => pdf.go(1)), tb('prev', 'Previous Page', () => pdf.go(pdf.current() - 1)), h('input', {type: 'text', id: 'pgno', onchange: e => { pdf.go(+e.target.value || 1); e.target.blur() }}), h('span', {id: 'pgall'}), tb('next', 'Next Page', () => pdf.go(pdf.current() + 1)), tb('last', 'Last Page', () => pdf.go(pdf.pages.length)), tb('fitw', 'Fit to Width', () => pdf.setZoom('w')), tb('fitp', 'Fit to Window', () => pdf.setZoom('p')), ...last)
  $('#pdfstat').append(...first, h('span', {id: 'pgst'}), h('span', {className: 'sp'}), tb('minus', 'Zoom Out', () => pdf.setZoom(pdf.scale / 1.15)), h('input', {type: 'range', id: 'zr', min: 25, max: 300, title: 'Zoom', oninput: e => pdf.setZoom(e.target.value / 75)}), tb('plus', 'Zoom In', () => pdf.setZoom(pdf.scale * 1.15)), h('span', {id: 'zv'}))
}
// Menu chuột phải: mục đầu nằm ngay dưới con trỏ
let shutCtx = null
export function ctxMenu(x, y, items) {
  shutCtx?.(); const u = h('ul', {className: 'ctx'}), off = e => { if (e && e.type === 'mousedown' && u.contains(e.target)) return; u.remove(); removeEventListener('mousedown', off, true); removeEventListener('keydown', key, true); removeEventListener('blur', off); removeEventListener('wheel', off, true); shutCtx = null }, key = e => { if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation() } off() }
  items.forEach(i => u.append(i ? h('li', {}, h('button', {disabled: !i[2], onclick: () => { off(); i[2]() }}, h('span', {textContent: i[0]}), h('kbd', {textContent: i[1] || ''}))) : h('li', {className: 'sep'})))
  document.body.append(u); const r = u.getBoundingClientRect(); u.style.left = Math.max(4, Math.min(innerWidth - r.width - 4, x - 14)) + 'px'; u.style.top = Math.max(4, Math.min(innerHeight - r.height - 4, y - 14)) + 'px'
  shutCtx = off; addEventListener('mousedown', off, true); addEventListener('keydown', key, true); addEventListener('blur', off); addEventListener('wheel', off, true)
}
export const pdfMenu = (pdf, src, more) => [['Go to Source', '', src], 0, ['Fit to Width', '', () => pdf.setZoom('w')], ['Fit to Window', '', () => pdf.setZoom('p')], ['Zoom In', '', () => pdf.setZoom(pdf.scale * 1.15)], ['Zoom Out', '', () => pdf.setZoom(pdf.scale / 1.15)], 0, ...more]
