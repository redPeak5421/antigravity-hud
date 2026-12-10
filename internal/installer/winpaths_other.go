//go:build !windows

package installer

func windowsShortPath(p string) string { return p }

func windowsDocumentsDirs(home string) []string {
	return collectWindowsDocumentsDirs(home, "", false)
}

func windowsPS5ScriptAllowed() bool { return true }

func windowsSystemIsChinese() bool { return false }
