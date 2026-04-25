//go:build !windows

package capture

import (
	"fmt"
	"image"
)

func GrabDisplay(_ int) (image.Image, error) {
	return nil, fmt.Errorf("capture is only supported on windows")
}
