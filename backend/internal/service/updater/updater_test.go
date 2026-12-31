package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"fundapp/internal/config"
	"fundapp/internal/version"
)

func TestCmpVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.2.0", "v1.1.9", 1},
		{"v1.0.0", "v1.0.0", 0},
		{"1.0.0", "v1.0.1", -1},
		{"v2.0", "v1.9.9", 1},
		{"v1.0.0-rc1", "v1.0.0", 0},
	}
	for _, c := range cases {
		if got := cmpVersion(c.a, c.b); got != c.want {
			t.Errorf("cmpVersion(%q,%q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestNeedsUpdate(t *testing.T) {
	if needsUpdate("v1.0.0", "v1.0.0") {
		t.Fatal("same version should not need update")
	}
	if !needsUpdate("v1.0.0", "v1.0.1") {
		t.Fatal("newer version should need update")
	}
	if needsUpdate("v1.1.0", "v1.0.9") {
		t.Fatal("older release should not trigger downgrade")
	}
	if !needsUpdate("dev", "v1.0.0") {
		t.Fatal("dev build should see release as update")
	}
}

// makeTarGz 生成测试用更新包（含 fund-server 与 web/index.html）。
func makeTarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range files {
		hdr := &tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestExtractTarGzRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.tar.gz")
	if err := os.WriteFile(archive, makeTarGz(t, map[string]string{"../evil.txt": "x"}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := extractTarGz(archive, filepath.Join(dir, "out")); err == nil {
		t.Fatal("expected traversal to be rejected")
	}
}

// TestUpdateReplacesFiles 端到端：模拟 GitHub API 与下载，验证二进制与前端目录被替换。
func TestUpdateReplacesFiles(t *testing.T) {
	pkg := makeTarGz(t, map[string]string{
		"fund-server":         "NEW-BINARY",
		"web/index.html":      "<html>new</html>",
		"DEPLOY.md":           "deploy",
		"config.json.example": "{}",
	})
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/me/fund/releases/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     "v9.9.9",
				"body":         "notes",
				"published_at": "2026-12-31T00:00:00Z",
				"assets": []map[string]any{{
					"name":                 "fund-app.tar.gz",
					"size":                 len(pkg),
					"browser_download_url": srv.URL + "/download/fund-app.tar.gz",
				}},
			})
		case "/download/fund-app.tar.gz":
			_, _ = w.Write(pkg)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	oldVersion := version.Version
	version.Version = "v1.0.0"
	defer func() { version.Version = oldVersion }()

	appDir := t.TempDir()
	exePath := filepath.Join(appDir, "fund-server")
	webDir := filepath.Join(appDir, "web")
	if err := os.WriteFile(exePath, []byte("OLD-BINARY"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(webDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(webDir, "index.html"), []byte("<html>old</html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.UpdateRepo = "me/fund"
	cfg.DataDir = filepath.Join(appDir, "data")
	s := New(cfg)
	s.apiBase = srv.URL
	s.apiClient = srv.Client()
	s.dlClient = srv.Client()
	s.exeFn = func() (string, error) { return exePath, nil }
	s.webDirFn = func() string { return webDir }

	info := s.Check(context.Background())
	if !info.HasUpdate || info.Latest != "v9.9.9" {
		t.Fatalf("check result = %+v", info)
	}
	if _, err := s.Update(context.Background()); err != nil {
		t.Fatalf("update: %v", err)
	}
	// 重启路径必须在替换前记录（旧进程 /proc/self/exe 在文件被替换/删除后会失效）
	if s.restartExe != exePath {
		t.Fatalf("restartExe = %q, want %q", s.restartExe, exePath)
	}
	bin, _ := os.ReadFile(exePath)
	if string(bin) != "NEW-BINARY" {
		t.Fatalf("binary not replaced: %q", bin)
	}
	html, _ := os.ReadFile(filepath.Join(webDir, "index.html"))
	if string(html) != "<html>new</html>" {
		t.Fatalf("web not replaced: %q", html)
	}
	if _, err := os.Stat(exePath + ".old"); !os.IsNotExist(err) {
		t.Fatal("old binary backup should be removed")
	}
}
