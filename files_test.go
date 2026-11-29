package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func call(t *testing.T, h http.HandlerFunc, method, url string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, url, rd)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func waitJobs(t *testing.T) {
	for i := 0; i < 100; i++ {
		busy := false
		jobMu.Lock()
		for _, j := range jobs {
			if j.Status == "running" {
				busy = true
			}
		}
		jobMu.Unlock()
		if !busy {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("jobs did not finish")
}

func TestFileManager(t *testing.T) {
	root := t.TempDir()
	old, oldData := filesRoot, dataDir
	filesRoot, dataDir = root, t.TempDir()
	defer func() { filesRoot, dataDir = old, oldData }()
	pool := filepath.Join(root, "pool")
	os.MkdirAll(pool, 0755)
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret"), []byte("x"), 0644)
	os.Symlink(outside, filepath.Join(pool, "link"))

	// safePath
	for _, bad := range []string{"/etc/passwd", root + "/../x", pool + "/link/secret", pool + "/link/new"} {
		if _, err := safePath(bad); err == nil {
			t.Errorf("safePath(%q) should fail", bad)
		}
	}
	if !isProtected(pool) || !isProtected(root) || isProtected(pool+"/a") {
		t.Error("isProtected wrong")
	}

	// mkdir
	if c, b := call(t, apiFilesMkdir, "POST", "/", map[string]string{"path": pool, "name": "docs"}); c != 200 {
		t.Fatalf("mkdir %d %s", c, b)
	}
	if c, _ := call(t, apiFilesMkdir, "POST", "/", map[string]string{"path": pool, "name": "../x"}); c == 200 {
		t.Error("mkdir with ../ accepted")
	}
	if c, _ := call(t, apiFilesMkdir, "POST", "/", map[string]string{"path": pool + "/link", "name": "evil"}); c == 200 || exists(outside+"/evil") {
		t.Error("mkdir through link accepted")
	}

	// upload, incl. a folder upload with relative path
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("f", "hello.txt")
	fw.Write([]byte("hello world"))
	fw, _ = mw.CreateFormFile("f", "sub/deep/a.txt")
	fw.Write([]byte("aaa"))
	fw, _ = mw.CreateFormFile("f", "../../escape.txt")
	fw.Write([]byte("no"))
	mw.Close()
	req := httptest.NewRequest("POST", "/api/files/upload?path="+pool+"/docs", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	apiFilesUpload(rec, req)
	if rec.Code != 200 {
		t.Fatalf("upload %d %s", rec.Code, rec.Body)
	}
	if b, _ := os.ReadFile(pool + "/docs/sub/deep/a.txt"); string(b) != "aaa" {
		t.Error("folder upload missing")
	}
	if exists(root+"/escape.txt") || exists(pool+"/escape.txt") {
		t.Error("upload escaped the folder")
	}
	if !exists(pool + "/docs/escape.txt") {
		t.Log("note: ../ name was cleaned into the folder")
	}

	// list
	c, b := call(t, apiFilesList, "GET", "/api/files?path="+pool+"/docs", nil)
	if c != 200 || !strings.Contains(string(b), "hello.txt") || !strings.Contains(string(b), `"sub"`) {
		t.Fatalf("list %d %s", c, b)
	}
	if c, _ := call(t, apiFilesList, "GET", "/api/files?path=/etc", nil); c == 200 {
		t.Error("list /etc accepted")
	}

	// download file and folder (zip)
	c, b = call(t, apiFilesDownload, "GET", "/api/files/download?path="+pool+"/docs/hello.txt", nil)
	if c != 200 || string(b) != "hello world" {
		t.Errorf("download %d %q", c, b)
	}
	c, b = call(t, apiFilesDownload, "GET", "/api/files/download?path="+pool+"/docs/sub", nil)
	if c != 200 || !bytes.HasPrefix(b, []byte("PK")) {
		t.Errorf("zip %d", c)
	}

	// rename
	if c, b := call(t, apiFilesRename, "POST", "/", map[string]string{"path": pool + "/docs/hello.txt", "name": "hi.txt"}); c != 200 || !exists(pool+"/docs/hi.txt") {
		t.Errorf("rename %d %s", c, b)
	}
	if c, _ := call(t, apiFilesRename, "POST", "/", map[string]string{"path": pool, "name": "other"}); c == 200 {
		t.Error("renaming a pool root accepted")
	}

	// copy and move
	os.MkdirAll(pool+"/backup", 0755)
	if c, b := call(t, apiFilesMove, "POST", "/", map[string]any{"paths": []string{pool + "/docs/sub"}, "dest": pool + "/backup", "copy": true}); c != 200 {
		t.Fatalf("copy %d %s", c, b)
	}
	waitJobs(t)
	if !exists(pool+"/backup/sub/deep/a.txt") || !exists(pool+"/docs/sub/deep/a.txt") {
		t.Error("copy wrong")
	}
	if c, _ := call(t, apiFilesMove, "POST", "/", map[string]any{"paths": []string{pool + "/docs"}, "dest": pool + "/docs/sub"}); c == 200 {
		t.Error("moving a folder into itself accepted")
	}
	if c, _ := call(t, apiFilesMove, "POST", "/", map[string]any{"paths": []string{pool + "/docs/sub"}, "dest": pool + "/backup"}); c == 200 {
		t.Error("move onto existing name accepted")
	}
	if c, b := call(t, apiFilesMove, "POST", "/", map[string]any{"paths": []string{pool + "/docs/hi.txt"}, "dest": pool + "/backup"}); c != 200 {
		t.Fatalf("move %d %s", c, b)
	}
	waitJobs(t)
	if exists(pool+"/docs/hi.txt") || !exists(pool+"/backup/hi.txt") {
		t.Error("move wrong")
	}

	// share link
	c, b = call(t, apiFilesLinkCreate, "POST", "/", map[string]any{"path": pool + "/backup/hi.txt", "days": 1})
	var l ShareLink
	json.Unmarshal(b, &l)
	if c != 200 || len(l.Token) != 32 {
		t.Fatalf("link %d %s", c, b)
	}
	c, b = call(t, publicLink, "GET", "/s/"+l.Token, nil)
	if c != 200 || string(b) != "hello world" {
		t.Errorf("public link %d %q", c, b)
	}
	if c, _ := call(t, publicLink, "GET", "/s/"+strings.Repeat("0", 32), nil); c != 404 {
		t.Error("wrong token served")
	}
	call(t, apiFilesLinkDelete, "POST", "/", map[string]string{"token": l.Token})
	if c, _ := call(t, publicLink, "GET", "/s/"+l.Token, nil); c != 404 {
		t.Error("deleted link still works")
	}

	// edit a text file (config of an app), keeps its rights
	os.WriteFile(pool+"/app.conf", []byte("a=1\n"), 0640)
	if c, b := call(t, apiFilesSave, "POST", "/", map[string]string{"path": pool + "/app.conf", "content": "a=2\n"}); c != 200 {
		t.Fatalf("save %d %s", c, b)
	}
	if b, _ := os.ReadFile(pool + "/app.conf"); string(b) != "a=2\n" {
		t.Error("save wrong")
	}
	if st, _ := os.Stat(pool + "/app.conf"); st.Mode().Perm() != 0640 {
		t.Errorf("rights changed: %v", st.Mode().Perm())
	}
	if c, _ := call(t, apiFilesSave, "POST", "/", map[string]string{"path": "/etc/x.conf", "content": "x"}); c == 200 {
		t.Error("save outside accepted")
	}
	if c, _ := call(t, apiFilesSave, "POST", "/", map[string]string{"path": pool + "/link/x.conf", "content": "x"}); c == 200 || exists(outside+"/x.conf") {
		t.Error("save through link accepted")
	}

	// delete
	if c, _ := call(t, apiFilesDelete, "POST", "/", map[string]any{"paths": []string{pool}}); c == 200 || !exists(pool) {
		t.Error("deleting a pool root accepted")
	}
	if c, b := call(t, apiFilesDelete, "POST", "/", map[string]any{"paths": []string{pool + "/backup"}}); c != 200 || exists(pool+"/backup") {
		t.Errorf("delete %d %s", c, b)
	}
	if !exists(outside + "/secret") {
		t.Error("outside file touched")
	}
}

func TestQuickTunnelURL(t *testing.T) {
	line := `2026-11-29T22:00:00Z INF |  https://quiet-river-1234.trycloudflare.com                                     |`
	if got := quickURL(line); got != "https://quiet-river-1234.trycloudflare.com" {
		t.Errorf("got %q", got)
	}
	if quickURL("POST https://api.trycloudflare.com/tunnel") != "" {
		t.Error("api host taken as tunnel address")
	}
}
