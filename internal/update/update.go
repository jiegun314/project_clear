// Package update checks GitHub Releases for a newer CLEAR build and replaces
// the running executable in place without touching the user's data/ or config/
// directories.
package update

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultAPIURL is the GitHub Releases endpoint for this project.
	DefaultAPIURL = "https://api.github.com/repos/jiegun314/project_clear/releases/latest"
	// DefaultReleasesHTMLURL is the human-readable releases page fallback.
	DefaultReleasesHTMLURL = "https://github.com/jiegun314/project_clear/releases/latest"
)

// httpTransport can be overridden in unit tests so they do not need to open a
// TCP listener.
var httpTransport http.RoundTripper = http.DefaultTransport

// Info describes the result of checking GitHub Releases against CurrentVersion.
type Info struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	ReleaseURL     string `json:"releaseUrl"`
	AssetName      string `json:"assetName"`
	AssetURL       string `json:"assetUrl"`
	AssetSize      int64  `json:"assetSize"`
	AssetSHA256    string `json:"assetSha256,omitempty"`
	Notes          string `json:"notes"`
	PublishedAt    string `json:"publishedAt"`
}

// Progress reports download and installation progress to the caller.
type Progress func(stage string, percent int, downloadedBytes, totalBytes int64)

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	HTMLURL     string        `json:"html_url"`
	PublishedAt string        `json:"published_at"`
	Assets      []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
}

// Check queries the GitHub Releases API and reports whether a newer version is
// available for the given GOOS/GOARCH. If the anonymous REST API is rate-limited
// (HTTP 403/429 on shared corporate NATs), it automatically falls back to
// resolving the `releases/latest` redirect on github.com.
func Check(ctx context.Context, currentVersion, goos, goarch, apiURL string) (*Info, error) {
	usingDefault := apiURL == ""
	if usingDefault {
		apiURL = DefaultAPIURL
	}
	client := &http.Client{Timeout: 15 * time.Second, Transport: httpTransport}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, fmt.Errorf("构建更新检查请求失败: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "CLEAR-Updater/"+currentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连接 GitHub 检查更新失败: %w", err)
	}
	defer resp.Body.Close()

	if (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests) && usingDefault {
		if info, ferr := checkViaWebRedirect(ctx, currentVersion, goos, goarch, DefaultReleasesHTMLURL); ferr == nil {
			return info, nil
		}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub 更新接口返回状态码 %d", resp.StatusCode)
	}

	var rel githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("解析 GitHub Release 信息失败: %w", err)
	}

	latest := NormalizeVersion(rel.TagName)
	current := NormalizeVersion(currentVersion)
	hasUpdate := CompareVersions(latest, current) > 0

	releaseURL := strings.TrimSpace(rel.HTMLURL)
	if releaseURL == "" {
		releaseURL = DefaultReleasesHTMLURL
	}

	out := &Info{
		CurrentVersion: current,
		LatestVersion:  latest,
		HasUpdate:      hasUpdate,
		ReleaseURL:     releaseURL,
		Notes:          strings.TrimSpace(rel.Body),
		PublishedAt:    strings.TrimSpace(rel.PublishedAt),
	}

	wantSuffix := expectedAssetSuffix(goos, goarch)
	for _, a := range rel.Assets {
		if wantSuffix != "" && strings.HasSuffix(strings.ToLower(a.Name), wantSuffix) {
			out.AssetName = a.Name
			out.AssetURL = a.BrowserDownloadURL
			out.AssetSize = a.Size
			out.AssetSHA256 = parseSHA256Digest(a.Digest)
			break
		}
	}
	return out, nil
}

// checkViaWebRedirect resolves `https://github.com/<owner>/<repo>/releases/latest`
// without hitting `api.github.com` (which has a 60 req/hr per-IP unauthenticated
// limit). GitHub redirects `/releases/latest` to `/releases/tag/v<version>`, from
// which the deterministic asset download URL is constructed.
func checkViaWebRedirect(ctx context.Context, currentVersion, goos, goarch, latestHTMLURL string) (*Info, error) {
	client := &http.Client{
		Timeout:   15 * time.Second,
		Transport: httpTransport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, latestHTMLURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "CLEAR-Updater/"+currentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	loc := strings.TrimSpace(resp.Header.Get("Location"))
	const marker = "/releases/tag/"
	idx := strings.Index(loc, marker)
	if idx < 0 {
		return nil, fmt.Errorf("无法从重定向地址解析最新版本号")
	}
	tag := strings.TrimSpace(loc[idx+len(marker):])
	if q := strings.IndexAny(tag, "?#/"); q >= 0 {
		tag = tag[:q]
	}
	latest := NormalizeVersion(tag)
	if latest == "" {
		return nil, fmt.Errorf("解析到的版本号为空")
	}
	current := NormalizeVersion(currentVersion)
	suffix := expectedAssetSuffix(goos, goarch)
	assetName := fmt.Sprintf("CLEAR-%s%s", latest, suffix)
	baseRepo := strings.TrimSuffix(latestHTMLURL, "/releases/latest")
	assetURL := fmt.Sprintf("%s/releases/download/%s/%s", baseRepo, tag, assetName)
	releaseURL := fmt.Sprintf("%s/releases/tag/%s", baseRepo, tag)

	return &Info{
		CurrentVersion: current,
		LatestVersion:  latest,
		HasUpdate:      CompareVersions(latest, current) > 0,
		ReleaseURL:     releaseURL,
		AssetName:      assetName,
		AssetURL:       assetURL,
	}, nil
}

func expectedAssetSuffix(goos, goarch string) string {
	switch goos {
	case "darwin":
		return fmt.Sprintf("-darwin-%s.zip", goarch)
	case "windows":
		return fmt.Sprintf("-windows-%s.zip", goarch)
	default:
		return fmt.Sprintf("-%s-%s.zip", goos, goarch)
	}
}

func parseSHA256Digest(digest string) string {
	digest = strings.TrimSpace(digest)
	if strings.HasPrefix(strings.ToLower(digest), "sha256:") {
		return strings.ToLower(strings.TrimSpace(digest[len("sha256:"):]))
	}
	return ""
}

// NormalizeVersion strips a leading "v" or "V" and surrounding whitespace.
func NormalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	return strings.TrimSpace(v)
}

// CompareVersions compares two dotted numeric version strings (e.g. "2.6.5" vs
// "2.6.0"). It returns 1 if a > b, -1 if a < b, and 0 if equal.
func CompareVersions(a, b string) int {
	pa := parseVersionParts(a)
	pb := parseVersionParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		if i < len(pa) {
			va = pa[i]
		}
		if i < len(pb) {
			vb = pb[i]
		}
		if va > vb {
			return 1
		}
		if va < vb {
			return -1
		}
	}
	return 0
}

func parseVersionParts(v string) []int {
	v = NormalizeVersion(v)
	if idx := strings.IndexByte(v, '-'); idx >= 0 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			n = 0
		}
		out = append(out, n)
	}
	return out
}

// CleanStaleExecutable removes a leftover `<exe>.old` file left behind by a
// previous in-place update on Windows. Errors are ignored because this is best-effort.
func CleanStaleExecutable(exePath string) {
	if exePath == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return
		}
	}
	_ = os.Remove(exePath + ".old")
}

// DownloadAndApply downloads the release zip from info.AssetURL, verifies its
// SHA-256 digest when available, and replaces the target executable or macOS
// .app bundle in place without touching the sibling data/ or config/ folders.
//
// It returns the path that should be launched to start the updated application.
func DownloadAndApply(ctx context.Context, info Info, exePath string, progress Progress) (string, error) {
	if strings.TrimSpace(info.AssetURL) == "" {
		return "", fmt.Errorf("未找到适用于当前系统的安装包下载链接")
	}
	if exePath == "" {
		var err error
		exePath, err = os.Executable()
		if err != nil {
			return "", fmt.Errorf("无法定位当前程序路径: %w", err)
		}
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil && resolved != "" {
		exePath = resolved
	}

	tmpDir, err := os.MkdirTemp("", "clear-update-*")
	if err != nil {
		return "", fmt.Errorf("创建临时更新目录失败: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	zipPath := filepath.Join(tmpDir, "release.zip")
	if err := downloadFile(ctx, info.AssetURL, zipPath, info.AssetSize, info.AssetSHA256, progress); err != nil {
		return "", err
	}

	if progress != nil {
		progress("正在解压并替换程序文件", 92, info.AssetSize, info.AssetSize)
	}

	if bundlePath := findMacAppBundle(exePath); bundlePath != "" {
		if err := applyMacAppBundleUpdate(zipPath, tmpDir, bundlePath); err != nil {
			return "", err
		}
		if progress != nil {
			progress("更新完成，准备重启", 100, info.AssetSize, info.AssetSize)
		}
		return bundlePath, nil
	}

	if err := applyExecutableUpdate(zipPath, exePath); err != nil {
		return "", err
	}
	if progress != nil {
		progress("更新完成，准备重启", 100, info.AssetSize, info.AssetSize)
	}
	return exePath, nil
}

func downloadFile(ctx context.Context, url, dest string, expectedSize int64, expectedSHA256 string, progress Progress) error {
	if progress != nil {
		progress("正在连接下载服务器", 0, 0, expectedSize)
	}
	client := &http.Client{Timeout: 10 * time.Minute, Transport: httpTransport}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("创建下载请求失败: %w", err)
	}
	req.Header.Set("User-Agent", "CLEAR-Updater")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("下载更新包失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载服务器返回状态码 %d", resp.StatusCode)
	}
	total := resp.ContentLength
	if total <= 0 {
		total = expectedSize
	}

	out, err := os.Create(dest)
	if err != nil {
		return fmt.Errorf("创建临时下载文件失败: %w", err)
	}
	defer out.Close()

	hasher := sha256.New()
	buf := make([]byte, 64*1024)
	var downloaded int64
	lastPct := -1

	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return fmt.Errorf("写入更新包失败: %w", werr)
			}
			_, _ = hasher.Write(buf[:n])
			downloaded += int64(n)
			if progress != nil {
				pct := 0
				if total > 0 {
					pct = int(downloaded * 88 / total)
					if pct > 88 {
						pct = 88
					}
				}
				if pct != lastPct {
					lastPct = pct
					progress("正在下载更新包", pct, downloaded, total)
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return fmt.Errorf("读取下载流失败: %w", rerr)
		}
	}
	if err := out.Close(); err != nil {
		return err
	}

	if expectedSize > 0 && downloaded != expectedSize {
		return fmt.Errorf("更新包文件大小不完整（期望 %d 字节，实际下载 %d 字节）", expectedSize, downloaded)
	}
	if expectedSHA256 != "" {
		got := hex.EncodeToString(hasher.Sum(nil))
		if !strings.EqualFold(got, expectedSHA256) {
			return fmt.Errorf("更新包 SHA256 校验未通过（期望 %s，实际 %s）", expectedSHA256, got)
		}
	}
	return nil
}

// findMacAppBundle returns the enclosing `*.app` directory when exePath sits at
// `<bundle>.app/Contents/MacOS/<binary>`, or "" otherwise.
func findMacAppBundle(exePath string) string {
	dir := filepath.Dir(exePath)
	if filepath.Base(dir) != "MacOS" {
		return ""
	}
	contents := filepath.Dir(dir)
	if filepath.Base(contents) != "Contents" {
		return ""
	}
	bundle := filepath.Dir(contents)
	if !strings.HasSuffix(strings.ToLower(filepath.Base(bundle)), ".app") {
		return ""
	}
	return bundle
}

// applyMacAppBundleUpdate extracts CLEAR.app from zipPath into extractDir and
// swaps it with targetBundle atomically on the target filesystem. Sibling
// directories (such as data/ and config/ next to CLEAR.app) are never touched.
func applyMacAppBundleUpdate(zipPath, extractDir, targetBundle string) error {
	extractedApp, err := extractMacAppFromZip(zipPath, extractDir)
	if err != nil {
		return err
	}
	// Strip quarantine attributes if any were attached, and re-sign the bundle
	// ad-hoc so macOS Gatekeeper / Apple Silicon code-signature verification
	// never rejects the extracted app.
	_ = exec.Command("xattr", "-cr", extractedApp).Run()
	_ = exec.Command("codesign", "--force", "--deep", "-s", "-", extractedApp).Run()

	parentDir := filepath.Dir(targetBundle)
	stagingBundle := filepath.Join(parentDir, ".CLEAR.app.new")
	backupBundle := filepath.Join(parentDir, ".CLEAR.app.old")
	_ = os.RemoveAll(stagingBundle)
	_ = os.RemoveAll(backupBundle)

	// Copy or move onto the same filesystem as targetBundle so the final swap is
	// an atomic rename.
	if err := moveOrCopyDir(extractedApp, stagingBundle); err != nil {
		_ = os.RemoveAll(stagingBundle)
		return fmt.Errorf("准备新版本程序包失败（请确认程序所在目录有写入权限）: %w", err)
	}
	defer os.RemoveAll(stagingBundle)

	if err := os.Rename(targetBundle, backupBundle); err != nil {
		return fmt.Errorf("替换旧版本程序包失败: %w", err)
	}
	if err := os.Rename(stagingBundle, targetBundle); err != nil {
		// Roll back so the user is never left without an app bundle.
		_ = os.Rename(backupBundle, targetBundle)
		return fmt.Errorf("启用新版本程序包失败: %w", err)
	}
	_ = os.RemoveAll(backupBundle)
	return nil
}

func extractMacAppFromZip(zipPath, destDir string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", fmt.Errorf("打开更新压缩包失败: %w", err)
	}
	defer zr.Close()

	var appRootName string
	for _, f := range zr.File {
		clean := filepath.Clean(f.Name)
		if strings.HasPrefix(clean, "..") {
			continue
		}
		parts := strings.Split(filepath.ToSlash(clean), "/")
		if len(parts) > 0 && strings.HasSuffix(strings.ToLower(parts[0]), ".app") {
			appRootName = parts[0]
		}
		target := filepath.Join(destDir, clean)
		if !strings.HasPrefix(target, filepath.Clean(destDir)+string(os.PathSeparator)) {
			continue
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, f.Mode()); err != nil {
				return "", err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			linkTarget, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return "", err
			}
			_ = os.Remove(target)
			if err := os.Symlink(string(linkTarget), target); err != nil {
				return "", err
			}
			continue
		}
		if err := extractZipEntry(f, target); err != nil {
			return "", err
		}
	}
	if appRootName == "" {
		return "", fmt.Errorf("更新压缩包中未找到 .app 应用程序包")
	}
	return filepath.Join(destDir, appRootName), nil
}

// applyExecutableUpdate extracts the single binary (CLEAR.exe on Windows or
// bare binary) from zipPath and swaps it into targetExe.
//
// On Windows a running .exe cannot be overwritten or deleted, but it *can* be
// renamed. We rename `CLEAR.exe` -> `CLEAR.exe.old`, write the new `CLEAR.exe`
// into place, and remove `.old` on the next startup. Sibling `data/` and
// `config/` folders are completely untouched.
func applyExecutableUpdate(zipPath, targetExe string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("打开更新压缩包失败: %w", err)
	}
	defer zr.Close()

	var found *zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := strings.ToLower(filepath.Base(f.Name))
		if base == "clear.exe" || base == "clear" {
			found = f
			break
		}
	}
	if found == nil {
		return fmt.Errorf("更新压缩包中未找到可执行文件 CLEAR.exe")
	}

	newExe := targetExe + ".new"
	oldExe := targetExe + ".old"
	_ = os.Remove(newExe)
	_ = os.Remove(oldExe)

	if err := extractZipEntry(found, newExe); err != nil {
		_ = os.Remove(newExe)
		return fmt.Errorf("解压新版本可执行文件失败: %w", err)
	}
	if err := os.Chmod(newExe, 0o755); err != nil {
		_ = os.Remove(newExe)
		return err
	}

	if err := os.Rename(targetExe, oldExe); err != nil {
		_ = os.Remove(newExe)
		return fmt.Errorf("重命名当前运行程序失败: %w", err)
	}
	if err := os.Rename(newExe, targetExe); err != nil {
		_ = os.Rename(oldExe, targetExe)
		_ = os.Remove(newExe)
		return fmt.Errorf("替换新版本可执行文件失败: %w", err)
	}
	// Best-effort removal; on Windows this may fail while the process is still
	// alive, and CleanStaleExecutable cleans it up on next boot.
	_ = os.Remove(oldExe)
	return nil
}

func extractZipEntry(f *zip.File, dest string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	mode := f.Mode()
	if mode == 0 {
		mode = 0o755
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func moveOrCopyDir(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

// Relaunch starts the newly updated application binary or macOS .app bundle in
// a detached process so the current process can exit cleanly.
func Relaunch(targetPath string) error {
	if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(targetPath), ".app") {
		// Launch a new instance after a brief delay so the current instance can
		// release its database lock and exit first.
		script := fmt.Sprintf(`sleep 0.6; open -n %q`, targetPath)
		cmd := exec.Command("/bin/sh", "-c", script)
		return cmd.Start()
	}
	cmd := exec.Command(targetPath)
	cmd.Dir = filepath.Dir(targetPath)
	return cmd.Start()
}
