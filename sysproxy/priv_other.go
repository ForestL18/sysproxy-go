//go:build !darwin

package sysproxy

// DropPrivilegesOnStart is a no-op on non-macOS platforms.
func DropPrivilegesOnStart() {}
