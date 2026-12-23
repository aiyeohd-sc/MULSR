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

var musicDir = "/sdcard/Music/downloaded_music"
var dirsPrefix = "downloaded_music_"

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

func workWithDirectory(dirName string, waitG *sync.WaitGroup, ctx context.Context) {
	defer waitG.Done()
	var origBuf bytes.Buffer
	var metaBuf bytes.Buffer
	var buf bytes.Buffer

	files, err := os.ReadDir(filepath.Join(musicDir, dirName))
	if err != nil {
		fmt.Printf("не удалось прочитать данные из директории: [%s]\n%s", filepath.Join(musicDir, dirName), err)
		return
	}

	for _, file := range files {
		select {
		case <-ctx.Done():
			return
		default:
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
						fmt.Printf("не удалось прочитать метаданные файла %s\n%s", filepath.Join(dirName, file.Name()), err)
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
						fmt.Printf("не удалось прочитать метаданные файла %s\n%s", filepath.Join(dirName, file.Name()), err)
						continue
					}

					newFileName += ext

					replaceOriginalName(dirName, file.Name(), newFileName, ext)
				case 4:
					if err := normalizeMetadata(musicDir, dirName, file.Name()); err != nil {
						fmt.Printf("ошибка при нормализации метаданных файла %s!\n%s", filepath.Join(dirName, file.Name()), err)
						continue
					}

					if err := changeMetadata(musicDir, dirName, file.Name(), &searchTags, &changeTags, *printFlag); err != nil {
						fmt.Printf("ошибка при изменении метаданных файла %s\n%s", filepath.Join(dirName, file.Name()), err)
						continue
					}
				}
			}
		}
	}

	if *modeFlag == 1 {
		if err := writeToFile(justSongNamesFile, buf); err != nil {
			fmt.Printf("ошибка при записи в файл %s\n%s", justSongNamesFile, err)
			return
		}
	}

	if *modeFlag == 2 {
		if err := writeToFile(creatingOrigFileName, origBuf); err != nil {
			fmt.Printf("ошибка при записи в файл %s\n%s", creatingOrigFileName, err)
			return
		}
		if err := writeToFile(creatingMetaFileName, metaBuf); err != nil {
			fmt.Printf("ошибка при записи в файл %s\n%s", creatingMetaFileName, err)
			return
		}
	}
}

func changeDefaults(scanner *bufio.Scanner) error {
	var err error

	musicDir, err = changeMusicDir(scanner, musicDir)
	if err != nil {
		return err
	}

	dirsPrefix, err = changeDirsPrefix(scanner, dirsPrefix)
	if err != nil {
		return err
	}

	return nil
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

func runChecks(wg *sync.WaitGroup, scanner *bufio.Scanner) error {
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

	dirs, err := os.ReadDir(musicDir)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	fmt.Println("запуск проверки на переименование")

	for _, dir := range dirs {
		if dir.IsDir() && strings.HasPrefix(dir.Name(), dirsPrefix) {
			wg.Add(1)
			go checkBeforeRename(musicDir, dir.Name(), wg, ctx)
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

func main() {
	scanner := bufio.NewScanner(os.Stdin)
	flag.Parse()
	switch *modeFlag {
	case 0:
		fmt.Println("программа не работает без заданных флагов")
		return
	case 1:
		if !*defaultFlag {
			if err := changeDefaults(scanner); err != nil {
				fmt.Printf("не удалось поменять musicDir [%s] и dirsPrefix [%s]\n%s ", musicDir, dirsPrefix, err)
				os.Exit(1)
			}
		}

		if err := os.WriteFile(filepath.Join(musicDir, justSongNamesFile), nil, 0644); err != nil {
			fmt.Printf("не удалось создать файл [%s]\n%s", justSongNamesFile, err)
			os.Exit(1)
		}

	case 2:
		if !*defaultFlag {
			if err := changeDefaults(scanner); err != nil {
				fmt.Printf("не удалось поменять musicDir [%s] и dirsPrefix [%s]\n%s ", musicDir, dirsPrefix, err)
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
		if !*defaultFlag {
			if err := changeDefaults(scanner); err != nil {
				fmt.Printf("не удалось поменять musicDir [%s] и dirsPrefix [%s]\n%s ", musicDir, dirsPrefix, err)
				os.Exit(1)
			}
		}

		isCheckFailed.Store(false)

		if err := runChecks(&wg, scanner); err != nil {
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
		if !*defaultFlag {
			if err := changeDefaults(scanner); err != nil {
				fmt.Printf("не удалось поменять musicDir [%s] и dirsPrefix [%s]\n%s ", musicDir, dirsPrefix, err)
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

	dirs, err := os.ReadDir(musicDir)
	if err != nil {
		fmt.Printf("не удалось прочитать данные из директории: [%s]\n%s", musicDir, err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	fmt.Println("программа начала свое выполнение")
	timeStart := time.Now()
	defer func() {
		fmt.Printf("время работы: %v\n", time.Since(timeStart))
	}()

	for _, dir := range dirs {
		if dir.IsDir() && strings.HasPrefix(dir.Name(), dirsPrefix) {
			wg.Add(1)
			go workWithDirectory(dir.Name(), &wg, ctx)
		}
	}

	wg.Wait()

	ctxErr := ctx.Err()
	stop()

	if ctxErr != nil {
		fmt.Println("\nоперация прервана пользователем")
	}
}
