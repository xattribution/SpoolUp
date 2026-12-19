//go:build !windows

package keys

// NewSendInput is Windows only.
func NewSendInput() (Sender, error) { return nil, ErrUnsupported }
