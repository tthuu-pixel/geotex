# Ghi lại cách rút gọn bộ LaTeX từ TinyTeX-2 (TeX Live 2026). Danh sách gói suy ra từ các file .fls của những main hay dùng.
# Kết quả đã nén sẵn ở tex-1.tar.xz. Khi làm lại bộ LaTeX thì tăng số: tex-2.tar.xz và phien-ban.txt bên trong.
import re,os,glob,json,shutil
S='full/.TinyTeX/';D='tex/'
P={};DEP={};cur=None;sec=None
for l in open(S+'tlpkg/texlive.tlpdb',encoding='utf8'):
    l=l.rstrip('\n')
    if l.startswith('name '):cur=l[5:];P[cur]=[];DEP[cur]=[];sec=0
    elif l.startswith('depend '):DEP[cur].append(l[7:])
    elif l.startswith('runfiles'):sec=1
    elif l.startswith(' ') and sec:P[cur].append(l.split()[0].replace('RELOC/','texmf-dist/'))
    elif not l.startswith(' '):sec=0
own={f:p for p,v in P.items() if '.' not in p for f in v}
use={};un=set()
for d in ['b1/bh/main','b1/cd/main','b1/dt/main','b2/full','b2/gv','b3/CTST9HKII-Q1','b4/TKTS10-2526-TK-Titan','m/on','m/hk2']:
    for l in open(d+'.fls',encoding='utf8',errors='replace'):
        m=re.search(r'INPUT .*?(texmf-dist/\S+)',l)
        if m:
            p=own.get(m[1])
            (use.setdefault(p,set()).add(d) if p else un.add(m[1]))
base='''latex latex-fonts tools graphics graphics-cfg graphics-def amsmath amsfonts amscls cm hyphen-base kpathsea pdftex
 latexconfig tex-ini-files unicode-data l3kernel l3packages l3backend firstaid babel babel-english babel-vietnamese hyphen-english dehyph
 vntex pgf cm-super ec mylatexformat xkeyval etoolbox kvoptions ms xypic fp ulem cancel caption float wrapfig colortbl
 hyperref multirow booktabs mathtools bm extsizes framed subfig subcaption tasks soul lm-math pdfpages pdflscape eso-pic microtype preview standalone
 currfile filemod svn-prov adjustbox collectbox zref ifoddpage tabularray ninecolors siunitx xstring listofitems tabto-ltx fontaxes psnfss symbol zapfding rsfs wasysym stmaryrd'''.split()
sel=set(use)|{p for p in base if p in P}
sel-={'cm-super'}  # xu li rieng
st=list(use)+[p for p in base if p in P]
while st:
    for d in DEP.get(st.pop(),[]):
        if d.startswith(('collection-','scheme-')) or d not in P or '.' in d or d in sel or d=='cm-super':continue
        if d in('luatex','xetex','luahbtex','luaotfload','texlive.infra','tlshell','ghostscript','lm','tex-gyre','biber','texlive-scripts','dvips'):continue
        sel.add(d);st.append(d)
shutil.rmtree(D,ignore_errors=True)
bad=re.compile(r'fonts/(opentype|truetype)/|/(scripts|doc|source)/|\.(lua|otf|ttf)$|tex/(luatex|lualatex|xetex|xelatex|context)/')
keepcms=re.compile(r'/sf(rm|sl|ti|bx|bi|bl|cc|ss|si|so|sx|tt|st|it)\d+\.pfb$')
sz={};n=0
for p in sorted(sel|{'cm-super'}):
    for f in P[p]:
        if not f.startswith('texmf-dist/') or bad.search(f):continue
        if p=='cm-super' and f.endswith('.pfb') and not keepcms.search(f):continue
        s=S+f
        b=os.path.basename(f)
        if p in('lm','tex-gyre') and '/fonts/' in f and re.match(r'(l7x|qx|cs|texnansi)-',b):continue
        if p=='tex-gyre' and '/fonts/' in f and not re.search(r'q(ag|tm|hv)',b) and '/enc/' not in f and '/map/' not in f:continue
        if p=='lm' and '/afm/' in f or '/fonts/afm/' in f:continue
        if os.path.isfile(s):
            os.makedirs(os.path.dirname(D+f),exist_ok=True);shutil.copy2(s,D+f);k=os.path.getsize(s);sz[p]=sz.get(p,0)+k;n+=1
print('goi',len(sel),'file',n,'MB',round(sum(sz.values())/1e6,1),'| dung that',len(use))
print([(p,round(v/1e6,1)) for p,v in sorted(sz.items(),key=lambda x:-x[1])[:20]])
print('ngoai goi',un);print('khong co',[p for p in base if p not in P]);print('dung:',' '.join(sorted(use)))
