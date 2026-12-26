package main

import (
	"bufio"
	"compress/gzip"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

const sp = 65781.76 // sp trong 1bp

type rec struct {
	kind         byte
	tag, line    int
	x, y         float64
	w, h, d      float64
	page, parent int
}

type syncData struct {
	mu     sync.Mutex
	names  map[int]string // tên file thật, đã dò
	inputs map[int]string
	recs   []rec
	mtime  int64
	path   string
}

var (
	syncMu    sync.Mutex
	syncCache *syncData
)

func loadSync(pdf string) (*syncData, error) {
	p := strings.TrimSuffix(pdf, filepath.Ext(pdf)) + ".synctex.gz"
	syncMu.Lock()
	defer syncMu.Unlock()
	m := mtime(p)
	if syncCache != nil && syncCache.path == p && syncCache.mtime == m {
		return syncCache, nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, errors.New("Chưa có dữ liệu đồng bộ, hãy biên dịch trước.")
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	s := &syncData{names: map[int]string{}, inputs: map[int]string{}, mtime: m, path: p}
	sc := bufio.NewScanner(z)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	page := 0
	st := []int{-1}
	unit, xo, yo := 1.0, 0.0, 0.0
	for sc.Scan() {
		l := sc.Text()
		if l == "" {
			continue
		}
		switch l[0] {
		case 'I':
			if a := strings.SplitN(l, ":", 3); len(a) == 3 && a[0] == "Input" {
				t, _ := strconv.Atoi(a[1])
				s.inputs[t] = a[2]
			}
		case 'U':
			if v, err := strconv.ParseFloat(strings.TrimPrefix(l, "Unit:"), 64); err == nil && v > 0 {
				unit = v
			}
		case 'X':
			xo, _ = strconv.ParseFloat(strings.TrimPrefix(l, "X Offset:"), 64)
		case 'Y':
			yo, _ = strconv.ParseFloat(strings.TrimPrefix(l, "Y Offset:"), 64)
		case '{':
			page, _ = strconv.Atoi(l[1:])
			st = []int{-1}
		case ']', ')':
			if len(st) > 1 {
				st = st[:len(st)-1]
			}
		case '[', '(', 'h', 'v', 'k', 'g', '$', 'x', 'r':
			if page == 0 {
				continue
			}
			a := strings.Split(l[1:], ":")
			if len(a) < 2 {
				continue
			}
			tl, xy := strings.Split(a[0], ","), strings.Split(a[1], ",")
			if len(tl) < 2 || len(xy) < 2 {
				if l[0] == '[' || l[0] == '(' {
					st = append(st, st[len(st)-1])
				}
				continue
			}
			r := rec{kind: l[0], page: page, parent: st[len(st)-1]}
			r.tag, _ = strconv.Atoi(tl[0])
			r.line, _ = strconv.Atoi(tl[1])
			num := func(v string) float64 { f, _ := strconv.ParseFloat(v, 64); return f * unit / sp }
			r.x, r.y = num(xy[0])+xo/sp, num(xy[1])+yo/sp
			if len(xy) > 1 && xy[1] == "=" && len(s.recs) > 0 {
				r.y = s.recs[len(s.recs)-1].y
			}
			if len(a) > 2 {
				if b := strings.Split(a[2], ","); len(b) == 3 {
					r.w, r.h, r.d = num(b[0]), num(b[1]), num(b[2])
				}
			}
			s.recs = append(s.recs, r)
			if l[0] == '[' || l[0] == '(' {
				st = append(st, len(s.recs)-1)
			}
		}
	}
	syncCache = s
	return s, nil
}

func lookup(dir, seg string) string {
	if seg == ".." {
		return seg
	}
	if _, err := os.Stat(filepath.Join(dir, seg)); err == nil && !strings.Contains(seg, "?") {
		return seg
	}
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		n := []rune(e.Name())
		if len(n) != len(seg) {
			continue
		}
		ok := true
		for i, c := range n {
			if b := seg[i]; b != '?' && b < 128 && c < 128 && unicode.ToLower(rune(b)) != unicode.ToLower(c) || c < 128 && (b == '?' || b >= 128) {
				ok = false
				break
			}
		}
		if ok {
			return e.Name()
		}
	}
	return seg
}

func (s *syncData) file(tag int, dir, main string) string {
	if p, ok := s.names[tag]; ok {
		return p
	}
	p := s.realName(tag, dir, main)
	s.names[tag] = p
	return p
}

// Trên Windows, pdfTeX ghi đường dẫn theo bảng mã cũ nên chữ có dấu bị hỏng:
// dò lại tên thật trong thư mục.
func (s *syncData) realName(tag int, dir, main string) string {
	raw := s.inputs[tag]
	if raw == "" {
		return ""
	}
	if i := strings.Index(raw, "/./"); i >= 0 {
		raw = raw[i+3:]
	}
	p := filepath.FromSlash(raw)
	if !filepath.IsAbs(p) {
		q := dir
		for _, seg := range strings.Split(filepath.ToSlash(raw), "/") {
			q = filepath.Join(q, lookup(q, seg))
		}
		p = q
	}
	p = filepath.Clean(p)
	if strings.HasPrefix(filepath.Base(p), quickName) {
		return main
	}
	return p
}

type syncReq struct {
	Pdf  string  `json:"pdf"`
	Main string  `json:"main"`
	File string  `json:"file"`
	Line int     `json:"line"`
	Page int     `json:"page"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

func forward(r syncReq) (any, error) {
	s, err := loadSync(r.Pdf)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Dir(r.Main)
	tags := map[int]bool{}
	for t := range s.inputs {
		if same(s.file(t, dir, r.Main), r.File) {
			tags[t] = true
		}
	}
	best, bd := -1, math.MaxInt
	for i, k := range s.recs {
		if !tags[k.tag] || k.kind == '[' || k.kind == 'v' {
			continue
		}
		d := k.line - r.Line
		if d < 0 {
			d = -d*2 + 1 // ưu tiên dòng sau
		} else {
			d *= 2
		}
		if k.kind == '(' || k.kind == 'h' {
			d++
		}
		if d < bd {
			best, bd = i, d
		}
	}
	if best < 0 {
		return nil, errors.New("Phần này không có trong bản PDF đang xem.")
	}
	k := s.recs[best]
	b := k // hộp dòng chứa nó
	for q := k.parent; q >= 0; q = s.recs[q].parent {
		if s.recs[q].kind == '(' {
			b = s.recs[q]
			break
		}
	}
	return M{"page": k.page, "x": b.x, "y": b.y - math.Max(b.h, 6), "w": math.Max(b.w, 40), "h": math.Max(b.h, 6) + b.d + 2}, nil
}

func inverse(r syncReq) (any, error) {
	s, err := loadSync(r.Pdf)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Dir(r.Main)
	texDir := strings.ToLower(filepath.Clean(texRoot()))
	pre := preambleFiles(r.Main) // logo, nền trang... vẽ từ file khai báo
	ok := map[int]bool{}
	for t := range s.inputs {
		f := s.file(t, dir, r.Main)
		if e := strings.ToLower(filepath.Ext(f)); e == ".tex" && !strings.HasPrefix(strings.ToLower(f), texDir) && !pre[strings.ToLower(f)] {
			ok[t] = true
		}
	}
	// Khung trang, đầu trang, chân trang đều mang dòng của file chính lúc sang trang:
	// chỉ chọn chúng khi quanh đó không có nội dung nào khác.
	frame := rec{tag: -1}
	for _, k := range s.recs {
		if k.page == r.Page {
			frame = k
			break
		}
	}
	framePen := 0.0 // sang trang ngay giữa bài: dòng đó cũng là nội dung thật
	if same(s.file(frame.tag, dir, r.Main), r.Main) {
		framePen = 200
	}
	best, bd := -1, math.MaxFloat64
	for i, k := range s.recs {
		if k.page != r.Page || !ok[k.tag] || k.kind == '[' || k.kind == 'v' {
			continue
		}
		dx, dy := 0.0, 0.0
		if k.kind == '(' || k.kind == 'h' {
			if r.X < k.x {
				dx = k.x - r.X
			} else if r.X > k.x+k.w {
				dx = r.X - k.x - k.w
			}
			top, bot := k.y-k.h, k.y+k.d
			if r.Y < top {
				dy = top - r.Y
			} else if r.Y > bot {
				dy = r.Y - bot
			}
			dx += 3 + k.w/50 + k.h/5 // hộp nhỏ được ưu tiên
		} else {
			dx = math.Abs(r.X - k.x)
			if r.Y > k.y+3 {
				dy = r.Y - k.y - 3
			} else if r.Y < k.y-9 {
				dy = k.y - 9 - r.Y
			}
		}
		d := dx + dy*8
		if k.tag == frame.tag && k.line == frame.line {
			d += framePen
		}
		if d < bd {
			best, bd = i, d
		}
	}
	if best < 0 {
		return nil, errors.New("Không tìm được dòng tương ứng.")
	}
	k := s.recs[best]
	return M{"file": s.file(k.tag, dir, r.Main), "line": k.line}, nil
}

func preambleFiles(main string) map[string]bool {
	out := map[string]bool{}
	t, err := readText(main)
	if err != nil {
		return out
	}
	head, _, found := strings.Cut(t.Text, "\\begin{document}")
	if !found {
		return out
	}
	dir := filepath.Dir(main)
	var add func(text string)
	add = func(text string) {
		for _, l := range strings.Split(text, "\n") {
			for _, m := range reInput.FindAllStringSubmatch(stripComment(l), -1) {
				p := resolve(dir, m[1])
				if k := strings.ToLower(filepath.Clean(p)); p != "" && !out[k] {
					out[k] = true
					if f, err := readText(p); err == nil {
						add(f.Text)
					}
				}
			}
		}
	}
	add(head)
	return out
}
