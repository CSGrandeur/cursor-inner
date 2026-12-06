//go:build !windows

package geminilaunch

func Close(string) (bool, error) { return false, nil }

func ManagedRunning(string) bool { return false }
