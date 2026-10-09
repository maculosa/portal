//go:build !unix

package core

// shellRunner 在不支持的平台上直接报错，保证其他平台仍能编译与启动。
type shellRunner struct{}

// Start 在不支持的平台上返回 ErrUnsupported。
func (r *shellRunner) Start(string, string, []string, func(string), func(int, bool)) (Session, error) {
	return nil, ErrUnsupported
}

// execRemote 在不支持的平台上返回 ErrUnsupported。
func execRemote([]string, func(string), func(int, bool)) (Session, error) {
	return nil, ErrUnsupported
}
