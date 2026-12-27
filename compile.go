package main

import (
	"bytes"
	"crypto/sha1"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const quickName = "_xemnhanh"

var quickKeep = []string{".aux", ".toc", ".out", ".thm"}

type compileReq struct {
	Main   string `json:"main"`
	File   string `json:"file"`
	Mode   string `json:"mode"` // fast: 1 lượt, full: đủ lượt, quick: chỉ phần đang soạn
	Engine string `json:"engine"`
	Sel    string `json:"sel"`
	Bg     bool   `json:"bg"` // chạy nền, lần dựng mới được quyền ngắt
}

var (
	cmdMu    sync.Mutex
	cmds     = map[*exec.Cmd]bool{}
	inBg     atomic.Bool
	stopped  atomic.Bool
	pageNo   atomic.Int64
	busy     atomic.Bool
	reShipCh = regexp.MustCompile(`\[(\d+)`)
)

func itoa(n int) string { return strconv.Itoa(n) }
func progress() int64   { return pageNo.Load() }

func texRoot() string {
	if d := os.Getenv("GEOTEX_TEX"); d != "" {
		return d
	}
	return filepath.Join(exeDir, "tex")
}

func enginePath(custom string) (string, []string) {
	if custom != "" {
		return custom, nil
	}
	n := filepath.Join(texRoot(), "bin", "windows", "pdftex.exe")
	if runtime.GOOS != "windows" {
		n = filepath.Join(texRoot(), "bin", "x86_64-linux", "pdftex")
	}
	return n, []string{"-fmt=pdflatex", "-progname=pdflatex"}
}

func engineInfo() string {
	p, _ := enginePath("")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

func stopCompile() {
	stopped.Store(true)
	cmdMu.Lock()
	defer cmdMu.Unlock()
	for c := range cmds {
		if c.Process != nil {
			c.Process.Kill()
		}
	}
}

type pageWriter struct{ tail []byte }

func (w *pageWriter) Write(b []byte) (int, error) {
	w.tail = append(w.tail, b...)
	if n := len(w.tail); n > 4000 {
		w.tail = append([]byte{}, w.tail[n-2000:]...)
	}
	for _, m := range reShipCh.FindAllSubmatch(b, -1) {
		if n, err := strconv.ParseInt(string(m[1]), 10, 64); err == nil && n < 100000 {
			pageNo.Store(n)
		}
	}
	return len(b), nil
}

var texFlags = []string{"-interaction=nonstopmode", "-file-line-error", "-no-shell-escape", "-synctex=1"}

func runTex(engine string, args []string, dir string, last []string, env string, low bool) (string, error) {
	c := exec.Command(engine, append(append([]string{}, args...), last...)...)
	c.Dir = dir
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(strings.ToUpper(e), "=")
		if strings.HasPrefix(k, "TEX") && k != "GEOTEX_DATA" || k == "SELFAUTOLOC" {
			continue
		}
		c.Env = append(c.Env, e)
	}
	c.Env = append(c.Env, "PATH="+filepath.Dir(engine)+string(os.PathListSeparator)+os.Getenv("PATH"), "max_print_line=10000")
	if env != "" {
		c.Env = append(c.Env, env)
	}
	pw := &pageWriter{}
	c.Stdout, c.Stderr = pw, pw
	hideWindow(c, low)
	cmdMu.Lock()
	if stopped.Load() {
		cmdMu.Unlock()
		return "", errors.New("đã dừng")
	}
	err := c.Start()
	if err == nil {
		cmds[c] = true
	}
	cmdMu.Unlock()
	if err != nil {
		return "", err
	}
	c.Wait()
	cmdMu.Lock()
	delete(cmds, c)
	cmdMu.Unlock()
	return toUTF8(pw.tail), nil
}

func auxState(dir, base string) (hash string, marks int) {
	h := sha1.New()
	for _, e := range []string{".aux", ".toc", ".out", ".lof", ".lot"} {
		b, _ := os.ReadFile(filepath.Join(dir, base+e))
		h.Write([]byte(e))
		h.Write(b)
		if e == ".aux" {
			marks = bytes.Count(b, []byte(`\pgfsyspdfmark`)) + bytes.Count(b, []byte(`\newlabel`))
		}
	}
	return string(h.Sum(nil)), marks
}

var writing atomic.Value // PDF đang được lượt chạy nền ghi dở

// Trong lúc lượt nền đang ghi, hoặc file bị dở vì máy tắt giữa chừng, thì đưa bản sao của lần trước.
func heldPdf(p string) string {
	w, _ := writing.Load().([2]string)
	b, _ := os.ReadFile(p)
	if !(w[0] != "" && same(w[0], p)) && bytes.Contains(b[max(0, len(b)-1024):], []byte("%%EOF")) {
		return ""
	}
	if q := filepath.Join(stateDir(strings.TrimSuffix(p, filepath.Ext(p))+".tex"), "ban.pdf"); mtime(q) != 0 {
		return q
	}
	return ""
}

func compile(r compileReq) (any, error) {
	for i := 0; !busy.CompareAndSwap(false, true); i++ {
		if !inBg.Load() || r.Bg || i > 200 {
			return nil, errors.New("Đang biên dịch, chờ xong hoặc bấm Dừng.")
		}
		stopCompile()
		time.Sleep(30 * time.Millisecond)
	}
	inBg.Store(r.Bg)
	defer func() { inBg.Store(false); busy.Store(false) }()
	stopped.Store(false)
	pageNo.Store(0)
	engine, pre := enginePath(r.Engine)
	if _, err := os.Stat(engine); err != nil {
		return nil, errors.New("Không thấy bộ chạy LaTeX tại " + engine)
	}
	for _, c := range engine {
		if r.Engine == "" && c > 126 {
			return nil, errors.New("GeoTex đang nằm trong thư mục có dấu tiếng Việt nên bộ LaTeX không chạy được. Cài lại vào chỗ không dấu, ví dụ C:\\GeoTex. (Bài soạn thì để thư mục có dấu được.)")
		}
	}
	if r.Main == "" {
		return nil, errors.New("Chưa có file chính. Mở file có \\documentclass, hoặc dùng Options > Root Document.")
	}
	t0 := time.Now()
	dir, base := filepath.Dir(r.Main), strings.TrimSuffix(filepath.Base(r.Main), filepath.Ext(r.Main))
	outDir, quick := dir, r.Mode == "quick" && !same(r.Main, r.File) || r.Mode == "preview"
	if r.Mode == "parts" {
		if m := compileParts(r, engine, pre); m != nil {
			return m, nil
		}
		return M{"skip": true}, nil
	}
	if quick {
		sub := "xemnhanh"
		src, err := "", error(nil)
		if r.Mode == "preview" {
			sub = "xemthu"
			src, err = previewSource(r.Main, r.Sel)
		} else {
			src, err = quickSource(r.Main, r.File)
		}
		if err != nil {
			return nil, err
		}
		base = quickName
		outDir = filepath.Join(dataDir, sub)
		os.MkdirAll(outDir, 0o755)
		key := filepath.Join(outDir, "nguon.txt")
		if b, _ := os.ReadFile(key); string(b) == r.Main+"|"+r.File { // dùng lại .aux của lần trước
			for _, e := range quickKeep {
				moveFile(filepath.Join(outDir, base+e), filepath.Join(dir, base+e))
			}
		} else {
			for _, e := range quickKeep {
				os.Remove(filepath.Join(outDir, base+e))
			}
		}
		os.WriteFile(key, []byte(r.Main+"|"+r.File), 0o644)
		if err := os.WriteFile(filepath.Join(dir, base+".tex"), []byte(src), 0o644); err != nil {
			return nil, err
		}
		defer func() {
			for _, e := range append([]string{".log", ".pdf", ".synctex.gz"}, quickKeep...) {
				moveFile(filepath.Join(dir, base+e), filepath.Join(outDir, base+e))
			}
			fs, _ := filepath.Glob(filepath.Join(globEsc(dir), quickName+"*"))
			for _, f := range fs {
				if strings.HasPrefix(filepath.Base(f), quickName) {
					os.Remove(f)
				}
			}
		}()
	}
	pdf := filepath.Join(dir, base+".pdf")
	old := mtime(pdf)
	if r.Bg {
		writing.Store([2]string{pdf})
		defer writing.Store([2]string{})
	}
	os.Remove(filepath.Join(dir, base+".log"))
	maxRun := 4
	last, files := []string{base + ".tex"}, map[string]string{}
	rec := !quick && r.Engine == ""
	if rec {
		files = hashFiles(r.Main)
		if a := recordArgs(r.Main, base, engine, pre); a != nil {
			last = a
		}
	}
	again := false
	runs, imported := 0, []string{}
	var log string
	for tries := 0; runs < maxRun && tries < 40; tries++ {
		h0, m0 := auxState(dir, base)
		out, err := runTex(engine, append(append([]string{}, pre...), texFlags...), dir, last, "", r.Bg)
		if stopped.Load() {
			break
		}
		if err != nil {
			return nil, err
		}
		b, _ := os.ReadFile(filepath.Join(dir, base+".log"))
		if log = toUTF8(b); len(b) == 0 {
			log = "! Bộ LaTeX không chạy được: " + strings.TrimSpace(out)
		}
		if r.Engine == "" {
			if p := importMissing(log); len(p) > 0 { // lấy gói thiếu từ TeX Live đang cài, rồi chạy lại
				imported = append(imported, p...)
				continue
			}
		}
		runs++
		h1, m1 := auxState(dir, base)
		if strings.Contains(log, "no output PDF file produced") || h0 == h1 || (r.Mode != "full" && m0 == m1) {
			break
		}
		if r.Mode == "once" && time.Since(t0) > 4*time.Second { // bài ngắn thì chạy đủ lượt luôn, bài dài để lượt nền
			again = true
			break
		}
	}
	msgs := parseLog(log, dir)
	hintNear(msgs, r.Main)
	if quick {
		for i := range msgs {
			if filepath.Base(msgs[i].File) == quickName+".tex" {
				msgs[i].File = r.Main
			}
		}
	}
	ok := mtime(pdf) != 0 && (mtime(pdf) != old || strings.Contains(log, "Output written on"))
	if stopped.Load() {
		ok = false
		if !quick {
			restoreState(r.Main, base)
		}
	} else if rec && ok {
		saveState(r.Main, base, files)
		if !again && r.Bg {
			makeFormat(r.Main, engine, pre)
		} else if !again {
			go func() { // làm khuôn khi máy rảnh
				time.Sleep(1500 * time.Millisecond)
				if busy.CompareAndSwap(false, true) {
					stopped.Store(false)
					inBg.Store(true)
					makeFormat(r.Main, engine, pre)
					inBg.Store(false)
					busy.Store(false)
				}
			}()
		}
	}
	return M{"ok": ok, "stopped": stopped.Load(), "pdf": filepath.Join(outDir, base+".pdf"), "messages": msgs, "log": log,
		"runs": runs, "ms": time.Since(t0).Milliseconds(), "quick": quick, "imported": imported, "again": again}, nil
}

func moveFile(a, b string) {
	if _, err := os.Stat(a); err != nil {
		return
	}
	os.Remove(b)
	if os.Rename(a, b) == nil {
		return
	}
	if d, err := os.ReadFile(a); err == nil && os.WriteFile(b, d, 0o644) == nil {
		os.Remove(a)
	}
}

func toUTF8(b []byte) string {
	return strings.ToValidUTF8(strings.ReplaceAll(string(b), "\r\n", "\n"), "·")
}

var (
	reChapter = regexp.MustCompile(`\\chapter(?:\[[^\]]*\])?\s*\{`)
	reSection = regexp.MustCompile(`\\section(?:\[[^\]]*\])?\s*\{`)
	reTOC     = regexp.MustCompile(`\\tableofcontents`)
)

func countSections(dir, f string, seen map[string]bool) int {
	if seen[f] {
		return 0
	}
	seen[f] = true
	t, _ := readText(f)
	n := 0
	for _, l := range strings.Split(t.Text, "\n") {
		l = stripComment(l)
		n += len(reSection.FindAllString(l, -1))
		for _, m := range reInput.FindAllStringSubmatch(l, -1) {
			if p := resolve(dir, m[1]); p != "" {
				n += countSections(dir, p, seen)
			}
		}
	}
	return n
}

// Bản tạm của file chính, chỉ giữ \input của phần đang soạn. Số dòng không đổi để nhảy qua lại đúng chỗ.
func quickSource(main, file string) (string, error) {
	f, err := readText(main)
	if err != nil {
		return "", err
	}
	dir := filepath.Dir(main)
	ls := strings.Split(f.Text, "\n")
	body, target, lastChap := -1, -1, -1
	for i, l := range ls {
		l = stripComment(l)
		if body < 0 {
			if strings.Contains(l, `\begin{document}`) {
				body = i
			}
			continue
		}
		if target < 0 && reChapter.MatchString(l) {
			lastChap = i
		}
		for _, m := range reInput.FindAllStringSubmatch(l, -1) {
			if p := resolve(dir, m[1]); target < 0 && p != "" && includes(dir, p, file, map[string]bool{}) {
				target = i
			}
		}
	}
	if body < 0 || target < 0 {
		return "", errors.New("File đang mở chưa được \\input trong " + filepath.Base(main) + " (hoặc dòng \\input đang bị tắt bằng %), nên không chạy riêng được.")
	}
	for i := body + 1; i < len(ls); i++ {
		c := stripComment(ls[i])
		if i != lastChap && reChapter.MatchString(c) {
			if i < target {
				ls[i] = `\stepcounter{chapter}%`
			} else {
				ls[i] = "%"
			}
			continue
		}
		c = reTOC.ReplaceAllString(c, "")
		out := reInput.ReplaceAllStringFunc(c, func(s string) string {
			p := resolve(dir, reInput.FindStringSubmatch(s)[1])
			if i == target && p != "" && includes(dir, p, file, map[string]bool{}) {
				return s
			}
			if p != "" && i < target {
				if n := countSections(dir, p, map[string]bool{}); n > 0 {
					return `\addtocounter{section}{` + itoa(n) + `}`
				}
			}
			return ""
		})
		if out != stripComment(ls[i]) {
			ls[i] = out + "%"
		}
	}
	return strings.Join(ls, "\n"), nil
}

// Xem thử một đoạn: dùng phần khai báo của file chính, trang cắt sát nội dung.
func previewSource(main, sel string) (string, error) {
	f, err := readText(main)
	if err != nil {
		return "", err
	}
	i := strings.Index(f.Text, "\n\\begin{document}")
	if i < 0 {
		return "", errors.New("File chính chưa có \\begin{document}.")
	}
	return f.Text[:i] + "\n\\usepackage[active,tightpage]{preview}\\PreviewBorder=8pt\n\\begin{document}\\begin{preview}\n" + sel + "\n\\end{preview}\\end{document}\n", nil
}

type message struct {
	Kind   string `json:"kind"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Text   string `json:"text"`
	Hint   string `json:"hint,omitempty"`
	Detail string `json:"detail,omitempty"`
}

var (
	reErr   = regexp.MustCompile(`^(.+?\.[A-Za-z]{2,4}):(\d+): (.*)$`)
	reLNum  = regexp.MustCompile(`^l\.(\d+) ?(.*)$`)
	reOnLn  = regexp.MustCompile(`on input line (\d+)`)
	reBox   = regexp.MustCompile(`^(Overfull|Underfull) \\([hv])box .*?(?:at lines? (\d+))?(?:--\d+)?$`)
	reWarn  = regexp.MustCompile(`^(?:LaTeX|Package (\S+)|Class (\S+))(?: Font)? Warning: (.*)$`)
	reFileP = regexp.MustCompile(`\(((?:[A-Za-z]:)?[^()\s"]*\.(?:tex|sty|cls|ltx|def|cfg|fd|aux|toc|out))|\("([^"]+)"|\(|\)`)
	rePt    = regexp.MustCompile(`\(([\d.]+)pt too`)
	reMiss  = regexp.MustCompile("File [`']([^']+)' not found")
	reTikz  = regexp.MustCompile(`tikz library '([^']+)'`)
)

func parseLog(log, dir string) []message {
	ms := []message{}
	ls := strings.Split(log, "\n")
	var stack []string
	abs := func(f string) string {
		f = filepath.FromSlash(strings.Trim(f, `"`))
		if f != "" && !filepath.IsAbs(f) {
			f = filepath.Join(dir, f)
		}
		return filepath.Clean(f)
	}
	cur := func() string {
		for i := len(stack) - 1; i >= 0; i-- {
			if stack[i] != "" {
				return abs(stack[i])
			}
		}
		return ""
	}
	seen := map[string]bool{}
	add := func(m message) {
		k := m.Kind + m.File + itoa(m.Line) + m.Text
		if !seen[k] && len(ms) < 2000 {
			seen[k] = true
			ms = append(ms, m)
		}
	}
	for i := 0; i < len(ls); i++ {
		l := ls[i]
		var m message
		if g := reErr.FindStringSubmatch(l); g != nil {
			n, _ := strconv.Atoi(g[2])
			m = message{Kind: "error", File: abs(g[1]), Line: n, Text: g[3]}
		} else if strings.HasPrefix(l, "! ") {
			m = message{Kind: "error", File: cur(), Text: l[2:]}
		} else if strings.HasPrefix(l, "!pdfTeX error") {
			m = message{Kind: "error", File: cur(), Text: l[1:]}
		}
		if m.Kind != "" {
			if strings.HasPrefix(m.Text, "==> Fatal") || strings.HasPrefix(m.Text, " ==> Fatal") || m.Text == "Emergency stop." && len(ms) > 0 {
				continue
			}
			bad := "" // lệnh gây lỗi nằm cuối dòng ngữ cảnh đầu tiên
			if i+1 < len(ls) {
				bad = ls[i+1]
			}
			for j := i + 1; j < len(ls) && j < i+40; j++ {
				if g := reLNum.FindStringSubmatch(ls[j]); g != nil {
					if m.Line == 0 {
						m.Line, _ = strconv.Atoi(g[1])
					}
					m.Detail = strings.TrimSpace(g[2])
					i = j
					break
				}
				if reErr.MatchString(ls[j]) || strings.HasPrefix(ls[j], "! ") {
					break
				}
			}
			m.Hint = hint(m.Text, bad)
			add(m)
			continue
		}
		if g := reWarn.FindStringSubmatch(l); g != nil {
			t := g[3]
			if strings.Contains(t, "Shell escape feature") {
				continue
			}
			for j := i + 1; j < len(ls) && j < i+4 && strings.HasPrefix(ls[j], "("); j++ {
				if k := strings.Index(ls[j], ")"); k > 0 {
					t += " " + strings.TrimSpace(ls[j][k+1:])
				}
			}
			n := 0
			if x := reOnLn.FindStringSubmatch(t); x != nil {
				n, _ = strconv.Atoi(x[1])
			}
			if n == 0 && g[1] != "" && strings.ToLower(filepath.Ext(cur())) != ".tex" {
				continue // lời nhắc nội bộ của gói, xem trong Nhật kí
			}
			k := "warning"
			if strings.Contains(l, "Font Warning") {
				k = "box"
			}
			add(message{Kind: k, File: cur(), Line: n, Text: strings.TrimSpace(g[1] + g[2] + " " + t), Hint: hint(t, "")})
			continue
		}
		if g := reBox.FindStringSubmatch(l); g != nil {
			if x := rePt.FindStringSubmatch(l); x != nil { // lệch dưới 2pt mắt thường không thấy
				if v, _ := strconv.ParseFloat(x[1], 64); v < 2 {
					continue
				}
			}
			n, _ := strconv.Atoi(g[3])
			add(message{Kind: "box", File: cur(), Line: n, Text: l})
			continue
		}
		for _, g := range reFileP.FindAllStringSubmatch(l, -1) {
			if g[0] == ")" {
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
			} else {
				stack = append(stack, g[1]+g[2])
			}
		}
	}
	return ms
}

func hint(t, d string) string {
	has := func(s string) bool { return strings.Contains(t, s) }
	switch {
	case has("Undefined control sequence"):
		f := strings.Fields(d)
		c := ""
		if len(f) > 0 {
			if k := strings.LastIndex(f[len(f)-1], `\`); k >= 0 {
				c = " " + f[len(f)-1][k:]
			}
		}
		return "Lệnh" + c + " chưa được định nghĩa: gõ sai tên lệnh hoặc thiếu gói."
	case has("not found") && reMiss.MatchString(t):
		n := reMiss.FindStringSubmatch(t)[1]
		if strings.HasSuffix(n, ".sty") || strings.HasSuffix(n, ".cls") {
			return "Thiếu gói " + n + ". Chép file này vào thư mục gói thêm (Options > Configure GeoTex), hoặc để cạnh file chính."
		}
		return "Không có file " + n + " trong thư mục của tài liệu."
	case has("tikz library"):
		return "Thiếu thư viện TikZ này trong bộ gói."
	case has("Missing $ inserted"):
		return "Có kí hiệu toán nằm ngoài $...$, hoặc thiếu một dấu $."
	case has("Extra }, or forgotten $"), has("Too many }'s"):
		return "Dư dấu } hoặc thiếu dấu $."
	case has("Missing } inserted"), has("Missing { inserted"):
		return "Ngoặc nhọn { } chưa đủ cặp."
	case has("Runaway argument"), has("File ended while scanning"), has("Paragraph ended before"):
		return "Thiếu dấu } để đóng một lệnh phía trước."
	case has(`\begin{`) && has(`ended by \end{`):
		return "Môi trường mở và đóng không khớp nhau."
	case has("Extra alignment tab"):
		return "Bảng có nhiều cột (&) hơn khai báo."
	case has("Misplaced alignment tab"):
		return `Dấu & nằm ngoài bảng. Muốn in dấu này thì gõ \&.`
	case has("Environment") && has("undefined"):
		return "Môi trường này chưa được định nghĩa: gõ sai tên hoặc thiếu gói."
	case has("Missing \\begin{document}"):
		return "Có chữ nằm trước \\begin{document}."
	case has("I can't write on file"):
		return "File PDF đang mở ở chương trình khác. Đóng lại rồi chạy tiếp."
	case has("Double superscript"):
		return "Hai số mũ liền nhau, cần thêm { }."
	case has("Double subscript"):
		return "Hai chỉ số dưới liền nhau, cần thêm { }."
	case has("Missing number"), has("Illegal unit"):
		return "Chỗ này cần một số hoặc độ dài có đơn vị (cm, pt...)."
	case has("Did you forget a semicolon"), has("Giving up on this path"):
		return "Lệnh TikZ thiếu dấu ; hoặc sai cú pháp."
	case has("No shape named"), has("Unknown operator"), has("Unknown function"):
		return "TikZ gặp tên điểm hoặc phép tính chưa khai báo."
	case has("Unicode character"):
		return "Có kí tự lạ trong bài, thường do chép từ Word hoặc web."
	case has("Label") && has("may have changed"):
		return "Chạy lại một lượt nữa để số trang và tham chiếu đúng."
	case has("invalid at this point"):
		return "Có chữ lạ nằm trong số hoặc độ dài."
	}
	return ""
}

func clean(main string) int {
	dir, base := filepath.Dir(main), strings.TrimSuffix(filepath.Base(main), filepath.Ext(main))
	n := 0
	if main == "" {
		return 0
	}
	for _, e := range []string{".aux", ".log", ".out", ".toc", ".lof", ".lot", ".thm", ".fls", ".fdb_latexmk", ".synctex.gz", ".synctex(busy)", ".synctex(busy).gz"} {
		if os.Remove(filepath.Join(dir, base+e)) == nil {
			n++
		}
	}
	return n
}

// ---- lấy gói thiếu từ TeX Live / MiKTeX đang cài trên máy ----

var (
	treeOnce sync.Once
	trees    []string
	tried    sync.Map
)

func installedTrees() []string {
	treeOnce.Do(func() {
		pats := []string{`C:\texlive\*\texmf-dist`, `D:\texlive\*\texmf-dist`, `C:\Program Files\MiKTeX*`, filepath.Join(os.Getenv("LOCALAPPDATA"), `Programs\MiKTeX`)}
		if v := os.Getenv("GEOTEX_TREES"); v != "" {
			pats = []string{v}
		}
		for _, p := range pats {
			g, _ := filepath.Glob(p)
			for i := len(g) - 1; i >= 0; i-- {
				trees = append(trees, g[i])
			}
		}
	})
	return trees
}

func importMissing(log string) []string {
	want := map[string]bool{}
	for _, m := range reMiss.FindAllStringSubmatch(log, -1) {
		if e := filepath.Ext(m[1]); e == ".sty" || e == ".cls" || e == ".def" || e == ".fd" {
			want[m[1]] = true
		}
	}
	for _, m := range reTikz.FindAllStringSubmatch(log, -1) {
		want["tikzlibrary"+m[1]+".code.tex"] = true
	}
	if strings.Contains(log, "CASIOfonts.map") {
		want["CASIOfonts.map"] = true
	}
	got := []string{}
	for f := range want {
		if _, dup := tried.LoadOrStore(f, true); dup || strings.ContainsAny(f, `/\*?`) {
			continue
		}
		for _, t := range installedTrees() {
			if n := importFile(t, f); n > 0 {
				got = append(got, f)
				break
			}
		}
	}
	return got
}

func importFile(tree, name string) int {
	dst := filepath.Join(texRoot(), "goi-them")
	var hit string
	casio := strings.HasPrefix(name, "CASIO")
	var fonts []string
	filepath.WalkDir(tree, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if n := d.Name(); n == "doc" || n == "source" || n == "scripts" {
				return filepath.SkipDir
			}
			return nil
		}
		if casio {
			if strings.Contains(strings.ToLower(d.Name()), "casio") {
				fonts = append(fonts, p)
				hit = p
			}
		} else if strings.EqualFold(d.Name(), name) {
			hit = p
			return filepath.SkipAll
		}
		return nil
	})
	if hit == "" {
		return 0
	}
	n := 0
	cp := func(p string) {
		rel, err := filepath.Rel(tree, p)
		if err != nil {
			return
		}
		b, err := os.ReadFile(p)
		q := filepath.Join(dst, rel)
		if err != nil || os.MkdirAll(filepath.Dir(q), 0o755) != nil {
			return
		}
		if os.WriteFile(q, b, 0o644) == nil {
			n++
		}
	}
	if casio {
		for _, p := range fonts {
			cp(p)
		}
		return n
	}
	// cả thư mục của gói và font cùng tên gói
	pkg := filepath.Base(filepath.Dir(hit))
	es, _ := os.ReadDir(filepath.Dir(hit))
	for _, e := range es {
		if !e.IsDir() {
			cp(filepath.Join(filepath.Dir(hit), e.Name()))
		}
	}
	if _, err := os.Stat(filepath.Join(tree, "fonts")); err == nil && pkg != "latex" && pkg != "base" {
		filepath.WalkDir(filepath.Join(tree, "fonts"), func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && filepath.Base(filepath.Dir(p)) == pkg {
				if x := strings.ToLower(filepath.Ext(p)); x == ".tfm" || x == ".vf" || x == ".pfb" || x == ".enc" || x == ".map" {
					cp(p)
				}
			}
			return nil
		})
	}
	return n
}
