package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/dhowden/tag"
)

const musicDir = "/sdcard/Music/downloaded_music"

var itsOk atomic.Bool
var modeFlag = flag.Int("mode", 0, "режимы работы программы:\n0 - режим проверки дубликатов\n1 - создаст файл с именами песен из метаданных\n2 - создаст файл с оригинальными именами песен\n3 - переименует песни именами, полученными из метаданных")
var creatingFileName string

func scanInput() (string, error) {
	fmt.Print("введите путь до файла, который хотите проверить на дубликаты\nпуть до файла: ")
	scanner := bufio.NewScanner(os.Stdin)
	if ok := scanner.Scan(); !ok {
		return "", errors.New("ошибка ввода")
	}

	text := scanner.Text()
	if text == "" {
		return "", errors.New("вы ничего не ввели")
	}

	return text, nil
}

func checkDuplicates() error {
	hasDuplicates := false
	fileName, err := scanInput()
	if err != nil {
		return err
	}

	if strings.HasPrefix(fileName, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}

		fileName = filepath.Join(home, fileName[2:])
	}

	file, err := os.Open(fileName)
	if err != nil {
		return err
	}

	defer file.Close()

	seen := make(map[string]bool)

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := scanner.Text()

		if seen[line] {
			hasDuplicates = true
			fmt.Println(line)
			continue
		}

		seen[line] = true
	}

	if err := scanner.Err(); err != nil {
		return err
	}

	if !hasDuplicates {
		log.Print("дубликатов нет")
	}
	return nil
}

func normalizeArtist(name string) string {
	if name == "SDI" || name == "OZ" {
		return name
	}

	var builder strings.Builder

	builder.Grow(len(name))

	capitalizeNext := true

	for _, r := range name {
		if unicode.IsSpace(r) {
			builder.WriteRune(r)
			capitalizeNext = true
			continue
		}
		if capitalizeNext {
			builder.WriteRune(unicode.ToUpper(r))
			capitalizeNext = false
		} else {
			builder.WriteRune(unicode.ToLower(r))
		}
	}

	return builder.String()
}

func replaceOriginalNamesWithMetadata(dirName, fileName, newFileName string) {
	if newFileName != fileName {
		if err := os.Rename(
			filepath.Join(musicDir, dirName, fileName),
			filepath.Join(musicDir, dirName, newFileName),
		); err != nil {
			log.Printf("случилось говно!\nне удалось переименовать файл %s\n%s", fileName, err)
		}
	}
}

func writeMetadataSongNamesToFile(dirName, fileName string) (string, error) {
	filePtr, err := os.Open(filepath.Join(musicDir, dirName, fileName))
	if err != nil {
		// log.Printf("случилось говно!\nне удалось открыть файл %s\n%s", fileName, err)
		return "", err
	}

	metaData, err := tag.ReadFrom(filePtr)
	filePtr.Close()
	if err != nil {
		// log.Printf("случилось говно!\nне удалось получить метаданные файла %s\n%s", file.Name(), err)
		return "", err
	}

	songNumber, _ := metaData.Track()
	songAuthor := normalizeArtist(metaData.Artist())
	songTitle := metaData.Title()

	fileName = fmt.Sprintf("%02d - %s - %s", songNumber, songAuthor, songTitle)
	return filepath.Join(dirName, fileName), nil
}

func workWithDirectory(dirName string, waitG *sync.WaitGroup) {
	defer waitG.Done()
	var buf bytes.Buffer

	if *modeFlag == 0 {
		return
	}

	files, err := os.ReadDir(filepath.Join(musicDir, dirName))
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		itsOk.Store(false)
		return
	}

	for _, file := range files {
		ext := strings.ToLower(filepath.Ext(file.Name()))
		if !file.IsDir() && (ext == ".mp3" || ext == ".m4a" || ext == ".flac") {
			newFileName := ""
			if *modeFlag == 1 {
				newFileName, err = writeMetadataSongNamesToFile(dirName, file.Name())
				if err != nil {
					log.Printf("случилось говно!\n%s", err)
					continue
				}
				newFileName += ext
			} else if *modeFlag == 2 {
				newFileName = filepath.Join(dirName, file.Name())
			} else if *modeFlag == 3 {
				newFileName, err = writeMetadataSongNamesToFile(dirName, file.Name())
				if err != nil {
					log.Printf("случилось говно!\n%s", err)
					continue
				}
				newFileName += ext
				replaceOriginalNamesWithMetadata(dirName, file.Name(), newFileName)
			}

			buf.WriteString(newFileName)
			buf.WriteByte('\n')
		}
	}

	if buf.Len() == 0 {
		return
	}

	file, err := os.OpenFile(filepath.Join(musicDir, creatingFileName), os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		itsOk.Store(false)
		return
	}

	defer file.Close()

	_, err = file.Write(buf.Bytes())
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		itsOk.Store(false)
		return
	}
}

func main() {
	timeStart := time.Now()
	var timeSpent time.Duration

	flag.Parse()
	if *modeFlag < 0 || *modeFlag > 3 {
		log.Printf("все говно, переделывай!\nневерный аргумент для флага mode: %d (допустимо 0..3)\n", *modeFlag)
		os.Exit(1)
	}

	if *modeFlag == 0 {
		err := checkDuplicates()
		if err != nil {
			log.Printf("все говно, переделывай\n%s", err)
			os.Exit(1)
		}
		log.Print("проверка прошла успешно")
		os.Exit(0)
	}

	itsOk.Store(true)

	if *modeFlag == 1 || *modeFlag == 3 {
		creatingFileName = "meta_song_names.txt"
	} else if *modeFlag == 2 {
		creatingFileName = "orig_song_names.txt"
	}
	if err := os.WriteFile(filepath.Join(musicDir, creatingFileName), nil, 0644); err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		itsOk.Store(false)
		os.Exit(1)
	}

	wg := &sync.WaitGroup{}

	dirs, err := os.ReadDir(musicDir)
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		itsOk.Store(false)
		os.Exit(1)
	}

	for _, dir := range dirs {
		if dir.IsDir() && strings.HasPrefix(dir.Name(), "downloaded_music_") {
			wg.Add(1)
			go workWithDirectory(dir.Name(), wg)
		}
	}

	wg.Wait()

	if itsOk.Load() {
		log.Print("ну типа ок, да")
	}

	timeSpent = time.Since(timeStart)
	log.Printf("время работы: %v", timeSpent)
}
