//go:build !windows

package imgviewer

import (
	"context"
	"fmt"
	"image"
	"io"

	"github.com/redpeak5421/antigravity-hud/internal/media"
)

func CanUseNativeHDWindow(_ io.Writer) bool          { return false }
func CanSpawnNativeHDViewer() bool                   { return false }
func shouldUseNativeHDWindow(_ Options, _ int, _ string) bool { return false }
func runNativeHDWindow(_ context.Context, _ *State, _ io.Reader) error {
	return fmt.Errorf("imgviewer: native window unsupported")
}
func decodeImageOSFallback(_ string) (image.Image, error) {
	return nil, media.ErrUnsupportedImage
}
