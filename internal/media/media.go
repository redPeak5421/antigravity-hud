package media

import (
	"bufio"; "bytes"; "context"; "crypto/sha256"; "encoding/base64"; "encoding/binary"; "encoding/hex"; "encoding/json"
	"errors"; "fmt"; "image"; "image/draw"; "image/gif"; "image/jpeg"; "image/png"; "io"; "math"; "net"; "net/url"
	"os"; "os/exec"; "path/filepath"; "runtime"; "slices"; "strconv"; "strings"; "sync"; "time"; "unsafe"
	"github.com/redpeak5421/antigravity-hud/internal/core"
)

const (
	kittyMaxChunkBytes, DefaultMaxImageEdge, DefaultScreenshotWindow = 4096, 1280, 90 * time.Second
	KittyDeleteAllSeq, deleteArtifactPath                            = "\x1b_Ga=d,d=A,q=2\x1b\\", "/exa.language_server_pb.LanguageServerService/DeleteMediaArtifact"
	jxaProbe                                                         = `ObjC.import('AppKit');ObjC.import('Foundation');var pb=$.NSPasteboard.generalPasteboard;if(!pb||pb.isNil()){JSON.stringify({unchanged:false,change_count:0,has_text:false,has_image:false})}else{var cc=Number(pb.changeCount),pO=$.NSProcessInfo.processInfo.environment.objectForKey('AGY_PREV_CC'),prev=pO&&!pO.isNil()?Number(ObjC.unwrap(pO)):-1;if(prev>=0&&cc===prev){JSON.stringify({unchanged:true,change_count:cc})}else{var txt=pb.stringForType($.NSPasteboardTypeString),out={unchanged:false,change_count:cc,has_text:!!(txt&&!txt.isNil()&&ObjC.unwrap(txt).length>0),has_image:false},fu=pb.stringForType('public.file-url');if(fu&&!fu.isNil()){var u=$.NSURL.URLWithString(fu);if(u&&!u.isNil()&&Boolean(u.isFileURL)){var fp=u.filePathURL;if(fp&&!fp.isNil())fu=fp.absoluteString}out.file_url=ObjC.unwrap(fu)}var png=pb.dataForType('public.png'),jpg=pb.dataForType('public.jpeg'),tif=pb.dataForType('public.tiff');if(png&&!png.isNil()&&Number(png.length)>0){var t=Number(png.length);out={unchanged:false,change_count:cc,has_text:out.has_text,file_url:out.file_url,has_image:true,kind:'png',source:'clipboard',mime:'image/png',bytes:t,head_b64:ObjC.unwrap(png.subdataWithRange($.NSMakeRange(0,t<4096?t:4096)).base64EncodedStringWithOptions(0))}}else if(jpg&&!jpg.isNil()&&Number(jpg.length)>0){var t=Number(jpg.length);out={unchanged:false,change_count:cc,has_text:out.has_text,file_url:out.file_url,has_image:true,kind:'jpeg',source:'clipboard',mime:'image/jpeg',bytes:t,head_b64:ObjC.unwrap(jpg.subdataWithRange($.NSMakeRange(0,t<65536?t:65536)).base64EncodedStringWithOptions(0))}}else{if(tif&&!tif.isNil()&&Number(tif.length)>0){var r=$.NSBitmapImageRep.imageRepWithData(tif);if(r&&!r.isNil()){out.has_image=true;out.kind='tiff';out.source='clipboard';out.mime='image/png';out.bytes=Number(tif.length);out.width=Number(r.pixelsWide);out.height=Number(r.pixelsHigh)}}if(!out.has_image&&Boolean($.NSImage.canInitWithPasteboard(pb))){var im=$.NSImage.alloc.initWithPasteboard(pb);if(im&&!im.isNil()){out.has_image=true;out.kind='nsimage';out.source='clipboard';out.mime='image/png';var sz=im.size;if(sz&&Number(sz.width)>0&&Number(sz.height)>0){out.width=Math.round(Number(sz.width));out.height=Math.round(Number(sz.height))}}}}JSON.stringify(out)}}`
	jxaClear                                                         = `ObjC.import('AppKit');var pb=$.NSPasteboard.generalPasteboard,t=pb.stringForType($.NSPasteboardTypeString),h=!!(t&&!t.isNil()&&ObjC.unwrap(t).length>0),s=h?ObjC.unwrap(t):'';pb.clearContents;if(h)pb.setStringForType($(s),$.NSPasteboardTypeString);JSON.stringify({has_text:h})`
	jxaRead                                                          = `ObjC.import('AppKit');ObjC.import('Foundation');var pb=$.NSPasteboard.generalPasteboard;if(!pb||pb.isNil()){JSON.stringify({ok:false})}else{var out={ok:false},fu=pb.stringForType('public.file-url');if(fu&&!fu.isNil()){var u=$.NSURL.URLWithString(fu);if(u&&!u.isNil()&&Boolean(u.isFileURL)){var fp=u.filePathURL;if(fp&&!fp.isNil())fu=fp.absoluteString}out.file_url=ObjC.unwrap(fu)}var png=pb.dataForType('public.png'),jpg=pb.dataForType('public.jpeg'),tif=pb.dataForType('public.tiff');if(png&&!png.isNil()&&Number(png.length)>0){out.ok=true;out.kind='png';out.mime='image/png';out.b64=ObjC.unwrap(png.base64EncodedStringWithOptions(0))}else if(jpg&&!jpg.isNil()&&Number(jpg.length)>0){out.ok=true;out.kind='jpeg';out.mime='image/jpeg';out.b64=ObjC.unwrap(jpg.base64EncodedStringWithOptions(0))}else{if(tif&&!tif.isNil()&&Number(tif.length)>0){var r=$.NSBitmapImageRep.imageRepWithData(tif),pd=r&&!r.isNil()?r.representationUsingTypeProperties($.NSBitmapImageFileTypePNG,$({})):null;if(pd&&!pd.isNil()){out.ok=true;out.kind='tiff';out.mime='image/png';out.b64=ObjC.unwrap(pd.base64EncodedStringWithOptions(0))}}if(!out.ok&&Boolean($.NSImage.canInitWithPasteboard(pb))){var im=$.NSImage.alloc.initWithPasteboard(pb),tr=im&&!im.isNil()?im.TIFFRepresentation:null,ir=tr&&!tr.isNil()&&Number(tr.length)>0?$.NSBitmapImageRep.imageRepWithData(tr):null,p2=ir&&!ir.isNil()?ir.representationUsingTypeProperties($.NSBitmapImageFileTypePNG,$({})):null;if(p2&&!p2.isNil()&&Number(p2.length)>0){out.ok=true;out.kind='nsimage';out.mime='image/png';out.b64=ObjC.unwrap(p2.base64EncodedStringWithOptions(0))}}}JSON.stringify(out)}`
	jxaWrite                                                         = `ObjC.import('AppKit');ObjC.import('Foundation');var e=$.NSProcessInfo.processInfo.environment,p=ObjC.unwrap(e.objectForKey('AGY_CLIP_IMG_PATH')),t=ObjC.unwrap(e.objectForKey('AGY_CLIP_TYPE')),to=e.objectForKey('AGY_CLIP_TEXT'),tx=to&&!to.isNil()?ObjC.unwrap(to):'',d=$.NSData.dataWithContentsOfFile($(p));if(!d||d.isNil())throw new Error('read');var pb=$.NSPasteboard.generalPasteboard;pb.clearContents;var it=$.NSPasteboardItem.alloc.init;it.setDataForType(d,$(t));if(tx.length>0)it.setStringForType($(tx),$.NSPasteboardTypeString);pb.writeObjects($.NSArray.arrayWithObject(it))`
	psClipRead                                                       = `Add-Type -AssemblyName System.Windows.Forms,System.Drawing;$o=@{has_text=[bool][Windows.Forms.Clipboard]::ContainsText();has_image=$false};if([Windows.Forms.Clipboard]::ContainsFileDropList()){$fl=[Windows.Forms.Clipboard]::GetFileDropList();if($fl -and $fl.Count -gt 0){$o.file_path=[string]$fl[0]}};if([Windows.Forms.Clipboard]::ContainsImage()){$im=[Windows.Forms.Clipboard]::GetImage();if($im){$w=$im.Width;$h=$im.Height;$ms=New-Object IO.MemoryStream;$im.Save($ms,[Drawing.Imaging.ImageFormat]::Png);$b=$ms.ToArray();$ms.Dispose();$im.Dispose();$o.has_image=$true;$o.width=$w;$o.height=$h;$o.bytes=$b.Length;$o.b64=[Convert]::ToBase64String($b)}};$o|ConvertTo-Json -Compress`
	psClipWrite                                                      = `Add-Type -AssemblyName System.Windows.Forms,System.Drawing;$b=[Convert]::FromBase64String(([Console]::In.ReadToEnd()).Trim());$ms=New-Object IO.MemoryStream(,$b);$im=[Drawing.Image]::FromStream($ms);$bmp=New-Object Drawing.Bitmap($im);$im.Dispose();$ms.Dispose();$d=New-Object Windows.Forms.DataObject;$d.SetImage($bmp);if($env:AGY_CLIP_TEXT){$d.SetText($env:AGY_CLIP_TEXT)};[Windows.Forms.Clipboard]::SetDataObject($d,$true);$bmp.Dispose()`
	psClipClear                                                      = `Add-Type -AssemblyName System.Windows.Forms;$h=[Windows.Forms.Clipboard]::ContainsText();$t=if($h){[Windows.Forms.Clipboard]::GetText()}else{''};[Windows.Forms.Clipboard]::Clear();if($h -and $t.Length -gt 0){[Windows.Forms.Clipboard]::SetText($t)};@{has_text=($h -and $t.Length -gt 0)}|ConvertTo-Json -Compress`
	psClipReadText                                                   = `[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false);Add-Type -AssemblyName System.Windows.Forms;if([Windows.Forms.Clipboard]::ContainsText()){[Console]::Out.Write([Windows.Forms.Clipboard]::GetText())}`
	psClipWriteText                                                  = `[Console]::InputEncoding=[Text.UTF8Encoding]::new($false);Add-Type -AssemblyName System.Windows.Forms;$t=[Console]::In.ReadToEnd();if($t.Length -gt 0){[Windows.Forms.Clipboard]::SetText($t)}else{[Windows.Forms.Clipboard]::Clear()}`
)

var (
	ErrUnsupportedImage, ErrNoClipboardImage, ErrStagedItemNotFound = errors.New("media: unsupported or corrupt image header"), errors.New("media: no image found on clipboard"), errors.New("media: staged item not found")
	rpcPostFunc, rpcDial, winPSBinFn, winPSRunFn, cacheMu, decIdx   = defaultRPCPost, func(a string, to time.Duration) (net.Conn, error) { return net.DialTimeout("tcp", a, to) }, defaultWinPSBin, defaultWinPSRun, sync.Mutex{}, 0
	extMime                                                         = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml", ".bmp": "image/bmp", ".ico": "image/x-icon", ".pdf": "application/pdf", ".mp4": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime"}
	mimeExt, protoAliases                                           = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp", "application/pdf": ".pdf"}, map[string]string{"kitty": "kitty", "iterm2": "iterm2", "iterm": "iterm2", "osc1337": "iterm2", "sixel": "sixel", "halfblock": "halfblock", "unicode": "halfblock", "truecolor": "halfblock", "ansi": "halfblock", "block": "halfblock", "quadrant": "halfblock"}
	quadGlyphs, quadMasks                                           = [16]string{" ", "▘", "▝", "▀", "▖", "▌", "▞", "▛", "▗", "▚", "▐", "▜", "▄", "▙", "▟", "█"}, [7]uint8{3, 5, 9, 1, 2, 4, 8} // fg bitmask TL=1 TR=2 BL=4 BR=8; ▀ first so uniform/vertical cells keep the classic half block
	shotPats, imgMimes                                              = []string{"screenshot", "screen shot", "screen_shot", "cleanshot", "flameshot", "spectacle", "ksnip", "grim", "captura", "bildschirmfoto", "capture d’écran", "capture d'écran", "截屏", "截图", "屏幕快照", "スクリーンショット", "화면"}, []string{"image/png", "image/jpeg", "image/webp", "image/gif"}
	stagedCache, sessionCache, shotCache, decCache                  = map[string]stagedCacheEntry{}, map[string]sessionCacheEntry{}, map[string]shotCacheEntry{}, [2]decCacheEntry{}
)

type (
	ImageHeader        struct { Mime string `json:"mime"`; Format string `json:"format"`; Width int `json:"width"`; Height int `json:"height"`; EstTokens int `json:"est_tokens"` }
	OptimizeResult     struct { Path string `json:"path,omitempty"`; Mime string `json:"mime"`; OrigWidth int `json:"orig_width"`; OrigHeight int `json:"orig_height"`; OrigBytes int64 `json:"orig_bytes"`; Width int `json:"width"`; Height int `json:"height"`; Bytes int64 `json:"bytes"`; EstTokens int `json:"est_tokens"`; SavedPct float64 `json:"saved_pct"`; SHA256 string `json:"sha256"` }
	HiResPlacementSpec struct { Path, Protocol string; CanvasCols, CanvasRows int; CellPxW, CellPxH, Zoom, PanX, PanY float64 }
	HiResPlacement     struct { Protocol string; CellW, CellH, OffsetCol, OffsetRow, PixelW, PixelH, OrigW, OrigH int; EscapePayload string; HalfBlockRows []string }
	MockClipboardState struct { ChangeCount int64 `json:"change_count"`; Text string `json:"text,omitempty"`; FileURL string `json:"file_url,omitempty"`; ImagePath string `json:"image_path,omitempty"`; ImageBase64 string `json:"image_base64,omitempty"`; Mime string `json:"mime,omitempty"` }
	stagedCacheEntry   struct { mtime, size int64; items []core.StagedMediaItem }; dirSig struct { path string; mtime int64 }
	sessionCacheEntry  struct { dirs []dirSig; tMt, tSz int64; items []core.SessionMediaItem }
	shotCacheEntry     struct { dirs []dirSig; cutoff time.Time; items []core.SessionMediaItem }; shotDirSpec struct { path string; ded bool }
	decCacheEntry      struct { path string; mtime, size int64; raw []byte; img image.Image }; stagedSrc struct { item core.StagedMediaItem; dir string; pending bool }
	psClipPayload      struct { HasText bool `json:"has_text"`; HasImage bool `json:"has_image"`; FilePath string `json:"file_path"`; Width int `json:"width"`; Height int `json:"height"`; Bytes int64 `json:"bytes"`; B64 string `json:"b64"` }
	axTap              struct{ s, n, wo int }; sixBox struct { lo, hi int; pop uint64; ext int }
)

// --- Header Inspection, MIME & Hashing ---
func EstImageTokens(w, h int) int { if w <= 0 || h <= 0 { return 0 }; fw, fh := float64(w), float64(h); if e := max(fw, fh); e > 1568 { s := 1568 / e; fw, fh = fw*s, fh*s }; return max(85, int(math.Ceil(fw*fh/750))) }
func mkHdr(f, m string, w, h int) (*ImageHeader, error) { if w <= 0 || h <= 0 { return nil, ErrUnsupportedImage }; return &ImageHeader{m, f, w, h, EstImageTokens(w, h)}, nil }
func InspectImageBytes(d []byte) (*ImageHeader, error) {
	n := len(d); if n < 10 { return nil, ErrUnsupportedImage }
	if n >= 24 && string(d[:8]) == "\x89PNG\r\n\x1a\n" && string(d[12:16]) == "IHDR" { return mkHdr("png", "image/png", int(binary.BigEndian.Uint32(d[16:20])), int(binary.BigEndian.Uint32(d[20:24]))) }
	if string(d[:4]) == "GIF8" && (d[4] == '7' || d[4] == '9') && d[5] == 'a' { return mkHdr("gif", "image/gif", int(binary.LittleEndian.Uint16(d[6:8])), int(binary.LittleEndian.Uint16(d[8:10]))) }
	if n >= 20 && string(d[:4]) == "RIFF" && string(d[8:12]) == "WEBP" {
		for off := 12; off+8 <= n; {
			cc, sz, p := string(d[off:off+4]), int(binary.LittleEndian.Uint32(d[off+4:off+8])), off+8; if sz < 0 { return nil, ErrUnsupportedImage }
			if cc == "VP8X" { if p+10 <= n && sz >= 10 { return mkHdr("webp", "image/webp", (int(d[p+4])|int(d[p+5])<<8|int(d[p+6])<<16)+1, (int(d[p+7])|int(d[p+8])<<8|int(d[p+9])<<16)+1) }; return nil, ErrUnsupportedImage }
			if cc == "VP8L" { if p+5 <= n && sz >= 5 && d[p] == 0x2F { b := binary.LittleEndian.Uint32(d[p+1 : p+5]); return mkHdr("webp", "image/webp", int(b&0x3FFF)+1, int((b>>14)&0x3FFF)+1) }; return nil, ErrUnsupportedImage }
			if cc == "VP8 " { if p+10 <= n && sz >= 10 && d[p]&1 == 0 && d[p+3] == 0x9D && d[p+4] == 0x01 && d[p+5] == 0x2A { return mkHdr("webp", "image/webp", int(binary.LittleEndian.Uint16(d[p+6:p+8])&0x3FFF), int(binary.LittleEndian.Uint16(d[p+8:p+10])&0x3FFF)) }; return nil, ErrUnsupportedImage }
			if nx := p + sz + (sz & 1); nx > off { off = nx } else { break }
		}; return nil, ErrUnsupportedImage
	}
	if d[0] == 0xFF && d[1] == 0xD8 {
		for i := 2; i < n; {
			for i < n && d[i] != 0xFF { i++ }; for i < n && d[i] == 0xFF { i++ }; if i >= n { break }
			m := d[i]; i++; if m == 0xD9 || m == 0xDA { break }; if m == 0 || m == 1 || (m >= 0xD0 && m <= 0xD8) { continue }; if i+2 > n { break }
			seg := int(binary.BigEndian.Uint16(d[i : i+2])); if seg < 2 { return nil, ErrUnsupportedImage }
			if m >= 0xC0 && m <= 0xCF && m != 0xC4 && m != 0xC8 && m != 0xCC { if seg < 7 || i+7 > n { return nil, ErrUnsupportedImage }; return mkHdr("jpeg", "image/jpeg", int(binary.BigEndian.Uint16(d[i+5:i+7])), int(binary.BigEndian.Uint16(d[i+3:i+5]))) }; i += seg
		}
	}; return nil, ErrUnsupportedImage
}
func InspectImageHeader(r io.Reader) (*ImageHeader, error) { if r == nil { return nil, ErrUnsupportedImage }; b, err := io.ReadAll(io.LimitReader(r, 256<<10)); if err != nil { return nil, err }; return InspectImageBytes(b) }
func InspectImageFile(path string) (*ImageHeader, error) {
	f, err := os.Open(path); if err != nil { return nil, err }; defer f.Close(); var s [512]byte; n, err := io.ReadFull(f, s[:]); if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) { return nil, err }
	if n >= 10 { if h, e := InspectImageBytes(s[:n]); e == nil { return h, nil }; if n == len(s) && ((s[0] == 0xFF && s[1] == 0xD8) || (string(s[:4]) == "RIFF" && string(s[8:12]) == "WEBP")) { if _, e := f.Seek(0, io.SeekStart); e == nil { return InspectImageHeader(f) } } }; return nil, ErrUnsupportedImage
}
func DetectMediaMime(name string, header []byte) string { if h, e := InspectImageBytes(header); e == nil { return h.Mime }; if len(header) >= 5 && string(header[:5]) == "%PDF-" { return "application/pdf" }; if m, ok := extMime[strings.ToLower(filepath.Ext(name))]; ok { return m }; return "application/octet-stream" }
func SHA256Hex(data []byte) string { s := sha256.Sum256(data); return hex.EncodeToString(s[:]) }
func SHA256File(path string) (string, int64, error) { f, err := os.Open(path); if err != nil { return "", 0, err }; defer f.Close(); h := sha256.New(); n, err := io.Copy(h, f); if err != nil { return "", 0, err }; return hex.EncodeToString(h.Sum(nil)), n, nil }

// --- Parallel SWAR 16.16 Fixed-Point Scaling & Optimization ---
func ScaleImage(src image.Image, dstW, dstH int) *image.RGBA { if src == nil { return image.NewRGBA(image.Rect(0, 0, max(1, dstW), max(1, dstH))) }; return scaleRect(src, src.Bounds(), dstW, dstH) }
func fpAxis4(d, src, dst int) (int, int, uint32) { f := ((d*2+1)*src<<15)/dst - (1 << 15); if f <= 0 { return 0, 0, 0 }; if f >= (src-1)<<16 { return src - 1, src - 1, 0 }; return f >> 16, (f >> 16) + 1, uint32(((f & 0xFFFF) + 2048) >> 12) }
func premulU32(v uint32) uint32 { a := v >> 24; if a == 255 { return v }; if a == 0 { return 0 }; return (((v&0xFF)*a + 127) / 255) | ((((v>>8)&0xFF)*a + 127) / 255)<<8 | ((((v>>16)&0xFF)*a + 127) / 255)<<16 | a<<24 }
func parFor(n int, minWork bool, fn func(a, b int)) { if w := min(runtime.GOMAXPROCS(0), 8); minWork && w > 1 && n > 1 { var wg sync.WaitGroup; step := (n + w - 1) / w; for i := 0; i < w; i++ { if a, b := i*step, min(n, (i+1)*step); a < b { wg.Add(1); go func(a, b int) { defer wg.Done(); fn(a, b) }(a, b) } }; wg.Wait(); return }; fn(0, n) }
// areaTaps builds per-destination resampling taps along one axis with 14-bit weights summing to 1<<14: a box/area-averaging
// footprint covering every source pixel when downscaling (dst < src), and 2-tap center-aligned bilinear when upscaling.
func areaTaps(src, dst int) ([]axTap, []int32) {
	taps, ws := make([]axTap, dst), make([]int32, 0, dst*(src/max(1, dst)+2))
	if dst < src {
		for d := 0; d < dst; d++ {
			lo, hi := d*src, (d+1)*src; i0, i1, wo, tot, bi, bw := lo/dst, (hi+dst-1)/dst, len(ws), int32(0), len(ws), int32(-1)
			for i := i0; i < i1; i++ { w := int32((int64(min(hi, (i+1)*dst)-max(lo, i*dst))<<14 + int64(src)/2) / int64(src)); ws = append(ws, w); tot += w; if w > bw { bi, bw = len(ws)-1, w } }
			ws[bi] += 1<<14 - tot; taps[d] = axTap{i0, i1 - i0, wo}
		}
		return taps, ws
	}
	for d := 0; d < dst; d++ {
		f, i0, fr := (int64(2*d+1)*int64(src)<<13)/int64(dst)-1<<13, 0, int32(0); if f > 0 { i0, fr = int(f>>14), int32(f&0x3FFF) }; if i0 >= src-1 { i0, fr = src-1, 0 }
		if wo := len(ws); fr == 0 { ws = append(ws, 1<<14); taps[d] = axTap{i0, 1, wo} } else { ws = append(ws, 1<<14-fr, fr); taps[d] = axTap{i0, 2, wo} }
	}
	return taps, ws
}

// sharpenEdges applies a light unsharp mask (≈0.4 × detail vs. the 3×3 box mean) whose overshoot is limited to a quarter of each
// pixel's 3×3 local contrast range, so downscaled text strokes and UI borders regain contrast without visible halos or ringing.
func sharpenEdges(img *image.RGBA) {
	w, h, st := img.Rect.Dx(), img.Rect.Dy(), img.Stride; if w < 3 || h < 3 { return }; src := slices.Clone(img.Pix[:(h-1)*st+w*4])
	parFor(h, w*h >= 65536, func(y0, y1 int) {
		for y := y0; y < y1; y++ {
			ya, yb := max(0, y-1), min(h-1, y+1)
			for x := 0; x < w; x++ {
				o, xa, xb := y*st+x*4, max(0, x-1), min(w-1, x+1); a := int32(src[o+3]); if a == 0 { continue }
				for c := 0; c < 3; c++ {
					sum, lo, hi, n := int32(0), int32(255), int32(0), int32(0)
					for yy := ya; yy <= yb; yy++ { for xx := xa; xx <= xb; xx++ { v := int32(src[yy*st+xx*4+c]); sum += v; lo, hi, n = min(lo, v), max(hi, v), n+1 } }
					v := int32(src[o+c]); m := (hi - lo) / 4; img.Pix[o+c] = uint8(min(a, max(0, min(hi+m, max(lo-m, v+(v*n-sum)*13/(n*32))))))
				}
			}
		}
	})
}
func scaleRect(src image.Image, rect image.Rectangle, dstW, dstH int) *image.RGBA { return scaleRectOpt(src, rect, dstW, dstH, true) }

// scaleRectOpt resamples rect of src to dstW×dstH: fast SWAR bilinear when upscaling, and separable fixed-point area-averaging
// (every source pixel integrated into its destination footprint, parallel scanlines) when downscaling either axis, optionally
// followed by edge-preserving sharpening so downscaled screenshots keep crisp text instead of aliased 2×2-tap sampling.
func scaleRectOpt(src image.Image, rect image.Rectangle, dstW, dstH int, sharpen bool) *image.RGBA {
	dstW, dstH, rect = max(1, dstW), max(1, dstH), rect.Intersect(src.Bounds()); sw, sh, dst := rect.Dx(), rect.Dy(), image.NewRGBA(image.Rect(0, 0, dstW, dstH)); if sw <= 0 || sh <= 0 { return dst }
	var pix []byte; var stride, ox, oy int; var nrgba bool
	switch im := src.(type) {
	case *image.RGBA: pix, stride, ox, oy = im.Pix, im.Stride, rect.Min.X-im.Rect.Min.X, rect.Min.Y-im.Rect.Min.Y
	case *image.NRGBA: pix, stride, ox, oy, nrgba = im.Pix, im.Stride, rect.Min.X-im.Rect.Min.X, rect.Min.Y-im.Rect.Min.Y, true
	default: tmp := image.NewRGBA(image.Rect(0, 0, sw, sh)); draw.Draw(tmp, tmp.Bounds(), src, rect.Min, draw.Src); if sw == dstW && sh == dstH { return tmp }; pix, stride = tmp.Pix, tmp.Stride
	}
	if sw == dstW && sh == dstH && !nrgba { for y := 0; y < dstH; y++ { so := (oy+y)*stride + ox*4; copy(dst.Pix[y*dst.Stride:y*dst.Stride+dstW*4], pix[so:so+dstW*4]) }; return dst }
	if dstW < sw || dstH < sh {
		xt, xw := areaTaps(sw, dstW); yt, yw := areaTaps(sh, dstH)
		parFor(dstH, sw*sh >= 65536, func(y0s, y1s int) {
			acc := make([]int32, sw*4)
			for dy := y0s; dy < y1s; dy++ {
				clear(acc); t := yt[dy]
				for k := 0; k < t.n; k++ {
					w, row := yw[t.wo+k], pix[(oy+t.s+k)*stride+ox*4:]
					for x := 0; x < sw; x++ {
						p, q := row[x*4:x*4+4:x*4+4], acc[x*4:x*4+4:x*4+4]; r, g, b, a := int32(p[0]), int32(p[1]), int32(p[2]), int32(p[3])
						if nrgba && a != 255 { r, g, b = (r*a+127)/255, (g*a+127)/255, (b*a+127)/255 }; q[0] += r * w; q[1] += g * w; q[2] += b * w; q[3] += a * w
					}
				}
				dr := dst.Pix[dy*dst.Stride:]
				for dx, t := range xt {
					var r, g, b, a int64; for k := 0; k < t.n; k++ { w, q := int64(xw[t.wo+k]), acc[(t.s+k)*4:(t.s+k)*4+4]; r += int64(q[0]) * w; g += int64(q[1]) * w; b += int64(q[2]) * w; a += int64(q[3]) * w }
					dr[dx*4], dr[dx*4+1], dr[dx*4+2], dr[dx*4+3] = uint8(min(255, (r+1<<27)>>28)), uint8(min(255, (g+1<<27)>>28)), uint8(min(255, (b+1<<27)>>28)), uint8(min(255, (a+1<<27)>>28))
				}
			}
		})
		if sharpen && (sw*4 > dstW*5 || sh*4 > dstH*5) { sharpenEdges(dst) }; return dst
	}
	type xTap struct{ o0, o1 int; wx uint32 }; xTab := make([]xTap, dstW); for dx := 0; dx < dstW; dx++ { x0, x1, wx := fpAxis4(dx, sw, dstW); xTab[dx] = xTap{(ox + x0) * 4, (ox + x1) * 4, wx} }
	parFor(dstH, dstW*dstH >= 65536, func(y0s, y1s int) {
		for dy := y0s; dy < y1s; dy++ {
			y0, y1, wy := fpAxis4(dy, sh, dstH); r0, r1, dr, iwy := pix[(oy+y0)*stride:], pix[(oy+y1)*stride:], dst.Pix[dy*dst.Stride:], 16-wy
			for dx, t := range xTab {
				iwx := 16 - t.wx; w00, w10, w01, w11 := iwx*iwy, t.wx*iwy, iwx*wy, t.wx*wy
				v00, v10, v01, v11 := binary.LittleEndian.Uint32(r0[t.o0:]), binary.LittleEndian.Uint32(r0[t.o1:]), binary.LittleEndian.Uint32(r1[t.o0:]), binary.LittleEndian.Uint32(r1[t.o1:])
				if nrgba && v00&v10&v01&v11 < 0xFF000000 { v00, v10, v01, v11 = premulU32(v00), premulU32(v10), premulU32(v01), premulU32(v11) }
				rb := (((v00&0x00FF00FF)*w00 + (v10&0x00FF00FF)*w10 + (v01&0x00FF00FF)*w01 + (v11&0x00FF00FF)*w11 + 0x00800080) >> 8) & 0x00FF00FF
				ga := (((v00>>8)&0x00FF00FF)*w00 + ((v10>>8)&0x00FF00FF)*w10 + ((v01>>8)&0x00FF00FF)*w01 + ((v11>>8)&0x00FF00FF)*w11 + 0x00800080) & 0xFF00FF00
				binary.LittleEndian.PutUint32(dr[dx*4:], rb|ga)
			}
		}
	}); return dst
}
func OptimizeImageBytes(data []byte, maxEdge int, targetFormat string) ([]byte, *OptimizeResult, error) {
	if len(data) == 0 { return nil, nil, errors.New("media: empty image payload") }; if maxEdge <= 0 { maxEdge = DefaultMaxImageEdge }
	src, sf, err := image.Decode(bytes.NewReader(data)); if err != nil { return nil, nil, fmt.Errorf("media: decode image failed: %w", err) }; b := src.Bounds(); ow, oh := b.Dx(), b.Dy(); if ow <= 0 || oh <= 0 { return nil, nil, errors.New("media: decoded image has empty bounds") }
	dw, dh := ow, oh; if ow > maxEdge || oh > maxEdge { if ow >= oh { dw, dh = maxEdge, max(1, int(math.Round(float64(oh)*float64(maxEdge)/float64(ow)))) } else { dw, dh = max(1, int(math.Round(float64(ow)*float64(maxEdge)/float64(oh)))), maxEdge } }
	sc, f := scaleRectOpt(src, b, dw, dh, false), strings.ToLower(strings.TrimSpace(targetFormat)); if f == "jpg" { f = "jpeg" } else if f == "" { f = sf }; var outBuf bytes.Buffer; mime := "image/png"
	if f == "jpeg" { mime, err = "image/jpeg", jpeg.Encode(&outBuf, sc, &jpeg.Options{Quality: 82}) } else if f == "gif" { mime, err = "image/gif", gif.Encode(&outBuf, sc, &gif.Options{NumColors: 256}) } else { enc := png.Encoder{CompressionLevel: png.DefaultCompression}; if err = enc.Encode(&outBuf, sc); err == nil && len(data) > 64<<10 && outBuf.Len()*100 > len(data)*35 { for i := 0; i+3 < len(sc.Pix); i += 4 { sc.Pix[i] &= 0xFC; sc.Pix[i+1] &= 0xFC; sc.Pix[i+2] &= 0xFC }; var q bytes.Buffer; if enc.Encode(&q, sc) == nil && q.Len() < outBuf.Len() { outBuf = q } } }
	if err != nil { return nil, nil, err }; out, ol, nl, sv := outBuf.Bytes(), int64(len(data)), int64(outBuf.Len()), 0.0; if ol > 0 && nl < ol { sv = float64(ol-nl) * 100 / float64(ol) }; return out, &OptimizeResult{"", mime, ow, oh, ol, dw, dh, nl, EstImageTokens(dw, dh), sv, SHA256Hex(out)}, nil
}
func OptimizeImageFile(srcPath, dstPath string, maxEdge int) (*OptimizeResult, error) {
	if strings.TrimSpace(srcPath) == "" { return nil, errors.New("media: empty source image path") }; if strings.TrimSpace(dstPath) == "" { dstPath = srcPath }; raw, err := os.ReadFile(srcPath); if err != nil { return nil, err }
	tf, perm := map[string]string{".png": "png", ".jpg": "jpeg", ".jpeg": "jpeg", ".gif": "gif"}[strings.ToLower(filepath.Ext(dstPath))], os.FileMode(0o600); if fi, e := os.Stat(srcPath); e == nil { perm = fi.Mode().Perm() }
	out, res, err := OptimizeImageBytes(raw, maxEdge, tf); if err != nil { return nil, err }
	if filepath.Clean(srcPath) == filepath.Clean(dstPath) && res.Width == res.OrigWidth && res.Height == res.OrigHeight && int64(len(out)) >= int64(len(raw)) { res.Path, res.Bytes, res.SavedPct, res.SHA256 = dstPath, int64(len(raw)), 0, SHA256Hex(raw); return res, nil }
	if err := core.WriteBytesAtomic(dstPath, out, perm); err != nil { return nil, err }; res.Path = dstPath; return res, nil
}

// --- Retina Kitty / iTerm2 / Sixel / Quadrant-Block Preview ---
// ResolvePreviewMode maps explicit modes/aliases, then AGY_HUD_IMAGE_PROTOCOL, then the shared terminal capability table
// (also used by imgviewer) to "kitty", "iterm2", "sixel" or "halfblock" (24-bit 2×2 quadrant blocks).
func ResolvePreviewMode(mode string) string {
	if p := protoAliases[strings.ToLower(strings.TrimSpace(mode))]; p != "" { return p }
	if env := strings.ToLower(strings.TrimSpace(os.Getenv("AGY_HUD_IMAGE_PROTOCOL"))); env != "" && env != "auto" { if p := protoAliases[env]; p != "" { return p }; return "halfblock" }
	return DetectGraphicsProtocol(os.Getenv)
}

// DetectGraphicsProtocol statically classifies the hosting terminal from its environment for the current OS.
func DetectGraphicsProtocol(getenv func(string) string) string { return DetectGraphicsProtocolForOS(runtime.GOOS, getenv) }

// DetectGraphicsProtocolForOS statically classifies the hosting terminal from its environment for goos: on Windows, ConPTY
// (conhost.exe) does not pass through Kitty APC or iTerm2 OSC 1337 and System32\conhost.exe strips DCS Sixel, so ConPTY-hosted
// terminals (including Warp) use 24-bit TrueColor 2×2 quadrant blocks ("halfblock"), leaving only Mintty (non-ConPTY) on "iterm2".
// On macOS/Linux: Kitty graphics (Kitty, Ghostty, Konsole, Warp), iTerm2 OSC 1337 (iTerm2, WezTerm, Rio, Tabby, Mintty), Sixel
// (Foot, mlterm), or quadrant-block fallback (tmux/Zellij, VS Code, Cursor, Zed, JetBrains, Apple Terminal, Alacritty, Hyper).
func DetectGraphicsProtocolForOS(goos string, getenv func(string) string) string {
	if getenv == nil { getenv = os.Getenv }; g := func(k string) string { return strings.ToLower(strings.TrimSpace(getenv(k))) }
	if g("TMUX") != "" || g("ZELLIJ") != "" || g("ZELLIJ_SESSION_NAME") != "" { return "halfblock" }
	t, tp, te, lc := g("TERM"), g("TERM_PROGRAM"), g("TERMINAL_EMULATOR"), g("LC_TERMINAL")
	if strings.HasPrefix(t, "screen") || strings.Contains(te, "jetbrains") || strings.Contains(t, "alacritty") { return "halfblock" }
	if goos == "windows" {
		if tp == "mintty" || strings.Contains(t, "mintty") { return "iterm2" }
		return "halfblock"
	}
	switch tp { case "vscode", "cursor", "zed", "apple_terminal", "alacritty", "hyper": return "halfblock"; case "ghostty", "kitty", "konsole", "warpterminal": return "kitty"; case "iterm.app", "wezterm", "rio", "tabby", "mintty": return "iterm2" }
	if g("WARP_IS_LOCAL_SHELL_SESSION") != "" { return "kitty" }
	if g("WT_SESSION") != "" { return "halfblock" }
	if strings.Contains(t, "ghostty") || g("GHOSTTY_RESOURCES_DIR") != "" || strings.Contains(t, "kitty") || g("KITTY_WINDOW_ID") != "" || g("KONSOLE_VERSION") != "" || g("KONSOLE_DBUS_SESSION") != "" { return "kitty" }
	if lc == "iterm2" || g("ITERM_SESSION_ID") != "" || g("WEZTERM_PANE") != "" || g("WEZTERM_EXECUTABLE") != "" || strings.Contains(t, "rio") || g("TABBY_CONFIG_DIRECTORY") != "" || strings.Contains(t, "mintty") { return "iterm2" }
	if strings.HasPrefix(t, "foot") || strings.HasPrefix(t, "mlterm") { return "sixel" }; return "halfblock"
}
func BuildHiResPlacement(spec HiResPlacementSpec) (*HiResPlacement, error) {
	if strings.TrimSpace(spec.Path) == "" { return nil, errors.New("media: empty image path") }; fi, err := os.Stat(spec.Path); if err != nil { return nil, err }; if fi.Size() == 0 { return nil, errors.New("media: empty image data") }
	cc, cr, pxW, pxH := max(2, spec.CanvasCols), max(2, spec.CanvasRows), clampPos(spec.CellPxW, 24), clampPos(spec.CellPxH, 48)
	zoom, panX, panY, proto := clampRange(spec.Zoom, 1, 4, 1), clampRange(spec.PanX, -1, 1, 0), clampRange(spec.PanY, -1, 1, 0), ResolvePreviewMode(spec.Protocol)
	fit := func(w, h int) (int, int) { ca, ia := pxW/pxH, float64(w)/float64(h); if ia >= float64(cc)*ca/float64(cr) { return cc, min(cr, max(1, int(math.Round(float64(cc)*ca/ia)))) }; return min(cc, max(1, int(math.Round(float64(cr)*ia/ca)))), cr }
	budget := func(cw, ch int) (int, int) { return min(3840, max(1920, int(math.Round(float64(cw)*pxW*2.5)))), min(2400, max(1200, int(math.Round(float64(ch)*pxH*2.5)))) }
	mt, sz, slot := fi.ModTime().UnixNano(), fi.Size(), -1; var raw []byte; var src image.Image
	cacheMu.Lock(); for i := range decCache { if decCache[i].path == spec.Path && decCache[i].mtime == mt && decCache[i].size == sz { raw, src, slot = decCache[i].raw, decCache[i].img, i; break } }; cacheMu.Unlock()
	if (proto == "kitty" || proto == "iterm2") && zoom <= 1.001 {
		if raw == nil { if raw, err = os.ReadFile(spec.Path); err != nil { return nil, err }; if sz <= 8<<20 { cacheMu.Lock(); if slot >= 0 { decCache[slot].raw = raw } else { decCache[decIdx] = decCacheEntry{spec.Path, mt, sz, raw, nil}; slot = decIdx; decIdx ^= 1 }; cacheMu.Unlock() } }
		if h, e := InspectImageBytes(raw); e == nil && h.Mime == "image/png" && h.Width > 0 && h.Height > 0 { if cw, ch := fit(h.Width, h.Height); func() bool { mw, mh := budget(cw, ch); return h.Width <= mw && h.Height <= mh }() { return &HiResPlacement{proto, cw, ch, max(0, (cc-cw)/2), max(0, (cr-ch)/2), h.Width, h.Height, h.Width, h.Height, encodeGraphicsEscape(proto, raw, cw, ch, true), nil}, nil } }
	}
	if src == nil {
		if raw == nil { if raw, err = os.ReadFile(spec.Path); err != nil { return nil, err } }; if src, _, err = image.Decode(bytes.NewReader(raw)); err != nil { return nil, fmt.Errorf("media: decode preview image failed: %w", err) }
		var rKeep []byte; if sz <= 8<<20 { rKeep = raw }; cacheMu.Lock(); if slot >= 0 { decCache[slot].img, decCache[slot].raw = src, rKeep } else { decCache[decIdx] = decCacheEntry{spec.Path, mt, sz, rKeep, src}; decIdx ^= 1 }; cacheMu.Unlock()
	}
	b := src.Bounds(); ow, oh := b.Dx(), b.Dy(); if ow <= 0 || oh <= 0 { return nil, errors.New("media: image has zero dimensions") }; rect, cw0, ch0 := b, ow, oh
	if zoom > 1.001 { cw0, ch0 = max(1, int(math.Round(float64(ow)/zoom))), max(1, int(math.Round(float64(oh)/zoom))); ox, oy := min(ow-cw0, max(0, int(math.Round(float64(ow-cw0)*(panX+1)/2)))), min(oh-ch0, max(0, int(math.Round(float64(oh-ch0)*(panY+1)/2)))); rect = image.Rect(b.Min.X+ox, b.Min.Y+oy, b.Min.X+ox+cw0, b.Min.Y+oy+ch0) }
	cw, ch := fit(cw0, ch0); if proto == "halfblock" { rows, aw0 := renderHalfBlockRows(src, rect, cw, ch, true); aw, ah := min(cc, max(1, aw0)), min(cr, max(1, len(rows))); return &HiResPlacement{"halfblock", aw, ah, max(0, (cc-aw)/2), max(0, (cr-ah)/2), aw * 2, len(rows) * 2, ow, oh, "", rows}, nil }
	if proto == "sixel" { // Sixel paints raw device pixels (no terminal-side scaling): rasterise exactly into the fitted cell box.
		bw, bh := float64(cc)*pxW, float64(cr)*pxH; s := min(bw/float64(cw0), bh/float64(ch0)); pw, ph := max(1, min(int(bw), int(math.Round(float64(cw0)*s)))), max(1, min(int(bh), int(math.Round(float64(ch0)*s))))
		if pw > 3840 || ph > 2400 { k := min(3840/float64(pw), 2400/float64(ph)); pw, ph = max(1, int(float64(pw)*k)), max(1, int(float64(ph)*k)) }
		scw, sch := min(cc, max(1, int(math.Ceil(float64(pw)/pxW-1e-6)))), min(cr, max(1, int(math.Ceil(float64(ph)/pxH-1e-6))))
		return &HiResPlacement{"sixel", scw, sch, max(0, (cc-scw)/2), max(0, (cr-sch)/2), pw, ph, ow, oh, encodeSixelEscape(scaleRect(src, rect, pw, ph)), nil}, nil
	}
	mw, mh := budget(cw, ch); pw, ph, outImg := cw0, ch0, src
	if cw0 > mw || ch0 > mh { s := min(float64(mw)/float64(cw0), float64(mh)/float64(ch0)); pw, ph = min(mw, max(1, int(math.Round(float64(cw0)*s)))), min(mh, max(1, int(math.Round(float64(ch0)*s)))); outImg = scaleRect(src, rect, pw, ph) } else if rect != b { if sub, ok := src.(interface{ SubImage(image.Rectangle) image.Image }); ok { outImg = sub.SubImage(rect) } else { outImg = scaleRect(src, rect, cw0, ch0) } }
	var buf bytes.Buffer; if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, outImg); err != nil { return nil, err }; return &HiResPlacement{proto, cw, ch, max(0, (cc-cw)/2), max(0, (cr-ch)/2), pw, ph, ow, oh, encodeGraphicsEscape(proto, buf.Bytes(), cw, ch, true), nil}, nil
}
func RenderThumbnailANSI(path string, cols, rows int) (string, error) { return RenderImagePreview(path, cols, rows, "auto") }
func RenderImagePreview(path string, cols, rows int, mode string) (string, error) { if strings.TrimSpace(path) == "" { return "", errors.New("media: empty image path") }; raw, err := os.ReadFile(path); if err != nil { return "", err }; return RenderImageBytesPreview(raw, cols, rows, mode) }
func RenderImageBytesPreview(data []byte, cols, rows int, mode string) (string, error) {
	if len(data) == 0 { return "", errors.New("media: empty image data") }; if cols <= 0 { cols = 32 }; if rows <= 0 { rows = 12 }
	src, _, err := image.Decode(bytes.NewReader(data)); if err != nil { return "", fmt.Errorf("media: decode preview image failed: %w", err) }; b := src.Bounds(); if b.Dx() <= 0 || b.Dy() <= 0 { return "", errors.New("media: image has zero dimensions") }
	proto := ResolvePreviewMode(mode); if proto == "halfblock" { hb, _ := renderHalfBlockRows(src, b, cols, rows, false); return strings.Join(hb, "\n"), nil }
	if proto == "sixel" { s := min(float64(cols*10)/float64(b.Dx()), float64(rows*20)/float64(b.Dy())); return encodeSixelEscape(scaleRect(src, b, max(1, min(cols*10, int(math.Round(float64(b.Dx())*s)))), max(1, min(rows*20, int(math.Round(float64(b.Dy())*s)))))), nil }
	cw, pxH := fitGrid(b.Dx(), b.Dy(), cols, rows*2); ch := max(1, (pxH+1)/2); mw, mh := cw*10, ch*20; if mw > 640 { mh, mw = max(1, int(math.Round(float64(mh)*640/float64(mw)))), 640 }
	dw, dh := b.Dx(), b.Dy(); if dw > mw || dh > mh { s := min(float64(mw)/float64(dw), float64(mh)/float64(dh)); dw, dh = max(1, int(math.Round(float64(dw)*s))), max(1, int(math.Round(float64(dh)*s))) }
	var buf bytes.Buffer; if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, scaleRect(src, b, dw, dh)); err != nil { return "", err }; return encodeGraphicsEscape(proto, buf.Bytes(), cw, ch, false), nil
}
func encodeGraphicsEscape(proto string, pngBytes []byte, cw, ch int, hiRes bool) string {
	encLen := base64.StdEncoding.EncodedLen(len(pngBytes))
	if proto == "iterm2" { sfx := ""; if hiRes { sfx = ";doNotMoveCursor=1" }; hdr := fmt.Sprintf("\x1b]1337;File=inline=1;size=%d;width=%d;height=%d;preserveAspectRatio=1%s:", len(pngBytes), cw, ch, sfx); out := make([]byte, len(hdr)+encLen+1); copy(out, hdr); parFor(max(1, (len(pngBytes)+3071)/3072), len(pngBytes) >= 64<<10, func(a, b int) { if s, e := a*3072, min(len(pngBytes), b*3072); s < e { base64.StdEncoding.Encode(out[len(hdr)+a*4096:], pngBytes[s:e]) } }); out[len(out)-1] = '\x07'; return unsafe.String(unsafe.SliceData(out), len(out)) }
	const rawChunk = (kittyMaxChunkBytes / 4) * 3; idS, cS, mS := "", "", ""; if hiRes { idS, cS = "i=1,", ",C=1" }; if encLen > kittyMaxChunkBytes { mS = ",m=1" }
	firstHdr, nChunks := fmt.Sprintf("\x1b_Ga=T,f=100,%sc=%d,r=%d%s,q=2%s;", idS, cw, ch, cS, mS), max(1, (len(pngBytes)+rawChunk-1)/rawChunk); out := make([]byte, len(firstHdr)+encLen+nChunks*2+(nChunks-1)*7); copy(out, firstHdr)
	parFor(nChunks, len(pngBytes) >= 64<<10, func(a, b int) { for k := a; k < b; k++ { off, end, pos := k*rawChunk, min(len(pngBytes), (k+1)*rawChunk), len(firstHdr); if k > 0 { pos += kittyMaxChunkBytes + 2 + (k-1)*(kittyMaxChunkBytes+9); if end < len(pngBytes) { pos += copy(out[pos:], "\x1b_Gm=1;") } else { pos += copy(out[pos:], "\x1b_Gm=0;") } }; cl := base64.StdEncoding.EncodedLen(end - off); base64.StdEncoding.Encode(out[pos:pos+cl], pngBytes[off:end]); copy(out[pos+cl:], "\x1b\\") } })
	return unsafe.String(unsafe.SliceData(out), len(out))
}
// renderHalfBlockRows renders rect as 24-bit 2×2 quadrant-block rows (U+2580..U+259F): it samples (2·cols)×(2·rows) subpixels and,
// per cell, picks the FG/BG partition of (TL,TR,BL,BR) minimising RGB squared error (▀ wins ties, so uniform or vertically
// split cells keep the classic half block), doubling horizontal detail at exactly one column per cell. fill upscales to the
// maxC×maxR box (viewer/zoom); otherwise images are never enlarged (thumbnails).
func renderHalfBlockRows(src image.Image, rect image.Rectangle, maxC, maxR int, fill bool) ([]string, int) {
	pxW, pxH := fitGrid(rect.Dx(), rect.Dy(), maxC, maxR*2); if fill { pxW, pxH = fillGrid(rect.Dx(), rect.Dy(), maxC, maxR*2) }
	if pxH%2 != 0 { if pxH+1 <= maxR*2 { pxH++ } else { pxH = max(2, pxH-1) } }; sc := scaleRect(src, rect, pxW*2, pxH); rows, buf := make([]string, pxH/2), make([]byte, 0, pxW*40+8)
	appU8 := func(v uint8) { if v >= 100 { buf = append(buf, '0'+v/100, '0'+(v/10)%10, '0'+v%10) } else if v >= 10 { buf = append(buf, '0'+v/10, '0'+v%10) } else { buf = append(buf, '0'+v) } }
	appRGB := func(p string, c uint32) { buf = append(buf, p...); appU8(uint8(c >> 16)); buf = append(buf, ';'); appU8(uint8(c >> 8)); buf = append(buf, ';'); appU8(uint8(c)) }
	var q [4][3]int32
	for r := 0; r < pxH/2; r++ {
		buf = buf[:0]; pt, pb := uint32(1<<31), uint32(1<<31)
		for x := 0; x < pxW; x++ {
			for k := 0; k < 4; k++ { cr, cg, cb := checkerRGB(sc, x*2+(k&1), r*2+(k>>1)); q[k] = [3]int32{int32(cr), int32(cg), int32(cb)} }
			glyph, ct, cb := quadrantCell(&q)
			if ct != pt || cb != pb { buf = append(buf, '\x1b', '['); if ct != pt { appRGB("38;2;", ct); if cb != pb { buf = append(buf, ';') } }; if cb != pb { appRGB("48;2;", cb) }; buf = append(buf, 'm'); pt, pb = ct, cb }; buf = append(buf, glyph...)
		}
		rows[r] = string(append(buf, "\x1b[0m"...))
	}; return rows, pxW
}

// quadrantCell picks the best 2-colour partition of a 2×2 cell (q = TL,TR,BL,BR) and returns its glyph plus packed FG/BG RGB.
func quadrantCell(q *[4][3]int32) (string, uint32, uint32) {
	bestM, bestE, bf, bb := uint8(3), int64(-1), [3]int32{}, [3]int32{}
	for _, m := range quadMasks {
		var sf, sb [3]int32; nf := int32(0)
		for k := 0; k < 4; k++ { if m&(1<<k) != 0 { nf++; sf[0] += q[k][0]; sf[1] += q[k][1]; sf[2] += q[k][2] } else { sb[0] += q[k][0]; sb[1] += q[k][1]; sb[2] += q[k][2] } }
		nb := 4 - nf; var f, b [3]int32; for c := 0; c < 3; c++ { f[c], b[c] = (sf[c]+nf/2)/nf, (sb[c]+nb/2)/nb }
		e := int64(0); for k := 0; k < 4; k++ { ref := &b; if m&(1<<k) != 0 { ref = &f }; for c := 0; c < 3; c++ { d := int64(q[k][c] - ref[c]); e += d * d } }
		if bestE < 0 || e < bestE { bestM, bestE, bf, bb = m, e, f, b; if e == 0 { break } }
	}
	return quadGlyphs[bestM], uint32(bf[0])<<16 | uint32(bf[1])<<8 | uint32(bf[2]), uint32(bb[0])<<16 | uint32(bb[1])<<8 | uint32(bb[2])
}
func checkerRGB(img *image.RGBA, x, y int) (uint8, uint8, uint8) { p := img.Pix[min(y, img.Rect.Dy()-1)*img.Stride+x*4:]; if p[3] == 255 { return p[0], p[1], p[2] }; bgR, bgG, bgB, inv := uint32(0x1E), uint32(0x1E), uint32(0x2E), 255-uint32(p[3]); if ((x>>1)+(y>>1))&1 == 1 { bgR, bgG, bgB = 0x2A, 0x2A, 0x3C }; return uint8(min(255, uint32(p[0])+(bgR*inv+127)/255)), uint8(min(255, uint32(p[1])+(bgG*inv+127)/255)), uint8(min(255, uint32(p[2])+(bgB*inv+127)/255)) }
func fitGrid(sw, sh, mw, mh int) (int, int) { s := min(1.0, min(float64(max(1, mw))/float64(sw), float64(max(2, mh))/float64(sh))); return max(1, int(math.Round(float64(sw)*s))), max(2, int(math.Round(float64(sh)*s))) }

// fillGrid scales (sw,sh) to fill the (mw,mh) box preserving aspect, upscaling small or zoomed-in crops (no s<=1 clamp).
func fillGrid(sw, sh, mw, mh int) (int, int) { mw, mh = max(1, mw), max(2, mh); s := min(float64(mw)/float64(max(1, sw)), float64(mh)/float64(max(1, sh))); return min(mw, max(1, int(math.Round(float64(sw)*s)))), min(mh, max(2, int(math.Round(float64(sh)*s)))) }

// encodeSixelEscape renders img as a DECSIXEL DCS payload: an adaptive <=256-colour palette (exact colours for flat UI art,
// population-weighted median cut otherwise; no dithering so text and flat backgrounds stay crisp), 6-row bands per colour with
// RLE ("!<n><ch>"), "$" carriage returns, "-" band feeds and an ST terminator. Transparent pixels are left unpainted (P2=1).
func encodeSixelEscape(img *image.RGBA) string {
	w, h := img.Rect.Dx(), img.Rect.Dy(); if w <= 0 || h <= 0 { return "" }; idx := make([]int16, w*h); pal := quantizeSixel(img, idx)
	out := make([]byte, 0, w*h/3+len(pal)*20+64); out = append(out, "\x1bP0;1;8q\"1;1;"...); out = strconv.AppendInt(out, int64(w), 10); out = append(out, ';'); out = strconv.AppendInt(out, int64(h), 10)
	pct := func(v uint8) int64 { return (int64(v)*100 + 127) / 255 }
	for i, c := range pal { out = append(out, '#'); out = strconv.AppendInt(out, int64(i), 10); out = append(out, ";2;"...); out = strconv.AppendInt(out, pct(c[0]), 10); out = append(out, ';'); out = strconv.AppendInt(out, pct(c[1]), 10); out = append(out, ';'); out = strconv.AppendInt(out, pct(c[2]), 10) }
	run := func(ch byte, n int) { if n >= 4 { out = append(out, '!'); out = strconv.AppendInt(out, int64(n), 10); out = append(out, ch) } else { for ; n > 0; n-- { out = append(out, ch) } } }
	slotOf, used, bits, xmin, xmax := make([]int, len(pal)), make([]int, 0, len(pal)), make([]byte, 0, 8*w), make([]int, len(pal)), make([]int, len(pal)); for i := range slotOf { slotOf[i] = -1 }
	for y0 := 0; y0 < h; y0 += 6 {
		used = used[:0]
		for k := 0; k < 6 && y0+k < h; k++ {
			for x, ci := range idx[(y0+k)*w : (y0+k+1)*w] {
				if ci < 0 { continue }; s := slotOf[ci]
				if s < 0 { s = len(used); slotOf[ci] = s; used = append(used, int(ci)); need := (s + 1) * w; if cap(bits) < need { nb := make([]byte, need, need*2); copy(nb, bits); bits = nb }; bits = bits[:need]; clear(bits[s*w : need]); xmin[s], xmax[s] = x, x }
				bits[s*w+x] |= 1 << k; xmin[s], xmax[s] = min(xmin[s], x), max(xmax[s], x)
			}
		}
		for s, ci := range used {
			out = append(out, '#'); out = strconv.AppendInt(out, int64(ci), 10); row := bits[s*w : (s+1)*w]; if xmin[s] > 0 { run('?', xmin[s]) }
			for x := xmin[s]; x <= xmax[s]; { ch, n := row[x], 1; for x+n <= xmax[s] && row[x+n] == ch { n++ }; run(63+ch, n); x += n }
			out = append(out, '$'); slotOf[ci] = -1
		}
		if y0+6 < h { out = append(out, '-') }
	}
	out = append(out, "\x1b\\"...); return unsafe.String(unsafe.SliceData(out), len(out))
}

// quantizeSixel fills idx with palette indices (-1 = transparent) and returns the palette. Pixels are composited over the
// viewer background, binned to RGB555; <=256 bins keep exact per-bin mean colours, otherwise bins are median-cut (split the box
// with the largest population×extent on its widest channel at the population median) down to 256 representative colours.
func quantizeSixel(img *image.RGBA, idx []int16) [][3]uint8 {
	w, h := img.Rect.Dx(), img.Rect.Dy(); key, cnt, sum := make([]uint16, w*h), make([]uint32, 32768), make([][3]uint64, 32768)
	for y := 0; y < h; y++ {
		for x, p := 0, img.Pix[y*img.Stride:]; x < w; x++ {
			i, a := y*w+x, uint32(p[x*4+3]); if a < 16 { idx[i] = -1; continue }; inv := 255 - a
			r, g, b := min(255, uint32(p[x*4])+(0x1E*inv+127)/255), min(255, uint32(p[x*4+1])+(0x1E*inv+127)/255), min(255, uint32(p[x*4+2])+(0x2E*inv+127)/255)
			k := uint16(r>>3<<10 | g>>3<<5 | b>>3); key[i] = k; cnt[k]++; sum[k][0] += uint64(r); sum[k][1] += uint64(g); sum[k][2] += uint64(b)
		}
	}
	bins := make([]uint16, 0, 1024); for k, c := range cnt { if c > 0 { bins = append(bins, uint16(k)) } }; if len(bins) == 0 { return [][3]uint8{{0, 0, 0}} }
	mean := func(k uint16, c int) uint8 { return uint8((sum[k][c] + uint64(cnt[k])/2) / uint64(cnt[k])) }; lut := make([]int16, 32768); var pal [][3]uint8
	if len(bins) <= 256 {
		for i, k := range bins { lut[k] = int16(i); pal = append(pal, [3]uint8{mean(k, 0), mean(k, 1), mean(k, 2)}) }
	} else {
		mk := func(lo, hi int) sixBox { var mn, mx [3]int; mn = [3]int{255, 255, 255}; var pop uint64; for _, k := range bins[lo:hi] { pop += uint64(cnt[k]); for c := 0; c < 3; c++ { v := int(mean(k, c)); mn[c], mx[c] = min(mn[c], v), max(mx[c], v) } }; return sixBox{lo, hi, pop, max(mx[0]-mn[0], mx[1]-mn[1], mx[2]-mn[2])} }
		boxes := []sixBox{mk(0, len(bins))}
		for len(boxes) < 256 {
			bi, bs := -1, uint64(0); for i, bx := range boxes { if sc := bx.pop * uint64(bx.ext); bx.hi-bx.lo > 1 && bx.ext > 0 && sc > bs { bi, bs = i, sc } }; if bi < 0 { break }
			bx := boxes[bi]; var mn, mx [3]int; mn = [3]int{255, 255, 255}; for _, k := range bins[bx.lo:bx.hi] { for c := 0; c < 3; c++ { v := int(mean(k, c)); mn[c], mx[c] = min(mn[c], v), max(mx[c], v) } }
			ch := 0; if mx[1]-mn[1] > mx[ch]-mn[ch] { ch = 1 }; if mx[2]-mn[2] > mx[ch]-mn[ch] { ch = 2 }
			seg := bins[bx.lo:bx.hi]; slices.SortFunc(seg, func(a, b uint16) int { return int(mean(a, ch)) - int(mean(b, ch)) })
			m, acc := bx.lo+1, uint64(0); for i, k := range seg { acc += uint64(cnt[k]); if acc*2 >= bx.pop { m = bx.lo + i + 1; break } }; m = min(bx.hi-1, max(bx.lo+1, m))
			boxes[bi] = mk(bx.lo, m); boxes = append(boxes, mk(m, bx.hi))
		}
		for i, bx := range boxes { var s [3]uint64; var n uint64; for _, k := range bins[bx.lo:bx.hi] { lut[k] = int16(i); n += uint64(cnt[k]); s[0] += sum[k][0]; s[1] += sum[k][1]; s[2] += sum[k][2] }; pal = append(pal, [3]uint8{uint8((s[0] + n/2) / n), uint8((s[1] + n/2) / n), uint8((s[2] + n/2) / n)}) }
	}
	for i, k := range key { if idx[i] >= 0 { idx[i] = lut[k] } }; return pal
}
func clampPos(v, def float64) float64 { if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) { return def }; return v }
func clampRange(v, lo, hi, def float64) float64 { if math.IsNaN(v) || math.IsInf(v, 0) { return def }; return min(hi, max(lo, v)) }
func extForMime(m string) string { if e, ok := mimeExt[strings.ToLower(strings.TrimSpace(m))]; ok { return e }; return ".bin" }
func shortHash(s string) string { return s[:min(8, len(s))] }
func isRasterExt(n string) bool { e := strings.ToLower(filepath.Ext(n)); return e == ".png" || e == ".jpg" || e == ".jpeg" || e == ".webp" || e == ".gif" }

// --- Clipboard (Mock + macOS JXA + Linux wl-paste/xclip/xsel + Windows/WSL2 PowerShell) ---
func mockEnv() string { return strings.TrimSpace(os.Getenv("AGY_HUD_MOCK_CLIPBOARD")) }
func isWSL() bool { return runtime.GOOS == "linux" && (os.Getenv("WSL_DISTRO_NAME") != "" || os.Getenv("WSL_INTEROP") != "") }
func defaultWinPSBin() string {
	if runtime.GOOS == "windows" { if p, e := exec.LookPath("powershell.exe"); e == nil { return p }; if p, e := exec.LookPath("pwsh"); e == nil { return p }; return "" }
	if isWSL() { if p, e := exec.LookPath("powershell.exe"); e == nil { return p }; const def = "/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe"; if fi, e := os.Stat(def); e == nil && !fi.IsDir() { return def } }; return ""
}
func defaultWinPSRun(to time.Duration, stdin []byte, env []string, script string) ([]byte, error) { ps := winPSBinFn(); if ps == "" { return nil, errors.New("media: powershell.exe not found") }; return runCmd(to, stdin, env, ps, "-NoProfile", "-NonInteractive", "-STA", "-Command", script) }
func resolveHostPath(raw string) string { s := strings.TrimSpace(raw); if runtime.GOOS == "linux" && len(s) >= 3 && s[1] == ':' && (s[2] == '\\' || s[2] == '/') { return "/mnt/" + strings.ToLower(s[:1]) + "/" + strings.ReplaceAll(s[3:], "\\", "/") }; return s }
func resolveLocalFileURLPath(raw string) (string, bool) { u, e := url.Parse(strings.TrimSpace(raw)); if e != nil || u.Scheme != "file" || u.Path == "" || (u.Host != "" && !strings.EqualFold(u.Host, "localhost")) { return "", false }; p := u.Path; if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == ':' { p = filepath.FromSlash(p[1:]) }; return p, true }
func resolveFileURLImagePath(raw string) (string, *ImageHeader, bool) { p, ok := resolveLocalFileURLPath(raw); if !ok { return "", nil, false }; if fi, e := os.Stat(p); e != nil || !fi.Mode().IsRegular() { return "", nil, false }; h, e := InspectImageFile(p); if e != nil { return "", nil, false }; return p, h, true }
func shouldSuppressFinderIconFallback(rawURL, kind string) bool { if kind == "png" || kind == "jpeg" { return false }; p, ok := resolveLocalFileURLPath(rawURL); if !ok { return false }; _, e := os.Stat(p); return e == nil }
func fillClipFilePath(c *core.ClipboardMedia, p, uri, id string) bool { if p == "" { return false }; fi, e := os.Stat(p); if e != nil || !fi.Mode().IsRegular() { return false }; h, e := InspectImageFile(p); if e != nil { return false }; sum, _, _ := SHA256File(p); if id == "" { id = "clip-" + shortHash(sum) }; if uri == "" { uri = "file://" + filepath.ToSlash(p) }; c.HasImage, c.ID, c.Name, c.Path, c.URI, c.Mime, c.Width, c.Height, c.Bytes, c.EstTokens, c.SHA256, c.Source = true, id, filepath.Base(p), p, uri, h.Mime, h.Width, h.Height, fi.Size(), h.EstTokens, sum, "file-url"; return true }
func fillClipFileURL(c *core.ClipboardMedia, rawURL, id string) bool { p, ok := resolveLocalFileURLPath(rawURL); if !ok { return false }; return fillClipFilePath(c, p, strings.TrimSpace(rawURL), id) }
func loadMockClip(env string) (*MockClipboardState, error) { if env == "empty" || env == "none" { return &MockClipboardState{ChangeCount: 1}, nil }; if strings.EqualFold(filepath.Ext(env), ".json") { var st MockClipboardState; if e := core.ReadJSONSafe(env, &st); e != nil { if errors.Is(e, os.ErrNotExist) { return &MockClipboardState{ChangeCount: 1}, nil }; return nil, e }; if st.ChangeCount == 0 { st.ChangeCount = 1 }; return &st, nil }; txt, _ := os.ReadFile(env + ".txt"); if _, e := os.Stat(env + ".cleared"); e == nil { return &MockClipboardState{ChangeCount: 2, Text: string(txt)}, nil }; fi, e := os.Stat(env); if e != nil { return &MockClipboardState{ChangeCount: 1}, nil }; return &MockClipboardState{ChangeCount: fi.ModTime().UnixNano() ^ fi.Size(), Text: string(txt), ImagePath: env}, nil }
func saveMockClip(env string, st *MockClipboardState) error { if env == "empty" || env == "none" { return nil }; if strings.EqualFold(filepath.Ext(env), ".json") { return core.WriteJSONAtomic(env, st) }; if st.Text != "" { _ = core.WriteBytesAtomic(env+".txt", []byte(st.Text), 0o600) } else { _ = os.Remove(env + ".txt") }; if st.FileURL == "" && st.ImagePath == "" && st.ImageBase64 == "" { return core.WriteBytesAtomic(env+".cleared", []byte("1"), 0o600) }; _ = os.Remove(env + ".cleared"); if st.ImageBase64 != "" { raw, e := base64.StdEncoding.DecodeString(st.ImageBase64); if e != nil { return e }; return core.WriteBytesAtomic(env, raw, 0o600) }; return nil }
func readMockImage(st *MockClipboardState) ([]byte, string, string, error) { if st == nil { return nil, "", "", ErrNoClipboardImage }; if p, h, ok := resolveFileURLImagePath(st.FileURL); ok { if b, e := os.ReadFile(p); e == nil && len(b) > 0 { return b, filepath.Base(p), h.Mime, nil } }; var raw []byte; var err error; if st.ImageBase64 != "" { raw, err = base64.StdEncoding.DecodeString(st.ImageBase64) } else if st.ImagePath != "" { if raw, err = os.ReadFile(st.ImagePath); err != nil { return nil, "", "", ErrNoClipboardImage } } else { return nil, "", "", ErrNoClipboardImage }; if err != nil { return nil, "", "", err }; mime := st.Mime; if h, e := InspectImageBytes(raw); e == nil { mime = h.Mime } else if mime == "" && st.ImagePath != "" { mime = DetectMediaMime(st.ImagePath, raw) }; return raw, "", mime, nil }
func runCmd(to time.Duration, stdin []byte, env []string, name string, args ...string) ([]byte, error) { ctx, cancel := context.WithTimeout(context.Background(), to); defer cancel(); c := exec.CommandContext(ctx, name, args...); core.ConfigureBackgroundCmd(c); if len(stdin) > 0 { c.Stdin = bytes.NewReader(stdin) }; if len(env) > 0 { c.Env = append(os.Environ(), env...) }; return c.Output() }
func runJXA(to time.Duration, env []string, script string) ([]byte, error) { return runCmd(to, nil, env, "osascript", "-l", "JavaScript", "-e", script) }
func runFirstCmd(to time.Duration, stdin []byte, cmds ...[]string) ([]byte, bool, error) { for _, c := range cmds { if _, e := exec.LookPath(c[0]); e == nil { b, err := runCmd(to, stdin, nil, c[0], c[1:]...); return b, true, err } }; return nil, false, errors.New("media: no clipboard utility found (wl-copy/xclip/xsel)") }
func parsePSClip(to time.Duration) (*psClipPayload, error) { out, err := winPSRunFn(to, nil, nil, psClipRead); if err != nil { return nil, err }; var p psClipPayload; return &p, json.Unmarshal(bytes.TrimSpace(out), &p) }
func probePSClipboard() (*core.ClipboardMedia, error) {
	p, err := parsePSClip(1500 * time.Millisecond); if err != nil { return nil, err }; clip := &core.ClipboardMedia{HasText: p.HasText, CreatedAt: time.Now().UTC()}
	if p.FilePath != "" && fillClipFilePath(clip, resolveHostPath(p.FilePath), "", "") { return clip, nil }
	if p.HasImage && p.B64 != "" { if b, e := base64.StdEncoding.DecodeString(p.B64); e == nil && len(b) > 0 { clip.HasImage, clip.Mime, clip.Bytes, clip.SHA256, clip.Name, clip.Source = true, "image/png", int64(len(b)), SHA256Hex(b), "clipboard.png", "clipboard"; clip.ID = "clip-" + shortHash(clip.SHA256); if h, he := InspectImageBytes(b); he == nil { clip.Width, clip.Height, clip.Mime, clip.EstTokens = h.Width, h.Height, h.Mime, h.EstTokens } else if p.Width > 0 && p.Height > 0 { clip.Width, clip.Height, clip.EstTokens = p.Width, p.Height, EstImageTokens(p.Width, p.Height) } } }
	return clip, nil
}
func readPSClipboardImage() ([]byte, string, string, error) {
	p, err := parsePSClip(2 * time.Second); if err != nil { return nil, "", "", err }
	if fp := resolveHostPath(p.FilePath); fp != "" { if h, e := InspectImageFile(fp); e == nil { if b, re := os.ReadFile(fp); re == nil && len(b) > 0 { return b, filepath.Base(fp), h.Mime, nil } } }
	if p.HasImage && p.B64 != "" { b, e := base64.StdEncoding.DecodeString(p.B64); return b, "", "image/png", e }; return nil, "", "", ErrNoClipboardImage
}
func writePSClipboardImage(imgBytes []byte, plain string) error { var env []string; if plain != "" { env = []string{"AGY_CLIP_TEXT=" + plain} }; _, err := winPSRunFn(2*time.Second, []byte(base64.StdEncoding.EncodeToString(imgBytes)), env, psClipWrite); return err }
func clearPSClipboardImage() (bool, error) { out, err := winPSRunFn(1500*time.Millisecond, nil, nil, psClipClear); if err != nil { return false, err }; var r struct{ HasText bool `json:"has_text"` }; _ = json.Unmarshal(bytes.TrimSpace(out), &r); return r.HasText, nil }
func ProbeClipboard(force bool) (*core.ClipboardMedia, error) {
	cp := core.ClipboardCachePath(); var cached core.ClipboardMedia; hasC := core.ReadJSONSafe(cp, &cached) == nil
	if me := mockEnv(); me != "" {
		st, err := loadMockClip(me); if err != nil { return nil, err }; if !force && hasC && cached.ChangeCount == st.ChangeCount && st.ChangeCount != 0 { return &cached, nil }; c := &core.ClipboardMedia{HasText: st.Text != "", ChangeCount: st.ChangeCount, CreatedAt: time.Now().UTC()}
		if !fillClipFileURL(c, st.FileURL, "") { if raw, _, mime, re := readMockImage(st); re == nil && len(raw) > 0 { c.HasImage, c.Bytes, c.SHA256, c.Source, c.Name = true, int64(len(raw)), SHA256Hex(raw), "clipboard", "clipboard.png"; c.ID = "clip-" + shortHash(c.SHA256); if st.ImagePath != "" { c.Path, c.URI, c.Name = st.ImagePath, "file://"+st.ImagePath, filepath.Base(st.ImagePath) }; if h, e := InspectImageBytes(raw); e == nil { c.Mime, c.Width, c.Height, c.EstTokens = h.Mime, h.Width, h.Height, h.EstTokens } else if mime != "" { c.Mime = mime } else { c.Mime = DetectMediaMime(c.Name, raw) } } }
		_ = core.WriteJSONCompactAtomic(cp, c); return c, nil
	}
	if !force && hasC && !cached.CreatedAt.IsZero() && time.Since(cached.CreatedAt) < 400*time.Millisecond { return &cached, nil }; var clip *core.ClipboardMedia; var err error
	switch runtime.GOOS {
	case "darwin":
		prev := int64(-1); if !force && hasC && cached.ChangeCount > 0 { prev = cached.ChangeCount }
		if out, oerr := runJXA(150*time.Millisecond, []string{"AGY_PREV_CC=" + strconv.FormatInt(prev, 10)}, jxaProbe); oerr != nil { err = oerr } else {
			var p struct { Unchanged bool `json:"unchanged"`; ChangeCount int64 `json:"change_count"`; HasText bool `json:"has_text"`; HasImage bool `json:"has_image"`; Kind string `json:"kind"`; Source string `json:"source"`; FileURL string `json:"file_url"`; Mime string `json:"mime"`; Bytes int64 `json:"bytes"`; HeadB64 string `json:"head_b64"`; Width int `json:"width"`; Height int `json:"height"` }
			if err = json.Unmarshal(bytes.TrimSpace(out), &p); err == nil { if p.Unchanged && hasC { cached.CreatedAt = time.Now().UTC(); return &cached, nil }; clip = &core.ClipboardMedia{HasText: p.HasText, ChangeCount: p.ChangeCount, CreatedAt: time.Now().UTC()}; if !fillClipFileURL(clip, p.FileURL, fmt.Sprintf("clip-%d", p.ChangeCount)) && p.HasImage && !shouldSuppressFinderIconFallback(p.FileURL, p.Kind) { clip.HasImage, clip.ID, clip.Mime, clip.Bytes, clip.Source, clip.Name = true, fmt.Sprintf("clip-%d", p.ChangeCount), p.Mime, p.Bytes, p.Source, "clipboard"+extForMime(p.Mime); if p.HeadB64 != "" { if hb, e := base64.StdEncoding.DecodeString(p.HeadB64); e == nil { if h, e2 := InspectImageBytes(hb); e2 == nil { clip.Width, clip.Height, clip.Mime, clip.EstTokens = h.Width, h.Height, h.Mime, h.EstTokens } } } else if p.Width > 0 && p.Height > 0 { clip.Width, clip.Height, clip.EstTokens = p.Width, p.Height, EstImageTokens(p.Width, p.Height) } } }
		}
	case "windows":
		if !force && hasC && !cached.CreatedAt.IsZero() && time.Since(cached.CreatedAt) < 2*time.Second { return &cached, nil }; clip, err = probePSClipboard()
	case "linux":
		if !force && hasC && !cached.CreatedAt.IsZero() && time.Since(cached.CreatedAt) < 2*time.Second { return &cached, nil }; clip = &core.ClipboardMedia{CreatedAt: time.Now().UTC()}; out, wl, hasNative := []byte(nil), false, false
		if b, ok, e := runFirstCmd(150*time.Millisecond, nil, []string{"wl-paste", "--list-types"}); ok { hasNative = true; if e == nil { out, wl = b, true } } else if b, ok, e := runFirstCmd(150*time.Millisecond, nil, []string{"xclip", "-selection", "clipboard", "-t", "TARGETS", "-o"}); ok { hasNative = true; if e == nil { out = b } }
		if hasNative {
			ts := string(out); clip.HasText = strings.Contains(ts, "text/plain") || strings.Contains(ts, "UTF8_STRING")
			for _, m := range imgMimes { if !strings.Contains(ts, m) { continue }; var b []byte; if wl { b, _ = runCmd(150*time.Millisecond, nil, nil, "wl-paste", "--type", m) } else { b, _ = runCmd(150*time.Millisecond, nil, nil, "xclip", "-selection", "clipboard", "-t", m, "-o") }; if len(b) > 0 { clip.HasImage, clip.Mime, clip.Bytes, clip.SHA256, clip.Name, clip.Source = true, m, int64(len(b)), SHA256Hex(b), "clipboard"+extForMime(m), "clipboard"; clip.ID = "clip-" + shortHash(clip.SHA256); if h, e := InspectImageBytes(b); e == nil { clip.Width, clip.Height, clip.EstTokens = h.Width, h.Height, h.EstTokens } }; break }
		} else if winPSBinFn() != "" { clip, err = probePSClipboard() } else if b, ok, e := runFirstCmd(150*time.Millisecond, nil, []string{"xsel", "-ob"}); ok && e == nil { clip.HasText = len(b) > 0 }
	default: clip = &core.ClipboardMedia{CreatedAt: time.Now().UTC()}
	}
	if err != nil { if hasC { return &cached, nil }; return &core.ClipboardMedia{CreatedAt: time.Now().UTC()}, err }; _ = core.WriteJSONCompactAtomic(cp, clip); return clip, nil
}
func ClearClipboardImage() error {
	if me := mockEnv(); me != "" { st, err := loadMockClip(me); if err != nil { return err }; st.ChangeCount++; st.FileURL, st.ImagePath, st.ImageBase64, st.Mime = "", "", "", ""; if err := saveMockClip(me, st); err != nil { return err }; return core.WriteJSONCompactAtomic(core.ClipboardCachePath(), &core.ClipboardMedia{HasText: st.Text != "", ChangeCount: st.ChangeCount, CreatedAt: time.Now().UTC()}) }
	var hasText bool; var err error
	switch runtime.GOOS {
	case "darwin": var out []byte; if out, err = runJXA(600*time.Millisecond, nil, jxaClear); err != nil { return err }; var r struct{ HasText bool `json:"has_text"` }; _ = json.Unmarshal(bytes.TrimSpace(out), &r); hasText = r.HasText
	case "windows": if hasText, err = clearPSClipboardImage(); err != nil { return err }
	case "linux": plain, _ := ReadClipboardText(); if _, ok, _ := runFirstCmd(600*time.Millisecond, nil, []string{"wl-copy", "--clear"}); ok { if plain != "" { _ = WriteClipboardText(plain); hasText = true } } else if _, ok, e := runFirstCmd(600*time.Millisecond, []byte(plain), []string{"xclip", "-selection", "clipboard", "-i"}); ok { if e != nil { return e }; hasText = plain != "" } else if _, ok, e := runFirstCmd(600*time.Millisecond, nil, []string{"xsel", "-cb"}); ok { if e != nil { return e }; if plain != "" { _ = WriteClipboardText(plain); hasText = true } } else if winPSBinFn() != "" { if hasText, err = clearPSClipboardImage(); err != nil { return err } }
	default: return nil
	}; _ = core.WriteJSONCompactAtomic(core.ClipboardCachePath(), &core.ClipboardMedia{HasText: hasText, CreatedAt: time.Now().UTC()}); return nil
}
func OptimizeClipboardImage(maxEdge int) (*core.ClipboardMedia, error) {
	if maxEdge <= 0 { maxEdge = DefaultMaxImageEdge }
	if me := mockEnv(); me != "" {
		st, err := loadMockClip(me); if err != nil { return nil, err }; raw, _, om, err := readMockImage(st); if err != nil { return nil, err }; tf := "png"; if om == "image/jpeg" { tf = "jpeg" }; opt, res, err := OptimizeImageBytes(raw, maxEdge, tf); if err != nil { return nil, err }; st.ChangeCount++; st.Mime = res.Mime
		if st.ImagePath != "" && !strings.EqualFold(filepath.Ext(me), ".json") { if err := core.WriteBytesAtomic(st.ImagePath, opt, 0o600); err != nil { return nil, err } } else { st.FileURL, st.ImagePath, st.ImageBase64 = "", "", base64.StdEncoding.EncodeToString(opt) }; if err := saveMockClip(me, st); err != nil { return nil, err }; return ProbeClipboard(true)
	}
	raw, om, err := ReadClipboardImageBytes(); if err != nil { return nil, err }; plain, _ := ReadClipboardText(); tf := "png"; if om == "image/jpeg" { tf = "jpeg" }; opt, res, err := OptimizeImageBytes(raw, maxEdge, tf); if err != nil { return nil, err }
	switch runtime.GOOS {
	case "darwin": f, err := os.CreateTemp("", "agy-hud-clip-*"+extForMime(res.Mime)); if err != nil { return nil, err }; defer os.Remove(f.Name()); _, we := f.Write(opt); ce := f.Close(); if we != nil || ce != nil { return nil, errors.Join(we, ce) }; pt := "public.png"; if res.Mime == "image/jpeg" { pt = "public.jpeg" }; if _, err = runJXA(600*time.Millisecond, []string{"AGY_CLIP_IMG_PATH=" + f.Name(), "AGY_CLIP_TYPE=" + pt, "AGY_CLIP_TEXT=" + plain}, jxaWrite); err != nil { return nil, err }
	case "windows": if err = writePSClipboardImage(opt, plain); err != nil { return nil, err }
	case "linux": if _, ok, err := runFirstCmd(600*time.Millisecond, opt, []string{"wl-copy", "--type", res.Mime}, []string{"xclip", "-selection", "clipboard", "-t", res.Mime, "-i"}); ok { if err != nil { return nil, err } } else if winPSBinFn() != "" { if err = writePSClipboardImage(opt, plain); err != nil { return nil, err } } else { return nil, err }
	}
	clip := &core.ClipboardMedia{HasImage: true, HasText: plain != "", ID: "clip-" + shortHash(res.SHA256), Name: "clipboard" + extForMime(res.Mime), Mime: res.Mime, Width: res.Width, Height: res.Height, Bytes: res.Bytes, EstTokens: res.EstTokens, SHA256: res.SHA256, Source: "clipboard", CreatedAt: time.Now().UTC()}
	if runtime.GOOS == "darwin" { if p, e := ProbeClipboard(true); e == nil && p != nil && p.HasImage { p.SHA256, p.Width, p.Height, p.Bytes, p.EstTokens = res.SHA256, res.Width, res.Height, res.Bytes, res.EstTokens; _ = core.WriteJSONCompactAtomic(core.ClipboardCachePath(), p); return p, nil } }; _ = core.WriteJSONCompactAtomic(core.ClipboardCachePath(), clip); return clip, nil
}
func ReadClipboardImageBytes() ([]byte, string, error) { d, _, m, e := ReadClipboardImageWithMeta(); return d, m, e }
func ReadClipboardImageWithMeta() ([]byte, string, string, error) {
	if me := mockEnv(); me != "" { st, err := loadMockClip(me); if err != nil { return nil, "", "", err }; return readMockImage(st) }
	switch runtime.GOOS {
	case "darwin":
		out, err := runJXA(2*time.Second, nil, jxaRead); if err != nil { return nil, "", "", err }; var p struct { OK bool `json:"ok"`; Kind string `json:"kind"`; FileURL string `json:"file_url"`; Mime string `json:"mime"`; B64 string `json:"b64"` }; if err := json.Unmarshal(bytes.TrimSpace(out), &p); err != nil { return nil, "", "", err }
		if lp, h, ok := resolveFileURLImagePath(p.FileURL); ok { if b, e := os.ReadFile(lp); e == nil && len(b) > 0 { return b, filepath.Base(lp), h.Mime, nil } }; if shouldSuppressFinderIconFallback(p.FileURL, p.Kind) { return nil, "", "", ErrNoClipboardImage }; if p.OK && p.B64 != "" { b, err := base64.StdEncoding.DecodeString(p.B64); return b, "", p.Mime, err }
	case "windows": return readPSClipboardImage()
	case "linux":
		found := false; for _, m := range imgMimes { if b, ok, e := runFirstCmd(500*time.Millisecond, nil, []string{"wl-paste", "--type", m}, []string{"xclip", "-selection", "clipboard", "-t", m, "-o"}); ok { found = true; if e == nil && len(b) > 0 { return b, "", m, nil } } else { break } }
		if !found && winPSBinFn() != "" { return readPSClipboardImage() }
	}; return nil, "", "", ErrNoClipboardImage
}
func ReadClipboardText() (string, error) {
	if me := mockEnv(); me != "" { st, err := loadMockClip(me); if err != nil { return "", err }; return st.Text, nil }
	switch runtime.GOOS {
	case "darwin": b, err := runCmd(150*time.Millisecond, nil, nil, "pbpaste"); return string(b), err
	case "windows": b, err := winPSRunFn(1500*time.Millisecond, nil, nil, psClipReadText); return string(b), err
	case "linux": if b, ok, e := runFirstCmd(150*time.Millisecond, nil, []string{"wl-paste", "--no-newline", "--type", "text/plain"}, []string{"xclip", "-selection", "clipboard", "-t", "UTF8_STRING", "-o"}, []string{"xsel", "-ob"}); ok { if e == nil { return string(b), nil }; return "", e }; if winPSBinFn() != "" { b, err := winPSRunFn(1500*time.Millisecond, nil, nil, psClipReadText); return string(b), err }
	}; return "", nil
}
func WriteClipboardText(text string) error {
	if me := mockEnv(); me != "" { st, err := loadMockClip(me); if err != nil { st = &MockClipboardState{ChangeCount: 1} }; st.ChangeCount++; st.Text = text; return saveMockClip(me, st) }
	switch runtime.GOOS {
	case "darwin": _, err := runCmd(600*time.Millisecond, []byte(text), nil, "pbcopy"); return err
	case "windows": _, err := winPSRunFn(1500*time.Millisecond, []byte(text), nil, psClipWriteText); return err
	case "linux": if _, ok, err := runFirstCmd(600*time.Millisecond, []byte(text), []string{"wl-copy", "--type", "text/plain"}, []string{"xclip", "-selection", "clipboard", "-t", "UTF8_STRING", "-i"}, []string{"xsel", "-ib"}); ok { return err }; if winPSBinFn() != "" { _, err := winPSRunFn(1500*time.Millisecond, []byte(text), nil, psClipWriteText); return err }
	}; return nil
}

// --- Recent Screenshots (Cross-Platform Discovery + Dir-Mtime Memoized) ---
func parseXDGUserDirs(home string) (pics, desk string) {
	cfg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); if cfg == "" { cfg = filepath.Join(home, ".config") } else { cfg = core.ExpandHome(cfg) }
	raw, err := os.ReadFile(filepath.Join(cfg, "user-dirs.dirs")); if err != nil { return "", "" }
	exp := func(v string) string { v = strings.Trim(strings.TrimSpace(v), `"'`); if strings.HasPrefix(v, "$HOME/") { return filepath.Join(home, v[6:]) }; if strings.HasPrefix(v, "${HOME}/") { return filepath.Join(home, v[8:]) }; if v == "$HOME" || v == "${HOME}" { return home }; return core.ExpandHome(v) }
	for _, ln := range strings.Split(string(raw), "\n") { if s := strings.TrimSpace(strings.TrimSuffix(ln, "\r")); s != "" && s[0] != '#' { if k, v, ok := strings.Cut(s, "="); ok { switch strings.TrimSpace(k) { case "XDG_PICTURES_DIR": pics = exp(v); case "XDG_DESKTOP_DIR": desk = exp(v) } } } }
	return pics, desk
}
func screenshotDirsForOS(goos string) []shotDirSpec {
	var dirs []shotDirSpec; idx := map[string]int{}
	add := func(p string, ded bool) { p = strings.TrimSpace(p); if p == "" { return }; cp := filepath.Clean(core.ExpandHome(p)); if i, ok := idx[cp]; ok { if ded { dirs[i].ded = true }; return }; idx[cp] = len(dirs); dirs = append(dirs, shotDirSpec{cp, ded}) }
	if ov := strings.TrimSpace(os.Getenv("AGY_HUD_SCREENSHOT_DIR")); ov != "" { for _, p := range filepath.SplitList(ov) { add(p, true) }; return dirs }
	home := core.HomeDir()
	switch goos {
	case "darwin":
		cf := filepath.Join(core.CacheDir(), "screencapture-loc.json"); var c struct{ Location string `json:"location"`; CheckedAt time.Time `json:"checked_at"` }; loc := ""
		if core.ReadJSONSafe(cf, &c) == nil && time.Since(c.CheckedAt) < time.Minute { loc = c.Location } else { if b, e := runCmd(60*time.Millisecond, nil, nil, "defaults", "read", "com.apple.screencapture", "location"); e == nil { loc = strings.TrimSpace(string(b)) }; c.Location, c.CheckedAt = loc, time.Now().UTC(); _ = core.WriteJSONCompactAtomic(cf, c) }
		if loc != "" { cp := filepath.Clean(core.ExpandHome(loc)); add(cp, cp != filepath.Join(home, "Desktop")) }; add(filepath.Join(home, "Pictures", "Screenshots"), true); add(filepath.Join(home, "Desktop"), false)
	case "windows":
		add(filepath.Join(home, "Pictures", "Screenshots"), true); for _, k := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial"} { if od := strings.TrimSpace(os.Getenv(k)); od != "" { add(filepath.Join(od, "Pictures", "Screenshots"), true); add(filepath.Join(od, "Desktop"), false) } }; add(filepath.Join(home, "Desktop"), false)
	default:
		pics, desk := strings.TrimSpace(os.Getenv("XDG_PICTURES_DIR")), strings.TrimSpace(os.Getenv("XDG_DESKTOP_DIR")); if pics == "" || desk == "" { fp, fd := parseXDGUserDirs(home); if pics == "" { pics = fp }; if desk == "" { desk = fd } }
		if pics != "" { add(filepath.Join(pics, "Screenshots"), true) }; add(filepath.Join(home, "Pictures", "Screenshots"), true); if desk != "" { add(desk, false) }; add(filepath.Join(home, "Desktop"), false)
	}; return dirs
}
func LatestRecentScreenshot(within time.Duration, convID string) (*core.SessionMediaItem, error) { items, err := DetectRecentScreenshots(within, convID); if err != nil || len(items) == 0 { return nil, err }; return &items[0], nil }
func DetectRecentScreenshots(within time.Duration, convID string) ([]core.SessionMediaItem, error) {
	if within <= 0 { within = DefaultScreenshotWindow }; cutoff, stagedP, stagedH := time.Now().Add(-within), map[string]struct{}{}, map[string]struct{}{}
	if strings.TrimSpace(convID) != "" { if st, err := ListStaged(convID); err == nil { for _, it := range st { if it.Path != "" { stagedP[filepath.Clean(it.Path)] = struct{}{} }; if it.SHA256 != "" { stagedH[it.SHA256] = struct{}{} } } } }
	dirs := screenshotDirsForOS(runtime.GOOS); sigs := make([]dirSig, len(dirs)); var kb strings.Builder
	for i, d := range dirs { mt, _ := statSig(d.path); sigs[i] = dirSig{d.path, mt}; kb.WriteString(d.path); kb.WriteByte(0); if d.ded { kb.WriteByte('1') } else { kb.WriteByte('0') }; kb.WriteByte(0) }
	ck := kb.String(); var raw []core.SessionMediaItem; hit := false
	cacheMu.Lock(); if ce, ok := shotCache[ck]; ok && len(ce.dirs) == len(sigs) && !cutoff.Before(ce.cutoff) { same := true; for i := range sigs { if ce.dirs[i] != sigs[i] { same = false; break } }; if same { raw, hit = ce.items, true } }; cacheMu.Unlock()
	if !hit {
		seen := map[string]struct{}{}
		for _, d := range dirs {
			ents, err := os.ReadDir(d.path); if err != nil { continue }
			for _, ent := range ents {
				name := ent.Name(); if ent.IsDir() || strings.HasPrefix(name, ".") || !isRasterExt(name) || (!d.ded && !slices.ContainsFunc(shotPats, func(p string) bool { return strings.Contains(strings.ToLower(name), p) })) { continue }
				fp := filepath.Clean(filepath.Join(d.path, name)); if _, ok := seen[fp]; ok { continue }; seen[fp] = struct{}{}
				fi, err := ent.Info(); if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 || fi.ModTime().Before(cutoff) { continue }; h, err := InspectImageFile(fp); if err != nil { continue }
				sum := ""; if fi.Size() <= 32<<20 { sum, _, _ = SHA256File(fp) }; id := "shot-" + shortHash(sum); if sum == "" { id = "shot-" + core.SanitizeID(name) }
				raw = append(raw, core.SessionMediaItem{ID: id, Name: name, Path: fp, URI: "file://" + fp, Mime: h.Mime, Width: h.Width, Height: h.Height, Bytes: fi.Size(), EstTokens: h.EstTokens, SHA256: sum, Source: "screenshot", CreatedAt: fi.ModTime().UTC()})
			}
		}
		slices.SortFunc(raw, func(a, b core.SessionMediaItem) int { return b.CreatedAt.Compare(a.CreatedAt) })
		cacheMu.Lock(); if len(shotCache) >= 64 { clear(shotCache) }; shotCache[ck] = shotCacheEntry{sigs, cutoff, slices.Clone(raw)}; cacheMu.Unlock()
	}
	var res []core.SessionMediaItem
	for _, it := range raw { if !it.CreatedAt.Before(cutoff) { if _, ok := stagedP[it.Path]; !ok { if _, ok := stagedH[it.SHA256]; it.SHA256 == "" || !ok { res = append(res, it) } } } }
	return res, nil
}

// --- Staged Media Tray (Mtime-Memoized) ---
func ListStaged(convID string) ([]core.StagedMediaItem, error) {
	mp := core.StagedManifestPath(convID); fi, err := os.Stat(mp); if err != nil { if errors.Is(err, os.ErrNotExist) { cacheMu.Lock(); delete(stagedCache, mp); cacheMu.Unlock(); return []core.StagedMediaItem{}, nil }; return nil, err }
	mt, sz := fi.ModTime().UnixNano(), fi.Size(); cacheMu.Lock(); if e, ok := stagedCache[mp]; ok && e.mtime == mt && e.size == sz { out := slices.Clone(e.items); cacheMu.Unlock(); return out, nil }; cacheMu.Unlock()
	raw, err := os.ReadFile(mp); if err != nil { return nil, err }; tr := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})); if len(tr) == 0 { return []core.StagedMediaItem{}, nil }
	var items []core.StagedMediaItem; if tr[0] == '[' { if err := json.Unmarshal(tr, &items); err != nil { return nil, err } } else { var w struct{ Items []core.StagedMediaItem `json:"items"` }; if err := json.Unmarshal(tr, &w); err != nil { return nil, err }; items = w.Items }
	for i := range items { items[i].Index = i + 1 }; cacheMu.Lock(); if len(stagedCache) >= 128 { clear(stagedCache) }; stagedCache[mp] = stagedCacheEntry{mt, sz, slices.Clone(items)}; cacheMu.Unlock(); return items, nil
}
func saveStaged(convID string, items []core.StagedMediaItem) error { for i := range items { items[i].Index = i + 1 }; if items == nil { items = []core.StagedMediaItem{} }; mp := core.StagedManifestPath(convID); if err := core.WriteJSONAtomic(mp, items); err != nil { return err }; cacheMu.Lock(); if fi, e := os.Stat(mp); e == nil { stagedCache[mp] = stagedCacheEntry{fi.ModTime().UnixNano(), fi.Size(), slices.Clone(items)} } else { delete(stagedCache, mp) }; cacheMu.Unlock(); return nil }
func StageFile(convID, path, source string) (*core.StagedMediaItem, error) { cp := filepath.Clean(core.ExpandHome(path)); data, err := os.ReadFile(cp); if err != nil { return nil, err }; if source == "" { source = "file" }; return StageBytes(convID, filepath.Base(cp), DetectMediaMime(cp, data), data, source) }
func StageBytes(convID, name, mime string, data []byte, source string) (*core.StagedMediaItem, error) {
	if len(data) == 0 { return nil, errors.New("media: cannot stage empty payload") }; if strings.TrimSpace(source) == "" { source = "file" }; items, _ := ListStaged(convID); sum := SHA256Hex(data)
	for i := range items { if items[i].SHA256 == sum { if _, e := os.Stat(items[i].Path); e == nil { ex := items[i]; return &ex, nil } } }
	var w, h, tok int; if hdr, e := InspectImageBytes(data); e == nil { mime, w, h, tok = hdr.Mime, hdr.Width, hdr.Height, hdr.EstTokens } else if strings.TrimSpace(mime) == "" { mime = DetectMediaMime(name, data) }
	clean, dir := sanitizeAttachName(name, mime), core.StagedMediaDir(convID); if err := os.MkdirAll(dir, 0o700); err != nil { return nil, err }; sp := filepath.Join(dir, shortHash(sum)+"-"+clean); if err := core.WriteBytesAtomic(sp, data, 0o600); err != nil { return nil, err }
	items = append(items, core.StagedMediaItem{ID: "img-" + shortHash(sum), Index: len(items) + 1, Name: clean, Path: sp, URI: "file://" + sp, Mime: mime, Width: w, Height: h, Bytes: int64(len(data)), EstTokens: tok, SHA256: sum, Source: source, CreatedAt: time.Now().UTC()})
	if err := saveStaged(convID, items); err != nil { return nil, err }; return &items[len(items)-1], nil
}
func StageClipboard(convID string) (*core.StagedMediaItem, error) { d, name, mime, err := ReadClipboardImageWithMeta(); if err != nil { return nil, err }; if strings.TrimSpace(name) == "" { name = "clipboard" + extForMime(mime) }; return StageBytes(convID, name, mime, d, "clipboard") }
func StageClipboardMatchingBasename(convID, pastedText string) (*core.StagedMediaItem, error) { t := strings.TrimSpace(pastedText); if t == "" || strings.ContainsAny(t, "/\\\n\r") { return nil, ErrNoClipboardImage }; c, err := ProbeClipboard(true); if err != nil || c == nil || !c.HasImage || c.Source != "file-url" || strings.TrimSpace(c.Path) == "" || !strings.EqualFold(filepath.Base(c.Path), t) { return nil, ErrNoClipboardImage }; return StageFile(convID, c.Path, "pasted") }
func RemoveStaged(convID, idOrIndex string) error { items, err := ListStaged(convID); if err != nil { return err }; idx := findStagedIdx(items, idOrIndex); if idx < 0 { return fmt.Errorf("%w: %q", ErrStagedItemNotFound, idOrIndex) }; safeRemove(items[idx].Path, core.StagedMediaDir(convID)); return saveStaged(convID, slices.Delete(items, idx, idx+1)) }
func ClearStaged(convID string) error { items, err := ListStaged(convID); if err != nil { return err }; dir, kept := core.StagedMediaDir(convID), make([]core.StagedMediaItem, 0, len(items)); for _, it := range items { if it.Pinned { kept = append(kept, it) } else { safeRemove(it.Path, dir) } }; return saveStaged(convID, kept) }
func TogglePin(convID, idOrIndex string) (*core.StagedMediaItem, error) { items, err := ListStaged(convID); if err != nil { return nil, err }; idx := findStagedIdx(items, idOrIndex); if idx < 0 { return nil, fmt.Errorf("%w: %q", ErrStagedItemNotFound, idOrIndex) }; items[idx].Pinned = !items[idx].Pinned; if err := saveStaged(convID, items); err != nil { return nil, err }; u := items[idx]; return &u, nil }
func drainStaged(convID, wrapID string, native bool) ([]string, []core.StagedMediaItem, error) {
	items, err := ListStaged(convID); if err != nil { return nil, nil, err }; cdir, seen, entries := core.StagedMediaDir(convID), map[string]struct{}{}, make([]stagedSrc, 0, len(items))
	for _, it := range items { if it.SHA256 != "" { seen[it.SHA256] = struct{}{} }; entries = append(entries, stagedSrc{it, cdir, false}) }
	var pid string; var had bool
	if !core.IsEphemeralSessionID(convID) { if wrapID = strings.TrimSpace(wrapID); wrapID == "" { wrapID = strings.TrimSpace(os.Getenv("AGY_HUD_WRAP_ID")) }; if wrapID != "" { pid = "pending-" + core.SanitizeID(wrapID); if pitems, e := ListStaged(pid); e == nil && len(pitems) > 0 { had = true; pdir := core.StagedMediaDir(pid); for _, it := range pitems { if it.SHA256 != "" { if _, dup := seen[it.SHA256]; dup { if !it.Pinned { safeRemove(it.Path, pdir) }; continue }; seen[it.SHA256] = struct{}{} }; entries = append(entries, stagedSrc{it, pdir, true}) } } } }
	cleanPending := func() { if had && pid != "" { mp := core.StagedManifestPath(pid); _ = os.Remove(mp); _ = os.Remove(core.StagedMediaDir(pid)); cacheMu.Lock(); delete(stagedCache, mp); cacheMu.Unlock() } }
	if len(entries) == 0 { cleanPending(); return nil, []core.StagedMediaItem{}, nil }; now, adir := time.Now().UTC(), ""
	if native { adir = core.SubmittedMediaArchiveDir(); if err := os.MkdirAll(adir, 0o700); err != nil { return nil, nil, err }; if ents, e := os.ReadDir(adir); e == nil { for _, ent := range ents { if fi, ie := ent.Info(); !ent.IsDir() && ie == nil && fi.Mode().IsRegular() && now.Sub(fi.ModTime()) > 10*time.Minute { _ = os.Remove(filepath.Join(adir, ent.Name())) } } } } else { adir = filepath.Join(core.BrainDir(convID), "scratch", "hud-staged"); if os.MkdirAll(adir, 0o700) != nil { adir = filepath.Join(cdir, "archive"); _ = os.MkdirAll(adir, 0o700) } }
	paths, consumed, kept, ts := make([]string, 0, len(entries)), make([]core.StagedMediaItem, 0, len(entries)), []core.StagedMediaItem{}, now.UnixNano()
	for i, e := range entries {
		it := e.item; data, rerr := os.ReadFile(it.Path)
		if native { if rerr != nil { if it.Pinned && !e.pending { kept = append(kept, it) }; continue }; bn := strings.TrimSpace(it.Name); if bn == "" { bn = filepath.Base(it.Path) }; ap := filepath.Join(adir, fmt.Sprintf("%d-%d-%s", ts, i+1, sanitizeAttachName(bn, it.Mime))); if werr := core.WriteBytesAtomic(ap, data, 0o600); werr != nil { return paths, consumed, werr }; paths = append(paths, ap) }
		if it.Pinned { if e.pending && rerr == nil && os.MkdirAll(cdir, 0o700) == nil { if dst := filepath.Join(cdir, filepath.Base(it.Path)); core.WriteBytesAtomic(dst, data, 0o600) == nil { safeRemove(it.Path, e.dir); it.Path, it.URI = dst, "file://"+dst } }; kept, consumed = append(kept, it), append(consumed, it) } else if !native { dp := filepath.Join(adir, filepath.Base(it.Path)); if rerr == nil && core.WriteBytesAtomic(dp, data, 0o600) == nil { safeRemove(it.Path, e.dir); it.Path, it.URI = dp, "file://"+dp }; consumed = append(consumed, it) } else { safeRemove(it.Path, e.dir) }
	}
	if err := saveStaged(convID, kept); err != nil { return paths, consumed, err }; cleanPending(); for i := range consumed { consumed[i].Index = i + 1 }; if len(paths) == 0 { paths = nil }; return paths, consumed, nil
}
func ArchiveStagedForNativeSubmit(convID string) ([]string, error) { return ArchiveStagedForNativeSubmitWithWrap(convID, "") }
func ArchiveStagedForNativeSubmitWithWrap(convID, wrapID string) ([]string, error) { p, _, err := drainStaged(convID, wrapID, true); return p, err }
func ConsumeForInvocation(convID string) ([]core.StagedMediaItem, error) { _, c, err := drainStaged(convID, "", false); return c, err }
func findStagedIdx(items []core.StagedMediaItem, q string) int { if q = strings.TrimSpace(q); q == "" { return -1 }; for i := range items { if items[i].ID == q { return i } }; if n, err := strconv.Atoi(strings.TrimPrefix(q, "#")); err == nil && n >= 1 { for i := range items { if items[i].Index == n { return i } }; if n <= len(items) { return n - 1 } }; for i := range items { if items[i].Name == q || filepath.Base(items[i].Path) == q { return i } }; return -1 }
func sanitizeAttachName(name, mime string) string { base := filepath.Base(strings.TrimSpace(name)); if base == "" || base == "." || base == "/" { base = "attachment" + extForMime(mime) }; ext := filepath.Ext(base); stem := core.SanitizeID(strings.TrimSuffix(base, ext)); if re := strings.TrimPrefix(ext, "."); re == "" { ext = extForMime(mime) } else { ext = "." + core.SanitizeID(re) }; return stem + strings.ToLower(ext) }
func safeRemove(t, r string) { if p, ok := resolveConfinedPath(t, r); ok { _ = os.Remove(p) } }
func resolveConfinedPath(targetPath, rootDir string) (string, bool) {
	if strings.TrimSpace(targetPath) == "" || strings.TrimSpace(rootDir) == "" { return "", false }; evalRoot, err := filepath.EvalSymlinks(filepath.Clean(rootDir)); if err != nil { return "", false }; ct := filepath.Clean(targetPath); base := filepath.Base(ct); if base == "" || base == "." || base == ".." || base == string(filepath.Separator) { return "", false }
	evalParent, err := filepath.EvalSymlinks(filepath.Dir(ct)); if err != nil { return "", false }; cand := filepath.Join(evalParent, base); rel, err := filepath.Rel(evalRoot, cand); if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) { return "", false }; fi, lerr := os.Lstat(cand); if lerr != nil { return cand, errors.Is(lerr, os.ErrNotExist) }; return cand, !fi.IsDir()
}

// --- Session Media Manager (Dir-Mtime Memoized, Zero net/http) ---
func statSig(p string) (int64, int64) { if fi, err := os.Stat(p); err == nil { return fi.ModTime().UnixNano(), fi.Size() }; return -1, -1 }
func localPathFromURI(uri string) string { if strings.HasPrefix(uri, "file://") { if p, ok := resolveLocalFileURLPath(uri); ok { return filepath.Clean(p) }; return filepath.Clean(strings.TrimPrefix(uri, "file://")) }; if filepath.IsAbs(uri) { return filepath.Clean(uri) }; return "" }
func ListSessionMedia(convID string) ([]core.SessionMediaItem, error) {
	brainRoot, tPath := core.BrainDir(convID), core.TranscriptPath(convID); ck := brainRoot + "\x00" + tPath; tMt, tSz := statSig(tPath)
	cacheMu.Lock(); if ce, ok := sessionCache[ck]; ok && ce.tMt == tMt && ce.tSz == tSz { valid := true; for _, d := range ce.dirs { if mt, _ := statSig(d.path); mt != d.mtime { valid = false; break } }; if valid { out := slices.Clone(ce.items); cacheMu.Unlock(); return out, nil } }; cacheMu.Unlock()
	byKey, dirs := map[string]*core.SessionMediaItem{}, []dirSig{}
	makeItem := func(uri, lp, mime, src string, sIdx int, ct time.Time) *core.SessionMediaItem { name, sum := filepath.Base(uri), ""; var w, h, tok int; var sz int64; if lp != "" { name = filepath.Base(lp); if fi, e := os.Stat(lp); e == nil && fi.Mode().IsRegular() { sz = fi.Size(); if ct.IsZero() { ct = fi.ModTime().UTC() }; if isRasterExt(lp) || src == "transcript" { if hdr, he := InspectImageFile(lp); he == nil { w, h, tok = hdr.Width, hdr.Height, hdr.EstTokens; if mime == "" || src != "transcript" { mime = hdr.Mime } } }; if sz <= 16<<20 { sum, _, _ = SHA256File(lp) } } }; if mime == "" { mime = DetectMediaMime(name, nil) }; id := "med-" + shortHash(SHA256Hex([]byte(uri))); if sum != "" { id = "med-" + shortHash(sum) }; return &core.SessionMediaItem{ID: id, Name: name, Path: lp, URI: uri, Mime: mime, Width: w, Height: h, Bytes: sz, EstTokens: tok, SHA256: sum, Source: src, StepIndex: sIdx, CreatedAt: ct} }
	if fi, err := os.Stat(brainRoot); err == nil && fi.IsDir() {
		_ = filepath.WalkDir(brainRoot, func(path string, d os.DirEntry, we error) error {
			if we != nil { return nil }; if d.IsDir() { if d.Name() == ".system_generated" { return filepath.SkipDir }; mt, _ := statSig(path); dirs = append(dirs, dirSig{path, mt}); return nil }
			if _, ok := extMime[strings.ToLower(filepath.Ext(d.Name()))]; strings.HasPrefix(d.Name(), ".") || !ok { return nil }; if fi, ie := d.Info(); ie != nil || !fi.Mode().IsRegular() { return nil }
			cp := filepath.Clean(path); rel, _ := filepath.Rel(brainRoot, cp); sl := filepath.ToSlash(rel); src := "artifact"; if sl == ".user_uploaded" || strings.HasPrefix(sl, ".user_uploaded/") { src = "uploaded" } else if sl == "scratch" || strings.HasPrefix(sl, "scratch/") { src = "scratch" }; byKey[cp] = makeItem("file://"+cp, cp, DetectMediaMime(cp, nil), src, 0, time.Time{}); return nil
		})
	} else { dirs = append(dirs, dirSig{brainRoot, -1}) }
	if tf, err := os.Open(tPath); err == nil {
		sc := bufio.NewScanner(tf); sc.Buffer(make([]byte, 64<<10), 2<<20)
		for sc.Scan() {
			var step core.TranscriptStepLine; if line := bytes.TrimSpace(sc.Bytes()); len(line) == 0 || json.Unmarshal(line, &step) != nil { continue }
			sIdx := 0; if step.StepIndex != nil { sIdx = int(*step.StepIndex) }; var st time.Time; for _, lay := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05"} { if t, e := time.Parse(lay, strings.TrimSpace(step.CreatedAt)); e == nil { st = t.UTC(); break } }
			add := func(uri, lp, mime string) { k := uri; if lp != "" { k = lp }; if ex, ok := byKey[k]; ok { if ex.StepIndex == 0 && sIdx > 0 { ex.StepIndex = sIdx }; return }; byKey[k] = makeItem(uri, lp, mime, "transcript", sIdx, st) }
			for _, m := range step.Media { if u := strings.TrimSpace(m.URI); u != "" { add(u, localPathFromURI(u), m.MimeType) } }; for _, tc := range step.ToolCalls { if tc.Name != "read_file" || tc.Args == nil { continue }; rp, _ := tc.Args["Path"].(string); if rp == "" { rp, _ = tc.Args["path"].(string) }; if rp != "" && isRasterExt(rp) { cp := filepath.Clean(rp); add("file://"+cp, cp, "") } }
		}; _ = tf.Close()
	}
	out := make([]core.SessionMediaItem, 0, len(byKey)); for _, v := range byKey { out = append(out, *v) }; slices.SortFunc(out, func(a, b core.SessionMediaItem) int { if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 { return c }; return b.StepIndex - a.StepIndex })
	cacheMu.Lock(); if len(sessionCache) >= 64 { clear(sessionCache) }; sessionCache[ck] = sessionCacheEntry{dirs, tMt, tSz, slices.Clone(out)}; cacheMu.Unlock(); return out, nil
}
func DeleteSessionMedia(convID, idOrURI string) error {
	q := strings.TrimSpace(idOrURI); if q == "" { return errors.New("media: empty media ID or URI") }; upName := ""; if strings.HasPrefix(q, "up-") { if c := strings.TrimPrefix(q, "up-"); c != "" && c != "." && c != ".." && !strings.ContainsAny(c, `/\`) && filepath.Base(c) == c { upName = c } }
	var matched *core.SessionMediaItem; if items, err := ListSessionMedia(convID); err == nil { for i := range items { if it := &items[i]; it.ID == q || it.URI == q || it.Path == q || it.Name == q || (upName != "" && it.Source == "uploaded" && it.Name == upName) { matched = it; break } } }
	tURI, tPath := q, localPathFromURI(q); if matched != nil { if matched.URI != "" { tURI = matched.URI }; if matched.Path != "" { tPath = matched.Path } } else if upName != "" { tPath = filepath.Join(core.BrainDir(convID), ".user_uploaded", upName); tURI = "file://" + tPath }
	lsAddr, csrf := strings.TrimSpace(os.Getenv("ANTIGRAVITY_LS_ADDRESS")), strings.TrimSpace(os.Getenv("ANTIGRAVITY_CSRF_TOKEN")); var rpcErr error; didRPC := lsAddr != "" && csrf != "" && tURI != ""
	if didRPC { if p, e := json.Marshal(map[string]string{"uri": tURI}); e == nil { rpcErr = rpcPostFunc(lsAddr, csrf, deleteArtifactPath, p) } else { rpcErr = e } }
	didLocal := false; if tPath != "" { for _, root := range []string{core.BrainDir(convID), core.StagedMediaDir(convID)} { if sp, ok := resolveConfinedPath(tPath, root); ok && os.Remove(sp) == nil { didLocal = true; break } } }; if RemoveStaged(convID, q) == nil { didLocal = true }
	if didLocal { cacheMu.Lock(); delete(sessionCache, core.BrainDir(convID)+"\x00"+core.TranscriptPath(convID)); cacheMu.Unlock(); return nil }; if rpcErr != nil { return rpcErr }; if !didRPC { return fmt.Errorf("media: session media %q not found or outside managed directories", q) }; return nil
}
func defaultRPCPost(lsAddr, csrf, endpoint string, payload []byte) error {
	base := lsAddr; if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") { base = "http://" + base }; fullURL := strings.TrimRight(base, "/") + endpoint; u, err := url.Parse(fullURL); if err != nil { return err }
	if u.Scheme == "https" { out, cerr := runCmd(2*time.Second, payload, nil, "curl", "-sS", "-m", "2", "-w", "\n%{http_code}", "-X", "POST", "-H", "Content-Type: application/json", "-H", "Connect-Protocol-Version: 1", "-H", "x-codeium-csrf-token: "+csrf, "--data-binary", "@-", fullURL); if cerr != nil { return fmt.Errorf("media: DeleteMediaArtifact RPC failed: %w", cerr) }; i := bytes.LastIndexByte(out, '\n'); code, _ := strconv.Atoi(strings.TrimSpace(string(out[i+1:]))); if code < 200 || code >= 300 { return fmt.Errorf("media: DeleteMediaArtifact RPC returned HTTP %d: %s", code, strings.TrimSpace(string(out[:max(0, i)]))) }; return nil }
	conn, err := rpcDial(u.Host, 1500*time.Millisecond); if err != nil { return fmt.Errorf("media: DeleteMediaArtifact RPC failed: %w", err) }; defer conn.Close(); _ = conn.SetDeadline(time.Now().Add(1500 * time.Millisecond))
	req := fmt.Sprintf("POST %s HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nConnect-Protocol-Version: 1\r\nx-codeium-csrf-token: %s\r\nContent-Length: %d\r\nConnection: close\r\n\r\n", u.RequestURI(), u.Host, csrf, len(payload))
	if _, err := conn.Write(append([]byte(req), payload...)); err != nil { return fmt.Errorf("media: DeleteMediaArtifact RPC failed: %w", err) }; br := bufio.NewReader(conn); sl, err := br.ReadString('\n'); if err != nil { return fmt.Errorf("media: DeleteMediaArtifact RPC failed: %w", err) }
	fields, code := strings.Fields(sl), 0; if len(fields) >= 2 { code, _ = strconv.Atoi(fields[1]) }; for { l, e := br.ReadString('\n'); if e != nil || strings.TrimSpace(l) == "" { break } }; body, _ := io.ReadAll(io.LimitReader(br, 4096)); if code < 200 || code >= 300 { return fmt.Errorf("media: DeleteMediaArtifact RPC returned HTTP %d: %s", code, strings.TrimSpace(string(body))) }; return nil
}
