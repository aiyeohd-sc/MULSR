package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type MetadataTags struct {
	Artwork     *[]byte
	AlbumArtist *string
	Artist      *string
	Title       *string
	Album       *string
	TrackTotal  *int
	TrackNumber *int
	Year        *int
}

func printMenu() string {
	return fmt.Sprintln("[0] - AlbumArtist\n[1] - Artist\n[2] - Title\n[3] - Album\n[4] - TrackTotal\n[5] - TrackNumber\n[6] - Year\n[7] - Artwork\n[?] - list\n[n, next] - закончить выбор")
}

func changeDirsPrefix(scanner *bufio.Scanner, dirsPrefix string) (string, error) {
	fmt.Printf("введите префикс. папки, в названии которых будет этот префикс, будут проверены\nВНИМАНИЕ! ВЫ ВВОДИТЕ КАСТОМНЫЙ ПРЕФИКС, ЕСЛИ ЕГО НЕТ, ПРОГРАММА ПРОСТО ОТРАБОТАЕТ ВПУСТУЮ, ПРОВЕРИТЬ НА ЭТАПЕ ВВОДА НИКАК НЕЛЬЗЯ\nпо дефолту [%s]: ", dirsPrefix)

	if ok := scanner.Scan(); !ok {
		return "", inpErr
	}

	path := scanner.Text()
	if path == "" {
		fmt.Printf("введенный путь пуст. выбран дефолтный префикс: [%s]\n\n", dirsPrefix)
		return dirsPrefix, nil
	}

	dirsPrefix = path
	fmt.Printf("программой будут проверены подпапки с префиксом: [%s]\n\n", dirsPrefix)

	return dirsPrefix, nil
}

func changeMusicDir(scanner *bufio.Scanner, musicDir string) (string, error) {
	fmt.Printf("введите путь до папки, в которой хранится музыка или файлы с музыкой\nпуть по дефолту [%s]: ", musicDir)

	if ok := scanner.Scan(); !ok {
		return "", inpErr
	}

	path := scanner.Text()
	if path == "" {
		fmt.Printf("введенный путь пуст. выбрана дефолтная папка: [%s]\n\n", musicDir)
		return musicDir, nil
	}

	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}

		path = filepath.Join(home, path[2:])
	}

	info, err := os.Stat(path)
	if err == nil && info.IsDir() {
		musicDir = path
		fmt.Printf("выбрана папка: [%s]\n\n", musicDir)
	} else {
		return "", invalidPath
	}

	return musicDir, nil
}

func (m *MetadataTags) fillMetadataTags(scanner *bufio.Scanner) error {
	fmt.Println(printMenu())

	retry := true
	for retry {
		fmt.Print("> ")
		if ok := scanner.Scan(); !ok {
			return inpErr
		}

		switch scanner.Text() {
		case "0":
			fmt.Print("введите AlbumArtist: ")
			if ok := scanner.Scan(); !ok {
				return inpErr
			}

			newAlbumArtist := scanner.Text()

			m.AlbumArtist = &newAlbumArtist
		case "1":
			fmt.Print("введите Artist: ")
			if ok := scanner.Scan(); !ok {
				return inpErr
			}

			newArtist := scanner.Text()

			m.Artist = &newArtist
		case "2":
			fmt.Print("введите Title: ")
			if ok := scanner.Scan(); !ok {
				return inpErr
			}

			newTitle := scanner.Text()

			m.Title = &newTitle
		case "3":
			fmt.Print("введите Album: ")
			if ok := scanner.Scan(); !ok {
				return inpErr
			}

			newAlbum := scanner.Text()

			m.Album = &newAlbum
		case "4":
			fmt.Print("введите TrackTotal: ")
			if ok := scanner.Scan(); !ok {
				return inpErr
			}

			newTrackTotal, err := strconv.Atoi(scanner.Text())
			if err != nil {
				return err
			}

			m.TrackTotal = &newTrackTotal
		case "5":
			fmt.Print("введите TrackNumber: ")
			if ok := scanner.Scan(); !ok {
				return inpErr
			}

			newTrackNumber, err := strconv.Atoi(scanner.Text())
			if err != nil {
				return err
			}

			m.TrackNumber = &newTrackNumber
		case "6":
			fmt.Print("введите Year: ")
			if ok := scanner.Scan(); !ok {
				return inpErr
			}

			newYear, err := strconv.Atoi(scanner.Text())
			if err != nil {
				return err
			}

			m.Year = &newYear
		case "7":
			fmt.Print("ввудите путь до нового Artwork: ")
			if ok := scanner.Scan(); !ok {
				return inpErr
			}

			newArtworkPath := scanner.Text()

			artwork, err := os.ReadFile(newArtworkPath)
			if err != nil {
				return err
			}

			m.Artwork = &artwork
		case "?":
			printMenu()
		case "n", "next":
			retry = false
		}
	}

	return nil
}
