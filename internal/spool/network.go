package spool

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// networkPort is the raw ESC/POS port every network receipt printer listens on.
const networkPort = "9100"

// Target decides whether a configured printer string is a network endpoint
// rather than a Windows queue name. Accepted forms are a bare IP (192.168.31.121),
// an IP with a port, or an explicit tcp:// address; a plain name stays a Windows
// queue so installed drivers keep working exactly as before.
func Target(name string) (addr string, ok bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", false
	}
	if rest, found := strings.CutPrefix(name, "tcp://"); found {
		if rest == "" {
			return "", false
		}
		if host, port, err := net.SplitHostPort(rest); err == nil {
			if host == "" || !validPort(port) {
				return "", false
			}
			return rest, true
		}
		return net.JoinHostPort(rest, networkPort), true
	}
	if host, port, err := net.SplitHostPort(name); err == nil {
		if net.ParseIP(host) == nil || !validPort(port) {
			return "", false
		}
		return name, true
	}
	if net.ParseIP(name) != nil {
		return net.JoinHostPort(name, networkPort), true
	}
	return "", false
}

func validPort(port string) bool {
	n, err := strconv.Atoi(port)
	return err == nil && n > 0 && n <= 65535
}

// ErrUnreachable means the connection never opened, so no byte of the ticket
// reached the printer and the job can safely be retried later.
var ErrUnreachable = errors.New("网络打印机不可达")

// send writes the job straight to the printer over TCP. A successful write
// means the device accepted the whole payload; there is no spooler to poll.
func send(addr string, data []byte) error {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return fmt.Errorf("%w: %s（%v）", ErrUnreachable, addr, err)
	}
	defer conn.Close()
	if err := conn.SetWriteDeadline(time.Now().Add(20 * time.Second)); err != nil {
		return fmt.Errorf("网络打印机 %s: %w", addr, err)
	}
	if _, err := conn.Write(data); err != nil {
		return fmt.Errorf("发送到网络打印机 %s: %w", addr, err)
	}
	return nil
}
