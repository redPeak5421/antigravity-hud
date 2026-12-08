package stash

import (
	"bytes"; "encoding/base64"; "image"; "image/color"; "image/png"; "path/filepath"; "strings"; "testing"
	"github.com/redpeak5421/antigravity-hud/internal/core"; "github.com/redpeak5421/antigravity-hud/internal/media"
)

func TestStashRoundtrip(t *testing.T) {
	for k, v := range map[string]string{"AGY_HUD_DATA_DIR": "", "PLUGIN_DATA": t.TempDir(), "ANTIGRAVITY_APP_DATA_DIR": t.TempDir(), "AGY_HUD_MOCK_CLIPBOARD": filepath.Join(t.TempDir(), "clip.json"), "TMUX": ""} { t.Setenv(k, v) }
	mkPNG := func(r uint8) []byte { img := image.NewRGBA(image.Rect(0, 0, 8, 8)); img.SetRGBA(0, 0, color.RGBA{R: r, A: 255}); var b bytes.Buffer; _ = png.Encode(&b, img); return b.Bytes() }
	req := func(ok bool, m string) { if !ok { t.Fatal(m) } }
	s1, err := media.StageBytes("orig", "a.png", "image/png", mkPNG(10), "file"); req(err == nil, "s1"); _, _ = media.TogglePin("orig", s1.ID)
	_, err = media.StageBytes("orig", "b.png", "image/png", mkPNG(200), "screenshot"); req(err == nil, "s2"); staged, _ := media.ListStaged("orig"); draft := "Fix layout\nDetails"
	st1, err := Push("orig", "/ws", draft, staged); st2, err2 := Push("orig", "/ws", "Hotfix", nil); ls, _ := List()
	req(err == nil && err2 == nil && st1.Title == "Fix layout" && len(st1.MediaItems) == 2 && len(ls) == 2 && ls[0].ID == st2.ID && Remove("#1") == nil, "push/rm")
	_, _ = media.TogglePin("orig", s1.ID); _ = media.ClearStaged("orig"); var osc bytes.Buffer; SetOSC52Writer(&osc); defer SetOSC52Writer(nil)
	pop, err := Pop(st1.ID, "dest"); clip, _ := media.ReadClipboardText(); rest, _ := media.ListStaged("dest")
	req(err == nil && pop.Text == draft && len(pop.MediaItems) == 2 && osc.String() == "\x1b]52;c;"+base64.StdEncoding.EncodeToString([]byte(draft))+"\x07" && clip == draft && len(rest) == 2 && rest[0].Pinned && !rest[1].Pinned, "pop/rest")
	t.Setenv("TMUX", "/tmp/tmux,1,0"); tx := FormatOSC52("hi"); _, eEmpty := Push("orig", "", "  ", nil); arr, ok := core.ReadJSONOptional[[]core.StashEntry](core.StashesIndexPath(), nil)
	req(strings.HasPrefix(tx, "\x1bPtmux;\x1b\x1b]52;c;") && strings.HasSuffix(tx, "\x1b\\") && eEmpty == ErrEmptyStashPush && Remove("") != nil && ok && len(arr) == 0, "tmux/err")
}
