package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnsupportedImage indicates that data does not match a supported raster image header.
var ErrUnsupportedImage = errors.New("media: unsupported or corrupt image header")

// maxHeaderReadBytes caps header inspection reads from streams/files (256 KiB handles
// JPEGs with large EXIF/ICC APP1/APP2 segments while remaining sub-0.1ms).
const maxHeaderReadBytes = 256 << 10

// ImageHeader holds fast header-decoded image dimensions, format, MIME type, and token estimate.
type ImageHeader struct {
	Mime      string `json:"mime"`
	Format    string `json:"format"` // "png" | "jpeg" | "gif" | "webp"
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	EstTokens int    `json:"est_tokens"`
}

// EstImageTokens estimates multimodal LLM context tokens for an image of dimensions w x h.
// Mirrors modern vision tokenization (proportional downscaling to <=1568px long edge, ~750 px/tok,
// with an 85-token floor for tiny icons).
func EstImageTokens(w, h int) int {
	if w <= 0 || h <= 0 {
		return 0
	}
	fw := float64(w)
	fh := float64(h)
	const maxVisionEdge = 1568.0
	longEdge := math.Max(fw, fh)
	if longEdge > maxVisionEdge {
		scale := maxVisionEdge / longEdge
		fw *= scale
		fh *= scale
	}
	tokens := int(math.Ceil((fw * fh) / 750.0))
	if tokens < 85 {
		tokens = 85
	}
	return tokens
}

// InspectImageBytes parses PNG (IHDR), JPEG (SOF0..SOF3+), GIF (87a/89a), and WebP
// (VP8 / VP8L / VP8X RIFF chunks) dimensions and MIME type in <0.1ms without decoding pixels.
func InspectImageBytes(data []byte) (*ImageHeader, error) {
	if len(data) < 10 {
		return nil, ErrUnsupportedImage
	}

	// 1. PNG: \x89PNG\r\n\x1a\n + 4B len + "IHDR" + 4B width + 4B height
	if len(data) >= 24 &&
		data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G' &&
		data[4] == 0x0D && data[5] == 0x0A && data[6] == 0x1A && data[7] == 0x0A &&
		string(data[12:16]) == "IHDR" {
		w := int(binary.BigEndian.Uint32(data[16:20]))
		h := int(binary.BigEndian.Uint32(data[20:24]))
		if w <= 0 || h <= 0 {
			return nil, fmt.Errorf("%w: invalid PNG IHDR dimensions %dx%d", ErrUnsupportedImage, w, h)
		}
		return &ImageHeader{
			Mime:      "image/png",
			Format:    "png",
			Width:     w,
			Height:    h,
			EstTokens: EstImageTokens(w, h),
		}, nil
	}

	// 2. GIF: "GIF87a" or "GIF89a" + 2B LE width + 2B LE height
	if len(data) >= 10 &&
		data[0] == 'G' && data[1] == 'I' && data[2] == 'F' && data[3] == '8' &&
		(data[4] == '7' || data[4] == '9') && data[5] == 'a' {
		w := int(binary.LittleEndian.Uint16(data[6:8]))
		h := int(binary.LittleEndian.Uint16(data[8:10]))
		if w <= 0 || h <= 0 {
			return nil, fmt.Errorf("%w: invalid GIF dimensions %dx%d", ErrUnsupportedImage, w, h)
		}
		return &ImageHeader{
			Mime:      "image/gif",
			Format:    "gif",
			Width:     w,
			Height:    h,
			EstTokens: EstImageTokens(w, h),
		}, nil
	}

	// 3. WebP: "RIFF" + 4B size + "WEBP" + chunks ("VP8 ", "VP8L", "VP8X")
	if len(data) >= 20 &&
		data[0] == 'R' && data[1] == 'I' && data[2] == 'F' && data[3] == 'F' &&
		data[8] == 'W' && data[9] == 'E' && data[10] == 'B' && data[11] == 'P' {
		return parseWebPHeader(data)
	}

	// 4. JPEG: \xFF\xD8 ... SOF0..SOF3/SOF5..SOF15
	if data[0] == 0xFF && data[1] == 0xD8 {
		return parseJPEGHeaderBytes(data)
	}

	return nil, ErrUnsupportedImage
}

// InspectImageHeader inspects an io.Reader without decoding full pixel frames.
func InspectImageHeader(r io.Reader) (*ImageHeader, error) {
	if r == nil {
		return nil, ErrUnsupportedImage
	}
	buf, err := io.ReadAll(io.LimitReader(r, maxHeaderReadBytes))
	if err != nil {
		return nil, err
	}
	return InspectImageBytes(buf)
}

// InspectImageFile opens path and parses only its header bytes to extract dimensions and MIME.
func InspectImageFile(path string) (*ImageHeader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// Fast path: read first 512 bytes (covers PNG, GIF, WebP, and baseline JPEGs without huge EXIF).
	var small [512]byte
	n, err := io.ReadFull(f, small[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	if n >= 10 {
		if hdr, herr := InspectImageBytes(small[:n]); herr == nil {
			return hdr, nil
		}
		// If it starts with JPEG SOI, read up to maxHeaderReadBytes to skip APP1/EXIF blocks.
		if small[0] == 0xFF && small[1] == 0xD8 && n == len(small) {
			if _, serr := f.Seek(0, io.SeekStart); serr == nil {
				return InspectImageHeader(f)
			}
		}
		// Similarly if RIFF WEBP had an unusually large non-VP8X leading chunk.
		if n >= 12 && string(small[0:4]) == "RIFF" && string(small[8:12]) == "WEBP" && n == len(small) {
			if _, serr := f.Seek(0, io.SeekStart); serr == nil {
				return InspectImageHeader(f)
			}
		}
	}
	return nil, ErrUnsupportedImage
}

func parseWebPHeader(data []byte) (*ImageHeader, error) {
	offset := 12
	for offset+8 <= len(data) {
		fourCC := string(data[offset : offset+4])
		chunkSize := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		payloadStart := offset + 8
		if chunkSize < 0 {
			return nil, ErrUnsupportedImage
		}

		switch fourCC {
		case "VP8X":
			if payloadStart+10 > len(data) || chunkSize < 10 {
				return nil, fmt.Errorf("%w: truncated WebP VP8X chunk", ErrUnsupportedImage)
			}
			p := data[payloadStart : payloadStart+10]
			w := (int(p[4]) | int(p[5])<<8 | int(p[6])<<16) + 1
			h := (int(p[7]) | int(p[8])<<8 | int(p[9])<<16) + 1
			if w <= 0 || h <= 0 {
				return nil, ErrUnsupportedImage
			}
			return &ImageHeader{
				Mime:      "image/webp",
				Format:    "webp",
				Width:     w,
				Height:    h,
				EstTokens: EstImageTokens(w, h),
			}, nil

		case "VP8L":
			if payloadStart+5 > len(data) || chunkSize < 5 {
				return nil, fmt.Errorf("%w: truncated WebP VP8L chunk", ErrUnsupportedImage)
			}
			p := data[payloadStart : payloadStart+5]
			if p[0] != 0x2F {
				return nil, fmt.Errorf("%w: invalid WebP VP8L signature 0x%02x", ErrUnsupportedImage, p[0])
			}
			bits := binary.LittleEndian.Uint32(p[1:5])
			w := int(bits&0x3FFF) + 1
			h := int((bits>>14)&0x3FFF) + 1
			return &ImageHeader{
				Mime:      "image/webp",
				Format:    "webp",
				Width:     w,
				Height:    h,
				EstTokens: EstImageTokens(w, h),
			}, nil

		case "VP8 ":
			if payloadStart+10 > len(data) || chunkSize < 10 {
				return nil, fmt.Errorf("%w: truncated WebP VP8 chunk", ErrUnsupportedImage)
			}
			p := data[payloadStart : payloadStart+10]
			// Keyframe has bit 0 of frame tag == 0 and 3-byte start code 0x9d 0x01 0x2a.
			if (p[0]&0x01) != 0 || p[3] != 0x9D || p[4] != 0x01 || p[5] != 0x2A {
				return nil, fmt.Errorf("%w: invalid WebP VP8 keyframe start code", ErrUnsupportedImage)
			}
			w := int(binary.LittleEndian.Uint16(p[6:8]) & 0x3FFF)
			h := int(binary.LittleEndian.Uint16(p[8:10]) & 0x3FFF)
			if w <= 0 || h <= 0 {
				return nil, ErrUnsupportedImage
			}
			return &ImageHeader{
				Mime:      "image/webp",
				Format:    "webp",
				Width:     w,
				Height:    h,
				EstTokens: EstImageTokens(w, h),
			}, nil
		}

		// Advance to next even-aligned RIFF chunk.
		padded := chunkSize + (chunkSize & 1)
		next := payloadStart + padded
		if next <= offset {
			break
		}
		offset = next
	}
	return nil, ErrUnsupportedImage
}

func parseJPEGHeaderBytes(data []byte) (*ImageHeader, error) {
	i := 2
	n := len(data)
	for i < n {
		// Find next 0xFF marker prefix.
		for i < n && data[i] != 0xFF {
			i++
		}
		// Skip fill 0xFF bytes.
		for i < n && data[i] == 0xFF {
			i++
		}
		if i >= n {
			break
		}
		marker := data[i]
		i++

		// End of image or start of entropy-coded scan before SOF.
		if marker == 0xD9 || marker == 0xDA {
			break
		}
		// Standalone markers without segment length.
		if marker == 0x00 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD8) {
			continue
		}

		if i+2 > n {
			break
		}
		segLen := int(binary.BigEndian.Uint16(data[i : i+2]))
		if segLen < 2 {
			return nil, fmt.Errorf("%w: invalid JPEG segment length %d", ErrUnsupportedImage, segLen)
		}

		if isJPEGSOFMarker(marker) {
			if segLen < 7 || i+7 > n {
				return nil, fmt.Errorf("%w: truncated JPEG SOF segment", ErrUnsupportedImage)
			}
			h := int(binary.BigEndian.Uint16(data[i+3 : i+5]))
			w := int(binary.BigEndian.Uint16(data[i+5 : i+7]))
			if w <= 0 || h <= 0 {
				return nil, fmt.Errorf("%w: invalid JPEG dimensions %dx%d", ErrUnsupportedImage, w, h)
			}
			return &ImageHeader{
				Mime:      "image/jpeg",
				Format:    "jpeg",
				Width:     w,
				Height:    h,
				EstTokens: EstImageTokens(w, h),
			}, nil
		}

		i += segLen
	}
	return nil, ErrUnsupportedImage
}

func isJPEGSOFMarker(m byte) bool {
	switch m {
	case 0xC0, 0xC1, 0xC2, 0xC3,
		0xC5, 0xC6, 0xC7,
		0xC9, 0xCA, 0xCB,
		0xCD, 0xCE, 0xCF:
		return true
	default:
		return false
	}
}

// DetectMediaMime infers a MIME type from header bytes first, falling back to file extension.
func DetectMediaMime(name string, header []byte) string {
	if hdr, err := InspectImageBytes(header); err == nil {
		return hdr.Mime
	}
	if len(header) >= 5 && bytes.Equal(header[:5], []byte("%PDF-")) {
		return "application/pdf"
	}
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".bmp":
		return "image/bmp"
	case ".ico":
		return "image/x-icon"
	case ".pdf":
		return "application/pdf"
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mov":
		return "video/quicktime"
	default:
		return "application/octet-stream"
	}
}

// SHA256Hex returns the lowercase hex SHA-256 digest of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// SHA256File streams path and returns its SHA-256 hex digest and byte count.
func SHA256File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}
