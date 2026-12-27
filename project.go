package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var (
	reInput = regexp.MustCompile(`\\(?:input|include|subfile)\s*\{([^}]+)\}`)
	reSec   = regexp.MustCompile(`\\(part|chapter|section|subsection|subsubsection)\*?(?:\[[^\]]*\])?\s*(\{.*)?`)
	reRoot  = regexp.MustCompile(`(?i)%\s*!TeX\s+root\s*=\s*(.+)`)
	reClass = regexp.MustCompile(`(?m)^[^%\n]*\\documentclass`)
)

func stripComment(l string) string {
	for i := 0; i < len(l); i++ {
		if l[i] == '%' && (i == 0 || l[i-1] != '\\') {
			return l[:i]
		}
	}
	return l
}

func braceArg(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || s[0] != '{' {
		return ""
	}
	d := 0
	for i, c := range s {
		if c == '{' {
			d++
		} else if c == '}' {
			if d--; d == 0 {
				return s[1:i]
			}
		}
	}
	return s[1:]
}

func resolve(dir, name string) string {
	name = strings.Trim(strings.TrimSpace(name), `"`)
	p := filepath.FromSlash(name)
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	if s, err := os.Stat(p + ".tex"); err == nil && !s.IsDir() {
		return p + ".tex"
	}
	if s, err := os.Stat(p); err == nil && !s.IsDir() {
		return p
	}
	return ""
}

type node struct {
	Kind  string  `json:"kind"`
	Title string  `json:"title"`
	File  string  `json:"file"`
	Line  int     `json:"line"`
	Level int     `json:"level"`
	Miss  bool    `json:"miss,omitempty"`
	Kids  []*node `json:"kids,omitempty"`
}

var levels = map[string]int{"part": 0, "chapter": 1, "section": 2, "subsection": 3, "subsubsection": 4}

func scan(dir, file string, seen map[string]bool) *node {
	n := &node{Kind: "file", Title: filepath.Base(file), File: file, Line: 1}
	key := strings.ToLower(file)
	if seen[key] || len(seen) > 2000 {
		return n
	}
	seen[key] = true
	f, err := readText(file)
	if err != nil {
		n.Miss = true
		return n
	}
	for i, l := range strings.Split(f.Text, "\n") {
		l = stripComment(l)
		if !strings.Contains(l, `\`) {
			continue
		}
		if strings.Contains(l, `\newcommand`) || strings.Contains(l, `\renewcommand`) || strings.Contains(l, `\def\`) || strings.Contains(l, `\titleformat`) {
			continue
		}
		if m := reSec.FindStringSubmatch(l); m != nil {
			t := braceArg(m[2])
			if t != "" && !strings.Contains(t, "#") {
				lv, ok := levels[m[1]]
				if !ok {
					lv = 2
				}
				n.Kids = append(n.Kids, &node{Kind: "sec", Title: t, File: file, Line: i + 1, Level: lv})
			}
		}
		for _, m := range reInput.FindAllStringSubmatch(l, -1) {
			if strings.ContainsAny(m[1], `#\`) {
				continue
			}
			if p := resolve(dir, m[1]); p != "" {
				if !seen[strings.ToLower(p)] {
					k := scan(dir, p, seen)
					k.Title = strings.TrimSpace(m[1])
					n.Kids = append(n.Kids, k)
				}
			} else {
				n.Kids = append(n.Kids, &node{Kind: "file", Title: m[1], File: file, Line: i + 1, Miss: true})
			}
		}
	}
	return n
}

type projectReq struct {
	Path  string `json:"path"`
	Quick bool   `json:"quick"` // chỉ đọc file chính, để hiện danh sách ngay
}

func project(r projectReq) (any, error) {
	if r.Path == "" {
		return M{"tree": nil}, nil
	}
	dir, seen := filepath.Dir(r.Path), map[string]bool{}
	t, err := readText(r.Path)
	if err != nil {
		return M{"tree": scan(dir, r.Path, seen)}, nil
	}
	if r.Quick {
		n := &node{Kind: "file", Title: filepath.Base(r.Path), File: r.Path, Line: 1}
		for _, l := range strings.Split(t.Text, "\n") {
			for _, m := range reInput.FindAllStringSubmatch(stripComment(l), -1) {
				p := filepath.Join(dir, filepath.FromSlash(strings.TrimSpace(m[1])))
				if strings.ContainsAny(m[1], `#\`) || seen[p] {
					continue
				}
				seen[p] = true
				if filepath.Ext(p) == "" {
					p += ".tex"
				}
				n.Kids = append(n.Kids, &node{Kind: "file", Title: strings.TrimSpace(m[1]), File: p, Line: 1})
			}
		}
		return M{"tree": n}, nil
	}
	// ổ mạng, Google Drive: đọc trước nhiều file cùng lúc cho đỡ chờ
	var wg sync.WaitGroup
	slot := make(chan bool, 8)
	for _, m := range reInput.FindAllStringSubmatch(t.Text, -1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slot <- true
			if p := resolve(dir, m[1]); p != "" {
				os.ReadFile(p)
			}
			<-slot
		}()
	}
	wg.Wait()
	return M{"tree": scan(dir, r.Path, seen)}, nil
}

func same(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }

// file có nằm trong chuỗi \input của main không
func includes(dir, from, target string, seen map[string]bool) bool {
	if same(from, target) {
		return true
	}
	k := strings.ToLower(from)
	if seen[k] {
		return false
	}
	seen[k] = true
	f, err := readText(from)
	if err != nil {
		return false
	}
	for _, l := range strings.Split(f.Text, "\n") {
		for _, m := range reInput.FindAllStringSubmatch(stripComment(l), -1) {
			if p := resolve(dir, m[1]); p != "" && includes(dir, p, target, seen) {
				return true
			}
		}
	}
	return false
}

func findMain(file string) string {
	f, err := readText(file)
	if err != nil {
		return ""
	}
	if reClass.MatchString(f.Text) {
		return file
	}
	if m := reRoot.FindStringSubmatch(f.Text); m != nil {
		if p := resolve(filepath.Dir(file), m[1]); p != "" {
			return p
		}
	}
	dir := filepath.Dir(file)
	for i := 0; i < 3; i++ {
		es, _ := filepath.Glob(filepath.Join(globEsc(dir), "*.tex"))
		sort.Slice(es, func(a, b int) bool { return mtime(es[a]) > mtime(es[b]) })
		for _, e := range es {
			if strings.HasPrefix(filepath.Base(e), quickName) {
				continue
			}
			if t, err := readText(e); err == nil && reClass.MatchString(t.Text) && includes(dir, e, file, map[string]bool{}) {
				return e
			}
		}
		dir = filepath.Dir(dir)
	}
	return ""
}

func globEsc(s string) string { // ngoặc vuông trong tên thư mục
	return strings.NewReplacer("[", "?", "]", "?", "*", "?").Replace(s)
}

type hit struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

func searchFiles(r struct {
	Main  string `json:"main"`
	Query string `json:"query"`
	Case  bool   `json:"case"`
}) (any, error) {
	hits := []hit{}
	q := r.Query
	if !r.Case {
		q = strings.ToLower(q)
	}
	var walk func(n *node)
	walk = func(n *node) {
		if n.Kind != "file" {
			return
		}
		if t, err := readText(n.File); err == nil && !n.Miss {
			for i, l := range strings.Split(t.Text, "\n") {
				x := l
				if !r.Case {
					x = strings.ToLower(l)
				}
				if strings.Contains(x, q) && len(hits) < 2000 {
					hits = append(hits, hit{n.File, i + 1, strings.TrimSpace(l)})
				}
			}
		}
		for _, k := range n.Kids {
			walk(k)
		}
	}
	if r.Main != "" && q != "" {
		walk(scan(filepath.Dir(r.Main), r.Main, map[string]bool{}))
	}
	return M{"hits": hits}, nil
}
