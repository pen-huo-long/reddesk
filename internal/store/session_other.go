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
