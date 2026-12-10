package service

import (
	"errors"
	"os"
	"os/exec"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"zhi-ai-assistant/internal/i18n"
)

const NotesWindowClass = "ZhiAi-Assistant-UpdateNotes"

func (a *App) ShowNotesWindow() {
	if a.ctx == nil || !a.notesOnly {
		return
	}
	a.notesShowOnce.Do(func() {
		runtime.WindowSetTitle(a.ctx, i18n.T("查看更新内容"))
		runtime.WindowCenter(a.ctx)
		runtime.WindowShow(a.ctx)
	})
}

func (a *App) CloseNotesWindow() {
	if a.ctx == nil || !a.notesOnly {
		return
	}
	a.quitRuntime()
}

func (a *App) OpenNotesWindow() error {
	exe, err := os.Executable()
	if err != nil {
		return errors.New(i18n.T("无法定位程序文件"))
	}
	return exec.Command(exe, "--release-notes").Start()
}
