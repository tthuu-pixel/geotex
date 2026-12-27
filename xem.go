package main

// Khung PDF tách ra cửa sổ riêng: một tiến trình GeoTex thứ hai chỉ hiện trang xem.html.
// Hai cửa sổ nói chuyện với nhau qua hai hàng đợi ở đây.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type mailbox struct {
	mu   sync.Mutex
	q    []json.RawMessage
	ping chan struct{}
}

var (
	boxes   = map[string]*mailbox{"chinh": {ping: make(chan struct{}, 1)}, "xem": {ping: make(chan struct{}, 1)}}
	viewMu  sync.Mutex
	viewCmd *exec.Cmd
	pageURL string
)

func (b *mailbox) put(m json.RawMessage) {
	b.mu.Lock()
	b.q = append(b.q, m)
	b.mu.Unlock()
	select {
	case b.ping <- struct{}{}:
	default:
	}
}

func (b *mailbox) take() []json.RawMessage {
	b.mu.Lock()
	defer b.mu.Unlock()
	q := b.q
	b.q = nil
	return q
}

type busReq struct {
	Who string          `json:"who"`
	Msg json.RawMessage `json:"msg"`
}

func busSend(r busReq) (any, error) {
	if b := boxes[r.Who]; b != nil {
		b.put(r.Msg)
	}
	return M{"ok": true}, nil
}

func busRecv(r busReq) (any, error) {
	b := boxes[r.Who]
	if b == nil {
		return M{"msgs": []int{}}, nil
	}
	end := time.After(20 * time.Second)
	for {
		if q := b.take(); len(q) > 0 {
			return M{"msgs": q}, nil
		}
		select {
		case <-b.ping:
		case <-end:
			return M{"msgs": []int{}}, nil
		}
	}
}

// Mở cửa sổ xem. win = false: trang tự mở bằng window.open.
func openViewer(struct{}) (any, error) {
	viewMu.Lock()
	defer viewMu.Unlock()
	if viewCmd != nil {
		return M{"win": true}, nil
	}
	boxes["xem"].take()
	if !hasWindow() {
		return M{"win": false}, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	c := exec.Command(exe)
	c.Env = append(os.Environ(), "GEOTEX_XEM="+pageURL)
	if err := c.Start(); err != nil {
		return nil, err
	}
	viewCmd = c
	go func() {
		c.Wait()
		viewMu.Lock()
		viewCmd = nil
		viewMu.Unlock()
		boxes["chinh"].put(json.RawMessage(`{"t":"closed"}`))
	}()
	return M{"win": true}, nil
}

func closeViewer() {
	viewMu.Lock()
	defer viewMu.Unlock()
	if viewCmd != nil && viewCmd.Process != nil {
		viewCmd.Process.Kill()
	}
}

// ---- gợi ý khi gõ: lệnh và môi trường khai báo trong bài, tên file để \input ----

var (
	reNewCmd = regexp.MustCompile(`\\(?:re)?(?:newcommand|providecommand|DeclareRobustCommand)\*?\s*\{?\s*(\\[a-zA-Z]+)\s*\}?\s*(?:\[(\d)\])?`)
	reNewDoc = regexp.MustCompile(`\\(?:New|Renew|Provide|Declare)DocumentCommand\s*\{?\s*(\\[a-zA-Z]+)\s*\}?\s*\{([^{}]*(?:\{[^{}]*\}[^{}]*)*)\}`)
	reDefCmd = regexp.MustCompile(`\\(?:def|gdef|let)\s*(\\[a-zA-Z]+)((?:#\d)*)`)
	reCsDef  = regexp.MustCompile(`\\def\\csname\s+([a-zA-Z]+)#1\\endcsname`) // \taochedo{ex}: \dongke#1 thành \dongkeex, \dongkebt...
	reNewEnv = regexp.MustCompile(`\\(?:(?:re)?newenvironment|(?:New|Renew|Provide|Declare)DocumentEnvironment|newtcolorbox|newtcbtheorem|newtheorem)\*?\s*(?:\[[^\]]*\])?\s*\{([a-zA-Z*]+)\}`)
	reMandat = regexp.MustCompile(`m`)
)

// Lệnh (kèm số tham số) và môi trường khai báo trong các file của bài.
func projectCmds(main string) (map[string]int, map[string]bool) {
	dir, seen := filepath.Dir(main), map[string]bool{}
	var visit func(f string)
	visit = func(f string) {
		if seen[f] {
			return
		}
		seen[f] = true
		t, _ := readText(f)
		for _, l := range strings.Split(t.Text, "\n") {
			for _, m := range reInput.FindAllStringSubmatch(stripComment(l), -1) {
				if p := resolve(dir, m[1]); p != "" {
					visit(p)
				}
			}
		}
	}
	visit(main)
	cmds, envs := map[string]int{}, map[string]bool{}
	for f := range seen {
		t, err := readText(f)
		if err != nil {
			continue
		}
		var b strings.Builder
		for _, l := range strings.Split(t.Text, "\n") {
			b.WriteString(stripComment(l) + "\n")
		}
		s := b.String()
		for _, m := range reDefCmd.FindAllStringSubmatch(s, -1) {
			if _, ok := cmds[m[1]]; !ok {
				cmds[m[1]] = len(m[2]) / 2
			}
		}
		for _, m := range reCsDef.FindAllStringSubmatch(s, -1) {
			for _, k := range []string{"ex", "bt", "vd"} {
				cmds[`\`+m[1]+k] = 0
			}
		}
		for _, m := range reNewCmd.FindAllStringSubmatch(s, -1) {
			n := 0
			if m[2] != "" {
				n = int(m[2][0] - '0')
			}
			cmds[m[1]] = n
		}
		for _, m := range reNewDoc.FindAllStringSubmatch(s, -1) {
			cmds[m[1]] = len(reMandat.FindAllString(regexp.MustCompile(`\{[^{}]*\}`).ReplaceAllString(m[2], ""), -1))
		}
		for _, m := range reNewEnv.FindAllStringSubmatch(s, -1) {
			envs[m[1]] = true
		}
	}
	return cmds, envs
}

// Tên lệnh có trong bài gần giống lệnh gõ sai.
func nearCmd(bad string, cmds map[string]int) string {
	best, d := "", min(3, len(bad)/3)+1
	for c := range cmds {
		if len(c) < 5 || len(bad) < 5 || !strings.EqualFold(c[:4], bad[:4]) {
			continue
		}
		if x := editDist(bad, c); x < d || x == d && best != "" && c < best {
			best, d = c, x
		}
	}
	return best
}

func editDist(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diag := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := diag
			if a[i-1] != b[j-1] {
				cost++
			}
			diag = row[j]
			row[j] = min(cost, row[j]+1, row[j-1]+1)
		}
	}
	return row[len(b)]
}

var reUndef = regexp.MustCompile(`Undefined control sequence\.? *(\\[a-zA-Z]+)`)

func hintNear(msgs []message, main string) {
	var cmds map[string]int
	for i := range msgs {
		if m := reUndef.FindStringSubmatch(msgs[i].Text); m != nil {
			if cmds == nil {
				cmds, _ = projectCmds(main)
			}
			if c := nearCmd(m[1], cmds); c != "" {
				msgs[i].Hint = "Lệnh " + m[1] + " chưa được định nghĩa. Trong bài có lệnh " + c + ", có phải bạn định dùng lệnh này?"
			}
		}
	}
}

func projectWords(r pathReq) (any, error) {
	dir := filepath.Dir(r.Path)
	cmds, envs := projectCmds(r.Path)
	files, imgs, n := []string{}, []string{}, 0
	var walk func(rel string, lv int)
	walk = func(rel string, lv int) {
		es, _ := os.ReadDir(filepath.Join(dir, rel))
		for _, e := range es {
			p := filepath.ToSlash(filepath.Join(rel, e.Name()))
			if n++; n > 6000 || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), quickName) {
				continue
			}
			if e.IsDir() {
				if lv < 3 {
					walk(p, lv+1)
				}
				continue
			}
			switch strings.ToLower(filepath.Ext(p)) {
			case ".tex":
				files = append(files, p[:len(p)-4])
			case ".png", ".jpg", ".jpeg", ".pdf":
				imgs = append(imgs, p)
			}
		}
	}
	walk("", 0)
	el := []string{}
	for e := range envs {
		el = append(el, e)
	}
	return M{"cmds": cmds, "envs": el, "files": files, "imgs": imgs}, nil
}
