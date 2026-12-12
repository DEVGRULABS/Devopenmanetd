//go:build !linux

package sigint

import "context"

func NewLiveCapture(h *Handler) *Capture {
	return NewCapture(h, func(context.Context, ...string) ([]byte, error) {
		return nil, ErrFallback
	}, func(string) (PacketSource, error) {
		return nil, ErrFallback
	}, nil)
}
