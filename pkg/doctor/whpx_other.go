//go:build !windows

package doctor

func probeWindowsWHPX() (bool, bool) {
	return false, false
}
