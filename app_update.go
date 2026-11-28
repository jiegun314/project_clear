package main

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"project_clear/internal/update"
	"project_clear/internal/view"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

// CheckUpdate queries GitHub Releases and returns the latest release metadata
// along with whether an update is available for this platform.
func (a *App) CheckUpdate() (out *view.UpdateInfo, err error) {
	defer a.recoverFault("CheckUpdate", &err)
	ctx := a.runCtx
	if ctx == nil {
		ctx = context.Background()
	}
	info, err := update.Check(ctx, AppVersion, runtime.GOOS, runtime.GOARCH, "")
	if err != nil {
		if a.log != nil {
			a.log.Warn("更新", "检查更新失败: %v", err)
		}
		return nil, err
	}
	if a.log != nil {
		if info.HasUpdate {
			a.log.Info("更新", "发现新版本 v%s（当前 v%s）", info.LatestVersion, info.CurrentVersion)
		} else {
			a.log.Info("更新", "当前已是最新版本 v%s", info.CurrentVersion)
		}
	}
	return &view.UpdateInfo{
		CurrentVersion: info.CurrentVersion,
		LatestVersion:  info.LatestVersion,
		HasUpdate:      info.HasUpdate,
		ReleaseURL:     info.ReleaseURL,
		AssetName:      info.AssetName,
		AssetURL:       info.AssetURL,
		AssetSize:      info.AssetSize,
		AssetSHA256:    info.AssetSHA256,
		Notes:          info.Notes,
		PublishedAt:    info.PublishedAt,
	}, nil
}

// ApplyUpdate downloads the latest release package for this platform, verifies
// its integrity, replaces the executable/app bundle in place (preserving data/
// and config/ untouched), and relaunches CLEAR.
func (a *App) ApplyUpdate() (err error) {
	defer a.recoverFault("ApplyUpdate", &err)
	ctx := a.runCtx
	if ctx == nil {
		ctx = context.Background()
	}
	info, err := update.Check(ctx, AppVersion, runtime.GOOS, runtime.GOARCH, "")
	if err != nil {
		return err
	}
	if !info.HasUpdate {
		return fmt.Errorf("当前已是最新版本 v%s，无需更新", info.CurrentVersion)
	}
	if a.log != nil {
		a.log.Info("更新", "开始下载并安装新版本 v%s (%s)", info.LatestVersion, info.AssetName)
	}
	target, err := update.DownloadAndApply(ctx, *info, "", func(stage string, percent int, downloaded, total int64) {
		if a.ctx != nil {
			wr.EventsEmit(a.ctx, "update:progress", map[string]any{
				"stage":      stage,
				"percent":    percent,
				"downloaded": downloaded,
				"total":      total,
			})
		}
	})
	if err != nil {
		if a.log != nil {
			a.log.Error("更新", "自动更新失败: %v", err)
		}
		return err
	}
	if a.log != nil {
		a.log.Success("更新", "已更新到 v%s，正在重启程序（用户参数与数据库均完整保留）", info.LatestVersion)
	}
	go func() {
		time.Sleep(350 * time.Millisecond)
		a.shutdown(a.ctx)
		_ = update.Relaunch(target)
		if a.ctx != nil {
			wr.Quit(a.ctx)
		}
	}()
	return nil
}
