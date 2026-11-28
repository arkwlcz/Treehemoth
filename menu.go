package main

import (
	"runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Native application menu. Labels come from the frontend language files
// (SetUIStrings); the menu is rebuilt whenever the language changes.
// Menu actions are forwarded to the frontend as "menu" events.

func (a *App) emitMenu(id string) menu.Callback {
	return func(*menu.CallbackData) {
		if a.ctx != nil {
			wruntime.EventsEmit(a.ctx, "menu", id)
		}
	}
}

func (a *App) buildMenu() *menu.Menu {
	mac := runtime.GOOS == "darwin"
	m := menu.NewMenu()
	if mac {
		m.Append(menu.AppMenu())
	}

	file := m.AddSubmenu(a.str("menu.file", "File"))
	file.AddText(a.str("menu.open", "Open…"), keys.CmdOrCtrl("o"), a.emitMenu("open"))
	file.AddText(a.str("menu.openClipboard", "Explore clipboard"), keys.Combo("v", keys.CmdOrCtrlKey, keys.ShiftKey), a.emitMenu("openClipboard"))
	file.AddSeparator()
	file.AddText(a.str("menu.save", "Save"), keys.CmdOrCtrl("s"), a.emitMenu("save"))
	file.AddText(a.str("menu.saveAs", "Save as…"), keys.Combo("s", keys.CmdOrCtrlKey, keys.ShiftKey), a.emitMenu("saveAs"))
	file.AddSeparator()
	file.AddText(a.str("menu.close", "Close file"), nil, a.emitMenu("close"))
	if !mac {
		file.AddSeparator()
		file.AddText(a.str("menu.quit", "Quit"), keys.CmdOrCtrl("q"), func(*menu.CallbackData) {
			if a.ctx != nil {
				wruntime.Quit(a.ctx)
			}
		})
	}

	if mac {
		m.Append(menu.EditMenu())
	}

	tl := m.AddSubmenu(a.str("menu.tools", "Tools"))
	tl.AddText(a.str("menu.toolJson", "JSON beautifier / validator"), keys.Combo("1", keys.CmdOrCtrlKey, keys.ShiftKey), a.emitMenu("tool:json"))
	tl.AddText(a.str("menu.toolXml", "XML beautifier / validator"), keys.Combo("2", keys.CmdOrCtrlKey, keys.ShiftKey), a.emitMenu("tool:xml"))
	tl.AddText(a.str("menu.toolJwt", "JWT viewer"), keys.Combo("3", keys.CmdOrCtrlKey, keys.ShiftKey), a.emitMenu("tool:jwt"))
	tl.AddText(a.str("menu.toolBcrypt", "Bcrypt generator"), keys.Combo("4", keys.CmdOrCtrlKey, keys.ShiftKey), a.emitMenu("tool:bcrypt"))

	help := m.AddSubmenu(a.str("menu.help", "Help"))
	help.AddText(a.str("menu.about", "About Treehemoth"), nil, a.emitMenu("about"))
	return m
}

// refreshMenu rebuilds the menu after a language change. Not on Linux: Wails v2
// does not tear down the old GTK menu (stale signal handlers, GTK calls off the
// main thread) and clicking an item then crashes the app. There the menu is
// built once at startup in the saved/system language; a language switch is
// applied to the menu on the next start.
func (a *App) refreshMenu() {
	if a.ctx == nil || runtime.GOOS == "linux" {
		return
	}
	wruntime.MenuSetApplicationMenu(a.ctx, a.buildMenu())
	wruntime.MenuUpdateApplicationMenu(a.ctx)
}
