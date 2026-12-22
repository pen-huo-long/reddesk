//go:build !linux

package store

import (
	"context"
	"errors"
)

func Restore(context.Context) Session { return Session{} }

func (Session) Save(context.Context) error {
	return errors.New("当前平台暂不支持系统密钥环记住登录")
}

func Forget(context.Context) error { return nil }

func LoadGitLabToken(context.Context, string) string { return "" }

func SaveGitLabToken(context.Context, string, string) error {
	return errors.New("当前平台暂不支持系统密钥环保存令牌，本次会话内存生效")
}

func ClearGitLabToken(context.Context, string) error { return nil }
