// Tô màu theo quy tắc của TeXstudio, gợi ý lệnh và mẫu chèn
import {StreamLanguage, foldService} from '@codemirror/language'
import {snippetCompletion as sc} from '@codemirror/autocomplete'
import {Tag} from '@lezer/highlight'

export const names = ['c', 'cb', 'mg', 'td', 'k', 'x', 'e', 'g', 's', 'md', 'mt', 'mk', 'a', 'v']
export const tag = Object.fromEntries(names.map(n => [n, Tag.define()]))
const structure = /^\\(part|chapter|section|subsection|subsubsection|paragraph|subparagraph|par)(?![a-zA-Z@])/
const mathEnv = /^(math|displaymath|equation|align|alignat|flalign|gather|multline|eqnarray|dmath)\*?$/
const green = /^\\(documentclass|usepackage|RequirePackage|ref|eqref|pageref|autoref|label|cite|citep|citet|bibliography)(?![a-zA-Z@])/
export const latex = StreamLanguage.define({
  name: 'latex', startState: () => ({m: '', c: 0, env: 0, end: 0, g: 0, d: 0, b: -1, verb: ''}),
  copyState: s => ({...s}),
  token(st, s) {
    if (st.sol()) { s.c = 0; if (s.g === 1) s.g = 0 }
    if (s.verb) { if (st.match(new RegExp('^\\\\end\\{' + s.verb + '\\}'), false)) s.verb = ''; else { st.next(); st.match(/^[^\\]+/); return 'v' } }
    if (s.c) { if (st.match(structure)) return 'cb'; st.next(); st.match(/^[^\\]+/); return s.c === 2 ? 'mg' : s.c === 3 ? 'td' : 'c' }
    if (s.env) { // \begin{tên}
      if (s.env === 1) { s.env = 2; st.next(); return 'x' }
      if (s.env === 2) { const m = st.match(/^[^}]*/); s.env = 3; const n = m[0]; if (mathEnv.test(n)) s.m = s.end ? '' : n; if (!s.end && /^(verbatim|lstlisting|verbatim\*)$/.test(n)) s.nv = n.replace('*', '\\*'); if (n) return 'e' }
      if (s.env === 3) { s.env = 0; if (s.nv) { s.verb = s.nv; s.nv = '' } if (st.eat('}')) return 'x' }
    }
    const ch = st.peek()
    if (ch === '%') { s.c = st.match(/^%\s?!\s?(TeX|BIB)/i, false) ? 2 : st.match(/^%\s*TODO/i, false) ? 3 : 1; st.next(); st.match(/^[^\\]+/); return s.c === 2 ? 'mg' : s.c === 3 ? 'td' : 'c' }
    const in_ = s.b >= 0 ? 's' : null
    if (ch === '\\') {
      let m
      if ((m = st.match(/^\\(begin|end)(?=\{)/))) { s.env = 1; s.end = m[1] === 'end' ? 1 : 0; return 'x' }
      if ((m = st.match(structure))) { if (m[1] !== 'par') s.sb = 1; return 'x' }
      if (st.match(green, false)) { st.match(/^\\[a-zA-Z]+/); s.g = 1; return s.m ? 'mk' : 'k' }
      if (st.match(/^\\[([]/)) { s.m = '\\'; return 'md' }
      if (st.match(/^\\[)\]]/)) { s.m = ''; return 'md' }
      if (st.match(/^\\verb\*?([^a-zA-Z\s])/, false)) { const q = st.match(/^\\verb\*?/) && st.next(); st.skipTo(q); st.next(); return 'v' }
      if (st.match(/^\\[a-zA-Z@]+\*?/) || st.match(/^\\./)) return s.m ? 'mk' : 'k'
      st.next(); return s.m ? 'mk' : 'k'
    }
    if (ch === '$') { const dbl = st.match('$$') || !st.next(); s.m = s.m ? '' : '$'; return 'md' }
    if (ch === '{') { st.next(); s.d++; if (s.sb) { s.sb = 0; s.b = s.d } if (s.g === 1) s.g = 2 + s.d; return s.m ? 'mt' : null }
    if (ch === '}') { st.next(); if (s.b === s.d) s.b = -1; if (s.g === 2 + s.d) s.g = 0; s.d = Math.max(0, s.d - 1); return s.m ? 'mt' : null }
    if (ch === '&') { st.next(); return 'a' }
    if (s.g === 1 && ch === '[') { st.match(/^\[[^\]]*\]?/); return null }
    st.next(); st.match(/^[^\\%${}&\[]+/)
    return s.m ? 'mt' : s.g > 1 ? 'g' : in_
  },
  tokenTable: tag, languageData: {commentTokens: {line: '%'}, closeBrackets: {brackets: ['(', '[', '{', '$']}},
})

const lv = ['part', 'chapter', 'section', 'subsection', 'subsubsection', 'paragraph', 'subparagraph'], sec = /\\(part|chapter|section|subsection|subsubsection|paragraph|subparagraph)(?![a-zA-Z@])/
export const folding = foldService.of((st, from, to) => {
  const D = st.doc, t0 = D.sliceString(from, to), code = t => t.replace(/(^|[^\\])%.*/, '$1'), first = D.lineAt(from).number, max = Math.min(D.lines, first + 4000), m = /^\s*\\begin\{([^}]+)\}/.exec(t0)
  if (m) { let d = 0
    for (let n = first; n <= max; n++) { const l = D.line(n); for (const k of code(l.text).matchAll(/\\(begin|end)\{([^}]+)\}/g)) if (k[2] === m[1]) d += k[1] === 'begin' ? 1 : -1
      if (d <= 0) return l.from > to ? {from: to, to: l.from - 1} : null } return null }
  const s = sec.exec(t0)
  if (s && !/\\(re)?newcommand|\\titleformat/.test(t0)) { const L = lv.indexOf(s[1]); for (let n = first + 1; n <= max; n++) { const x = sec.exec(D.line(n).text); if ((x && lv.indexOf(x[1]) <= L) || /\\end\{document\}/.test(D.line(n).text)) return D.line(n).from - 1 > to ? {from: to, to: D.line(n).from - 1} : null } return D.lines > first && max === D.lines ? {from: to, to: D.length} : null }
  let d = 0; for (const c of code(t0).replace(/\\[{}]/g, '')) d += c === '{' ? 1 : c === '}' ? -1 : 0
  if (d > 0) for (let n = first + 1; n <= max; n++) { const l = D.line(n); for (const c of code(l.text).replace(/\\[{}]/g, '')) d += c === '{' ? 1 : c === '}' ? -1 : 0; if (d <= 0) return l.from - 1 > to ? {from: to, to: l.from - 1} : null }
  return null
})

const plain = `alpha beta gamma delta varepsilon varphi pi omega Delta Omega Rightarrow Leftrightarrow Leftarrow rightarrow leq geq le ge ne neq approx equiv sim backsim cdot times div pm mp in notin subset subseteq cup cap varnothing emptyset infty perp parallel angle triangle widehat overline overrightarrow vec sin cos tan cot log ln max min sum prod int lim displaystyle limits quad qquad ldots dots cdots left right circ degree centering noindent newpage clearpage pagebreak par medskip bigskip smallskip vspace hspace textbf textit underline textcolor color MakeUppercase bfseries itshape sffamily small footnotesize large Large item hfill linewidth textwidth True dongkebt dongkeex dongkevd tatloigiaibt tatloigiaiex tatloigiaivd hienthiloigiaibt hienthiloigiaiex hienthiloigiaivd hienthiloigiai andapan hiendapan bangdapan baitap immini immini* choice choiceTF shortans loigiai heva hoac dethi deontap ind inden phan ngat vv draw path node coordinate foreach fill pic clip usetikzlibrary usepackage documentclass newcommand renewcommand def setcounter addtocounter label ref eqref includegraphics input include`.split(' ')
const snip = [
  ['\\frac', '\\frac{${tử}}{${mẫu}}${}'], ['\\dfrac', '\\dfrac{${tử}}{${mẫu}}${}'], ['\\sqrt', '\\sqrt{${}}'], ['\\sqrt[n]', '\\sqrt[${1:3}]{${}}'],
  ['\\widehat{}', '\\widehat{${ABC}}${}'], ['\\overline{}', '\\overline{${}}'], ['\\heva{}', '\\heva{&${}\\\\ &${}}'], ['\\hoac{}', '\\hoac{&${}\\\\ &${}}'],
  ['\\textbf{}', '\\textbf{${}}'], ['\\textit{}', '\\textit{${}}'], ['\\section{}', '\\section{${Tên bài}}\n${}'], ['\\subsection{}', '\\subsection{${Tên mục}}\n${}'],
  ['\\loigiai{}', '\\loigiai{\n\t${}\n}'], ['\\choice', '\\choice\n{${}}\n{${}}\n{${}}\n{${}}'], ['\\immini{}{}', '\\immini{\n\t${}\n}{\n\t${}\n}'], ['\\input{}', '\\input{data/${}}'], ['\\includegraphics', '\\includegraphics[width=${5cm}]{${}}'],
]
export const envs = {
  ex: ['Câu trắc nghiệm (ex)', '\\begin{ex}\n\t${Nội dung câu hỏi}\n\t\\choice\n\t{\\True ${}}\n\t{${}}\n\t{${}}\n\t{${}}\n\t\\loigiai{\n\t\t${}\n\t}\n\\end{ex}\n'],
  bt: ['Bài tự luận (bt)', '\\begin{bt}\n\t${Đề bài}\n\t\\begin{enumerate}\n\t\t\\item ${}\n\t\t\\item ${}\n\t\\end{enumerate}\n\t\\loigiai{\n\t\t${}\n\t}\n\\end{bt}\n'],
  vd: ['Ví dụ (vd)', '\\begin{vd}\n\t${Đề ví dụ}\n\t\\loigiai{\n\t\t${}\n\t}\n\\end{vd}\n'],
  dang: ['Dạng toán (dang)', '\\begin{dang}{${Tên dạng}}\n\t${Phương pháp giải}\n\\end{dang}\n'],
  tomtat: ['Tóm tắt lí thuyết (tomtat)', '\\begin{tomtat}\n\t${}\n\\end{tomtat}\n'],
  luuy: ['Lưu ý (luuy)', '\\begin{luuy}\n\t${}\n\\end{luuy}\n'], nx: ['Nhận xét (nx)', '\\begin{nx}\n\t${}\n\\end{nx}\n'],
  enumerate: ['Danh sách a), b), c)', '\\begin{enumerate}\n\t\\item ${}\n\t\\item ${}\n\\end{enumerate}\n'], itemize: ['Danh sách chấm tròn', '\\begin{itemize}\n\t\\item ${}\n\\end{itemize}\n'],
  multicols: ['Ý xếp nhiều cột', '\\begin{multicols}{${1:2}}\n\t\\begin{enumerate}\n\t\t\\item ${}\n\t\t\\item ${}\n\t\\end{enumerate}\n\\end{multicols}\n'],
  tikzpicture: ['Hình TikZ', '\\begin{tikzpicture}[scale=1,font=\\footnotesize,line join=round,line cap=round,>=stealth]\n\t${}\n\\end{tikzpicture}\n'],
  aligned: ['Biến đổi canh dấu =', '$\\begin{aligned}[t]\n\t${A}&=${}\\\\\n\t&=${}\n\\end{aligned}$'],
  tabular: ['Bảng', '\\begin{tabular}{|c|c|c|}\n\t\\hline\n\t${} & ${} & ${}\\\\ \\hline\n\t${} & ${} & ${}\\\\ \\hline\n\\end{tabular}\n'],
  center: ['Canh giữa', '\\begin{center}\n\t${}\n\\end{center}\n'],
}
const opts = [
  ...plain.map(c => ({label: '\\' + c, type: 'keyword'})),
  ...snip.map(([l, t]) => sc(t, {label: l, type: 'function', boost: 1})),
  ...Object.entries(envs).map(([k, [d, t]]) => sc(t, {label: '\\begin{' + k + '}', detail: d, type: 'class', boost: 2})),
]
const envNames = [...Object.keys(envs), 'note', 'align*', 'equation*', 'cases', 'minipage', 'tcolorbox', 'scope', 'axis', 'document', 'yy', 'listEX', 'enumEX']
export function complete(ctx) {
  let m = ctx.matchBefore(/\\(begin|end)\{[\w*]*/)
  if (m) {
    const p = m.from + m.text.indexOf('{') + 1
    if (m.text.startsWith('\\end')) { const o = openEnv(ctx.state, m.from); return {from: p, options: (o ? [o] : envNames).map(label => ({label, type: 'class'}))} }
    return {from: p, options: envNames.map(label => ({label, type: 'class', apply: (v, c, a, b) => {
      const after = v.state.sliceDoc(b, b + 1) === '}' ? 1 : 0, ind = /^\s*/.exec(v.state.doc.lineAt(a).text)[0]
      v.dispatch({changes: {from: a, to: b + after, insert: `${label}}\n${ind}\t\n${ind}\\end{${label}}`}, selection: {anchor: a + label.length + 2 + ind.length + 1}})
    }})), validFor: /^[\w*]*$/}
  }
  m = ctx.matchBefore(/\\[a-zA-Z*]*/)
  if (!m || (m.text.length < 3 && !ctx.explicit)) return null
  const seen = new Set(opts.map(o => o.label)), own = []
  for (const k of ctx.state.sliceDoc(0, 400000).matchAll(/\\[a-zA-Z]{3,}/g)) if (!seen.has(k[0]) && k.index !== m.from) { seen.add(k[0]); own.push({label: k[0], type: 'variable', boost: -1}) }
  return {from: m.from, options: opts.concat(own), validFor: /^\\[a-zA-Z*]*$/}
}
export function openEnv(st, pos) {
  const s = []
  for (const k of st.sliceDoc(0, pos).replace(/(^|[^\\])%.*/g, x => x[0] === '%' ? ' '.repeat(x.length) : x[0] + ' '.repeat(x.length - 1)).matchAll(/\\(begin|end)\{([^}]+)\}/g))
    k[1] === 'begin' ? s.push(k[2]) : s.at(-1) === k[2] && s.pop()
  return s.at(-1)
}
export const symbols = [
  ['Quan hệ', [['≤', '\\leq'], ['≥', '\\geq'], ['≠', '\\neq'], ['≈', '\\approx'], ['≡', '\\equiv'], ['∽', '\\backsim'], ['⊥', '\\perp'], ['∥', '\\parallel'], ['∈', '\\in'], ['∉', '\\notin'], ['⊂', '\\subset'], ['∪', '\\cup'], ['∩', '\\cap'], ['∅', '\\varnothing']]],
  ['Mũi tên', [['⇒', '\\Rightarrow'], ['⇔', '\\Leftrightarrow'], ['→', '\\rightarrow'], ['⇐', '\\Leftarrow'], ['↦', '\\mapsto']]],
  ['Phép tính', [['·', '\\cdot'], ['×', '\\times'], ['÷', '\\div'], ['±', '\\pm'], ['√', '\\sqrt{}'], ['∛', '\\sqrt[3]{}'], ['½', '\\dfrac{}{}'], ['x²', '^2'], ['xₙ', '_{}'], ['∞', '\\infty'], ['∑', '\\sum'], ['∫', '\\int']]],
  ['Hình học', [['△', '\\triangle'], ['∠', '\\widehat{}'], ['°', '^\\circ'], ['‾', '\\overline{}'], ['⃗', '\\overrightarrow{}'], ['⌒', '\\wideparen{}']]],
  ['Chữ Hi Lạp', [['α', '\\alpha'], ['β', '\\beta'], ['γ', '\\gamma'], ['δ', '\\delta'], ['ε', '\\varepsilon'], ['φ', '\\varphi'], ['π', '\\pi'], ['ω', '\\omega'], ['Δ', '\\Delta'], ['Ω', '\\Omega']]],
  ['Tập số', [['ℝ', '\\mathbb{R}'], ['ℤ', '\\mathbb{Z}'], ['ℕ', '\\mathbb{N}'], ['ℚ', '\\mathbb{Q}']]],
]
