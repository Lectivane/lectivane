package core

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"
)

func persistentMounts(r io.Reader) bool {
	var config, data bool
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		before, after, ok := strings.Cut(lines.Text(), " - ")
		fields := strings.Fields(before)
		if !ok || len(fields) < 6 {
			return false
		}
		target := fields[4]
		if target != "/config" && target != "/data" {
			continue
		}
		fsType, _, _ := strings.Cut(after, " ")
		if fsType == "" || fsType == "ramfs" || fsType == "tmpfs" || !strings.Contains(","+fields[5]+",", ",rw,") {
			return false
		}
		if target == "/config" {
			config = true
		} else {
			data = true
		}
	}
	return lines.Err() == nil && config && data
}

func privateOwner(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == uint32(os.Geteuid()) && (info.IsDir() || st.Nlink == 1)
}

// LockDockerVolumes runs before opening a listener or creating any database.
// A directory in a writable image layer is not a volume.
func LockDockerVolumes(data, downloads string) (*os.File, error) {
	mounts, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, errors.New("impossible de vérifier les volumes Docker")
	}
	defer mounts.Close()
	if data != "/data" || !persistentMounts(mounts) {
		return nil, errors.New("volumes persistants /config et /data obligatoires en lecture et écriture. Avec Docker, ajoutez -v lectivane_config:/config -v lectivane_data:/data")
	}
	if os.Geteuid() != 1000 {
		return nil, errors.New("l’image Lectivane attend l’utilisateur 1000")
	}
	return lockVolume(configRoot, data, downloads)
}

func lockVolume(dir, data, downloads string) (*os.File, error) {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 || !privateOwner(info) {
		return nil, errors.New("volume privé /config requis, propriétaire UID 1000, permissions 0700")
	}
	for _, other := range []string{data, downloads} {
		if f, e := os.Stat(other); e == nil && os.SameFile(info, f) {
			return nil, errors.New("réservez un volume distinct à /config")
		}
	}
	f, err := os.Open(dir)
	if err != nil {
		return nil, errors.New("volume /config inaccessible")
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil, errors.New("volume /config déjà utilisé ou verrouillage impossible")
	}
	probe, err := os.CreateTemp(dir, ".probe-")
	if err != nil {
		f.Close()
		return nil, errors.New("volume /config non accessible en écriture")
	}
	closeErr := probe.Close()
	if os.Remove(probe.Name()) != nil || closeErr != nil {
		f.Close()
		return nil, errors.New("vérification de /config impossible")
	}
	return f, nil
}
