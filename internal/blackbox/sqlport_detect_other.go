//go:build !windows

package blackbox

type noopSQLPortSource struct{}

// NewSQLPortSource returns a no-op SQLPortSource on non-Windows platforms.
func NewSQLPortSource() SQLPortSource {
	return noopSQLPortSource{}
}

func (noopSQLPortSource) Instances() ([]SQLInstance, error) {
	return nil, nil
}
