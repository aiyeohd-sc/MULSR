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

	"github.com/simonhull/audiometa"
)

const helpText = `режимы работы программы:
0 - режим проверки на дублирующиеся строки в файле
1 - создаст 1 файл с оригинальными названиями файлов (без путей)
2 - создаст 2 файла: с оригинальными названиями файлов и названиями из метаданных (в отличие от --mode 1 путь к файлу из общей музыкальной директории будет записан)
3 - переименует песни именами, полученными из метаданных. перед запуском --mode 3 требуется запустить --mode 2
4 - нормализует имена исполнителей в метаданных`

const (
	creatingOrigFileName = "orig_song_names.txt"
	creatingMetaFileName = "meta_song_names.txt"
	justSongNamesFile    = "song_names.txt"
)

var musicDir = "/sdcard/Music/downloaded_music"
var dirsPrefix = "downloaded_music_"

var isCheckFailed atomic.Bool

var modeFlag = flag.Int("mode", 0, helpText)

var wg sync.WaitGroup

func sanitizeFileName(name string) string {
	replacer := strings.NewReplacer(
		"/", "-",
		"\x00", "",
		"\n", " ",
		"\r", " ",
		"\"", "",
		"*", " ",
		":", "",
		"<", " ",
		">", " ",
		"?", "",
		"\\", "-",
		"|", "-",
	)

	return replacer.Replace(name)
}

func changeDirsPrefix(scanner *bufio.Scanner) error {
	fmt.Printf("введите префикс. папки, в названии которых будет этот префикс, будут проверены\nВНИМАНИЕ! ВЫ ВВОДИТЕ КАСТОМНЫЙ ПРЕФИКС, ЕСЛИ ЕГО НЕТ, ПРОГРАММА ПРОСТО ОТРАБОТАЕТ ВПУСТУЮ, ПРОВЕРИТЬ НА ЭТАПЕ ВВОДА НИКАК НЕЛЬЗЯ\nпо дефолту [%s]: ", dirsPrefix)

	if ok := scanner.Scan(); !ok {
		return errors.New("ошибка ввода")
	}

	path := scanner.Text()
	if path == "" {
		log.Printf("введенный путь пуст. выбран дефолтный префикс: [%s]", dirsPrefix)
		return nil
	}

	dirsPrefix = path
	log.Printf("программой будут проверены подпапки с префиксом [%s]", dirsPrefix)

	return nil
}

func changeMusicDir(scanner *bufio.Scanner) error {
	fmt.Printf("введите путь до папки, в которой хранится музыка или файлы с музыкой\nпуть по дефолту [%s]: ", musicDir)

	if ok := scanner.Scan(); !ok {
		return errors.New("ошибка ввода")
	}

	path := scanner.Text()
	if path == "" {
		log.Print("введенный путь пуст. выбрана дефолтная папка")
		return nil
	}

	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}

		path = filepath.Join(home, path[2:])
	}

	info, err := os.Stat(path)
	if err == nil && info.IsDir() {
		musicDir = path
		log.Printf("выбрана папка [%s]", musicDir)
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

func checkDuplicates(needInp bool, fileName string) (bool, error) {
	noDuplicates := true
	if needInp {
		inptScan, err := scanInput()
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

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := scanner.Text()

		if seen[line] {
			noDuplicates = false
			fmt.Println(line)
			continue
		}

		seen[line] = true
	}

	if err := scanner.Err(); err != nil {
		return false, err
	}

	if noDuplicates {
		log.Printf("в файле %s дубликатов нет", fileName)
	} else {
		log.Printf("в файле %s дубликаты есть", fileName)
	}
	return noDuplicates, nil
}

func normalizeArtist(name string) string {
	if name == "SDI" || name == "OZ" || name == "Tony MacAlpine" || name == "NME" {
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
		} else if r == '.' {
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

func replaceOriginalName(dirName, fileName, newFileName, ext string) {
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

func changeMetadata(dirName, fileName string) error {
	path := filepath.Join(musicDir, dirName, fileName)

	return audiometa.Write(path, func(f *audiometa.File) error {
		normalizedArtist := normalizeArtist(f.Tags.Artist)
		normalizedAlbumArtist := normalizeArtist(f.Tags.AlbumArtist)
		if normalizedArtist != f.Tags.Artist {
			f.Tags.Artist = normalizedArtist
		}
		if normalizedAlbumArtist != f.Tags.AlbumArtist {
			f.Tags.AlbumArtist = normalizedAlbumArtist
		}
		return nil
	})
}

func writeMetadataSongName(dirName, fileName string) (string, error) {
	file, err := audiometa.Open(filepath.Join(musicDir, dirName, fileName))
	if err != nil {
		return "", err
	}
	defer file.Close()

	songNumber := file.Tags.TrackNumber
	songAuthor := normalizeArtist(file.Tags.Artist)
	songTitle := file.Tags.Title

	fileName = fmt.Sprintf("%02d. %s - %s", songNumber, songAuthor, songTitle)
	fileName = sanitizeFileName(fileName)
	return fileName, nil
}

func checkBeforeRename(dirName string, waitG *sync.WaitGroup) {
	defer waitG.Done()

	files, err := os.ReadDir(filepath.Join(musicDir, dirName))
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		isCheckFailed.Store(true)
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
	var origBuf bytes.Buffer
	var metaBuf bytes.Buffer
	var buf bytes.Buffer

	files, err := os.ReadDir(filepath.Join(musicDir, dirName))
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		return
	}

	for _, file := range files {
		ext := strings.ToLower(filepath.Ext(file.Name()))
		if !file.IsDir() && (ext == ".mp3" || ext == ".m4a" || ext == ".flac") {
			switch *modeFlag {
			case 1:
				fileName := file.Name()

				buf.WriteString(fileName)
				buf.WriteByte('\n')
			case 2:
				origFileName := ""
				metaFileName := ""

				metaFileName, err = writeMetadataSongName(dirName, file.Name())
				if err != nil {
					log.Printf("случилось говно!\n%s", err)
					continue
				}

				metaFileName = filepath.Join(dirName, metaFileName) + ext
				origFileName = filepath.Join(dirName, file.Name())

				origBuf.WriteString(origFileName)
				origBuf.WriteByte('\n')

				metaBuf.WriteString(metaFileName)
				metaBuf.WriteByte('\n')
			case 3:
				newFileName, err := writeMetadataSongName(dirName, file.Name())
				if err != nil {
					log.Printf("случилось говно!\n%s", err)
					continue
				}

				newFileName += ext

				replaceOriginalName(dirName, file.Name(), newFileName, ext)
			case 4:
				if err := changeMetadata(dirName, file.Name()); err != nil {
					log.Printf("случилось говно!\n%s", err)
					continue
				}
			}
		}
	}

	if *modeFlag == 1 {
		if err := writeToFile(justSongNamesFile, buf); err != nil {
			log.Printf("все говно, переделывай!\n%s", err)
			return
		}
	}

	if *modeFlag == 2 {
		if err := writeToFile(creatingOrigFileName, origBuf); err != nil {
			log.Printf("все говно, переделывай!\n%s", err)
			return
		}
		if err := writeToFile(creatingMetaFileName, metaBuf); err != nil {
			log.Printf("все говно, переделывай!\n%s", err)
			return
		}
	}
}

func writeToFile(fileName string, buf bytes.Buffer) error {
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

func changeDefaults() error {
	scanner := bufio.NewScanner(os.Stdin)

	if err := changeMusicDir(scanner); err != nil {
		return err
	}
	if err := changeDirsPrefix(scanner); err != nil {
		return err
	}

	return nil
}

func runChecks(wg *sync.WaitGroup) error {
	ok, err := checkDuplicates(false, filepath.Join(musicDir, creatingOrigFileName))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("есть дубликаты в %s", filepath.Join(musicDir, creatingOrigFileName))
	}

	ok, err = checkDuplicates(false, filepath.Join(musicDir, creatingMetaFileName))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("случилось говно!\nесть дубликаты в %s", filepath.Join(musicDir, creatingOrigFileName))
	}

	dirs, err := os.ReadDir(musicDir)
	if err != nil {
		return err
	}

	for _, dir := range dirs {
		if dir.IsDir() && strings.HasPrefix(dir.Name(), dirsPrefix) {
			wg.Add(1)
			go checkBeforeRename(dir.Name(), wg)
		}
	}
	wg.Wait()

	if isCheckFailed.Load() {
		return fmt.Errorf("нет возможности безопасно переименовать все файлы. разрешите конфликты вручную")
	}

	fmt.Print("вы точно хотите переименовать названия файлов? [y/N]: ")

	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != "y" {
		return fmt.Errorf("переименование отменено")
	}

	return nil
}

func main() {
	flag.Parse()
	switch *modeFlag {
	case 0:
		ok, err := checkDuplicates(true, "")
		if err != nil {
			log.Printf("все говно, переделывай\n%s", err)
			os.Exit(1)
		}
		if ok {
			log.Print("проверка прошла успешно")
		} else {
			log.Print("есть дубликаты!")
		}

		os.Exit(0)
	case 1:
		if err := changeDefaults(); err != nil {
			log.Printf("все говно, переделывай!\n%s", err)
			os.Exit(1)
		}

		if err := os.WriteFile(filepath.Join(musicDir, justSongNamesFile), nil, 0644); err != nil {
			log.Printf("все говно, переделывай!\n%s", err)
			os.Exit(1)
		}

	case 2:
		if err := changeDefaults(); err != nil {
			log.Printf("все говно, переделывай!\n%s", err)
			os.Exit(1)
		}

		if err := os.WriteFile(filepath.Join(musicDir, creatingOrigFileName), nil, 0644); err != nil {
			log.Printf("все говно, переделывай!\n%s", err)
			os.Exit(1)
		}
		if err := os.WriteFile(filepath.Join(musicDir, creatingMetaFileName), nil, 0644); err != nil {
			log.Printf("все говно, переделывай!\n%s", err)
			os.Exit(1)
		}

	case 3:
		if err := changeDefaults(); err != nil {
			log.Printf("все говно, переделывай!\n%s", err)
			os.Exit(1)
		}

		isCheckFailed.Store(false)

		if err := runChecks(&wg); err != nil {
			log.Printf("все говно, переделывай!\n%s", err)
			os.Exit(1)
		}

	case 4:
		if err := changeDefaults(); err != nil {
			log.Printf("все говно, переделывай!\n%s", err)
			os.Exit(1)
		}

	default:
		log.Printf("все говно, переделывай!\nневерный аргумент для флага mode: %d (допустимо 0..4)\n", *modeFlag)
		os.Exit(1)
	}

	dirs, err := os.ReadDir(musicDir)
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		os.Exit(1)
	}

	timeStart := time.Now()
	defer func() {
		log.Printf("время работы: %v", time.Since(timeStart))
	}()

	for _, dir := range dirs {
		if dir.IsDir() && strings.HasPrefix(dir.Name(), dirsPrefix) {
			wg.Add(1)
			go workWithDirectory(dir.Name(), &wg)
		}
	}

	wg.Wait()
}
