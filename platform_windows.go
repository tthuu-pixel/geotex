package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	comdlg   = syscall.NewLazyDLL("comdlg32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	mainHwnd uintptr
	mainWin  webview2.WebView
)

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func fatalBox(s string) {
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(u16(s))), uintptr(unsafe.Pointer(u16("GeoTex"))), 0x10)
}

func hideWindow(c *exec.Cmd, low bool) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if low { // chạy nền nhường máy cho việc soạn
		c.SysProcAttr.CreationFlags |= 0x4000
	}
}

func focusWindow() {
	if mainHwnd != 0 {
		if r, _, _ := user32.NewProc("IsIconic").Call(mainHwnd); r != 0 {
			user32.NewProc("ShowWindow").Call(mainHwnd, 9)
		}
		user32.NewProc("SetForegroundWindow").Call(mainHwnd)
	}
}

func shellOpen(p string) error {
	shell32.NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(p))), 0, 0, 1)
	return nil
}

type openFileName struct {
	size                       uint32
	owner, inst                uintptr
	filter, customFilter       *uint16
	maxCustom, filterIndex     uint32
	file                       *uint16
	maxFile                    uint32
	fileTitle                  *uint16
	maxFileTitle               uint32
	initialDir, title          *uint16
	flags                      uint32
	fileOffset, fileExt        uint16
	defExt                     *uint16
	custData, hook, tmpl, resv uintptr
	dwReserved, flagsEx        uint32
}

func fileDialog(kind, dir, name string) []string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	filter := "File LaTeX (*.tex)\x00*.tex;*.sty;*.cls;*.ltx;*.bib;*.md;*.txt\x00Tất cả\x00*.*\x00\x00"
	if kind == "exe" {
		filter = "pdflatex.exe\x00pdflatex.exe\x00\x00"
	}
	var fl []uint16
	for _, part := range strings.SplitAfter(filter, "\x00") {
		if part = strings.TrimSuffix(part, "\x00"); part != "" {
			x, _ := syscall.UTF16FromString(part)
			fl = append(fl, x...)
		}
	}
	fl = append(fl, 0)
	buf := make([]uint16, 32768)
	if kind == "save" {
		n, _ := syscall.UTF16FromString(name)
		copy(buf, n)
	}
	o := openFileName{owner: mainHwnd, filter: &fl[0], filterIndex: 1, file: &buf[0], maxFile: uint32(len(buf)), defExt: u16("tex")}
	if dir != "" {
		o.initialDir = u16(dir)
	}
	o.size = uint32(unsafe.Sizeof(o))
	o.flags = 0x80000 | 0x8 | 0x800 // EXPLORER | NOCHANGEDIR | PATHMUSTEXIST
	fn := "GetOpenFileNameW"
	switch kind {
	case "save":
		fn = "GetSaveFileNameW"
		o.flags |= 0x2
	case "exe":
		o.flags |= 0x1000
	default:
		o.flags |= 0x1000 | 0x200
	}
	r, _, _ := comdlg.NewProc(fn).Call(uintptr(unsafe.Pointer(&o)))
	if r == 0 {
		return []string{}
	}
	var parts []string
	for i := 0; i < len(buf) && buf[i] != 0; {
		j := i
		for buf[j] != 0 {
			j++
		}
		parts = append(parts, syscall.UTF16ToString(buf[i:j]))
		i = j + 1
	}
	if len(parts) == 1 {
		return parts
	}
	out := []string{}
	for _, p := range parts[1:] {
		out = append(out, filepath.Join(parts[0], p))
	}
	return out
}

func runWindow(url string) {
	runtime.LockOSThread()
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus:     true,
		DataPath:      filepath.Join(os.Getenv("LOCALAPPDATA"), "GeoTex", "web"),
		WindowOptions: webview2.WindowOptions{Title: "GeoTex", Width: 1360, Height: 820, IconId: 1, Center: true},
	})
	if w == nil {
		// máy chưa có WebView2: mở bằng Edge ở dạng cửa sổ riêng
		prof := "--user-data-dir=" + filepath.Join(os.Getenv("LOCALAPPDATA"), "GeoTex", "edge")
		for _, b := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles")} {
			e := filepath.Join(b, `Microsoft\Edge\Application\msedge.exe`)
			if _, err := os.Stat(e); err == nil {
				if exec.Command(e, "--app="+url, prof).Run() == nil {
					return
				}
			}
		}
		fatalBox("Máy chưa có Microsoft Edge WebView2 Runtime. Cài gói này từ trang của Microsoft rồi mở lại GeoTex.")
		return
	}
	defer w.Destroy()
	mainWin = w
	if f := filepath.Join(dataDir, "ban-da-chay.txt"); version != "" { // vừa lên bản mới: nhắc Windows vẽ lại biểu tượng
		if b, _ := os.ReadFile(f); string(b) != version {
			os.WriteFile(f, []byte(version), 0o644)
			shell32.NewProc("SHChangeNotify").Call(0x08000000, 0, 0, 0)
		}
	}
	mainHwnd = uintptr(w.Window())
	w.Bind("datTieuDe", func(s string) { w.Dispatch(func() { w.SetTitle(s) }) })
	w.Bind("dongCuaSo", func() { w.Dispatch(func() { w.Terminate() }) })
	w.Navigate(url)
	go func() {
		time.Sleep(300 * time.Millisecond)
		w.Dispatch(func() { user32.NewProc("ShowWindow").Call(mainHwnd, 3) })
	}()
	w.Run()
}

func hasWindow() bool { return mainWin != nil }

type placement struct {
	Len, Flags, Show uint32
	Min, Max         [2]int32
	Rect             [4]int32
}

// Cửa sổ chỉ có khung PDF, nhớ chỗ đặt của lần trước (kể cả ở màn hình thứ hai).
func runViewer(url string) {
	runtime.LockOSThread()
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus:     true,
		DataPath:      filepath.Join(os.Getenv("LOCALAPPDATA"), "GeoTex", "web"),
		WindowOptions: webview2.WindowOptions{Title: "GeoTex PDF", Width: 900, Height: 960, IconId: 1, Center: true},
	})
	if w == nil {
		return
	}
	defer w.Destroy()
	hwnd := uintptr(w.Window())
	save := filepath.Join(dataDir, "cua-so-pdf.json")
	var wa [4]int32 // lần đầu: nửa phải màn hình
	if r, _, _ := user32.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&wa)), 0); r != 0 {
		half := (wa[2] - wa[0]) / 2
		user32.NewProc("SetWindowPos").Call(hwnd, 0, uintptr(wa[0]+half), uintptr(wa[1]), uintptr(half), uintptr(wa[3]-wa[1]), 0x4)
	}
	var p placement
	if b, err := os.ReadFile(save); err == nil && json.Unmarshal(b, &p) == nil {
		x, y := (p.Rect[0]+p.Rect[2])/2, p.Rect[1]+20
		if m, _, _ := user32.NewProc("MonitorFromRect").Call(uintptr(unsafe.Pointer(&[4]int32{x - 40, y - 10, x + 40, y + 10})), 0); m != 0 && p.Rect[2]-p.Rect[0] > 200 {
			p.Len = uint32(unsafe.Sizeof(p))
			if p.Show != 3 {
				p.Show = 1
			}
			user32.NewProc("SetWindowPlacement").Call(hwnd, uintptr(unsafe.Pointer(&p)))
		}
	}
	w.Bind("datTieuDe", func(s string) { w.Dispatch(func() { w.SetTitle(s) }) })
	w.Bind("dongCuaSo", func() { w.Dispatch(func() { w.Terminate() }) })
	w.Bind("nhuongCuaSo", func() { user32.NewProc("AllowSetForegroundWindow").Call(^uintptr(0)) })
	go func() {
		last := placement{}
		for {
			time.Sleep(700 * time.Millisecond)
			q := placement{}
			q.Len = uint32(unsafe.Sizeof(q))
			if r, _, _ := user32.NewProc("GetWindowPlacement").Call(hwnd, uintptr(unsafe.Pointer(&q))); r != 0 && q != last && q.Show != 2 {
				last = q
				b, _ := json.Marshal(q)
				os.WriteFile(save, b, 0o644)
			}
		}
	}()
	w.Navigate(url)
	w.Run()
}

func closeWindow() {
	if mainWin != nil {
		mainWin.Dispatch(func() { mainWin.Terminate() })
	} else {
		os.Exit(0)
	}
}
