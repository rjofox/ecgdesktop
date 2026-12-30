//go:build !linux && !windows

package main

func diskFreeBytesAt(folder string) int64 { return -1 }
