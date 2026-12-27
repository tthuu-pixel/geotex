package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"
)

type M = map[string]any

func handle[T any](mux *http.ServeMux, path string, f func(T) (any, error)) {
	mux.HandleFunc("POST /api/"+path, func(w http.ResponseWriter, r *http.Request) {
		var in T
		b, _ := io.ReadAll(r.Body)
		if len(b) > 0 {
			if err := json.Unmarshal(b, &in); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
		}
		out, err := f(in)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			out = M{"error": vnErr(err)}
		}
		json.NewEncoder(w).Encode(out)
	})
}

func vnErr(err error) string {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "Không tìm thấy file."
	case errors.Is(err, os.ErrPermission):
		return "Không có quyền đọc hoặc ghi file này (có thể file đang mở ở chương trình khác)."
	}
	return err.Error()
}

var (
	openMu    sync.Mutex
	openQueue []string
)

func queueOpen(f []string) { openMu.Lock(); openQueue = append(openQueue, f...); openMu.Unlock() }

type pathReq struct {
	Path string `json:"path"`
}

type fileData struct {
	Path  string `json:"path"`
	Text  string `json:"text"`
	Enc   string `json:"enc"`
	EOL   string `json:"eol"`
	Mtime int64  `json:"mtime"`
	Force bool   `json:"force"`
}

func mtime(p string) int64 {
	if s, err := os.Stat(p); err == nil {
		return s.ModTime().UnixMilli()
	}
	return 0
}

func readText(p string) (fileData, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return fileData{}, err
	}
	f := fileData{Path: p, Mtime: mtime(p), Enc: "utf8", EOL: "\n"}
	if len(b) >= 3 && string(b[:3]) == "\xef\xbb\xbf" {
		b, f.Enc = b[3:], "utf8bom"
	}
	if utf8.Valid(b) {
		f.Text = string(b)
	} else { // giữ nguyên từng byte để lưu lại không hỏng
		f.Enc = "latin1"
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		f.Text = string(r)
	}
	if strings.Contains(f.Text, "\r\n") {
		f.EOL = "\r\n"
	}
	f.Text = strings.ReplaceAll(f.Text, "\r\n", "\n")
	return f, nil
}

func writeText(f fileData) (int64, error) {
	t := f.Text
	if f.EOL == "\r\n" {
		t = strings.ReplaceAll(t, "\n", "\r\n")
	}
	b := []byte(t)
	switch f.Enc {
	case "utf8bom":
		b = append([]byte("\xef\xbb\xbf"), b...)
	case "latin1":
		o := make([]byte, 0, len(t))
		for _, r := range t {
			if r > 255 {
				o = nil
				break
			}
			o = append(o, byte(r))
		}
		if o != nil {
			b = o
		}
	}
	// ghi ra file tạm rồi đổi tên, mất điện giữa chừng không hỏng bài
	tmp := f.Path + ".tam~"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, f.Path); err != nil {
		os.Remove(tmp)
		if err2 := os.WriteFile(f.Path, b, 0o644); err2 != nil {
			return 0, err2
		}
	}
	return mtime(f.Path), nil
}

func routes(mux *http.ServeMux) {
	handle(mux, "handover", func(f []string) (any, error) { queueOpen(f); focusWindow(); return M{"ok": true}, nil })
	handle(mux, "poll", func(in struct {
		Files map[string]int64 `json:"files"`
	}) (any, error) {
		openMu.Lock()
		q := openQueue
		openQueue = nil
		openMu.Unlock()
		changed := []string{}
		for p, m := range in.Files {
			if n := mtime(p); n != 0 && n != m {
				changed = append(changed, p)
			}
		}
		return M{"open": q, "changed": changed, "pages": progress(), "down": upDone.Load()}, nil
	})
	handle(mux, "init", func(struct{}) (any, error) {
		cfg, rec := json.RawMessage("null"), json.RawMessage("null")
		if b, err := os.ReadFile(filepath.Join(dataDir, "cau-hinh.json")); err == nil && json.Valid(b) {
			cfg = b
		}
		if b, err := os.ReadFile(filepath.Join(dataDir, "chua-luu.json")); err == nil && json.Valid(b) {
			rec = b
		}
		return M{"config": cfg, "recover": rec, "version": version, "engine": engineInfo()}, nil
	})
	save := func(name string) func(json.RawMessage) (any, error) {
		return func(b json.RawMessage) (any, error) {
			p := filepath.Join(dataDir, name)
			if err := os.WriteFile(p+"~", b, 0o644); err != nil {
				return nil, err
			}
			return M{"ok": true}, os.Rename(p+"~", p)
		}
	}
	handle(mux, "config", save("cau-hinh.json"))
	handle(mux, "recover", save("chua-luu.json"))
	handle(mux, "read", func(r pathReq) (any, error) { return readText(r.Path) })
	handle(mux, "save", func(f fileData) (any, error) {
		if m := mtime(f.Path); !f.Force && f.Mtime != 0 && m != 0 && m != f.Mtime {
			return M{"conflict": true}, nil
		}
		m, err := writeText(f)
		return M{"mtime": m}, err
	})
	handle(mux, "dialog", func(r struct{ Kind, Dir, Name string }) (any, error) {
		return M{"paths": fileDialog(r.Kind, r.Dir, r.Name)}, nil
	})
	handle(mux, "findmain", func(r pathReq) (any, error) { return M{"main": findMain(r.Path)}, nil })
	handle(mux, "project", func(r pathReq) (any, error) { return project(r.Path), nil })
	handle(mux, "search", searchFiles)
	handle(mux, "compile", compile)
	handle(mux, "bus-send", busSend)
	handle(mux, "bus-recv", busRecv)
	handle(mux, "viewer", openViewer)
	handle(mux, "words", projectWords)
	handle(mux, "focus", func(struct{}) (any, error) { focusWindow(); return M{"ok": true}, nil })
	handle(mux, "update-check", checkUpdate)
	handle(mux, "update", doUpdate)
	handle(mux, "stop", func(struct{}) (any, error) { stopCompile(); return M{"ok": true}, nil })
	handle(mux, "clean", func(r pathReq) (any, error) { return M{"n": clean(r.Path)}, nil })
	handle(mux, "forward", forward)
	handle(mux, "inverse", inverse)
	handle(mux, "shell", func(r pathReq) (any, error) {
		p := r.Path
		if p == "goi-them" {
			p = filepath.Join(texRoot(), "goi-them")
			os.MkdirAll(p, 0o755)
		} else if e := strings.ToLower(filepath.Ext(p)); e != ".pdf" && e != "" {
			p = filepath.Dir(p)
		}
		return M{"ok": true}, shellOpen(p)
	})
	mux.HandleFunc("GET /api/pdf", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("path")
		if strings.ToLower(filepath.Ext(p)) != ".pdf" {
			http.Error(w, "forbidden", 403)
			return
		}
		if q := heldPdf(p); q != "" {
			p = q
		}
		b, err := os.ReadFile(p)
		if err != nil {
			http.Error(w, vnErr(err), 404)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(b)
	})
}
