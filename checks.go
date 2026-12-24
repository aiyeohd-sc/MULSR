package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

func checkDuplicates(needInp bool, fileName string, scanner *bufio.Scanner) (bool, error) {
	noDuplicates := true
	if needInp {
		inptScan, err := scanInput(scanner)
		if err != nil {
			return false, err
		}
		fileName = inptScan
	}

	if strings.HasPrefix(fileName, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return false, err
		}

		fileName = filepath.Join(home, fileName[2:])
	}

	file, err := os.Open(fileName)
	if err != nil {
		return false, err
	}

	defer file.Close()

	seen := make(map[string]bool)

	fileScanner := bufio.NewScanner(file)

	for fileScanner.Scan() {
		line := fileScanner.Text()

		if seen[line] {
			noDuplicates = false
			fmt.Println(line)
			continue
		}

		seen[line] = true
	}

	if err := fileScanner.Err(); err != nil {
		return false, err
	}

	if noDuplicates {
		fmt.Printf("в файле %s дубликатов нет\n", fileName)
	} else {
		fmt.Printf("в файле %s дубликаты есть\n", fileName)
	}

	return noDuplicates, nil
}

func scanInput(scanner *bufio.Scanner) (string, error) {
	fmt.Print("введите путь до файла, который хотите проверить на дубликаты\nпуть до файла: ")

	if ok := scanner.Scan(); !ok {
		return "", inpErr
	}

	text := scanner.Text()
	if text == "" {
		return "", emptyInput
	}

	return text, nil
}

func checkFileForRename(dirName, fileName, newFileName string) bool {
	if strings.EqualFold(newFileName, fileName) {
		return true
	}

	_, err := os.Lstat(filepath.Join(dirName, newFileName))

	return errors.Is(err, fs.ErrNotExist)
}

func checkBeforeRename(dirName string, waitG *sync.WaitGroup, ctx context.Context, skip, limit int) {
	defer waitG.Done()

	files, err := os.ReadDir(dirName)
	if err != nil {
		isCheckFailed.Store(true)
		fmt.Printf("ошибка при чтении директории [%s]\n%s\n", dirName, err)
		return
	}

	count := 0
	for _, file := range files {
		select {
		case <-ctx.Done():
			return
		default:
			ext := strings.ToLower(filepath.Ext(file.Name()))
			if isMusicFile(file, ext) {
				count++
				if count <= skip {
					continue
				}

				if count-skip == limit {
					break
				}

				newFileName := ""
				newFileName, err = writeMetadataSongName(dirName, file.Name())
				if err != nil {
					fmt.Printf("не удалось прочитать метаданные файла %s\n%s\n", filepath.Join(dirName, file.Name()), err)
					isCheckFailed.Store(true)
					continue
				}

				newFileName += ext
				if ok := checkFileForRename(dirName, file.Name(), newFileName); !ok {
					fmt.Printf("файл %s не может быть переименован в %s, в папке %s\n", file.Name(), newFileName, dirName)
					isCheckFailed.Store(true)
					continue
				}
			}
		}
	}
}

func isMusicFile(file fs.DirEntry, ext string) bool {
	if !file.IsDir() && (ext == ".mp3" || ext == ".m4a" || ext == ".flac") {
		return true
	}
	return false
}
