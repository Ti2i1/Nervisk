//go:build !windows && !linux

package watch

import "net"

func adapterDetails(_ []net.Interface) map[int]adapterInfo {
	return nil
}
