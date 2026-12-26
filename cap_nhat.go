package main

// Tự cập nhật: hỏi bản phát hành mới nhất trên GitHub, tải về, đối chiếu mã SHA-256 rồi thay file.

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed phien-ban.txt
var versionFile string

var version = strings.TrimSpace(versionFile)

const releaseURL = "https://github.com/tthuu-pixel/geotex/releases/latest/download/"

type asset struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type release struct {
	Version string `json:"version"`
	Tex     string `json:"tex"`
	Notes   string `json:"notes"`
	Exe     asset  `json:"exe"`
	Setup   asset  `json:"setup"`
}

var (
	updating atomic.Bool
	upDone   atomic.Int64
)

func feed() string {
	if u := os.Getenv("GEOTEX_FEED"); u != "" { // chỉ dùng khi chạy thử
		return u
	}
	return releaseURL
}

func texVersion() string {
	b, _ := os.ReadFile(filepath.Join(texRoot(), "phien-ban.txt"))
	return strings.TrimSpace(string(b))
}

func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		var m, n int
		if i < len(x) {
			m, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			n, _ = strconv.Atoi(y[i])
		}
		if m != n {
			return m > n
		}
	}
	return false
}

func fetchRelease() (release, error) {
	var r release
	c := http.Client{Timeout: 15 * time.Second}
	res, err := c.Get(feed() + "phien-ban.json")
	if err != nil {
		return r, errors.New("Không kết nối được GitHub để kiểm tra bản mới.")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return r, errors.New("Chưa đọc được thông tin bản phát hành (mã " + strconv.Itoa(res.StatusCode) + ").")
	}
	return r, json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&r)
}

func checkUpdate(struct{}) (any, error) {
	r, err := fetchRelease()
	if err != nil {
		return nil, err
	}
	a := r.Exe
	if r.Tex != texVersion() {
		a = r.Setup
	}
	return M{"version": r.Version, "newer": newer(r.Version, version), "notes": r.Notes, "size": a.Size, "current": version}, nil
}

type counter struct{ w io.Writer }

func (c counter) Write(b []byte) (int, error) { upDone.Add(int64(len(b))); return c.w.Write(b) }

func download(a asset, dst string) error {
	if a.Name != filepath.Base(a.Name) || len(a.SHA256) != 64 {
		return errors.New("Thông tin bản phát hành không hợp lệ.")
	}
	res, err := http.Get(feed() + a.Name)
	if err != nil || res.StatusCode != 200 {
		return errors.New("Không tải được bản mới, thử lại sau.")
	}
	defer res.Body.Close()
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(counter{f}, h), res.Body)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), a.SHA256) {
		err = errors.New("File tải về bị hỏng, chưa cài. Thử lại sau.")
	}
	if err != nil {
		os.Remove(dst)
	}
	return err
}

func doUpdate(struct{}) (any, error) {
	if !updating.CompareAndSwap(false, true) {
		return nil, errors.New("Đang tải bản mới.")
	}
	defer updating.Store(false)
	upDone.Store(0)
	r, err := fetchRelease()
	if err != nil {
		return nil, err
	}
	if !newer(r.Version, version) {
		return nil, errors.New("Đang dùng bản mới nhất.")
	}
	var run *exec.Cmd
	if r.Tex == texVersion() { // chỉ thay chương trình, giữ nguyên bộ LaTeX
		self := filepath.Join(exeDir, "GeoTex.exe")
		fresh, old := filepath.Join(exeDir, "GeoTex.moi.exe"), filepath.Join(exeDir, "GeoTex.cu.exe")
		if err := download(r.Exe, fresh); err != nil {
			return nil, err
		}
		os.Remove(old)
		if err := os.Rename(self, old); err != nil {
			return nil, err
		}
		if err := os.Rename(fresh, self); err != nil {
			os.Rename(old, self)
			return nil, err
		}
		run = exec.Command(self)
	} else {
		p := filepath.Join(os.TempDir(), filepath.Base(r.Setup.Name))
		if err := download(r.Setup, p); err != nil {
			return nil, err
		}
		run = exec.Command(p)
	}
	releaseLock()
	if err := run.Start(); err != nil {
		return nil, err
	}
	go func() { time.Sleep(700 * time.Millisecond); closeWindow() }()
	return M{"ok": true}, nil
}

func cleanOld() {
	go func() {
		for i := 0; i < 10; i++ {
			p := filepath.Join(exeDir, "GeoTex.cu.exe")
			if _, err := os.Stat(p); err != nil || os.Remove(p) == nil {
				return
			}
			time.Sleep(time.Second)
		}
	}()
}
