// Package updater 在线版本检查与自更新：
// 通过 GitHub Releases API 获取最新版本（tag 即版本号，资产名 fund-app.tar.gz），
// 下载更新包并替换当前二进制与前端目录，随后原地重启进程。
package updater

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"fundapp/internal/config"
	"fundapp/internal/version"
)

const (
	assetName    = "fund-app.tar.gz"
	checkTTL     = 5 * time.Minute
	maxAssetSize = 200 << 20 // 200MB 上限
)

// ReleaseInfo 版本检查结果。
type ReleaseInfo struct {
	Current      string `json:"current"`
	Latest       string `json:"latest"`
	HasUpdate    bool   `json:"has_update"`
	Configured   bool   `json:"configured"`
	Repo         string `json:"repo"`
	ReleaseNotes string `json:"release_notes"`
	PublishedAt  string `json:"published_at"`
	AssetSize    int64  `json:"asset_size"`
	CheckError   string `json:"check_error,omitempty"`
}

type ghRelease struct {
	TagName     string `json:"tag_name"`
	Body        string `json:"body"`
	PublishedAt string `json:"published_at"`
	Assets      []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

type cached struct {
	info     ReleaseInfo
	assetURL string
	at       time.Time
}

// Service 在线更新服务。
type Service struct {
	cfg        config.Config
	apiClient  *http.Client
	dlClient   *http.Client
	apiBase    string // GitHub API 地址，测试可替换
	exeFn      func() (string, error)
	webDirFn   func() string
	mu         sync.Mutex
	cache      *cached
	updating   bool
	restartExe string // 更新后的目标二进制路径（替换前记录，供重启使用）
}

func New(cfg config.Config) *Service {
	return &Service{
		cfg:       cfg,
		apiClient: &http.Client{Timeout: 20 * time.Second},
		dlClient:  &http.Client{Timeout: 10 * time.Minute},
		apiBase:   "https://api.github.com",
		exeFn:     resolveExecutable,
		webDirFn:  nil, // 默认按配置解析
	}
}

func resolveExecutable() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		return resolved, nil
	}
	return exePath, nil
}

func (s *Service) exePath() (string, error) {
	if s.exeFn != nil {
		return s.exeFn()
	}
	return resolveExecutable()
}

func (s *Service) webDirPath() string {
	if s.webDirFn != nil {
		return s.webDirFn()
	}
	webDir := s.cfg.WebDist
	if !filepath.IsAbs(webDir) {
		if cwd, err := os.Getwd(); err == nil {
			webDir = filepath.Join(cwd, webDir)
		}
	}
	return webDir
}

// Check 检查最新版本（结果缓存 5 分钟，避免频繁请求 GitHub API）。
func (s *Service) Check(ctx context.Context) ReleaseInfo {
	info, _ := s.check(ctx, true)
	return info
}

func (s *Service) check(ctx context.Context, useCache bool) (ReleaseInfo, string) {
	info := ReleaseInfo{Current: version.Version, Repo: s.cfg.UpdateRepo}
	if s.cfg.UpdateRepo == "" {
		return info, ""
	}
	info.Configured = true
	if useCache {
		s.mu.Lock()
		if s.cache != nil && time.Since(s.cache.at) < checkTTL {
			c := *s.cache
			s.mu.Unlock()
			return c.info, c.assetURL
		}
		s.mu.Unlock()
	}
	rel, err := s.fetchLatest(ctx)
	if err != nil {
		info.CheckError = err.Error()
		return info, ""
	}
	info.Latest = strings.TrimSpace(rel.TagName)
	info.ReleaseNotes = rel.Body
	info.PublishedAt = rel.PublishedAt
	assetURL := ""
	for _, a := range rel.Assets {
		if a.Name == assetName {
			assetURL = a.BrowserDownloadURL
			info.AssetSize = a.Size
			break
		}
	}
	info.HasUpdate = needsUpdate(version.Version, info.Latest)
	if assetURL == "" {
		info.CheckError = "最新 Release 未找到资产 " + assetName
	}
	s.mu.Lock()
	s.cache = &cached{info: info, assetURL: assetURL, at: time.Now()}
	s.mu.Unlock()
	return info, assetURL
}

func (s *Service) fetchLatest(ctx context.Context) (*ghRelease, error) {
	base := s.apiBase
	if base == "" {
		base = "https://api.github.com"
	}
	url := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(base, "/"), s.cfg.UpdateRepo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "fund-app-updater")
	if s.cfg.UpdateToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.cfg.UpdateToken)
	}
	resp, err := s.apiClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 GitHub 失败：%v", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, fmt.Errorf("仓库 %s 不存在或还没有发布 Release", s.cfg.UpdateRepo)
	case http.StatusForbidden, http.StatusTooManyRequests:
		return nil, fmt.Errorf("GitHub API 访问受限（HTTP %d），请稍后重试或配置 FUN_UPDATE_TOKEN", resp.StatusCode)
	default:
		return nil, fmt.Errorf("GitHub API 返回 HTTP %d", resp.StatusCode)
	}
	var rel ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("解析 GitHub 响应失败：%v", err)
	}
	return &rel, nil
}

// needsUpdate 判断 latest 是否比 current 新（current 为 dev 时只要存在 Release 即提示更新）。
func needsUpdate(current, latest string) bool {
	if latest == "" {
		return false
	}
	if current == "" || current == "dev" {
		return true
	}
	if strings.TrimPrefix(latest, "v") == strings.TrimPrefix(current, "v") {
		return false
	}
	return cmpVersion(latest, current) > 0
}

// cmpVersion 比较版本号（去 v 前缀、忽略预发布后缀），返回 -1/0/1。
func cmpVersion(a, b string) int {
	ai, bi := parseVersion(a), parseVersion(b)
	n := len(ai)
	if len(bi) > n {
		n = len(bi)
	}
	for i := 0; i < n; i++ {
		av, bv := 0, 0
		if i < len(ai) {
			av = ai[i]
		}
		if i < len(bi) {
			bv = bi[i]
		}
		if av != bv {
			if av > bv {
				return 1
			}
			return -1
		}
	}
	return 0
}

func parseVersion(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			n = 0
		}
		out = append(out, n)
	}
	return out
}

// Update 下载最新版本并替换二进制与前端目录。成功后需调用 Restart 重启进程。
func (s *Service) Update(ctx context.Context) (ReleaseInfo, error) {
	s.mu.Lock()
	if s.updating {
		s.mu.Unlock()
		return ReleaseInfo{}, fmt.Errorf("正在更新中，请稍候")
	}
	s.updating = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.updating = false
		s.mu.Unlock()
	}()

	info, assetURL := s.check(ctx, false)
	if !info.Configured {
		return info, fmt.Errorf("未配置更新仓库（config.json 的 update_repo 或环境变量 FUN_UPDATE_REPO）")
	}
	if info.CheckError != "" {
		return info, fmt.Errorf("检查更新失败：%s", info.CheckError)
	}
	if !info.HasUpdate {
		return info, fmt.Errorf("当前已是最新版本（%s）", info.Current)
	}
	if assetURL == "" {
		return info, fmt.Errorf("最新 Release 缺少资产 %s", assetName)
	}

	exePath, err := s.exePath()
	if err != nil {
		return info, fmt.Errorf("获取可执行文件路径失败：%v", err)
	}
	// 必须在替换/删除旧二进制之前记录新二进制所在路径：
	// Linux 下旧进程的 /proc/self/exe 在文件被改名/删除后会变成 "<原路径> (deleted)"，
	// 重启时不能再用 os.Executable() 解析路径。
	s.mu.Lock()
	s.restartExe = exePath
	s.mu.Unlock()
	webDir := s.webDirPath()

	updatesDir := filepath.Join(s.cfg.DataDir, "updates")
	if err := os.MkdirAll(updatesDir, 0o700); err != nil {
		return info, fmt.Errorf("创建更新目录失败：%v", err)
	}
	staging, err := os.MkdirTemp(updatesDir, "staging-*")
	if err != nil {
		return info, fmt.Errorf("创建临时目录失败：%v", err)
	}
	defer os.RemoveAll(staging)

	archivePath := filepath.Join(updatesDir, assetName)
	defer os.Remove(archivePath)
	if err := s.download(ctx, assetURL, archivePath, info.AssetSize); err != nil {
		return info, err
	}
	if err := extractTarGz(archivePath, staging); err != nil {
		return info, err
	}
	newBin := filepath.Join(staging, "fund-server")
	newWeb := filepath.Join(staging, "web")
	if !isRegularFile(newBin) {
		return info, fmt.Errorf("更新包缺少 fund-server")
	}
	if !isRegularFile(filepath.Join(newWeb, "index.html")) {
		return info, fmt.Errorf("更新包缺少 web/index.html")
	}
	if err := os.Chmod(newBin, 0o755); err != nil {
		return info, fmt.Errorf("设置新版本权限失败：%v", err)
	}

	// 替换二进制：旧文件先改名备份，失败时回滚
	oldBin := exePath + ".old"
	_ = os.Remove(oldBin)
	if err := os.Rename(exePath, oldBin); err != nil {
		return info, fmt.Errorf("备份旧版本失败：%v", err)
	}
	if err := os.Rename(newBin, exePath); err != nil {
		_ = os.Rename(oldBin, exePath)
		return info, fmt.Errorf("替换新版本失败：%v", err)
	}
	// 替换前端目录
	oldWeb := webDir + ".old"
	_ = os.RemoveAll(oldWeb)
	if _, err := os.Stat(webDir); err == nil {
		if err := os.Rename(webDir, oldWeb); err != nil {
			log.Printf("updater: 备份旧前端失败：%v", err)
		} else if err := os.Rename(newWeb, webDir); err != nil {
			_ = os.Rename(oldWeb, webDir)
			_ = os.Rename(oldBin, exePath)
			return info, fmt.Errorf("替换前端失败：%v", err)
		} else {
			_ = os.RemoveAll(oldWeb)
		}
	} else if err := os.Rename(newWeb, webDir); err != nil {
		_ = os.Rename(oldBin, exePath)
		return info, fmt.Errorf("替换前端失败：%v", err)
	}
	// 旧二进制已被新进程（重启后）取代，当前进程仍使用旧 inode，可安全删除目录项
	_ = os.Remove(oldBin)
	// 更新后清除检查缓存
	s.mu.Lock()
	s.cache = nil
	s.mu.Unlock()
	return info, nil
}

// Restart 延迟后用当前路径的新二进制原地替换进程（先让更新接口响应返回）。
func (s *Service) Restart(delay time.Duration) {
	time.Sleep(delay)
	s.mu.Lock()
	exePath := s.restartExe
	s.mu.Unlock()
	if exePath == "" {
		// 非更新触发（无记录路径）时按当前可执行文件路径重启
		var err error
		exePath, err = s.exePath()
		if err != nil {
			log.Printf("updater: restart failed: %v", err)
			return
		}
	}
	log.Printf("updater: restarting with %s", exePath)
	if err := syscall.Exec(exePath, os.Args, os.Environ()); err != nil {
		log.Printf("updater: exec new binary failed: %v", err)
	}
}

func (s *Service) download(ctx context.Context, url, dest string, wantSize int64) error {
	if !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("非法的下载地址")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "fund-app-updater")
	resp, err := s.dlClient.Do(req)
	if err != nil {
		return fmt.Errorf("下载更新包失败：%v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载更新包失败：HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(dest)
	if err != nil {
		return fmt.Errorf("创建更新包文件失败：%v", err)
	}
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(resp.Body, maxAssetSize+1))
	if err != nil {
		return fmt.Errorf("下载更新包失败：%v", err)
	}
	if n > maxAssetSize {
		return fmt.Errorf("更新包超过大小上限")
	}
	if wantSize > 0 && n != wantSize {
		return fmt.Errorf("更新包大小校验失败（期望 %d 字节，实际 %d 字节）", wantSize, n)
	}
	return nil
}

func isRegularFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}

// extractTarGz 安全解压 tar.gz（拒绝绝对路径与 .. 穿越，忽略链接等特殊条目）。
func extractTarGz(archivePath, destDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("更新包不是有效的 gzip：%v", err)
	}
	defer gz.Close()
	cleanDest := filepath.Clean(destDir)
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("解析更新包失败：%v", err)
		}
		name := filepath.Clean(hdr.Name)
		if name == "." || name == "" {
			continue
		}
		if filepath.IsAbs(name) || strings.HasPrefix(name, "..") {
			return fmt.Errorf("更新包含非法路径：%s", hdr.Name)
		}
		target := filepath.Join(cleanDest, name)
		if target != cleanDest && !strings.HasPrefix(target, cleanDest+string(os.PathSeparator)) {
			return fmt.Errorf("更新包含非法路径：%s", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode) & 0o777
			if mode == 0 {
				mode = 0o644
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, io.LimitReader(tr, maxAssetSize)); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		default:
			// 忽略符号链接等特殊条目
		}
	}
	return nil
}
