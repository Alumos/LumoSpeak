//go:build unix

package admin

import "syscall"

// diskSpace 返回 path 所在文件系统的可用字节数和总字节数。
func diskSpace(path string) (free, total uint64) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0
	}
	bs := uint64(st.Bsize) //nolint:unconvert // 不同平台类型不同
	return st.Bavail * bs, st.Blocks * bs
}
