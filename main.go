package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const modeHelpText = `режимы работы программы:
1 - создаст 1 файл с оригинальными названиями файлов (без путей)
2 - создаст 2 файла: с оригинальными названиями файлов и названиями из метаданных (в отличие от --mode 1 путь к файлу из общей музыкальной директории будет записан)
3 - переименует песни именами, полученными из метаданных. перед запуском --mode 3 требуется запустить --mode 2
4 - изменение метаданных`

const printHelpText = "нужен, чтобы просто вывести все поля подходящих под фильтр файлов. работает только в --mode 4"

const defaultHelpText = "убирает интерактивный выбор директорий, подставляя дефолтные значения"

const (
	creatingOrigFileName = "orig_song_names.txt"
	creatingMetaFileName = "meta_song_names.txt"
	justSongNamesFile    = "song_names.txt"
)

var searchTags MetadataTags
var changeTags MetadataTags

var isCheckFailed atomic.Bool

var modeFlag = flag.Int("mode", 0, modeHelpText)
var printFlag = flag.Bool("print", false, printHelpText)
var defaultFlag = flag.Bool("default", false, defaultHelpText)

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

func workWithDir(musicDir, dirName string, waitG *sync.WaitGroup, ctx context.Context, skip, limit int) {
	defer waitG.Done()

	var buf1 bytes.Buffer
	var buf2 bytes.Buffer

	files, err := os.ReadDir(dirName)
	if err != nil {
		fmt.Printf("не удалось прочитать данные из директории: [%s]\n%s\n", dirName, err)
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

				if count-skip > limit {
					break
				}

				switch *modeFlag {
				case 1:
					buf1.WriteString(file.Name())
					buf1.WriteByte('\n')
				case 2:
					origFileName := ""
					metaFileName := ""

					metaFileName, err = writeMetadataSongName(dirName, file.Name())
					if err != nil {
						fmt.Printf("не удалось прочитать метаданные файла %s\n%s\n", filepath.Join(dirName, file.Name()), err)
						continue
					}

					metaFileName = filepath.Join(dirName, metaFileName) + ext
					origFileName = filepath.Join(dirName, file.Name())

					buf1.WriteString(origFileName)
					buf1.WriteByte('\n')

					buf2.WriteString(metaFileName)
					buf2.WriteByte('\n')
				case 3:
					newFileName, err := writeMetadataSongName(dirName, file.Name())
					if err != nil {
						fmt.Printf("не удалось прочитать метаданные файла %s\n%s", filepath.Join(dirName, file.Name()), err)
						continue
					}

					newFileName += ext

					replaceOriginalName(dirName, file.Name(), newFileName, ext)
				case 4:
					if err := normalizeMetadata(dirName, file.Name()); err != nil {
						fmt.Printf("ошибка при нормализации метаданных файла %s!\n%s", filepath.Join(dirName, file.Name()), err)
						continue
					}

					if err := changeMetadata(dirName, file.Name(), &searchTags, &changeTags, *printFlag); err != nil {
						fmt.Printf("ошибка при изменении метаданных файла %s\n%s", filepath.Join(dirName, file.Name()), err)
						continue
					}
				}
			}
		}
	}
	switch *modeFlag {
	case 1:
		if err := writeToFile(musicDir, justSongNamesFile, buf1); err != nil {
			fmt.Printf("ошибка при записи в файл %s\n%s", justSongNamesFile, err)
			return
		}
	case 2:
		if err := writeToFile(musicDir, creatingOrigFileName, buf1); err != nil {
			fmt.Printf("ошибка при записи в файл %s\n%s", creatingOrigFileName, err)
			return
		}
		if err := writeToFile(musicDir, creatingMetaFileName, buf2); err != nil {
			fmt.Printf("ошибка при записи в файл %s\n%s", creatingMetaFileName, err)
			return
		}
	}
}

func pickWhatToChange(scanner *bufio.Scanner) error {
	fmt.Println("выберите, по каким полям метаданных будут искаться песни для совпадения")
	if err := searchTags.fillMetadataTags(scanner); err != nil {
		return err
	}
	if !*printFlag {
		fmt.Println()
		fmt.Println("выберите, какие поля изменятся, и введите данные для изменения")
		if err := changeTags.fillMetadataTags(scanner); err != nil {
			return err
		}
	}

	fmt.Print("вы точно хотите поменять метаданные файлов? [y/N]: ")

	if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != "y" {
		return fmt.Errorf("отмена изменений метаданных")
	}

	return nil
}

func runChecks(wg *sync.WaitGroup, scanner *bufio.Scanner, musicDir string, maxDepth int) error {
	ok, err := checkDuplicates(false, filepath.Join(musicDir, creatingOrigFileName), scanner)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("есть дубликаты в %s", filepath.Join(musicDir, creatingOrigFileName))
	}

	ok, err = checkDuplicates(false, filepath.Join(musicDir, creatingMetaFileName), scanner)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("есть дубликаты в %s", filepath.Join(musicDir, creatingMetaFileName))
	}

	dirs, err := findDirs(musicDir, maxDepth)
	if err != nil {
		fmt.Printf("не удалось получить список директорий\n%s", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	fmt.Println("запуск проверки на переименование")

	for dir, count := range dirs {
		if count == 0 {
			continue
		}

		countGoroutines := (count + 499) / 500
		filesPerGoroutine := (count + countGoroutines - 1) / countGoroutines

		skip := 0
		for i := range countGoroutines {
			skip = i * filesPerGoroutine
			wg.Add(1)
			go checkBeforeRename(dir, wg, ctx, skip, filesPerGoroutine)
		}
	}

	wg.Wait()

	ctxErr := ctx.Err()
	stop()

	if ctxErr != nil {
		return ctxErr
	}

	if isCheckFailed.Load() {
		return fmt.Errorf("нет возможности безопасно переименовать все файлы. разрешите конфликты вручную")
	}

	fmt.Print("вы точно хотите переименовать названия файлов? [y/N]: ")

	return nil
}

func findDirs(root string, maxDepth int) (map[string]int, error) {
	dirs := make(map[string]int)

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		depth := 0
		if rel != "." {
			depth = strings.Count(rel, string(os.PathSeparator)) + 1
		}

		if depth > maxDepth {
			fmt.Printf("директория %s не будет учитываться. слишком большой уровень вложенности", path)
			return filepath.SkipDir
		}

		files, err := os.ReadDir(path)
		if err != nil {
			return err
		}

		count := 0
		for _, file := range files {
			if isMusicFile(file, strings.ToLower(filepath.Ext(file.Name()))) {
				count++
			}
		}

		dirs[path] = count
		return nil
	})

	return dirs, err
}

func main() {
	var err error
	maxDepth := 10
	scanner := bufio.NewScanner(os.Stdin)
	musicDir := "/sdcard/Music/downloaded_music"

	flag.Parse()
	switch *modeFlag {
	case 0:
		fmt.Println("программа не работает без заданных флагов")
		return
	case 1:
		if *defaultFlag {
			fmt.Printf("выбрана дефолтная директория: [%s]\n", musicDir)
		} else {
			musicDir, err = changeMusicDir(scanner, musicDir)
			if err != nil {
				fmt.Printf("не удалось поменять musicDir [%s]\n%s\n", musicDir, err)
				os.Exit(1)
			}
		}

		if err := os.WriteFile(filepath.Join(musicDir, justSongNamesFile), nil, 0644); err != nil {
			fmt.Printf("не удалось создать файл [%s]\n%s", justSongNamesFile, err)
			os.Exit(1)
		}
	case 2:
		if *defaultFlag {
			fmt.Printf("выбрана дефолтная директория: [%s]\n", musicDir)
		} else {
			musicDir, err = changeMusicDir(scanner, musicDir)
			if err != nil {
				fmt.Printf("не удалось поменять musicDir [%s]\n%s\n", musicDir, err)
				os.Exit(1)
			}
		}

		if err := os.WriteFile(filepath.Join(musicDir, creatingOrigFileName), nil, 0644); err != nil {
			fmt.Printf("не удалось создать файл [%s]\n%s", creatingOrigFileName, err)
			os.Exit(1)
		}
		if err := os.WriteFile(filepath.Join(musicDir, creatingMetaFileName), nil, 0644); err != nil {
			fmt.Printf("не удалось создать файл [%s]\n%s", creatingMetaFileName, err)
			os.Exit(1)
		}
	case 3:
		if *defaultFlag {
			fmt.Printf("выбрана дефолтная директория: [%s]\n", musicDir)
		} else {
			musicDir, err = changeMusicDir(scanner, musicDir)
			if err != nil {
				fmt.Printf("не удалось поменять musicDir [%s]\n%s\n", musicDir, err)
				os.Exit(1)
			}
		}

		isCheckFailed.Store(false)

		if err := runChecks(&wg, scanner, musicDir, maxDepth); err != nil {
			if errors.Is(err, context.Canceled) {
				fmt.Println("проверка прервана")
				os.Exit(130)
			}

			fmt.Printf("проверка перед переименованием завершилась неуспешно\n%s", err)
			os.Exit(1)
		}

		if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != "y" {
			fmt.Println("переименование отменено")
			return
		}
	case 4:
		if *defaultFlag {
			fmt.Printf("выбрана дефолтная директория: [%s]\n", musicDir)
		} else {
			musicDir, err = changeMusicDir(scanner, musicDir)
			if err != nil {
				fmt.Printf("не удалось поменять musicDir [%s]\n%s\n", musicDir, err)
				os.Exit(1)
			}
		}

		if err := pickWhatToChange(scanner); err != nil {
			fmt.Printf("не удалось выбрать изменения в метаданных\n%s", err)
			os.Exit(1)
		}
	default:
		fmt.Printf("неверный аргумент для флага mode: %d (допустимо 0..4)\n", *modeFlag)
		os.Exit(1)
	}

	fmt.Println("идет обход директорий...")

	dirs, err := findDirs(musicDir, maxDepth)
	if err != nil {
		fmt.Printf("не удалось получить список директорий\n%s", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	fmt.Println("программа начала основную работу")
	timeStart := time.Now()
	defer func() {
		fmt.Printf("время работы: %v\n", time.Since(timeStart))
	}()

	for dir, count := range dirs {
		if count == 0 {
			continue
		}

		countGoroutines := (count + 499) / 500
		filesPerGoroutine := (count + countGoroutines - 1) / countGoroutines

		skip := 0
		for i := range countGoroutines {
			skip = i * filesPerGoroutine
			wg.Add(1)
			go workWithDir(musicDir, dir, &wg, ctx, skip, filesPerGoroutine)
		}
	}

	wg.Wait()

	ctxErr := ctx.Err()
	stop()

	if ctxErr != nil {
		fmt.Println("\nоперация прервана пользователем")
	}
}
