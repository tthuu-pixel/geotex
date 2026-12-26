#!/bin/bash
# Đóng gói GeoTex trên Linux: chương trình Windows + bộ cài + phien-ban.json. Kết quả ở thư mục ra/
set -euo pipefail
GOC=$(cd "$(dirname "$0")/.." && pwd); cd "$GOC"
VER=$(tr -d '[:space:]' < phien-ban.txt); RA="$GOC/ra"; mkdir -p "$RA/GeoTex"
TEX=$(ls tex-goc/tex-*.tar.xz | sort -V | tail -1)
[ -d "$RA/GeoTex/tex" ] || tar -xJf "$TEX" -C "$RA/GeoTex"
npm run -s build
sed "s/@VER@/$VER/g;s/@SO@/${VER//./,},0/g" dong-goi/app.rc.mau > app.rc
x86_64-w64-mingw32-windres --use-temp-file --preprocessor=cat app.rc -O coff -o rsrc_windows_amd64.syso
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o "$RA/GeoTex/GeoTex.exe" .
cp dong-goi/GIAY-PHEP.txt "$RA/GeoTex/"
makensis -V2 -DVER="$VER" -DGOC="$GOC" -DRA="$RA" dong-goi/bo-cai.nsi
cp "$RA/GeoTex/GeoTex.exe" "$RA/GeoTex.exe"
python3 - "$VER" "$RA" <<'P'
import sys,json,hashlib,os,re
v,ra=sys.argv[1:]
def a(n):
    b=open(f'{ra}/{n}','rb').read();return {'name':n,'sha256':hashlib.sha256(b).hexdigest(),'size':len(b)}
t=open('NHAT-KY.md',encoding='utf8').read();m=re.search(r'^## '+re.escape(v)+r'\b.*?\n(.*?)(?=^## |\Z)',t,re.S|re.M)
if not m: sys.exit(f'NHAT-KY.md chưa có mục "## {v}"')
notes=m[1].strip()
json.dump({'version':v,'tex':open(f'{ra}/GeoTex/tex/phien-ban.txt').read().strip(),'notes':notes,'exe':a('GeoTex.exe'),'setup':a(f'GeoTex-Setup-{v}.exe')},open(f'{ra}/phien-ban.json','w',encoding='utf8'),ensure_ascii=False,indent=1)
open(f'{ra}/ghi-chu.md','w',encoding='utf8').write(notes+f'\n\nTải `GeoTex-Setup-{v}.exe` rồi chạy. Máy đang có GeoTex 1.0.1 trở lên thì bấm nút Update ở góc dưới bên phải.\n')
P
ls -la "$RA"
