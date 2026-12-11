//go:build linux

package sigint

import (
	"context"
	"net"
	"os/exec"

	"golang.org/x/sys/unix"
)

func NewLiveCapture(h *Handler) *Capture {
	return NewCapture(h, execRunner, openMonitorSocket, liveBLE)
}

func execRunner(ctx context.Context, argv ...string) ([]byte, error) {
	if len(argv) == 0 {
		return nil, context.Canceled
	}
	return exec.CommandContext(ctx, argv[0], argv[1:]...).CombinedOutput()
}

type packetSocket struct {
	fd  int
	buf []byte
}

func openMonitorSocket(name string) (PacketSource, error) {
	ifi, err := net.InterfaceByName(name)
	if err != nil {
		return nil, err
	}
	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_RAW, int(htons(unix.ETH_P_ALL)))
	if err != nil {
		return nil, err
	}
	addr := &unix.SockaddrLinklayer{Protocol: htons(unix.ETH_P_ALL), Ifindex: ifi.Index}
	if err := unix.Bind(fd, addr); err != nil {
		unix.Close(fd)
		return nil, err
	}
	mreq := unix.PacketMreq{Ifindex: int32(ifi.Index), Type: unix.PACKET_MR_PROMISC}
	_ = unix.SetsockoptPacketMreq(fd, unix.SOL_PACKET, unix.PACKET_ADD_MEMBERSHIP, &mreq)
	tv := unix.Timeval{Usec: 200000}
	_ = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &tv)
	return &packetSocket{fd: fd, buf: make([]byte, 4096)}, nil
}

func (s *packetSocket) Read(ctx context.Context) ([]byte, error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n, err := unix.Read(s.fd, s.buf)
		if err == unix.EAGAIN || err == unix.EWOULDBLOCK || err == unix.EINTR {
			continue
		}
		if err != nil {
			return nil, err
		}
		out := make([]byte, n)
		copy(out, s.buf[:n])
		return out, nil
	}
}

func (s *packetSocket) Close() error {
	return unix.Close(s.fd)
}

func htons(v uint16) uint16 {
	return v<<8 | v>>8
}
