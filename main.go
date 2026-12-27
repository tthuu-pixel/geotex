// GeoTex: soạn và chạy LaTeX gọn nhẹ
package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed web/dist
var webFS embed.FS

var (
	token    string
	dataDir  string
	lockData []byte
	exeDir   string
)

type instance struct {
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func main() {
	exe, _ := os.Executable()
	exeDir = filepath.Dir(exe)
	if d := os.Getenv("GEOTEX_DATA"); d != "" {
		dataDir = d
	} else if d, err := os.UserConfigDir(); err == nil {
		dataDir = filepath.Join(d, "GeoTex")
	}
	if _, err := os.Stat(dataDir); err != nil { // giữ lại thiết lập của bản tên cũ
		old := filepath.Join(filepath.Dir(dataDir), "TeXGon")
		os.MkdirAll(dataDir, 0o755)
		for _, f := range []string{"cau-hinh.json", "chua-luu.json"} {
			if b, err := os.ReadFile(filepath.Join(old, f)); err == nil {
				os.WriteFile(filepath.Join(dataDir, f), b, 0o644)
			}
		}
	}
	os.MkdirAll(dataDir, 0o755)
	if u := os.Getenv("GEOTEX_XEM"); strings.HasPrefix(u, "http://127.0.0.1:") {
		runViewer(u)
		return
	}
	var files []string
	for _, a := range os.Args[1:] {
		if p, err := filepath.Abs(a); err == nil && !strings.HasPrefix(a, "--") {
			files = append(files, p)
		}
	}
	lock := filepath.Join(dataDir, "dang-chay.json")
	if handOver(lock, files) {
		return
	}
	b := make([]byte, 24)
	rand.Read(b)
	token = hex.EncodeToString(b)
	ln, err := net.Listen("tcp", "127.0.0.1:"+envOr("GEOTEX_PORT", "0"))
	if err != nil {
		fatalBox("Không mở được cổng nội bộ: " + err.Error())
		return
	}
	port := ln.Addr().(*net.TCPAddr).Port
	j, _ := json.Marshal(instance{port, token})
	lockData = j
	os.WriteFile(lock, j, 0o600)
	defer releaseLock()
	cleanOld()
	os.RemoveAll(filepath.Join(tmpDir(), "ra"))
	queueOpen(files)
	sub, _ := fs.Sub(webFS, "web/dist")
	mux := http.NewServeMux()
	routes(mux)
	static := http.FileServer(http.FS(sub))
	host := fmt.Sprintf("127.0.0.1:%d", port)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "forbidden", 403)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if r.Header.Get("X-Token") != token {
				http.Error(w, "forbidden", 403)
				return
			}
			mux.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		if strings.HasSuffix(r.URL.Path, ".mjs") {
			w.Header().Set("Content-Type", "text/javascript")
		}
		static.ServeHTTP(w, r)
	})
	go http.Serve(ln, h)
	url := "http://" + host + "/#" + token
	pageURL = "http://" + host + "/xem.html#" + token
	if os.Getenv("GEOTEX_HEADLESS") != "" {
		fmt.Println(url)
		select {}
	}
	runWindow(url)
	closeViewer()
	stopCompile()
	for i := 0; i < 100 && busy.Load(); i++ { // chờ trả lại PDF và .aux của bản trước
		time.Sleep(30 * time.Millisecond)
	}
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// Nếu chương trình đang mở sẵn thì chuyển file sang cửa sổ đó.
func handOver(lock string, files []string) bool {
	b, err := os.ReadFile(lock)
	if err != nil {
		return false
	}
	var in instance
	if json.Unmarshal(b, &in) != nil || in.Port == 0 {
		return false
	}
	body, _ := json.Marshal(files)
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/handover", in.Port), strings.NewReader(string(body)))
	req.Header.Set("X-Token", in.Token)
	c := http.Client{Timeout: 1500 * time.Millisecond}
	res, err := c.Do(req)
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == 200
}

// Chỉ xóa file đánh dấu của chính cửa sổ này.
func releaseLock() {
	p := filepath.Join(dataDir, "dang-chay.json")
	if b, err := os.ReadFile(p); err == nil && string(b) == string(lockData) {
		os.Remove(p)
	}
}
