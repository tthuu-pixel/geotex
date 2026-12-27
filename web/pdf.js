import * as lib from 'pdfjs-dist'
lib.GlobalWorkerOptions.workerSrc = 'pdf.worker.js'
// PDF đang xem có thể ghép từ bản đủ và vài đoạn vừa dựng lại: mỗi trang nhớ nó nằm ở file nào (src), trang mấy của file đó (ln).
export class Pdf {
  static async first(data) { const t = lib.getDocument({data}), d = await t.promise, p = await d.getPage(1), r = window.devicePixelRatio || 1, v = p.getViewport({scale: 1.5 * r}), c = document.createElement('canvas'); c.width = v.width; c.height = v.height; c.style.width = v.width / r + 'px'; await p.render({canvas: c, viewport: v}).promise; t.destroy(); return c }
  static async fetch(token, path) { const r = await fetch('/api/pdf?path=' + encodeURIComponent(path), {headers: {'X-Token': token}}); if (!r.ok) throw Error(await r.text()); return new Uint8Array(await r.arrayBuffer()) }
  async open(token, path, segs = []) { const srcs = [...new Set(segs.map(s => s.pdf))], [main, ...parts] = await Promise.all([path, ...srcs].map(p => Pdf.fetch(token, p))); await this.load({src: path, data: main}, segs, srcs.map((src, i) => ({src, data: parts[i]}))) }
  constructor(box, on) { this.box = box; this.on = on; this.zoom = 'w'; this.pages = []; this.gen = 0; this.tasks = []
    this.io = new IntersectionObserver(es => es.forEach(e => { const p = e.target._p; if (!p) return; p.vis = e.isIntersecting; p.vis ? this.draw(p) : this.drop(p) }), {root: box, rootMargin: '600px'})
    box.addEventListener('scroll', () => this.on.page(this.current()))
    new ResizeObserver(() => { clearTimeout(this.rt); this.rt = setTimeout(() => typeof this.zoom === 'string' && this.layout(), 120) }).observe(box)
    box.addEventListener('wheel', e => { if (e.ctrlKey) { e.preventDefault(); this.setZoom(this.scale * (e.deltaY < 0 ? 1.1 : 1 / 1.1)) } }, {passive: false})
    const at = e => { const el = e.target.closest?.('.pg'); if (!el) return; const r = el.getBoundingClientRect(), p = el._p; return {src: p.src, page: p.ln, x: (e.clientX - r.left) / this.scale, y: (e.clientY - r.top) / this.scale} }
    const click = e => { const q = at(e); q && this.on.click(q) }
    box.addEventListener('dblclick', click); box.addEventListener('click', e => e.ctrlKey && click(e))
    box.addEventListener('contextmenu', e => { e.preventDefault(); this.on.menu?.(e.clientX, e.clientY, at(e)) }) }
  async load(main, segs = [], parts = []) {
    const g = ++this.gen, tasks = [main, ...parts].map(x => lib.getDocument({data: x.data})), kill = l => l.forEach(t => t.destroy())
    let docs; try { docs = await Promise.all(tasks.map(t => t.promise)) } catch (e) { kill(tasks); throw e }
    if (g !== this.gen) return kill(tasks)
    const list = [], doc = docs[0], v = (await doc.getPage(1)).getViewport({scale: 1}), by = Object.fromEntries(parts.map((p, i) => [p.src, docs[i + 1]]))
    for (let i = 1; i <= doc.numPages; i++) { const s = segs.find(s => s.a <= i && i <= s.b); if (!s) list.push([doc, main.src, i]); else if (s.a === i) for (let k = 0; k < s.n; k++) list.push([by[s.pdf], s.pdf, s.from + k]) }
    if (g !== this.gen) return kill(tasks)
    const top = this.box.scrollTop, left = this.box.scrollLeft, keep = this.pages.length > 0, old = this.tasks, oldPages = this.pages
    this.tasks = tasks; this.io.disconnect()
    // trang khác khổ (bìa...) thì chỉnh lại sau
    this.pages = list.map(([doc, src, ln], i) => { const el = document.createElement('div'); el.className = 'pg'; const p = {n: i + 1, w: v.width, h: v.height, el, doc, src, ln}; el._p = p
      const o = oldPages[i]?.el.querySelector('canvas'); if (o) el.append(o); return p })
    this.box.replaceChildren(...this.pages.map(p => p.el)); this.layout()
    if (keep) { this.box.scrollTop = top; this.box.scrollLeft = left }
    this.pages.forEach(p => this.io.observe(p.el)); kill(old); this.on.page(this.current())
    this.fixSizes(g)
  }
  clear() { this.gen++; this.pages = []; this.scale = 0; this.box.replaceChildren() }
  async fixSizes(g) { let ch = false; for (const p of this.pages) { if (g !== this.gen) return; const q = await p.doc.getPage(p.ln).catch(() => null); if (!q || g !== this.gen) return
      const v = q.getViewport({scale: 1}); if (Math.abs(v.width - p.w) > 1 || Math.abs(v.height - p.h) > 1) { p.w = v.width; p.h = v.height; ch = true } } if (ch) this.layout() }
  layout() { if (!this.pages.length) return
    const p = this.pages[0], W = this.box.clientWidth, H = this.box.clientHeight, old = this.scale; if (!W) return
    const c = this.current(), pg = this.pages[c - 1], f = old ? (this.box.scrollTop - pg.el.offsetTop) / (pg.h * old) : 0
    this.scale = this.zoom === 'w' ? W / p.w : this.zoom === 'p' ? Math.min(W / p.w, H / p.h) : this.zoom
    this.scale = Math.max(.15, Math.min(6, this.scale))
    for (const q of this.pages) { q.el.style.width = q.w * this.scale + 'px'; q.el.style.height = q.h * this.scale + 'px' }
    if (old && old !== this.scale) this.box.scrollTop = pg.el.offsetTop + f * pg.h * this.scale
    for (const q of this.pages) if (q.vis) this.draw(q); this.on.page(c) }
  setZoom(z) { this.zoom = z; this.layout() }
  async draw(p) { const dpr = window.devicePixelRatio || 1, key = this.gen + '/' + this.scale + '/' + dpr
    if (p.key === key) return; p.key = key; p.task?.cancel()
    try { const pg = await p.doc.getPage(p.ln), vp = pg.getViewport({scale: this.scale * dpr}); if (p.key !== key) return
      const c = document.createElement('canvas'); c.width = vp.width; c.height = vp.height
      p.task = pg.render({canvas: c, viewport: vp}); await p.task.promise; if (p.key === key) { p.el.querySelectorAll('canvas').forEach(x => x.remove()); p.el.prepend(c) } } catch (e) { if (e?.name !== 'RenderingCancelledException') { p.key = null; console.error(e) } } }
  drop(p) { p.task?.cancel(); p.key = null; p.el.querySelectorAll('canvas').forEach(x => { x.width = 0; x.remove() }) }
  current() { const y = this.box.scrollTop + this.box.clientHeight / 3; let c = 1; for (const p of this.pages) if (p.el.offsetTop <= y) c = p.n; else break; return c }
  go(n) { const p = this.pages[Math.max(0, Math.min(this.pages.length, n) - 1)]; if (p) this.box.scrollTop = p.el.offsetTop }
  mark({src, page, x, y, w, h}) { const p = this.pages.find(p => p.src === src && p.ln === page); if (!p) return; const s = this.scale, d = document.createElement('div'); d.className = 'hl'
    Object.assign(d.style, {left: x * s - 3 + 'px', top: y * s - 2 + 'px', width: Math.min(w, p.w - x) * s + 6 + 'px', height: h * s + 4 + 'px'}); p.el.append(d); setTimeout(() => d.remove(), 2300)
    const t = p.el.offsetTop + y * s; if (t < this.box.scrollTop + 30 || t > this.box.scrollTop + this.box.clientHeight - 60) this.box.scrollTop = t - this.box.clientHeight / 3 }
}
