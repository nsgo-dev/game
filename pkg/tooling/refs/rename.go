package refs

import (
	"os"
	"time"
)

// renameWait bounds how long rename retries a rename another process blocks.
const renameWait = 2 * time.Second

// rename renames from to to in root. On Windows a file another process has open, such as the editor's background problem check reading a project file, cannot be renamed until it is closed, so a rename refused that way is retried for up to renameWait before its error is returned.
func rename(root *os.Root, from, to string) error {
	deadline := time.Now().Add(renameWait)
	for {
		err := root.Rename(from, to)
		if err == nil || !fileInUse(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
}
