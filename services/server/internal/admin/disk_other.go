//go:build !unix

package admin

func diskSpace(string) (free, total uint64) { return 0, 0 }
