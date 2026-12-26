import os,re,shutil,glob
D='tex/';F='full/.TinyTeX/'
W=D+'bin/windows/';os.makedirs(W,exist_ok=True)
for f in os.listdir(D+'bin'):
    if f!='windows':os.remove(D+'bin/'+f)
for f in ['pdftex.exe','pdftex.dll','kpathsealibw64.dll','kpsewhich.exe','msvcr100.dll']:shutil.copy2('winx/TinyTeX/bin/windows/'+f,W+f)
have={os.path.basename(p) for p in glob.glob(D+'texmf-dist/fonts/**/*',recursive=True)}
v=D+'texmf-var/';m=v+'fonts/map/pdftex/updmap/';os.makedirs(m,exist_ok=True)
out=[]
for l in open(F+'texmf-var/fonts/map/pdftex/updmap/pdftex.map',encoding='latin1'):
    if l[0] in '%\n':continue
    r=re.findall(r'<<?\[?\s*([^\s"]+)',l)
    if all(x in have for x in r):out.append(l)
open(m+'pdftex.map','w',encoding='latin1',newline='\n').writelines(out);print('map',len(out))
c=v+'tex/generic/config/';os.makedirs(c,exist_ok=True)
open(c+'language.dat','w').write('english hyphen.tex\n=usenglish\n=USenglish\n=american\ndumylang dumyhyph.tex\nnohyphenation zerohyph.tex\n')
open(c+'language.def','w').write('%% e-TeX V2.2\n\\addlanguage{USenglish}{hyphen}{}{2}{3}\n\\uselanguage{USenglish}\n')
g=v+'tex/latex/geotex/';os.makedirs(g,exist_ok=True)
open(g+'geotex-compat.ltx','w').write(r'''% GeoTex: giu cac main viet cho TeX Live 2022 chay duoc tren ban moi
\makeatletter
\ExplSyntaxOn
\msg_redirect_name:nnn { fontawesome5 } { incompatible-version } { none }
\ExplSyntaxOff
\AddToHook{file/casio580x.sty/before}{%
  \let\gon@DRC\DeclareRobustCommand
  \def\gon@t{\mul10expk}%
  \def\DeclareRobustCommand#1{\def\gon@a{#1}%
    \ifx\gon@a\gon@t\def\gon@n{\def\mul10expk}\else\def\gon@n{\gon@DRC{#1}}\fi\gon@n}}
\AddToHook{file/casio580x.sty/after}{\let\DeclareRobustCommand\gon@DRC}
\makeatother
''')
open(g+'geotex.ini','w').write(r'''\input pdftexconfig.tex
\pdfoutput=1
\let\gondump\dump \let\dump\relax
\input latex.ltx
\input geotex-compat.ltx
\gondump
''')
open(D+'texmf.cnf','w').write('''TEXMFLOCAL = $SELFAUTOPARENT/texmf-local
TEXMFSYSVAR = $SELFAUTOPARENT/texmf-var
TEXMFVAR = $SELFAUTOPARENT/texmf-var
TEXMFSYSCONFIG = $SELFAUTOPARENT/texmf-config
TEXMFCONFIG = $SELFAUTOPARENT/texmf-config
TEXMFHOME = $SELFAUTOPARENT/goi-them
MKTEXPK = 0
MKTEXTFM = 0
MKTEXMF = 0
max_print_line = 10000
error_line = 254
half_error_line = 238
main_memory = 12000000
extra_mem_bot = 4000000
extra_mem_top = 4000000
pool_size = 9000000
string_vacancies = 90000
max_strings = 800000
hash_extra = 900000
buf_size = 4000000
save_size = 400000
stack_size = 20000
param_size = 60000
font_mem_size = 12000000
''')
os.makedirs(D+'goi-them/tex/latex',exist_ok=True)
def lsr(root):
    o=['% ls-R -- filename database for kpathsea; do not change this line.']
    for a,b,c in os.walk(root):
        b.sort();rel='.' if a==root else './'+os.path.relpath(a,root).replace(os.sep,'/')
        o+=['',rel+':']+sorted(b+[x for x in c if x!='ls-R'])
    open(root+'/ls-R','w',newline='\n').write('\n'.join(o)+'\n')
lsr(D+'texmf-dist');lsr(D+'texmf-var')
