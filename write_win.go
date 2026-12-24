//go:build windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
)

var mutex sync.Mutex

func writeToFile(musicDir, fileName string, buf bytes.Buffer) error {
	if buf.Len() == 0 {
		return nil
	}

	mutex.Lock()
	defer mutex.Unlock()

	file, err := os.OpenFile(filepath.Join(musicDir, fileName), os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = file.Write(buf.Bytes())
	if err != nil {
		return err
	}

	return nil
}
