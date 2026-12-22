//go:build !linux

package updater

import "errors"

func (Release) Install([]byte) error {
	return errors.New("当前平台暂不支持自动替换，请前往发布页手动下载安装包")
}

func start(string) error {
	return errors.New("当前平台暂不支持自动重启")
}

func Ready() {}
