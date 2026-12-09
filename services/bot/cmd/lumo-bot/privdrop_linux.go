package main

import (
	"os"
	"syscall"
)

// dropPrivileges 在读完密钥后把进程降到 nobody：ffmpeg 解析的是不可信的音源。
func dropPrivileges() error {
	if os.Getuid() != 0 {
		return nil
	}
	if err := syscall.Setgroups(nil); err != nil {
		return err
	}
	if err := syscall.Setgid(65534); err != nil {
		return err
	}
	return syscall.Setuid(65534)
}
