//go:build !unix && !windows

package exec

// shellRunner 在不支持的平台上直接报错，保证其他平台仍能编译与启动。
type shellRunner struct{}

// Start 在不支持的平台上返回 ErrUnsupported。
func (r *shellRunner) Start(string, string, []string, func(string), func(int, bool)) (Session, error) {
	return nil, ErrUnsupported
}

// Tool 在不支持的平台上返回 ErrUnsupported。
func Tool([]string, func(string), func(int, bool)) (Session, error) {
	return nil, ErrUnsupported
}
