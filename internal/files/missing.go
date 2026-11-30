package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Missing returns the folders of paths that are gone: the folder is not there
// while its drive or share is. A drive that is not plugged in or a share that
// cannot be reached tells nothing, so their folders are not returned, and
// neither are drive roots or folders that cannot be read for other reasons.
func Missing(paths []string) []string {
	byVolume := map[string][]string{}
	for _, path := range paths {
		volume := filepath.VolumeName(path)
		if volume == "" || !filepath.IsAbs(path) {
			continue
		}
		if strings.Trim(path[len(volume):], `\/`) == "" {
			continue
		}
		key := strings.ToLower(volume)
		byVolume[key] = append(byVolume[key], path)
	}

	// Each drive or share is asked on its own, so a slow one does not hold the
	// others up.
	var (
		mu      sync.Mutex
		missing []string
		wg      sync.WaitGroup
	)
	for _, list := range byVolume {
		wg.Go(func() {
			if _, err := os.Stat(filepath.VolumeName(list[0]) + `\`); err != nil {
				return
			}
			for _, path := range list {
				if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
					mu.Lock()
					missing = append(missing, path)
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	return missing
}
