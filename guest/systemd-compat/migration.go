package main

import (
	"fmt"
	"os"
	"strings"
)

func validateMigration(root string) error {
	initNative()
	fs, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer fs.Close()
	m := Manager{fs: fs, hostWake: true}
	for _, target := range targets {
		dir := etc + "/" + target + ".wants"
		for _, name := range m.names(dir) {
			if !m.linked(target, name) {
				return fmt.Errorf("unsupported pre-existing enablement: %s/%s", dir, name)
			}
			c, err := load(fs, name, true)
			if err != nil {
				if _, local := fs.Lstat(etc + "/" + name); local == nil {
					return fmt.Errorf("unsupported enabled local unit %s: %w", name, err)
				} else if !os.IsNotExist(local) {
					return local
				}
				fmt.Fprintf(os.Stderr, "%s: existing distribution unit outside supported profile: %v\n", name, err)
				continue
			}
			if !strings.HasPrefix(c.path, etc+"/") {
				return fmt.Errorf("enabled distribution unit %s would be activated; install an explicitly selected local unit first", name)
			}
			if timer(name) {
				if _, err := load(fs, c.target, true); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
			}
		}
	}
	return nil
}
