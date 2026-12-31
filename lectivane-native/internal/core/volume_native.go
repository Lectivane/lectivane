//go:build !linux

package core

import (
	"errors"
	"os"
)

func LockDockerVolumes(_, _ string) (*os.File, error) {
	return nil, errors.New("les volumes de l’image Docker nécessitent Linux")
}
func privateOwner(os.FileInfo) bool { return true }
