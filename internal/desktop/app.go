package desktop

import (
	"context"
	"path/filepath"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	nsgodesktop "github.com/nsgo-dev/nsgo/desktop"
)

// Run launches the native Linux desktop GUI window via NSGo's GTK 4 purego backend.
func Run(ctx context.Context, cfg Config) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var store *Store
	nsgo.Run(func(cx *core.Scope) core.Node {
		cx.SetTitle("libgen")

		// Wire real OS desktop services when no test hook overrides them.
		if cfg.CopyFunc == nil {
			cfg.CopyFunc = func(text string) error {
				cx.SetClipboard(text)
				return nil
			}
		}
		if cfg.OpenURLFunc == nil {
			cfg.OpenURLFunc = func(u string) {
				cx.OpenURL(u, nil)
			}
		}
		if cfg.OpenFileFunc == nil {
			cfg.OpenFileFunc = func(path string) {
				abs, err := filepath.Abs(path)
				if err != nil {
					abs = path
				}
				cx.OpenFile(core.SharedFile{Path: abs}, nil)
			}
		}
		if cfg.RevealFileFunc == nil {
			cfg.RevealFileFunc = func(path string) {
				abs, err := filepath.Abs(path)
				if err != nil {
					abs = path
				}
				cx.RevealFile(abs, nil)
			}
		}
		if cfg.PickDirFunc == nil {
			cfg.PickDirFunc = func(current string, done func(dir string)) {
				start := current
				if abs, err := filepath.Abs(current); err == nil {
					start = abs
				}
				cx.PickDirectories(core.PickDirectoriesOptions{
					Title:  "Choose Download Folder",
					Button: "Select Folder",
					Start:  start,
					Write:  true,
				}, func(dirs []core.Directory, err error) {
					if err != nil || len(dirs) == 0 || dirs[0].Path == "" {
						return
					}
					if done != nil {
						done(dirs[0].Path)
					}
				})
			}
		}

		node, s := BuildApp(cx, cfg)
		store = s

		// Prompt before quitting if downloads are still active.
		nsgodesktop.OnQuitRequest(cx, func(q *nsgodesktop.QuitRequest) {
			if store != nil && store.ActiveDLCount.Get() > 0 && !q.Forced() {
				q.Cancel()
				store.ConfirmQuitOpen.Set(true)
			}
		})

		// Bridge context cancellation (SIGINT/SIGTERM) to cx.Quit without leaking the goroutine.
		watchDone := make(chan struct{})
		cx.Cleanup(func() {
			close(watchDone)
		})
		go func() {
			select {
			case <-runCtx.Done():
				cx.Post(func() {
					if store != nil {
						store.CancelAll()
					}
					cx.Quit()
				})
			case <-watchDone:
			}
		}()

		return node
	},
		nsgo.WindowSize(1280, 820),
		nsgo.WindowConstraints(core.WindowConstraints{MinWidth: 920, MinHeight: 600}),
		nsgo.Appearance(core.AppearanceSystem),
	)

	if store != nil {
		store.CancelAll()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return nil
}
