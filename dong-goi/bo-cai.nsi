Unicode true
!include MUI2.nsh
Name "GeoTex"
OutFile "${RA}/GeoTex-Setup-${VER}.exe"
InstallDir "C:\GeoTex"
RequestExecutionLevel user
SetCompressor /SOLID /FINAL lzma
SetCompressorDictSize 64
!define MUI_ICON "${GOC}/dong-goi/icon.ico"
!define MUI_UNICON "${GOC}/dong-goi/icon.ico"
!define MUI_DIRECTORYPAGE_TEXT_TOP "Chọn thư mục cài. Đường dẫn không được có dấu tiếng Việt."
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\GeoTex.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Mở GeoTex"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "Vietnamese"
VIProductVersion "${VER}.0"
VIAddVersionKey /LANG=${LANG_VIETNAMESE} "ProductName" "GeoTex"
VIAddVersionKey /LANG=${LANG_VIETNAMESE} "FileDescription" "Bộ cài GeoTex"
VIAddVersionKey /LANG=${LANG_VIETNAMESE} "FileVersion" "${VER}"
VIAddVersionKey /LANG=${LANG_VIETNAMESE} "LegalCopyright" "GeoTex"
Section
  SetOutPath "$INSTDIR"
  IfFileExists "$INSTDIR\GeoTex.exe" 0 +3
  ClearErrors
  RMDir /r "$INSTDIR\tex\texmf-dist"
  File /r "${RA}/GeoTex/*.*"
  ; go ban ten cu (TeXGon), giu goi da them
  ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\TeXGon" "DisplayIcon"
  StrCmp $0 "" xong
  GetFullPathName $1 "$0\.."
  IfFileExists "$1\GoCaiDat.exe" 0 xong
  CopyFiles /SILENT "$1\tex\goi-them\*.*" "$INSTDIR\tex\goi-them"
  ExecWait '"$1\GoCaiDat.exe" /S _?=$1'
  Delete "$1\GoCaiDat.exe"
  RMDir "$1"
  xong:
  WriteUninstaller "$INSTDIR\GoCaiDat.exe"
  CreateShortcut "$DESKTOP\GeoTex.lnk" "$INSTDIR\GeoTex.exe"
  CreateShortcut "$SMPROGRAMS\GeoTex.lnk" "$INSTDIR\GeoTex.exe"
  WriteRegStr HKCU "Software\Classes\Applications\GeoTex.exe\shell\open\command" "" '"$INSTDIR\GeoTex.exe" "%1"'
  WriteRegStr HKCU "Software\Classes\Applications\GeoTex.exe\SupportedTypes" ".tex" ""
  WriteRegStr HKCU "Software\Classes\.tex\OpenWithList\GeoTex.exe" "" ""
  !define U "Software\Microsoft\Windows\CurrentVersion\Uninstall\GeoTex"
  WriteRegStr HKCU "${U}" "DisplayName" "GeoTex"
  WriteRegStr HKCU "${U}" "DisplayVersion" "${VER}"
  WriteRegStr HKCU "${U}" "DisplayIcon" "$INSTDIR\GeoTex.exe"
  WriteRegStr HKCU "${U}" "UninstallString" '"$INSTDIR\GoCaiDat.exe"'
  WriteRegDWORD HKCU "${U}" "EstimatedSize" 135000
SectionEnd
Section "Uninstall"
  Delete "$INSTDIR\GeoTex.exe"
  Delete "$INSTDIR\GIAY-PHEP.txt"
  RMDir /r "$INSTDIR\tex\bin"
  RMDir /r "$INSTDIR\tex\texmf-dist"
  RMDir /r "$INSTDIR\tex\texmf-var"
  RMDir /r "$INSTDIR\tex\tam"
  Delete "$INSTDIR\tex\texmf.cnf"
  Delete "$INSTDIR\tex\phien-ban.txt"
  Delete "$INSTDIR\GeoTex.cu.exe"
  Delete "$INSTDIR\tex\goi-them\DOC.txt"
  RMDir "$INSTDIR\tex\goi-them\tex\latex"
  RMDir "$INSTDIR\tex\goi-them\tex"
  RMDir "$INSTDIR\tex\goi-them"
  RMDir "$INSTDIR\tex"
  Delete "$INSTDIR\GoCaiDat.exe"
  RMDir "$INSTDIR"
  Delete "$DESKTOP\GeoTex.lnk"
  Delete "$SMPROGRAMS\GeoTex.lnk"
  DeleteRegKey HKCU "Software\Classes\Applications\GeoTex.exe"
  DeleteRegKey HKCU "Software\Classes\.tex\OpenWithList\GeoTex.exe"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\GeoTex"
SectionEnd
