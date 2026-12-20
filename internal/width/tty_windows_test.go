//go:build windows

package width

import ("testing"; "unsafe")

func TestWindowsConsoleInfoABI(t *testing.T) {
	if got := unsafe.Sizeof(consoleScreenBufferInfo{}); got != 22 { t.Fatalf("CONSOLE_SCREEN_BUFFER_INFO size=%d want 22", got) }
	if consoleCols(0) != 0 { t.Fatal("zero handle must yield 0 cols") }
}

func TestWindowsPathDisplay(t *testing.T) {
	t.Setenv("HOME", "C:/Users/Alex")
	for _, tc := range []struct{ path, project, want string }{
		{"D:/", "", "D:/"},
		{"D:/development/project/src", "", "D:/d/project/src"},
		{"d:/Repos/My Project/src/lib", "D:/repos/My Project", "My Project/s/lib"},
		{"c:/users/alex/Projects/中文/src", "", "~/P/中文/src"},
		{"//server/share/Projects/app/src", "", "//server/share/P/app/src"},
	} {
		if got := FormatPath(tc.path, tc.project, 2); got != tc.want { t.Errorf("%q got %q, want %q", tc.path, got, tc.want) }
	}
	if got := AbbreviateFish("D:\\Repos\\My Project\\src"); got != "D:/R/M/src" { t.Errorf("abbreviated path %q", got) }
}
