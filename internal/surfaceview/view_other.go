//go:build !darwin || !arm64

package surfaceview

import "github.com/nsgo-dev/nsgo"

func Options() []nsgo.Option { return nil }
func Available() bool        { return false }
