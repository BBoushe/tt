package main

import (
	"os"
	"path/filepath"
)

type userDirectory struct{ rootPath string }

func openUserDirectory() (userDirectory, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return userDirectory{}, err
	}
	root := filepath.Join(home, ".tt")
	return userDirectory{rootPath: root}, os.MkdirAll(root, 0o700)
}

func (d userDirectory) configPath() string   { return filepath.Join(d.rootPath, "config") }
func (d userDirectory) aliasesPath() string  { return filepath.Join(d.rootPath, "aliases") }
func (d userDirectory) lockPath() string     { return filepath.Join(d.rootPath, "orchestrator.lock") }
func (d userDirectory) socketPath() string   { return filepath.Join(d.rootPath, "tt.sock") }
func (d userDirectory) crashLogPath() string { return filepath.Join(d.rootPath, "crash.log") }
