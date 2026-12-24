//go:build linux || android || darwin

package main

import (
	"bytes"
	"os"
	"path/filepath"
)

func writeToFile(musicDir, fileName string, buf bytes.Buffer) error {
	if buf.Len() == 0 {
		return nil
	}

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
