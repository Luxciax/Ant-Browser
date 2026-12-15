//go:build !windows

package backend

func detectHostGPUVendor() string {
	return "other"
}

func detectHostGPUNames() []string {
	return nil
}
