package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io/fs"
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

var musicDir = "/sdcard/Music/downloaded_music"
var dirsPrefix = "downloaded_music_"

var isCheckFailed atomic.Bool

var modeFlag = flag.Int("mode", 0, "режимы работы программы:\n0 - режим проверки дубликатов\n1 - создаст файл с именами песен из метаданных\n2 - создаст файл с оригинальными именами песен\n3 - переименует песни именами, полученными из метаданных")

var creatingFileName string

func sanitizeFileName(name string) string {
	replacer := strings.NewReplacer(
		"/", "-",
		"\x00", "",
		"\n", " ",
		"\r", " ",
		"\"", "-",
		"*", "-",
		":", "-",
		"<", "-",
		">", "-",
		"?", "-",
		"\\", "-",
		"|", "-",
	)

	return replacer.Replace(name)
}

func changeMusicDir() error {
	fmt.Printf("введите путь до папки, в которой хранится музыка или файлы с музыкой\nпуть по дефолту %s.: ", musicDir)
	scanner := bufio.NewScanner(os.Stdin)
	if ok := scanner.Scan(); !ok {
		return errors.New("ошибка ввода")
	}

	path := scanner.Text()
	if path == "" {
		fmt.Println("введенный путь пуст. выбрана дефолтная папка")
		return nil
	}

	info, err := os.Stat(path)
	if err == nil && info.IsDir() {
		musicDir = path
	} else {
		return errors.New("некорректный путь! проверьте существование вводимого пути!")
	}

	return nil
}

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
	if name == "SDI" || name == "OZ" || name == "Tony MacAlpine" {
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

func replaceOriginalNameWithMetadata(dirName, fileName, newFileName, ext string) {
	if newFileName != fileName && !strings.EqualFold(newFileName, fileName) {
		if err := os.Rename(
			filepath.Join(musicDir, dirName, fileName),
			filepath.Join(musicDir, dirName, newFileName),
		); err != nil {
			log.Printf("случилось говно!\nне удалось переименовать файл %s\n%s", fileName, err)
		}
	} else if newFileName != fileName && strings.EqualFold(newFileName, fileName) {
		if err := os.Rename(
			filepath.Join(musicDir, dirName, fileName),
			filepath.Join(musicDir, dirName, "temp"),
		); err != nil {
			log.Printf("случилось говно!\nне удалось переименовать файл %s\n%s", fileName, err)
			return
		}
		if err := os.Rename(
			filepath.Join(musicDir, dirName, "temp"),
			filepath.Join(musicDir, dirName, newFileName),
		); err != nil {
			log.Printf("случилось говно!\nне удалось переименовать файл %s\n%s", fileName, err)
		}
	}
}

func checkFileForRename(dirName, fileName, newFileName string) bool {
	if strings.EqualFold(newFileName, fileName) {
		return true
	}

	_, err := os.Lstat(filepath.Join(musicDir, dirName, newFileName))
	return errors.Is(err, fs.ErrNotExist)
}

func writeMetadataSongName(dirName, fileName string) (string, error) {
	filePtr, err := os.Open(filepath.Join(musicDir, dirName, fileName))
	if err != nil {
		return "", err
	}

	metaData, err := tag.ReadFrom(filePtr)
	filePtr.Close()
	if err != nil {
		return "", err
	}

	songNumber, _ := metaData.Track()
	songAuthor := normalizeArtist(metaData.Artist())
	songTitle := metaData.Title()

	fileName = fmt.Sprintf("%02d - %s - %s", songNumber, songAuthor, songTitle)
	fileName = sanitizeFileName(fileName)
	return fileName, nil
}

func checkBeforeRename(dirName string, waitG *sync.WaitGroup) {
	defer waitG.Done()

	files, err := os.ReadDir(filepath.Join(musicDir, dirName))
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		return
	}

	for _, file := range files {
		ext := strings.ToLower(filepath.Ext(file.Name()))
		if !file.IsDir() && (ext == ".mp3" || ext == ".m4a" || ext == ".flac") {
			newFileName := ""
			newFileName, err = writeMetadataSongName(dirName, file.Name())
			if err != nil {
				log.Printf("случилось говно!\n%s", err)
				isCheckFailed.Store(true)
				continue
			}

			newFileName += ext
			if ok := checkFileForRename(dirName, file.Name(), newFileName); !ok {
				log.Printf("файл %s не может быть переименован в %s, в папке %s", file.Name(), newFileName, dirName)
				isCheckFailed.Store(true)
				continue
			}
		}
	}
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
		return
	}

	for _, file := range files {
		ext := strings.ToLower(filepath.Ext(file.Name()))
		if !file.IsDir() && (ext == ".mp3" || ext == ".m4a" || ext == ".flac") {
			newFileName := ""
			if *modeFlag == 1 {
				newFileName, err = writeMetadataSongName(dirName, file.Name())
				if err != nil {
					log.Printf("случилось говно!\n%s", err)
					continue
				}
				newFileName = filepath.Join(dirName, newFileName) + ext
			} else if *modeFlag == 2 {
				newFileName = filepath.Join(dirName, file.Name())
			} else if *modeFlag == 3 {
				newFileName, err = writeMetadataSongName(dirName, file.Name())
				if err != nil {
					log.Printf("случилось говно!\n%s", err)
					continue
				}
				newFileName += ext
				replaceOriginalNameWithMetadata(dirName, file.Name(), newFileName, ext)
				newFileName = filepath.Join(dirName, newFileName)
			}
			if *modeFlag != 3 {
				buf.WriteString(newFileName)
				buf.WriteByte('\n')
			}
		}
	}

	if buf.Len() == 0 {
		return
	}

	file, err := os.OpenFile(filepath.Join(musicDir, creatingFileName), os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		return
	}

	defer file.Close()

	_, err = file.Write(buf.Bytes())
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		return
	}
}

func main() {
	flag.Parse()
	if *modeFlag < 0 || *modeFlag > 3 {
		log.Printf("все говно, переделывай!\nневерный аргумент для флага mode: %d (допустимо 0..3)\n", *modeFlag)
		os.Exit(1)
	}

	isCheckFailed.Store(false)

	if *modeFlag == 0 {
		err := checkDuplicates()
		if err != nil {
			log.Printf("все говно, переделывай\n%s", err)
			os.Exit(1)
		}
		log.Print("проверка прошла успешно")
		return
	}

	if err := changeMusicDir(); err != nil {
		log.Printf("не получилось поменять директорию!\n%s", err)
	}

	if *modeFlag == 1 {
		creatingFileName = "meta_song_names.txt"
	} else if *modeFlag == 2 {
		creatingFileName = "orig_song_names.txt"
	}

	if *modeFlag == 1 || *modeFlag == 2 {
		if err := os.WriteFile(filepath.Join(musicDir, creatingFileName), nil, 0644); err != nil {
			log.Printf("все говно, переделывай!\n%s", err)
			os.Exit(1)
		}
	}

	wg := &sync.WaitGroup{}

	dirs, err := os.ReadDir(musicDir)
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		os.Exit(1)
	}

	if *modeFlag == 3 {
		for _, dir := range dirs {
			if dir.IsDir() && strings.HasPrefix(dir.Name(), dirsPrefix) {
				wg.Add(1)
				go checkBeforeRename(dir.Name(), wg)
			}
		}
		wg.Wait()

		if isCheckFailed.Load() {
			log.Print("нет возможности безопасно переименовать все файлы. разрешите конфликты вручную")
			os.Exit(1)
		}

		fmt.Print("вы точно хотите переименовать названия файлов? [y/N]: ")

		scanner := bufio.NewScanner(os.Stdin)
		if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != "y" {
			log.Print("переименование отменено")
			return
		}
	}

	timeStart := time.Now()
	defer func() {
		log.Printf("время работы: %v", time.Since(timeStart))
	}()

	for _, dir := range dirs {
		if dir.IsDir() && strings.HasPrefix(dir.Name(), dirsPrefix) {
			wg.Add(1)
			go workWithDirectory(dir.Name(), wg)
		}
	}

	wg.Wait()
}
