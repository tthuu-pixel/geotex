# Chạy GeoTex thật trên Windows: cài, mở cửa sổ, dựng PDF, nhảy qua lại, báo lỗi, tự cập nhật.
import functools, http.server, json, os, pathlib, shutil, subprocess, sys, threading, time
from playwright.sync_api import sync_playwright

goc = pathlib.Path(__file__).resolve().parent.parent
ra, anh = goc / 'ra', goc / 'anh-thu'
anh.mkdir(exist_ok=True)
app = pathlib.Path(r'C:\GeoTex\GeoTex.exe')
setup = next(ra.glob('GeoTex-Setup-*.exe'))
ver = (goc / 'phien-ban.txt').read_text().strip()
mau = pathlib.Path(os.environ.get('RUNNER_TEMP', 'C:/Temp')) / 'Thư mục có dấu'
shutil.copytree(goc / 'tests/mau', mau, dirs_exist_ok=True)
main = mau / 'Bài thử số 1' / 'Đề ôn.tex'

subprocess.run([str(setup), '/S'], check=True, timeout=300)
assert app.exists(), 'bộ cài không tạo ra GeoTex.exe'
http.server.SimpleHTTPRequestHandler.log_message = lambda *a: None
srv = http.server.ThreadingHTTPServer(('127.0.0.1', 8899), functools.partial(http.server.SimpleHTTPRequestHandler, directory=str(ra / 'thu')))
threading.Thread(target=srv.serve_forever, daemon=True).start()
# chạy bằng quyền quản trị thì WebView2 bỏ qua biến môi trường, phải khai trong registry
subprocess.run(['reg', 'add', r'HKLM\SOFTWARE\Policies\Microsoft\Edge\WebView2\AdditionalBrowserArguments', '/v', 'GeoTex.exe', '/d', '--remote-debugging-port=9333 --remote-allow-origins=*', '/f'], check=True)
env = {**os.environ, 'GEOTEX_FEED': 'http://127.0.0.1:8899/'}
subprocess.Popen([str(app), str(main)], env=env)

def chup(ten):
    subprocess.run(['powershell', '-NoProfile', '-Command', "Add-Type -AssemblyName System.Windows.Forms,System.Drawing;$b=[Windows.Forms.Screen]::PrimaryScreen.Bounds;$i=New-Object Drawing.Bitmap $b.Width,$b.Height;[Drawing.Graphics]::FromImage($i).CopyFromScreen(0,0,0,0,$i.Size);$i.Save('%s')" % (anh / ten)])

def p_b(p): return p.chromium.connect_over_cdp('http://127.0.0.1:9333')

def noi(p):
    for _ in range(60):
        try:
            b = p.chromium.connect_over_cdp('http://127.0.0.1:9333')
            for pg in b.contexts[0].pages:
                if pg.url.startswith('http://127.0.0.1') and 'xem.html' not in pg.url:
                    pg.wait_for_function('window._t', timeout=20000)
                    return pg
        except Exception as e: loi = e
        time.sleep(1)
    chup('khong-mo-duoc.png')
    for c in ("Get-Process | ? {$_.ProcessName -match 'GeoTex|webview|edge'} | select Id,ProcessName,MainWindowTitle | ft -auto | out-string -width 200",
              "Get-ItemProperty 'HKLM:\\SOFTWARE\\WOW6432Node\\Microsoft\\EdgeUpdate\\Clients\\*' | select name,pv | ft -auto | out-string",
              "gci $env:APPDATA\\GeoTex,$env:LOCALAPPDATA\\GeoTex -recurse -depth 3 -ea 0 | select -first 30 FullName | ft -auto | out-string -width 200"):
        print(subprocess.run(['powershell', '-NoProfile', '-Command', c], capture_output=True, text=True, errors='replace').stdout)
    sys.exit(f'không nối được vào cửa sổ GeoTex: {loi}')

with sync_playwright() as p:
    pg = noi(p)
    loi = []
    pg.on('pageerror', lambda e: loi.append(str(e)))
    cho = lambda s, t=90000: pg.wait_for_function('s=>new RegExp(s).test(document.querySelector("#stMsg").textContent)', arg=s, timeout=t)
    trang = lambda n: pg.wait_for_function('n=>_t.pdf.pages.length===n&&document.querySelector("#pdf canvas")', arg=n, timeout=20000)
    pg.wait_for_function('_t.cur', timeout=15000)
    print('đã mở:', pg.evaluate('_t.cur.path'))
    pg.evaluate('_t.view.focus()'); pg.keyboard.press('F5'); cho('Dựng xong|Bản đủ đã xong, ')
    print(pg.inner_text('#stMsg'))
    trang(2)
    pg.evaluate('p=>_t.open(p)', str(main.parent / 'data' / 'Bài 2.tex')); pg.wait_for_timeout(500)
    pg.evaluate('()=>{const v=_t.view,l=v.state.doc.line(2);v.dispatch({selection:{anchor:l.from+3}});v.focus()}')
    pg.keyboard.press('F7'); pg.wait_for_timeout(700)
    assert pg.evaluate('_t.pdf.current()') == 2, 'F7 không đến trang 2'
    r = pg.evaluate('''async()=>{const T=location.hash.slice(1),R=_t.result,a=async(p,d)=>(await fetch('/api/'+p,{method:'POST',headers:{'X-Token':T},body:JSON.stringify(d)})).json();
      const f=await a('forward',{pdf:R.pdf,main:R.main,file:_t.cur.path,line:2});return a('inverse',{pdf:R.pdf,main:R.main,page:f.page,x:f.x+20,y:f.y+f.h/2})}''')
    print('PDF về bài:', r); assert r['file'].endswith('Bài 2.tex')
    chup('cua-so.png'); pg.screenshot(path=str(anh / 'giao-dien.png'))
    print('font:', pg.evaluate("[document.fonts.check('13px Consolas'),document.fonts.check('12px \"Segoe UI\"'),devicePixelRatio]"))
    pg.keyboard.press('Shift+F6'); cho('chỉ phần đang soạn'); trang(1)
    pg.evaluate("()=>_t.view.dispatch({changes:{from:_t.view.state.doc.length,insert:'\\n\\\\lenhsai'}})")
    pg.keyboard.press('F6'); cho('1 lỗi'); assert 'lenhsai' in pg.inner_text('#errs'); pg.screenshot(path=str(anh / 'bao-loi.png'))
    pg.keyboard.press('Control+z'); pg.keyboard.press('F5'); cho('Dựng xong|Bản đủ đã xong, ')
    pg.keyboard.press('F6'); cho('Đang dựng'); cho('Dựng xong|Bản đủ đã xong, ')  # bấm liền tay, không được bỏ qua phím
    # sách dài: sửa một bài thì chỉ dựng bài đó, bản đủ chạy nền
    sach = main.parent.parent / 'Sách dài'; (sach / 'data').mkdir(parents=True)
    hinh = '\\begin{tikzpicture}\n\\foreach \\i in {1,...,%d}{\\draw[rotate=\\i,line width=.1pt] (0,0) circle (1 and .5);\\fill[blue,opacity=.01] (\\i/900,0) circle (.2);}\n\\end{tikzpicture}'
    for i in range(1, 9): (sach / 'data' / f'Bài {i}.tex').write_text(f'\\section{{Bài số {i}}}\n\nNội dung $x={i}$.\n\n' + hinh % (2600 if i == 3 else 1300) + '\n\n\\newpage\nTrang hai của bài.\n', encoding='utf-8')
    dai = sach / 'Sách dài.tex'
    dai.write_text('\\documentclass[12pt]{article}\n\\usepackage[utf8]{vietnam}\n\\usepackage{amsmath,tikz}\n\\AddToHook{shipout/background}{\\begin{tikzpicture}[remember picture,overlay]\\fill[red] (current page.north west) rectangle ([yshift=-1cm]current page.north east);\\end{tikzpicture}}\n\\begin{document}\n' + ''.join(f'\\input{{data/Bài {i}}}\n\\clearpage\n' for i in range(1, 9)) + '\\end{document}\n', encoding='utf-8')
    pg.evaluate('p=>_t.open(p)', str(dai)); pg.wait_for_timeout(800); pg.evaluate('_t.view.focus()')
    pg.evaluate('document.querySelector("#stMsg").textContent=""'); pg.keyboard.press('F5'); cho('Dựng xong', 240000)
    # đầu trang (dải đỏ) phải có ngay từ lượt đầu, lúc lượt nền chưa xong
    pg.wait_for_function('''()=>{const c=_t.pdf.pages.length===16&&_t.pdf.pages[0].el.querySelector('canvas');if(!c)return false;const p=c.getContext('2d').getImageData(20,10,1,1).data;return p[0]>200&&p[1]<60}''', timeout=8000)
    assert pg.evaluate('!!_t.bg'), 'lượt nền xong quá sớm, phép thử đầu trang không còn ý nghĩa'; print('lượt đầu đã có đầu trang')
    cho('Bản đủ đã xong, ', 240000); print(pg.inner_text('#stMsg'), pg.inner_text('#msg').strip().splitlines()[-2:]); trang(16)
    # giữ Ctrl rê chuột vào \\input thì thành liên kết, bấm vào thì mở file
    pg.evaluate("()=>{const v=_t.view,l=v.state.doc.line(8);v.dispatch({selection:{anchor:0}});v.scrollDOM.scrollTop=0}")
    x = pg.evaluate("()=>{const v=_t.view,l=v.state.doc.line(8),c=v.coordsAtPos(l.from+14);return [c.left+2,(c.top+c.bottom)/2]}")
    pg.mouse.move(*x); pg.keyboard.down('Control'); pg.wait_for_selector('.cm-filelink', timeout=5000); print('liên kết:', pg.inner_text('.cm-filelink')); pg.screenshot(path=str(anh / 'lien-ket.png'))
    pg.mouse.click(*x); pg.keyboard.up('Control'); pg.wait_for_function("_t.cur.name==='Bài 2.tex'", timeout=8000)
    b3 = str(sach / 'data' / 'Bài 3.tex')
    for lan in (1, 2):
        pg.evaluate('p=>_t.open(p)', b3); pg.wait_for_timeout(500)
        pg.evaluate("()=>_t.view.dispatch({changes:{from:_t.view.state.doc.line(3).from,insert:'Thêm chữ. '}})")
        pg.evaluate('document.querySelector("#stMsg").textContent="";_t.view.focus()'); pg.keyboard.press('F5'); cho('Đã cập nhật Bài 3|Dựng xong|Không|lỗi'); print('sửa bài 3:', pg.inner_text('#stMsg'))
        assert 'Đã cập nhật Bài 3' in pg.inner_text('#stMsg'); trang(16); pg.wait_for_timeout(700); pg.screenshot(path=str(anh / f'sua-lan-{lan}.png'))
    # gợi ý lệnh
    pg.evaluate("()=>{const v=_t.view;v.dispatch({selection:{anchor:v.state.doc.length}});v.focus()}")
    goi = lambda t: (pg.keyboard.type(t, delay=40), pg.wait_for_selector('.cm-tooltip-autocomplete li', timeout=5000), pg.wait_for_timeout(200), pg.eval_on_selector_all('.cm-tooltip-autocomplete li', 'l=>l.slice(0,5).map(x=>x.innerText)'))[-1]
    x = goi('\\te'); print('gợi ý:', x); assert any('textbf' in i for i in x); pg.screenshot(path=str(anh / 'goi-y.png'))
    pg.keyboard.press('Escape'); pg.keyboard.press('Enter'); x = goi('/incl'); print('gợi ý:', x); assert 'include' in x[0]
    pg.keyboard.press('Escape'); pg.evaluate('p=>{const v=_t.view;const s=v.state.doc.toString();v.dispatch({changes:{from:s.lastIndexOf("\\\\te"),to:s.length}})}')
    # tách khung PDF, bấm chuột phải ở đó
    pg.click('button[title^="Windowed Viewer"]'); xem = None
    for _ in range(40):
        time.sleep(.5); xem = next((q for c in p_b(p).contexts for q in c.pages if 'xem.html' in q.url), None)
        if xem and xem.evaluate('window._x?.pdf.pages.length||0') == 16: break
    assert xem, 'không thấy cửa sổ PDF riêng'
    time.sleep(1); chup('tach-pdf.png'); xem.screenshot(path=str(anh / 'cua-so-pdf.png'))
    xem.evaluate('_x.pdf.go(9)'); xem.wait_for_timeout(800)
    h = xem.evaluate("()=>{const p=_x.pdf,r=p.pages[8].el.getBoundingClientRect();return [r.left+p.scale*160,r.top+p.scale*130]}")
    xem.mouse.click(*h, button='right'); xem.wait_for_timeout(300); xem.screenshot(path=str(anh / 'chuot-phai.png')); xem.mouse.click(*h); pg.wait_for_timeout(1500)
    print('chuột phải:', pg.evaluate('_t.cur.name'), pg.inner_text('#stLine')); assert pg.evaluate('_t.cur.name') == 'Bài 5.tex'
    xem.click('button[title^="Embedded Viewer"]'); pg.wait_for_function('!_t.tach&&_t.pdf.pages.length===16', timeout=15000)
    cho('Bản đủ đã xong, ', 240000)
    # tự cập nhật: để lại phần chưa lưu, phải còn sau khi mở lại
    pg.keyboard.press('Control+n'); pg.keyboard.type('chua luu 123'); pg.wait_for_timeout(300)
    pg.wait_for_function("!document.querySelector('#stUp').hidden", timeout=15000)
    pg.click('#stUp'); pg.wait_for_timeout(300); pg.screenshot(path=str(anh / 'cap-nhat.png')); pg.click('#modal .p')
    time.sleep(8)
    pg = noi(p); pg.wait_for_timeout(1500)
    moi = pg.evaluate("async()=>(await (await fetch('/api/init',{method:'POST',headers:{'X-Token':location.hash.slice(1)}})).json()).version")
    print('sau cập nhật:', ver, '->', moi); assert moi == '9.9.9'
    assert pg.evaluate("_t.docs.some(d=>d.dirty&&(d===_t.cur?_t.view.state:d.state).doc.toString().includes('chua luu 123'))"), 'mất phần chưa lưu'
    assert not loi, loi
subprocess.run(['taskkill', '/IM', 'GeoTex.exe', '/F'])
time.sleep(1)
subprocess.run([r'C:\GeoTex\GoCaiDat.exe', '/S', r'_?=C:\GeoTex'], timeout=120)
con = [str(x) for x in pathlib.Path(r'C:\GeoTex').rglob('*') if x.is_file() and x.name != 'GoCaiDat.exe']
print('còn lại sau khi gỡ:', con); assert not con
print('ĐẠT')
