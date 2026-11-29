package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func withMockHTTP(t *testing.T, fn func(*http.Request) (*http.Response, error)) {
	t.Helper()
	prev := httpTransport
	httpTransport = roundTripFunc(fn)
	t.Cleanup(func() { httpTransport = prev })
}

func jsonResponse(v any) *http.Response {
	b, _ := json.Marshal(v)
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(bytes.NewReader(b)),
	}
}

func bytesResponse(b []byte) *http.Response {
	return &http.Response{
		StatusCode:    http.StatusOK,
		ContentLength: int64(len(b)),
		Header:        make(http.Header),
		Body:          io.NopCloser(bytes.NewReader(b)),
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"2.6.5", "2.6.5", 0},
		{"v2.6.5", "2.6.5", 0},
		{"2.7.0", "2.6.5", 1},
		{"2.6.10", "2.6.5", 1},
		{"2.6.0", "2.6.5", -1},
		{"3.0.0", "2.9.9", 1},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestCheckFindsMatchingPlatformAsset(t *testing.T) {
	withMockHTTP(t, func(r *http.Request) (*http.Response, error) {
		return jsonResponse(githubRelease{
			TagName:     "v2.7.0",
			Name:        "CLEAR v2.7.0",
			Body:        "- 新增自动更新功能",
			HTMLURL:     "https://github.com/jiegun314/project_clear/releases/tag/v2.7.0",
			PublishedAt: "2026-11-28T09:00:00Z",
			Assets: []githubAsset{
				{
					Name:               "CLEAR-2.7.0-darwin-arm64.zip",
					Size:               10485760,
					BrowserDownloadURL: "https://example.com/CLEAR-2.7.0-darwin-arm64.zip",
					Digest:             "sha256:abcdef123456",
				},
				{
					Name:               "CLEAR-2.7.0-windows-amd64.zip",
					Size:               11534336,
					BrowserDownloadURL: "https://example.com/CLEAR-2.7.0-windows-amd64.zip",
					Digest:             "sha256:998877665544",
				},
			},
		}), nil
	})

	info, err := Check(context.Background(), "2.6.5", "darwin", "arm64", "https://example.com/latest")
	if err != nil {
		t.Fatal(err)
	}
	if !info.HasUpdate || info.LatestVersion != "2.7.0" || info.CurrentVersion != "2.6.5" {
		t.Fatalf("info = %+v", info)
	}
	if info.AssetName != "CLEAR-2.7.0-darwin-arm64.zip" || info.AssetSHA256 != "abcdef123456" {
		t.Fatalf("darwin asset = %+v", info)
	}

	winInfo, err := Check(context.Background(), "2.7.0", "windows", "amd64", "https://example.com/latest")
	if err != nil {
		t.Fatal(err)
	}
	if winInfo.HasUpdate {
		t.Fatalf("expected no update when current == latest: %+v", winInfo)
	}
	if winInfo.AssetName != "CLEAR-2.7.0-windows-amd64.zip" {
		t.Fatalf("windows asset = %+v", winInfo)
	}
}

func makeZip(t *testing.T, entries map[string]string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:])
}

func TestDownloadAndApplyWindowsPreservesConfigAndData(t *testing.T) {
	// Simulate a Windows install directory containing CLEAR.exe alongside
	// config/clear.yaml and data/clear.db.
	installDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(installDir); err == nil {
		installDir = resolved
	}
	exePath := filepath.Join(installDir, "CLEAR.exe")
	if err := os.WriteFile(exePath, []byte("old-exe-v2.6.5"), 0o755); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(installDir, "config", "clear.yaml")
	dataFile := filepath.Join(installDir, "data", "clear.db")
	if err := os.MkdirAll(filepath.Dir(configFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(dataFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configFile, []byte("exchangeRate: 7.25"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataFile, []byte("sqlite-user-database"), 0o644); err != nil {
		t.Fatal(err)
	}

	zipBytes, sum := makeZip(t, map[string]string{
		"CLEAR/CLEAR.exe":  "new-exe-v2.7.0",
		"CLEAR/README.txt": "release notes",
	})
	withMockHTTP(t, func(r *http.Request) (*http.Response, error) {
		return bytesResponse(zipBytes), nil
	})

	target, err := DownloadAndApply(context.Background(), Info{
		CurrentVersion: "2.6.5",
		LatestVersion:  "2.7.0",
		HasUpdate:      true,
		AssetName:      "CLEAR-2.7.0-windows-amd64.zip",
		AssetURL:       "https://example.com/CLEAR-2.7.0-windows-amd64.zip",
		AssetSize:      int64(len(zipBytes)),
		AssetSHA256:    sum,
	}, exePath, nil)
	if err != nil {
		t.Fatal(err)
	}
	if target != exePath {
		t.Fatalf("target = %q, want %q", target, exePath)
	}
	gotExe, err := os.ReadFile(exePath)
	if err != nil || string(gotExe) != "new-exe-v2.7.0" {
		t.Fatalf("updated exe = %q, err=%v", string(gotExe), err)
	}
	// Verify user settings and database are 100% preserved!
	gotCfg, err := os.ReadFile(configFile)
	if err != nil || string(gotCfg) != "exchangeRate: 7.25" {
		t.Fatalf("config after update = %q, err=%v", string(gotCfg), err)
	}
	gotDB, err := os.ReadFile(dataFile)
	if err != nil || string(gotDB) != "sqlite-user-database" {
		t.Fatalf("database after update = %q, err=%v", string(gotDB), err)
	}
}

func TestDownloadAndApplyMacAppBundlePreservesConfigAndData(t *testing.T) {
	// Simulate a macOS install directory containing CLEAR.app alongside
	// config/clear.yaml and data/clear.db.
	installDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(installDir); err == nil {
		installDir = resolved
	}
	exePath := filepath.Join(installDir, "CLEAR.app", "Contents", "MacOS", "CLEAR")
	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exePath, []byte("old-mac-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	configFile := filepath.Join(installDir, "config", "clear.yaml")
	dataFile := filepath.Join(installDir, "data", "clear.db")
	_ = os.MkdirAll(filepath.Dir(configFile), 0o755)
	_ = os.MkdirAll(filepath.Dir(dataFile), 0o755)
	_ = os.WriteFile(configFile, []byte("globalLocFilter: WH_CUSTOM"), 0o644)
	_ = os.WriteFile(dataFile, []byte("mac-user-db"), 0o644)

	zipBytes, sum := makeZip(t, map[string]string{
		"CLEAR.app/Contents/MacOS/CLEAR": "new-mac-binary-v2.7.0",
		"CLEAR.app/Contents/Info.plist":  "<plist/>",
	})
	withMockHTTP(t, func(r *http.Request) (*http.Response, error) {
		return bytesResponse(zipBytes), nil
	})

	var stages []string
	target, err := DownloadAndApply(context.Background(), Info{
		CurrentVersion: "2.6.5",
		LatestVersion:  "2.7.0",
		HasUpdate:      true,
		AssetName:      "CLEAR-2.7.0-darwin-arm64.zip",
		AssetURL:       "https://example.com/CLEAR-2.7.0-darwin-arm64.zip",
		AssetSize:      int64(len(zipBytes)),
		AssetSHA256:    sum,
	}, exePath, func(stage string, percent int, _, _ int64) {
		stages = append(stages, stage)
	})
	if err != nil {
		t.Fatal(err)
	}
	wantBundle := filepath.Join(installDir, "CLEAR.app")
	if target != wantBundle {
		t.Fatalf("target = %q, want %q", target, wantBundle)
	}
	gotBin, err := os.ReadFile(exePath)
	if err != nil || string(gotBin) != "new-mac-binary-v2.7.0" {
		t.Fatalf("updated mac binary = %q, err=%v", string(gotBin), err)
	}
	gotCfg, _ := os.ReadFile(configFile)
	if string(gotCfg) != "globalLocFilter: WH_CUSTOM" {
		t.Fatalf("config after mac update = %q", string(gotCfg))
	}
	gotDB, _ := os.ReadFile(dataFile)
	if string(gotDB) != "mac-user-db" {
		t.Fatalf("db after mac update = %q", string(gotDB))
	}
	if len(stages) == 0 {
		t.Errorf("expected progress callbacks to be invoked")
	}
}

func TestDownloadAndApplyRejectsCorruptedSHA256(t *testing.T) {
	installDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(installDir); err == nil {
		installDir = resolved
	}
	exePath := filepath.Join(installDir, "CLEAR.exe")
	_ = os.WriteFile(exePath, []byte("original"), 0o755)

	zipBytes, _ := makeZip(t, map[string]string{"CLEAR/CLEAR.exe": "tampered"})
	withMockHTTP(t, func(r *http.Request) (*http.Response, error) {
		return bytesResponse(zipBytes), nil
	})

	_, err := DownloadAndApply(context.Background(), Info{
		AssetURL:    "https://example.com/release.zip",
		AssetSHA256: "0000000000000000000000000000000000000000000000000000000000000000",
	}, exePath, nil)
	if err == nil || !strings.Contains(err.Error(), "SHA256") {
		t.Fatalf("expected SHA256 verification error, got %v", err)
	}
	got, _ := os.ReadFile(exePath)
	if string(got) != "original" {
		t.Fatalf("original executable was modified after failed checksum")
	}
}

func TestCheckFallsBackToWebRedirectOnRateLimit(t *testing.T) {
	withMockHTTP(t, func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Host, "api.github.com") {
			return &http.Response{
				StatusCode: http.StatusForbidden,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"message":"API rate limit exceeded"}`)),
			}, nil
		}
		h := make(http.Header)
		h.Set("Location", "https://github.com/jiegun314/project_clear/releases/tag/v2.7.0")
		return &http.Response{
			StatusCode: http.StatusFound,
			Header:     h,
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	})

	info, err := Check(context.Background(), "2.6.5", "windows", "amd64", "")
	if err != nil {
		t.Fatal(err)
	}
	if !info.HasUpdate || info.LatestVersion != "2.7.0" {
		t.Fatalf("fallback info = %+v", info)
	}
	wantURL := "https://github.com/jiegun314/project_clear/releases/download/v2.7.0/CLEAR-2.7.0-windows-amd64.zip"
	if info.AssetURL != wantURL {
		t.Fatalf("fallback assetUrl = %q, want %q", info.AssetURL, wantURL)
	}
}

func TestDownloadAndApplyRealDistPackages(t *testing.T) {
	// If the real built release packages sit in ../../dist, verify that our
	// zip extraction, SHA256 verification and in-place replacement work on the
	// actual 11 MB production archives.
	winZip := filepath.Join("..", "..", "dist", "CLEAR-2.6.5-windows-amd64.zip")
	macZip := filepath.Join("..", "..", "dist", "CLEAR-2.6.5-darwin-arm64.zip")

	if raw, err := os.ReadFile(winZip); err == nil {
		sum := sha256.Sum256(raw)
		hexSum := hex.EncodeToString(sum[:])
		installDir := t.TempDir()
		if resolved, err := filepath.EvalSymlinks(installDir); err == nil {
			installDir = resolved
		}
		exePath := filepath.Join(installDir, "CLEAR.exe")
		_ = os.WriteFile(exePath, []byte("old"), 0o755)

		withMockHTTP(t, func(r *http.Request) (*http.Response, error) {
			return bytesResponse(raw), nil
		})
		if _, err := DownloadAndApply(context.Background(), Info{
			AssetURL:    "https://example.com/win.zip",
			AssetSize:   int64(len(raw)),
			AssetSHA256: hexSum,
		}, exePath, nil); err != nil {
			t.Fatalf("real windows dist apply failed: %v", err)
		}
		fi, err := os.Stat(exePath)
		if err != nil || fi.Size() < 1024*1024 {
			t.Fatalf("extracted CLEAR.exe stat = %+v, err=%v", fi, err)
		}
	}

	if raw, err := os.ReadFile(macZip); err == nil {
		sum := sha256.Sum256(raw)
		hexSum := hex.EncodeToString(sum[:])
		installDir := t.TempDir()
		if resolved, err := filepath.EvalSymlinks(installDir); err == nil {
			installDir = resolved
		}
		exePath := filepath.Join(installDir, "CLEAR.app", "Contents", "MacOS", "CLEAR")
		_ = os.MkdirAll(filepath.Dir(exePath), 0o755)
		_ = os.WriteFile(exePath, []byte("old"), 0o755)

		withMockHTTP(t, func(r *http.Request) (*http.Response, error) {
			return bytesResponse(raw), nil
		})
		if _, err := DownloadAndApply(context.Background(), Info{
			AssetURL:    "https://example.com/mac.zip",
			AssetSize:   int64(len(raw)),
			AssetSHA256: hexSum,
		}, exePath, nil); err != nil {
			t.Fatalf("real darwin dist apply failed: %v", err)
		}
		fi, err := os.Stat(exePath)
		if err != nil || fi.Size() < 1024*1024 {
			t.Fatalf("extracted CLEAR.app binary stat = %+v, err=%v", fi, err)
		}
	}
}
