package install

import (
	"fmt"
	"os"
)

func replaceExecutable(next, target string) error {
	// A running Windows image can be renamed but cannot be overwritten.
	backup := target + ".previous"
	if err := os.Rename(target, backup); err != nil {
		return err
	}
	if err := os.Rename(next, target); err != nil {
		if restore := os.Rename(backup, target); restore != nil {
			return fmt.Errorf("update failed: %v; restore %s manually: %w", err, backup, restore)
		}
		return err
	}
	return nil
}
