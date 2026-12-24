//go:build !windows

package main

import "errors"

func openImageFileDialog() (string, error) {
	return "", errors.New("当前系统请直接输入本地镜像文件路径")
}
