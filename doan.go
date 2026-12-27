package main

// Dựng nhanh tài liệu dài: chỉ chạy lại những file \input vừa sửa, với bộ đếm lấy từ lần dựng đủ gần nhất.
// Các trang mới được ghép vào PDF đang xem, còn bản đủ vẫn do một lượt chạy bình thường tạo ra.

import (
	"bytes"
	"crypto/sha1"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed tex-goc/ghi-moc.tex
var hookTex string

type part struct {
	Name, File string
	BS, ES     int     // số trang đã ra trước khi vào và sau khi ra khỏi file
	EF         int     // 1: sau file còn chữ nằm trên trang chưa xong
	Secs       float64 // thời gian riêng của file
	Fast       float64 // thời gian khi dựng riêng, các hình nặng đã có sẵn
	B, E       string  // lệnh khôi phục bộ đếm
	New        bool    // file này chắc chắn bắt đầu ở trang mới
}

type buildState struct {
	Main  string
	Files map[string]string
	Parts []part
	Pages int
	Pre   float64
	Total float64
}

type seg struct {
	A    int    `json:"a"` // thay cho các trang A..B của bản đủ
	B    int    `json:"b"`
	Pdf  string `json:"pdf"`
	From int    `json:"from"`
	N    int    `json:"n"`

	group int
}

var (
	reBreak  = regexp.MustCompile(`\\(clearpage|cleardoublepage|newpage|chapter|part|include)(?:[^a-zA-Z]|$)`)
	reCaret  = regexp.MustCompile(`\^\^[0-9a-f]{2}`)
	reSafe   = regexp.MustCompile(`^[^#%{}~$^&"\\]+$`)
	keepExts = []string{".aux", ".toc", ".out", ".lof", ".lot", ".synctex.gz", ".pdf"}
)

func sum(b []byte) string { h := sha1.Sum(b); return hex.EncodeToString(h[:]) }

func tmpDir() string { return filepath.Join(texRoot(), "tam") }

func slash(p string) string { return strings.ReplaceAll(p, `\`, "/") }

func stateDir(main string) string {
	return filepath.Join(dataDir, "giu", sum([]byte(strings.ToLower(filepath.Clean(main))))[:16])
}

func hookFile() string {
	p := filepath.Join(tmpDir(), "ghi-moc.tex")
	if b, _ := os.ReadFile(p); string(b) != hookTex {
		os.MkdirAll(tmpDir(), 0o755)
		if os.WriteFile(p, []byte(hookTex), 0o644) != nil {
			return ""
		}
	}
	return slash(p)
}

// Mọi file .tex mà f kéo vào, kể cả chính nó.
func closure(dir, f string, out map[string]string) {
	k := strings.ToLower(filepath.Clean(f))
	if _, dup := out[k]; dup {
		return
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return
	}
	out[k] = sum(b)
	for _, l := range strings.Split(string(b), "\n") {
		for _, m := range reInput.FindAllStringSubmatch(stripComment(l), -1) {
			if p := resolve(dir, m[1]); p != "" {
				closure(dir, p, out)
			}
		}
	}
}

func hashFiles(main string) map[string]string {
	dir, out := filepath.Dir(main), map[string]string{}
	closure(dir, main, out)
	for _, pat := range []string{"*.sty", "*.cls", "*/*.sty", "*/*.cls"} {
		g, _ := filepath.Glob(filepath.Join(globEsc(dir), pat))
		for _, f := range g {
			if b, err := os.ReadFile(f); err == nil {
				out[strings.ToLower(f)] = sum(b)
			}
		}
	}
	return out
}

type bodyInput struct {
	name string
	brk  bool
}

// Các \input nằm trong thân file chính, và giữa hai file có lệnh sang trang hay không.
func bodyInputs(main string) (list []bodyInput) {
	b, err := os.ReadFile(main)
	if err != nil {
		return nil
	}
	in, brk := false, true
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		l = stripComment(l)
		if !in {
			i := strings.Index(l, `\begin{document}`)
			if i < 0 {
				continue
			}
			in, l = true, l[i+16:]
		}
		at := 0
		for _, m := range reInput.FindAllStringSubmatchIndex(l, -1) {
			brk = brk || reBreak.MatchString(l[at:m[0]]) || strings.HasPrefix(l[m[0]:], `\include`)
			list = append(list, bodyInput{strings.TrimSpace(l[m[2]:m[3]]), brk})
			at, brk = m[1], strings.HasPrefix(l[m[0]:], `\include`)
		}
		brk = brk || reBreak.MatchString(l[at:])
	}
	return list
}

// Cách gọi pdfTeX để vừa dựng vừa ghi mốc. Trả về nil nếu tài liệu không cần.
func recordArgs(main, base, engine string, pre []string) []string {
	if !reSafe.MatchString(base) {
		return nil
	}
	h := hookFile()
	if h == "" {
		return nil
	}
	pos := ""
	if v := slash(filepath.Join(tmpDir(), "vi-tri.tex")); os.WriteFile(v, []byte(headerSpots(main, engine, pre).tex()), 0o644) == nil {
		pos = `\def\gtvitri{\input{` + v + `}}`
	}
	return []string{"-jobname=" + base, pos + `\input{` + h + `}\input{` + base + `.tex}`}
}

// Vị trí hình ở đầu trang, chân trang: [chẵn lẻ, thứ tự trong trang] -> tọa độ.
type spots map[[2]int]string

func (s spots) tex() string {
	var b strings.Builder
	for k, v := range s {
		fmt.Fprintf(&b, "\\gtd{%d}{%d}{\\pgfqpoint%s}%%\n", k[0], k[1], v)
	}
	return b.String()
}

func (s spots) has(v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

var reSpot = regexp.MustCompile(`(?m)^\\pgfsyspdfmark ?\{pgfid(\d+)\}\{(-?\d+)\}\{(-?\d+)\}`)

func readSpots(aux []byte) spots {
	n := map[[2]int]map[string]int{}
	for _, m := range reSpot.FindAllSubmatch(aux, -1) {
		id, _ := strconv.Atoi(string(m[1]))
		if id < 1000000 {
			continue
		}
		k := [2]int{(id - 1000000) / 100 % 2, id % 100}
		if n[k] == nil {
			n[k] = map[string]int{}
		}
		n[k][fmt.Sprintf("{%ssp}{%ssp}", m[2], m[3])]++
	}
	out := spots{}
	for k, c := range n {
		best := 0
		for v, x := range c {
			if x > best || x == best && v < out[k] {
				best, out[k] = x, v
			}
		}
	}
	return out
}

// Lấy từ .aux có sẵn. Chưa có thì dựng thử ba trang trắng với cùng phần khai báo để đo, nhờ vậy lượt đầu đã đủ đầu trang.
func headerSpots(main, engine string, pre []string) spots {
	dir, base := filepath.Dir(main), strings.TrimSuffix(filepath.Base(main), filepath.Ext(main))
	aux, _ := os.ReadFile(filepath.Join(dir, base+".aux"))
	if s := readSpots(aux); len(s) > 0 {
		return s
	}
	raw, err := os.ReadFile(main)
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	i := beginDoc(raw)
	d := filepath.Join(tmpDir(), "dau")
	if err != nil || i <= 0 || engine == "" || freshDir(d, dir) != nil {
		return nil
	}
	defer os.RemoveAll(d)
	src := `\input{` + hookFile() + `}` + string(raw[:i]) + "\\begin{document}\\null\\newpage\\null\\newpage\\null\\newpage\\null\\end{document}\n"
	os.WriteFile(filepath.Join(d, quickName+".tex"), []byte(src), 0o644)
	runTex(engine, append(append(append([]string{}, pre...), "-output-directory="+slash(d)), texFlags...), dir, []string{quickName + ".tex"}, "TEXINPUTS="+slash(d)+string(os.PathListSeparator), false)
	pageNo.Store(0)
	aux, _ = os.ReadFile(filepath.Join(d, quickName+".aux"))
	return readSpots(aux)
}

type mark struct {
	kind              string
	n, pages, partial int
	at                float64
	name, st          string
}

func readMarks(p string) (ms []mark) {
	b, _ := os.ReadFile(p)
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		f := strings.SplitN(l, ";", 7)
		if len(f) < 7 {
			continue
		}
		m := mark{kind: f[0], name: reCaret.ReplaceAllStringFunc(f[5], func(s string) string { // chữ có dấu bị ghi thành ^^c3^^a0
			n, _ := strconv.ParseUint(s[2:], 16, 8)
			return string([]byte{byte(n)})
		}), st: f[6]}
		m.n, _ = strconv.Atoi(f[1])
		m.pages, _ = strconv.Atoi(f[2])
		m.partial, _ = strconv.Atoi(f[3])
		t, _ := strconv.Atoi(f[4])
		m.at = float64(t) / 65536
		ms = append(ms, m)
	}
	return ms
}

// Sau một lượt dựng đủ: cất mốc cùng bản sao các file phụ để lần sau dựng nhanh, hoặc để khôi phục khi dừng giữa chừng.
func saveState(main, base string, files map[string]string) {
	dir, sd := filepath.Dir(main), stateDir(main)
	ms := readMarks(filepath.Join(dir, base+".gtx"))
	os.Remove(filepath.Join(dir, base+".gtx"))
	os.MkdirAll(sd, 0o755)
	os.Remove(filepath.Join(sd, "moc.json"))
	for _, e := range keepExts {
		if b, err := os.ReadFile(filepath.Join(dir, base+e)); err == nil {
			os.WriteFile(filepath.Join(sd, "ban"+e), b, 0o644)
		} else {
			os.Remove(filepath.Join(sd, "ban"+e))
		}
	}
	trimStates()
	want := bodyInputs(main)
	if len(ms) < 3 || ms[len(ms)-1].kind != "Z" || len(want) < 2 || len(ms) != 2*len(want)+1 {
		return
	}
	s := buildState{Main: main, Files: files, Pages: ms[len(ms)-1].pages, Total: ms[len(ms)-1].at, Pre: ms[0].at}
	for i, w := range want {
		b, e := ms[2*i], ms[2*i+1]
		if b.kind != "B" || e.kind != "E" || b.name != w.name && slash(b.name) != slash(w.name) {
			return
		}
		p := part{Name: w.name, File: resolve(dir, w.name), BS: b.pages, ES: e.pages, EF: e.partial, B: b.st, E: e.st, Secs: e.at - b.at}
		p.New = i == 0 || w.brk && (b.pages > ms[2*i-1].pages || ms[2*i-1].partial == 0)
		s.Parts = append(s.Parts, p)
	}
	j, _ := json.Marshal(s)
	os.WriteFile(filepath.Join(sd, "moc.json"), j, 0o644)
}

func trimStates() {
	es, _ := os.ReadDir(filepath.Join(dataDir, "giu"))
	if len(es) <= 12 {
		return
	}
	sort.Slice(es, func(i, j int) bool {
		a, _ := es[i].Info()
		b, _ := es[j].Info()
		return a != nil && b != nil && a.ModTime().Before(b.ModTime())
	})
	for _, e := range es[:len(es)-12] {
		os.RemoveAll(filepath.Join(dataDir, "giu", e.Name()))
	}
}

// Dừng giữa chừng để lại .aux và PDF dở dang: trả về bản của lần dựng trước.
func restoreState(main, base string) {
	dir, sd := filepath.Dir(main), stateDir(main)
	os.Remove(filepath.Join(dir, base+".gtx"))
	os.Remove(filepath.Join(dir, base+".synctex(busy)"))
	if _, err := os.Stat(filepath.Join(sd, "ban.aux")); err != nil {
		os.Remove(filepath.Join(dir, base+".aux"))
		return
	}
	for _, e := range keepExts {
		if b, err := os.ReadFile(filepath.Join(sd, "ban"+e)); err == nil {
			os.WriteFile(filepath.Join(dir, base+e), b, 0o644)
		}
	}
}

func loadState(main string) *buildState {
	b, err := os.ReadFile(filepath.Join(stateDir(main), "moc.json"))
	s := &buildState{}
	if err != nil || json.Unmarshal(b, s) != nil || !same(s.Main, main) {
		return nil
	}
	return s
}

// Nhóm các file liền nhau không tách được ở chỗ sang trang.
func (s *buildState) groups() (g [][2]int) {
	for i := range s.Parts {
		if s.Parts[i].New {
			g = append(g, [2]int{i, i})
		} else {
			g[len(g)-1][1] = i
		}
	}
	return g
}

type job struct {
	groups []int
	load   float64
	dir    string
	log    string
	err    error
	segs   []seg
	secs   map[int]float64
}

var (
	kept     = map[string]seg{}
	keptFor  string
	reAnyErr = regexp.MustCompile(`(?m)^(?:\S.*\.\w+:\d+: |! )`)
)

// compileParts trả về nil khi nên chạy cả bài.
func compileParts(r compileReq, engine string, pre []string) M {
	t0 := time.Now()
	s := loadState(r.Main)
	if s == nil || r.Engine != "" || s.Total < 4 {
		return nil
	}
	dir, base := filepath.Dir(r.Main), strings.TrimSuffix(filepath.Base(r.Main), filepath.Ext(r.Main))
	now, want := hashFiles(r.Main), bodyInputs(r.Main)
	if len(want) != len(s.Parts) {
		return nil
	}
	for i, w := range want {
		if w.name != s.Parts[i].Name {
			return nil
		}
	}
	own := make([]map[string]string, len(s.Parts))
	for i, p := range s.Parts {
		own[i] = map[string]string{}
		if p.File != "" {
			closure(dir, p.File, own[i])
		}
	}
	dirty, all, any := make([]bool, len(s.Parts)), false, false
	chk := func(f string) {
		any = true
		hit := false
		for i := range own {
			if _, ok := own[i][f]; ok {
				dirty[i], hit = true, true
			}
		}
		all = all || !hit
	}
	for f, h := range now {
		if s.Files[f] != h {
			chk(f)
		}
	}
	for f := range s.Files {
		if _, ok := now[f]; !ok {
			chk(f)
		}
	}
	if !any {
		return nil
	}
	gs := s.groups()
	var todo []int
	weight := func(g int) (w float64) {
		for i := gs[g][0]; i <= gs[g][1]; i++ {
			if f := s.Parts[i].Fast; f > 0 {
				w += f * 1.2
			} else {
				w += s.Parts[i].Secs
			}
		}
		return w + .1
	}
	raw, err := os.ReadFile(r.Main)
	hook := hookFile()
	if err != nil || hook == "" {
		return nil
	}
	stateKey := fmt.Sprint(mtime(filepath.Join(stateDir(r.Main), "moc.json")))
	if keptFor != r.Main+stateKey+preFormat(r.Main, raw, now, own) {
		kept, keptFor = map[string]seg{}, r.Main+stateKey+preFormat(r.Main, raw, now, own)
	}
	segs, hashes, names := []seg{}, map[int]string{}, []string{}
	for g := range gs {
		need, h := all, ""
		for i := gs[g][0]; i <= gs[g][1]; i++ {
			need = need || dirty[i]
			fs := []string{}
			for f, x := range own[i] {
				fs = append(fs, f+x)
			}
			sort.Strings(fs)
			h += strings.Join(fs, "|")
		}
		if !need {
			continue
		}
		hashes[g] = itoa(g) + sum([]byte(h))
		if x, ok := kept[hashes[g]]; ok && mtime(x.Pdf) != 0 { // đã dựng ở lần trước, từ đó đến nay chưa sửa
			segs = append(segs, x)
			continue
		}
		todo = append(todo, g)
	}
	res := M{"ok": true, "stopped": false, "pdf": filepath.Join(dir, base+".pdf"), "messages": []message{}, "log": "", "runs": 1, "quick": false, "imported": []string{}, "again": true}
	if len(todo) == 0 { // chưa sửa gì thêm, mọi đoạn đều có sẵn
		res["segs"], res["parts"], res["ms"] = segs, names, time.Since(t0).Milliseconds()
		return res
	}
	sort.Slice(todo, func(i, j int) bool { return weight(todo[i]) > weight(todo[j]) })
	w := min(max(1, runtime.NumCPU()-1), 6, len(todo))
	jobs := make([]*job, w)
	for i := range jobs {
		jobs[i] = &job{dir: filepath.Join(tmpDir(), itoa(i+1))}
	}
	for _, g := range todo {
		b := jobs[0]
		for _, j := range jobs {
			if j.load < b.load {
				b = j
			}
		}
		b.groups = append(b.groups, g)
		b.load += weight(g)
	}
	worst := 0.
	for _, j := range jobs {
		worst = max(worst, j.load)
	}
	if worst+s.Pre > .8*s.Total {
		return nil
	}
	fmtFile := preFormat(r.Main, raw, now, own)
	key := filepath.Base(fmtFile)
	if mtime(fmtFile) == 0 || mtime(fmtFile+".hong") != 0 {
		fmtFile = ""
	}
	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Add(1)
		go func() { defer wg.Done(); runJob(j, s, gs, raw, fmtFile, key, r.Main, base, engine, pre) }()
	}
	wg.Wait()
	msgs, log, ok := []message{}, "", true
	out := filepath.Join(tmpDir(), "ra")
	for k, j := range jobs {
		if len(j.segs) > 0 { // cất riêng, vì thư mục của lượt chạy sẽ bị xóa ở lần sau
			os.MkdirAll(out, 0o755)
			src, dst := strings.TrimSuffix(j.segs[0].Pdf, ".pdf"), filepath.Join(out, fmt.Sprintf("%d-%d", time.Now().UnixMilli(), k))
			moveFile(src+".pdf", dst+".pdf")
			moveFile(src+".synctex.gz", dst+".synctex.gz")
			for i := range j.segs {
				j.segs[i].Pdf = dst + ".pdf"
				if j.err == nil && !reAnyErr.MatchString(j.log) {
					kept[hashes[j.segs[i].group]] = j.segs[i]
				}
			}
			for i, t := range j.secs {
				s.Parts[i].Fast = t
			}
		}
		segs = append(segs, j.segs...)
		if j.err != nil {
			ok = false
		}
		ms := parseLog(j.log, dir)
		for i := range ms {
			if filepath.Base(ms[i].File) == quickName+".tex" {
				ms[i].File = r.Main
			}
			if m := &ms[i]; m.Kind == "error" && m.Line > 0 {
				if t, err := readText(m.File); err == nil {
					if ls := strings.Split(t.Text, "\n"); m.Line <= len(ls) && strings.Contains(ls[m.Line-1], `\end{tikzpicture}`) {
						m.Hint = strings.TrimSpace("Lỗi nằm trong hình kết thúc ở dòng này. " + m.Hint)
					}
				}
			}
		}
		for _, m := range ms { // nhắc nhở của riêng cách dựng từng phần thì bỏ
			if !strings.HasPrefix(strings.ToLower(filepath.Clean(m.File)), strings.ToLower(filepath.Clean(tmpDir()))) {
				msgs = append(msgs, m)
			}
		}
		log += j.log + "\n"
	}
	if b, err := json.Marshal(s); err == nil {
		p := filepath.Join(stateDir(r.Main), "moc.json")
		m := time.UnixMilli(mtime(p))
		os.WriteFile(p, b, 0o644)
		os.Chtimes(p, m, m)
	}
	use := map[string]bool{}
	for _, x := range segs {
		use[filepath.Base(x.Pdf)] = true
	}
	for _, x := range kept {
		use[filepath.Base(x.Pdf)] = true
	}
	old, _ := filepath.Glob(filepath.Join(globEsc(out), "*.pdf"))
	for _, f := range old {
		if !use[filepath.Base(f)] {
			os.Remove(f)
			os.Remove(strings.TrimSuffix(f, ".pdf") + ".synctex.gz")
		}
	}
	if len(segs) == 0 && !stopped.Load() {
		if len(msgs) == 0 {
			return nil
		}
		ok = false
	}
	sort.Slice(segs, func(i, j int) bool { return segs[i].A < segs[j].A })
	for _, g := range todo {
		for i := gs[g][0]; i <= gs[g][1]; i++ {
			names = append(names, filepath.Base(s.Parts[i].File))
		}
	}
	sort.Strings(names)
	res["ok"], res["stopped"], res["segs"], res["parts"] = ok && !stopped.Load(), stopped.Load(), segs, names
	hintNear(msgs, r.Main)
	res["messages"], res["log"], res["ms"] = msgs, log, time.Since(t0).Milliseconds()
	return res
}

func runJob(j *job, s *buildState, gs [][2]int, raw []byte, fmtFile, key, main, base, engine string, pre []string) {
	dir, sd := filepath.Dir(main), stateDir(main)
	if j.err = freshDir(j.dir, dir); j.err != nil {
		return
	}
	var moc bytes.Buffer
	ctx := key
	for i, p := range s.Parts {
		fmt.Fprintf(&moc, "\\expandafter\\def\\csname gt@B%d\\endcsname{%s}%%\n\\expandafter\\def\\csname gt@E%d\\endcsname{%s}%%\n", i+1, p.B, i+1, p.E)
	}
	for _, g := range j.groups {
		for i := gs[g][0]; i <= gs[g][1]; i++ {
			fmt.Fprintf(&moc, "\\expandafter\\def\\csname gt@T%d\\endcsname{}%%\n", i+1)
			ctx += drawContext(s.Parts[i].File)
		}
	}
	fmt.Fprintf(&moc, "\\def\\gt@ctx{%s}%%\n%s", sum([]byte(ctx)), figureList())
	aux0, _ := os.ReadFile(filepath.Join(sd, "ban.aux"))
	heads := readSpots(aux0)
	moc.WriteString(heads.tex())
	os.WriteFile(filepath.Join(j.dir, "gtmoc.tex"), moc.Bytes(), 0o644)
	at := func(e string) string { return filepath.Join(j.dir, quickName+e) }
	put := func(extra []byte) {
		os.WriteFile(at(".aux"), append(append([]byte{}, aux0...), extra...), 0o644)
		for _, e := range []string{".toc", ".out", ".lof", ".lot"} {
			if b, err := os.ReadFile(filepath.Join(sd, "ban"+e)); err == nil {
				os.WriteFile(at(e), b, 0o644)
			}
		}
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	noFig := ""
	run := func(useFmt bool) bool {
		os.Remove(at(".pdf"))
		src, a := append([]byte(noFig+`\def\gtdoan{\input{gtmoc}}\input{`+slash(filepath.Join(tmpDir(), "ghi-moc.tex"))+`}`), raw...), append([]string{}, pre...)
		if useFmt {
			i := beginDoc(raw)
			src = append(bytes.Repeat([]byte("%\n"), bytes.Count(raw[:i], []byte("\n"))), raw[i:]...)
			for k := range a {
				if strings.HasPrefix(a[k], "-fmt=") {
					a[k] = "-fmt=" + slash(strings.TrimSuffix(fmtFile, ".fmt"))
				}
			}
		}
		os.WriteFile(at(".tex"), src, 0o644)
		a = append(a, "-output-directory="+slash(j.dir))
		out, err := runTex(engine, append(a, texFlags...), dir, []string{quickName + ".tex"}, "TEXINPUTS="+slash(j.dir)+string(os.PathListSeparator), false)
		b, _ := os.ReadFile(at(".log"))
		if j.log = toUTF8(b); len(b) == 0 {
			j.log = "! Bộ LaTeX không chạy được: " + strings.TrimSpace(out)
		}
		j.err = err
		return err == nil && strings.Contains(j.log, "Output written on")
	}
	ms := func() []mark { return readMarks(at(".gtx")) }
	put(nil)
	ok := false
	if fmtFile != "" {
		ok = run(true)
	}
	if fmtFile == "" {
		ok = run(false)
	}
	if !stopped.Load() && (!ok || strings.Contains(j.log, `\gt@`) && reGtErr.MatchString(j.log)) { // bài có kiểu gọi hình khác thường
		if !ok && strings.Contains(j.log, "/tam/hinh/") {
			os.RemoveAll(figDir())
		}
		noFig = `\def\gtkhonghinh{}`
		put(nil)
		if ok = run(false); ok && fmtFile != "" {
			os.WriteFile(fmtFile+".hong", nil, 0o644) // có gói không chịu được khuôn làm sẵn, từ nay bỏ qua
		}
	}
	saveFigures(j.dir, at(".pdf"))
	if ok && !stopped.Load() { // có tham chiếu hoặc vị trí mới: chạy thêm một lượt
		b, _ := os.ReadFile(at(".aux"))
		if extra := newMarks(aux0, b, func(id int) bool {
			for _, g := range j.groups {
				a, z := gs[g][0], gs[g][1]
				from, to, end := 0, serial(s.Parts[z].E), s.Pages
				if a > 0 {
					from = serial(s.Parts[a-1].E)
				}
				if z+1 < len(s.Parts) {
					end = s.Parts[z+1].BS
				}
				if id > from && id <= to || id >= 1000000+100*s.Parts[a].BS && id < 1000000+100*end+100 {
					return true
				}
			}
			return false
		}, heads); len(extra) > 0 {
			put(extra)
			ok = run(fmtFile != "" && mtime(fmtFile+".hong") == 0)
		}
	}
	if !ok || stopped.Load() {
		if j.err == nil {
			j.err = os.ErrInvalid
		}
		return
	}
	first, enter := map[int]mark{}, 0.
	j.secs = map[int]float64{}
	last := 0
	for _, m := range ms() {
		if m.kind == "B" {
			enter = m.at
		} else if m.kind == "E" {
			j.secs[m.n-1] = m.at - enter
		}
		if m.kind == "B" || m.kind == "b" {
			first[m.n] = m
		} else if m.kind == "Z" {
			last = m.pages
		}
	}
	for _, g := range j.groups {
		a, z := gs[g][0], gs[g][1]
		x := seg{group: g, A: s.Parts[a].BS + 1, B: s.Pages, Pdf: at(".pdf"), From: first[a+1].pages + 1}
		end := last
		if z+1 < len(s.Parts) {
			x.B, end = s.Parts[z+1].BS, first[z+2].pages
		}
		if x.N = end - x.From + 1; x.N > 0 && last > 0 {
			j.segs = append(j.segs, x)
		}
	}
}

var reMark = regexp.MustCompile(`(?m)^\\(?:pgfsyspdfmark|newlabel) ?\{([^}]*)\}.*$`)

// Số thứ tự hình đã ghi trong mốc: \gtp{trang}{số hình}...
func serial(st string) int {
	f := strings.SplitN(st, "{", 4)
	if len(f) < 3 {
		return 0
	}
	n, _ := strconv.Atoi(strings.SplitN(f[2], "}", 2)[0])
	return n
}

// Dòng \newlabel và vị trí hình trong .aux mới mà bản cũ chưa có hoặc ghi khác, chỉ tính hình thuộc phần đang dựng.
func newMarks(old, cur []byte, mine func(int) bool, heads spots) []byte {
	was := map[string]string{}
	for _, m := range reMark.FindAllSubmatch(old, -1) {
		was[string(m[1])] = string(m[0])
	}
	var out bytes.Buffer
	for _, m := range reMark.FindAllSubmatch(cur, -1) {
		pic := m[0][1] == 'p' || bytes.HasPrefix(m[1], []byte("pgfid"))
		if v, ok := was[string(m[1])]; ok && (v == string(m[0]) || !pic) {
			continue
		}
		if x := reSpot.FindSubmatch(m[0]); x != nil && len(m[1]) > 11 && heads.has(fmt.Sprintf("{%ssp}{%ssp}", x[2], x[3])) {
			continue // trang mới thêm, đầu trang nằm đúng chỗ như các trang khác
		}
		if pic {
			if id, err := strconv.Atoi(strings.TrimPrefix(string(m[1]), "pgfid")); err == nil && !mine(id) {
				continue
			}
		}
		out.Write(m[0])
		out.WriteByte('\n')
	}
	return out.Bytes()
}

// Thư mục tạm có sẵn các thư mục con của bài, vì bài có thể ghi file vào đó (Ansbook/...).
func freshDir(d, like string) error {
	os.RemoveAll(d)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	n := 0
	var walk func(rel string, lv int)
	walk = func(rel string, lv int) {
		es, _ := os.ReadDir(filepath.Join(like, rel))
		for _, e := range es {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && n < 200 {
				n++
				p := filepath.Join(rel, e.Name())
				os.MkdirAll(filepath.Join(d, p), 0o755)
				if lv < 2 {
					walk(p, lv+1)
				}
			}
		}
	}
	walk("", 0)
	return nil
}

func beginDoc(raw []byte) int {
	if bytes.HasPrefix(raw, []byte(`\begin{document}`)) {
		return 0
	}
	return bytes.Index(raw, []byte("\n\\begin{document}")) + 1
}

// Tên file khuôn .fmt chứa sẵn phần khai báo, đổi theo nội dung phần đó.
func preFormat(main string, raw []byte, files map[string]string, own []map[string]string) string {
	i := beginDoc(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
	if i <= 0 {
		return ""
	}
	ks := []string{}
	self := strings.ToLower(filepath.Clean(main))
next:
	for f, h := range files {
		if f == self {
			continue
		}
		for _, o := range own {
			if _, in := o[f]; in {
				continue next
			}
		}
		ks = append(ks, f+h)
	}
	sort.Strings(ks)
	return filepath.Join(tmpDir(), "khuon-"+sum([]byte(self + hookTex + string(raw[:i]) + strings.Join(ks, "|")))[:16]+".fmt")
}

// Làm khuôn sau khi đã dựng xong cả bài, để lần sửa kế tiếp khỏi đọc lại phần khai báo.
func makeFormat(main, engine string, pre []string) {
	s := loadState(main)
	raw, err := os.ReadFile(main)
	if s == nil || err != nil || s.Total < 4 || hookFile() == "" {
		return
	}
	dir := filepath.Dir(main)
	own := []map[string]string{}
	for _, p := range s.Parts {
		o := map[string]string{}
		if p.File != "" {
			closure(dir, p.File, o)
		}
		own = append(own, o)
	}
	f := preFormat(main, raw, hashFiles(main), own)
	if f == "" || mtime(f) != 0 || mtime(f+".hong") != 0 {
		return
	}
	old, _ := filepath.Glob(filepath.Join(globEsc(tmpDir()), "khuon-*.fmt"))
	if len(old) > 3 {
		sort.Slice(old, func(i, j int) bool { return mtime(old[i]) < mtime(old[j]) })
		for _, o := range old[:len(old)-3] {
			os.Remove(o)
			os.Remove(o + ".hong")
		}
	}
	d := filepath.Join(tmpDir(), "khuon")
	if freshDir(d, dir) != nil {
		return
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	src := `\def\gtdoan{\input{gtmoc}}\def\gtkhuon{}\input{` + slash(filepath.Join(tmpDir(), "ghi-moc.tex")) + `}` + string(raw[:beginDoc(raw)]) + "\n\\gondump\n"
	os.WriteFile(filepath.Join(d, "khuon.tex"), []byte(src), 0o644)
	a := []string{"-ini", "-jobname=khuon", "-progname=pdflatex", "-output-directory=" + slash(d), "-interaction=nonstopmode", "-no-shell-escape"}
	runTex(engine, a, dir, []string{"&pdflatex", "khuon.tex"}, "TEXINPUTS="+slash(d)+string(os.PathListSeparator), true)
	log, _ := os.ReadFile(filepath.Join(d, "khuon.log"))
	if !stopped.Load() && !bytes.Contains(log, []byte("\n! ")) {
		moveFile(filepath.Join(d, "khuon.fmt"), f)
	}
	os.RemoveAll(d)
}

var (
	reTikzEnv = regexp.MustCompile(`(?s)\\begin\{tikzpicture\}.*?\\end\{tikzpicture\}`)
	reDefLine = regexp.MustCompile(`\\(?:def|edef|let|(?:re)?newcommand|tikzset|tikzstyle|pgfmath\w*|setlength|colorlet|definecolor|usetikzlibrary|pgfplotsset)[^a-zA-Z]`)
	reGtErr   = regexp.MustCompile(`(?m)^(?:\S.*:\d+|!).*\\gt@`)
	reFigKey  = regexp.MustCompile(`^[0-9A-F]{32}$`)
	figMu     sync.Mutex
)

// Các dòng khai báo nằm ngoài hình có thể làm hình thay đổi.
func drawContext(f string) string {
	b, _ := os.ReadFile(f)
	out := ""
	for _, l := range strings.Split(reTikzEnv.ReplaceAllString(string(b), ""), "\n") {
		if l = stripComment(l); reDefLine.MatchString(l) {
			out += l + "\n"
		}
	}
	return out
}

func figDir() string { return filepath.Join(tmpDir(), "hinh") }

func figureList() string {
	figMu.Lock()
	defer figMu.Unlock()
	b, _ := os.ReadFile(filepath.Join(figDir(), "ds.txt"))
	var out strings.Builder
	have := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Split(l, ";")
		if len(f) != 7 {
			continue
		}
		p := filepath.Join(figDir(), f[1])
		if _, ok := have[f[1]]; !ok {
			have[f[1]] = mtime(p) != 0
		}
		if have[f[1]] {
			fmt.Fprintf(&out, "\\gth{%s}{%s}{%s}{%s}{%s}{%s}{%s}%%\n", f[0], slash(p), f[2], f[3], f[4], f[5], f[6])
		}
	}
	return out.String()
}

func saveFigures(dir, pdf string) {
	b, _ := os.ReadFile(strings.TrimSuffix(pdf, ".pdf") + ".gtx")
	add, name := "", time.Now().Format("0102150405")+"-"+filepath.Base(dir)+".pdf"
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		if f := strings.Split(l, ";"); f[0] == "H" && len(f) >= 7 && reFigKey.MatchString(f[1]) {
			add += strings.Join([]string{f[1], name, f[2], f[3], f[4], f[5], f[6]}, ";") + "\n"
		}
	}
	d, err := os.ReadFile(pdf)
	if add == "" || err != nil || stopped.Load() {
		return
	}
	figMu.Lock()
	defer figMu.Unlock()
	os.MkdirAll(figDir(), 0o755)
	if os.WriteFile(filepath.Join(figDir(), name), d, 0o644) != nil {
		return
	}
	ls := filepath.Join(figDir(), "ds.txt")
	old, _ := os.ReadFile(ls)
	keep := ""
	fs, _ := filepath.Glob(filepath.Join(globEsc(figDir()), "*.pdf"))
	sort.Strings(fs)
	for len(fs) > 40 {
		os.Remove(fs[0])
		fs = fs[1:]
	}
	for _, l := range strings.Split(string(old), "\n") {
		if f := strings.Split(l, ";"); len(f) == 7 && mtime(filepath.Join(figDir(), f[1])) != 0 {
			keep += l + "\n"
		}
	}
	os.WriteFile(ls, []byte(keep+add), 0o644)
}
