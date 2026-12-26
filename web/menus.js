// Lệnh LaTeX trong menu LaTeX, Math và các khung lệnh. | là chỗ đặt con trỏ, ↵ là xuống dòng.
const env = (l, body = '|') => l.split(' ').map(e => [`\\begin{${e}}`, `\\begin{${e}}↵\t${body}↵\\end{${e}}`])
const cs = (l, tail = '') => l.split(' ').map(c => ['\\' + c + (tail ? '{}' : ''), '\\' + c + (tail || ' ')])
const arg = (l, pre = '') => l.split(' ').map(c => [pre + c, '\\' + c + '{|}'])
const envm = l => l.split(' ').map(e => [`env ${e.replace('+', '')}${/^(equation|align|alignat|flalign|gather|multline|cases|split)\*?$/.test(e) && e !== 'equation' ? ' (amsmath)' : ''}`, `\\begin{${e}}↵\t|↵\\end{${e}}`])
const S = 0
export const latexMenu = [
  ['\\documentclass', '\\documentclass[12pt,a4paper]{|}'], ['\\usepackage{}', '\\usepackage{|}'], ['AMS packages', '\\usepackage{amsmath}↵\\usepackage{amssymb}↵\\usepackage{amsfonts}↵'], ['\\begin{document}', '\\begin{document}↵|↵\\end{document}'], ...arg('title author date').map(([a, b]) => ['\\' + a + '{}', b]), ['\\maketitle', '\\maketitle'], ['\\tableofcontents', '\\tableofcontents'],
  ['Sectioning', arg('part chapter section subsection subsubsection paragraph subparagraph part* chapter* section* subsection* subsubsection* paragraph* subparagraph*')],
  ['Environments', [...env('center flushleft flushright quote quotation verse verbatim'), ...env('table figure', '|↵\t\\caption{}'), ...env('titlepage')]],
  ['List Environments', [...env('itemize enumerate', '\\item |'), ...env('description', '\\item[|] '), ['\\begin{list}', '\\begin{list}{|}{}↵\t\\item ↵\\end{list}'], ['\\item', '\\item |', 'Ctrl+Shift+I']]],
  ['Boxes', [...arg('mbox'), ['makebox', '\\makebox[|]{}'], ...arg('fbox'), ['framebox', '\\framebox[|]{}'], ...arg('newsavebox'), ['sbox', '\\sbox{|}{}'], ['savebox', '\\savebox{|}{}'], ...arg('usebox'), ['raisebox', '\\raisebox{|}{}'], ['parbox', '\\parbox{|}{}'], ['\\begin{minipage}', '\\begin{minipage}{|\\linewidth}↵\t↵\\end{minipage}'], ['rule', '\\rule{|}{}']]],
  ['Font Styles', [['Emphasis - \\emph', '\\emph{|}', 'Ctrl+Shift+E'], ['Italics - \\textit', '\\textit{|}', 'Ctrl+I'], ['Slanted - \\textsl', '\\textsl{|}'], ['Boldface - \\textbf', '\\textbf{|}', 'Ctrl+B'], ['Typewriter - \\texttt', '\\texttt{|}', 'Ctrl+Shift+T'], ['Small Caps - \\textsc', '\\textsc{|}', 'Ctrl+Shift+C'], ['Sans Serif - \\textsf', '\\textsf{|}', 'Ctrl+Shift+A'], ['Underline - \\underline', '\\underline{|}']]],
  ['Font Sizes', 'tiny scriptsize footnotesize small normalsize large Large LARGE huge Huge'.split(' ').map(x => [x, `{\\${x} |}`])],
  ['Tabular Environment', [...env('tabbing'), ['\\begin{tabular}', '\\begin{tabular}{|}↵\t↵\\end{tabular}'], ['\\multicolumn', '\\multicolumn{|}{}{}'], ['\\multirow', '\\multirow{|}{*}{}'], ...cs('hline vline'), ['\\cline', '\\cline{|}']]],
  ['Horizontal Spacing', [...cs('space enspace quad qquad thinspace negthinspace'), ['\\hspace', '\\hspace{|}'], ...cs('hfill hrulefill dotfill')]],
  ['Vertical Spacing', [...cs('newpage linebreak pagebreak bigskip medskip smallskip'), ['\\vspace', '\\vspace{|}'], ...cs('vfill'), ['New line - \\\\', '\\\\↵', 'Ctrl+Enter']]],
  ['International Accents', [..."'`^\"~=.vuHrckbd"].map(c => [`\\${c}{}`, `\\${c}{|}`])],
  ['Input/Include Files', [['\\input{file}', '\\input{|}'], ['\\include{file}', '\\include{|}'], ['\\includeonly{filelist}', '\\includeonly{|}'], S, ['\\includegraphics{file}', '\\includegraphics{|}']]],
  ['Cross References', arg('label index cite footnote')], ['Bibliography', [['\\bibliographystyle{}', '\\bibliographystyle{|}'], ['\\addbibresource{}', '\\addbibresource{|}']]],
]
export const mathMenu = [
  ['Inline math - $...$', '$|$', 'Ctrl+Shift+M'], ['Inline math - \\(...\\)', '\\(|\\)'], ['Display math - \\[...\\]', '\\[|\\]', 'Alt+Shift+M'], ['Subscript - _{}', '_{|}', 'Ctrl+Shift+D'], ['Superscript - ^{}', '^{|}', 'Ctrl+Shift+U'], ['Fraction - \\frac{}{}', '\\frac{|}{}', 'Alt+Shift+F'], ['Fraction - \\dfrac{}{}', '\\dfrac{|}{}', 'Ctrl+Shift+F'], ['Square Root - \\sqrt{}', '\\sqrt{|}', 'Ctrl+Shift+Q'], ['\\left', '\\left ', 'Ctrl+Shift+L'], ['\\right', '\\right ', 'Ctrl+Shift+R'], ['\\begin{array}...\\end{array}', '\\begin{array}{|}↵\t↵\\end{array}'],
  ['Math Equations', [...envm('equation align alignat flalign gather multline'), S, ...envm('equation* align* alignat* flalign* gather* multline*'), S, ...envm('cases split')]],
  ['Math Functions', cs('arccos arcsin arctan cos cosh cot coth csc deg det dim exp gcd hom inf ker lg lim liminf limsup ln log max min sec sin sinh sup tan tanh')],
  ['Math Font Styles', [['Roman', 'mathrm'], ['Italic', 'mathit'], ['Bold', 'mathbf'], ['Sans Serif', 'mathsf'], ['Typewriter', 'mathtt'], ['Calligraphic', 'mathcal'], ['Blackboard Bold', 'mathbb'], ['Fraktur', 'mathfrak']].map(([n, c]) => [`${n} - \\${c}{}`, `\\${c}{|}`])],
  ['Math Stacking Symbols', [...arg('overline underline overbrace underbrace overleftarrow overrightarrow', '\\'), ...['stackrel', 'overset', 'underset'].map(c => ['\\' + c, `\\${c}{|}{}`])]],
  ['Math Accents', arg('acute grave tilde bar vec hat check breve dot ddot').map(([a, b]) => ['\\' + a + '{}', b])],
  ['Math Spaces', [['Negative - \\!', '\\!'], ['Thin - \\,', '\\,'], ['Medium - \\:', '\\:'], ['Thick - \\;', '\\;'], ['Interword - \\ ', '\\ '], ['One quad - \\quad', '\\quad '], ['Two quads - \\qquad', '\\qquad ']]],
]
export const wizards = [
  ['Quick Tabular...', '\\begin{tabular}{*{3}{c}}↵\t|&&\\\\ \\hline↵\t&&\\\\↵\\end{tabular}'], ['Quick Tabbing...', '\\begin{tabbing}↵\t|\\=\\=\\\\↵\\end{tabbing}'], ['Quick Array...', '\\begin{array}{ccc}↵\t|&&\\\\↵\t&&↵\\end{array}'], ['Insert Graphic...', '\\begin{center}↵\t\\includegraphics[width=0.7\\linewidth]{|}↵\\end{center}']]
export const bib = 'article inproceedings book manual mastersthesis phdthesis techreport misc'.split(' ').map(t => ['@' + t, `@${t}{|,↵\tauthor = {},↵\ttitle = {},↵\tyear = {},↵}`])
export const panels = {
  brackets: ['Left/Right Brackets', ['\\left( | \\right)', '\\left[ | \\right]', '\\left\\{ | \\right\\}', '\\left\\langle | \\right\\rangle', '\\left| | \\right|', '\\left\\{ | \\right.', '\\left[ | \\right.']],
  ps: ['PSTricks Commands', ['\\begin{pspicture}(|,)↵\\end{pspicture}', '\\psline(|)()', '\\psframe(|)()', '\\pscircle(|){}', '\\psarc(|){}{}{}', '\\psdots(|)', '\\rput(|){}', '\\uput{}[|](){}', '\\psaxes(|)()()', '\\psplot{|}{}{}']],
  mp: ['MetaPost Commands', ['beginfig(|);↵endfig;', 'draw |;', 'drawarrow |;', 'fill |;', 'label(btex | etex, );', 'dotlabel.top(|, );', 'pickup pencircle scaled |;', 'for i=|: ↵endfor']],
  tz: ['TikZ Commands', ['\\begin{tikzpicture}↵\t|↵\\end{tikzpicture}', '\\begin{scope}↵\t|↵\\end{scope}', '\\draw (|) -- ();', '\\path (|) coordinate ();', '\\coordinate (|) at ();', '\\node at (|) {};', '\\fill (|) circle (1pt);', '\\draw (|) circle ();', '\\draw (|) rectangle ();', '\\draw (|) arc (::);', '\\draw plot[domain=|:,samples=100] (\\x,{});', '\\foreach \\x in {|} {};', '\\foreach \\x/\\g in {A/90,B/180,C/0} \\draw[fill=black] (\\x) circle (.03)+(\\g:.3) node{$\\x$};', '\\pic[draw,angle radius=8pt]{angle=|----};', '\\clip (|) rectangle ();', '\\usetikzlibrary{|}']],
  as: ['Asymptote Commands', ['\\begin{asy}↵\t|↵\\end{asy}', 'draw(|--);', 'fill(|);', 'dot(|);', 'label("$|$",);', 'size(|);', 'import graph;', 'import geometry;']],
  beamer: ['Beamer Commands', ['\\begin{frame}{|}↵\t↵\\end{frame}', '\\begin{block}{|}↵\t↵\\end{block}', '\\begin{columns}↵\t\\begin{column}{0.5\\textwidth}↵\t\t|↵\t\\end{column}↵\\end{columns}', '\\pause', '\\onslide<|>{}', '\\only<|>{}', '\\alert{|}', '\\usetheme{|}']],
  xy: ['XY Commands', ['\\xymatrix{↵\t| & \\\\↵\t & ↵}', '\\ar[r]^{|}', '\\ar[d]_{|}', '\\ar[dr]|{|}', '\\xybox{|}']],
}
