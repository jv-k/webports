//go:build windows

package scan

import (
	"context"
	"errors"
)

// Listeners is not implemented on Windows yet.
func Listeners(ctx context.Context) ([]Listener, error) {
	return nil, errors.New("webports does not support Windows yet")
}
