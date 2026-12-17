package main

import (
	"bytes"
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

// const  musicDir = "/home/aiyeohd/music/downloaded_music"

// var mutex sync.Mutex
var itsOk atomic.Bool

func normalizeArtist(name string) string {
	/*
		words := strings.Fields(strings.ToLower(name))

		for i, word := range words {
			runes := []rune(word)
			if len(runes) > 0 {
				runes[0] = unicode.ToUpper(runes[0])
			}
			words[i] = string(runes)
		}

		return strings.Join(words, " ")
	*/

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

func readSongNamesFromDirectory(dirName string, waitG *sync.WaitGroup) {
	defer waitG.Done()
	var buf bytes.Buffer

	files, err := os.ReadDir(filepath.Join(musicDir, dirName))
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		itsOk.Store(false)
		return
	}

	for _, file := range files {
		ext := strings.ToLower(filepath.Ext(file.Name()))
		if !file.IsDir() && (ext == ".mp3" || ext == ".m4a" || ext == ".flac") {
			filePtr, err := os.Open(filepath.Join(musicDir, dirName, file.Name()))
			if err != nil {
				log.Printf("случилось говно!\nне удалось открыть файл %s\n%s", file.Name(), err)

				continue
			}

			metaData, err := tag.ReadFrom(filePtr)
			filePtr.Close()

			if err != nil {
				log.Printf("случилось говно!\nне удалось получить метаданные файла %s\n%s", file.Name(), err)
				continue
			}

			songNumber, _ := metaData.Track()
			songAuthor := normalizeArtist(metaData.Artist())
			// songAuthor := metaData.Artist()
			songTitle := metaData.Title()

			newFileName := fmt.Sprintf("%02d - %s - %s%s", songNumber, songAuthor, songTitle, ext)

			/*

				if newFileName != file.Name() {
					os.Rename(
						filepath.Join(musicDir, dirName, file.Name()),
						filepath.Join(musicDir, dirName, newFileName)
					)
					if err != nil {
						log.Printf("случилось говно!\nне удалось переименовать файл %s\n%s", file.Name(), err)
						continue
				}

			*/

			buf.WriteString(newFileName)
			buf.WriteByte('\n')
		}
	}
	if buf.Len() == 0 {
		return
	}

	// mutex.Lock()
	// defer mutex.Unlock()

	file, err := os.OpenFile(filepath.Join(musicDir, "song_names.txt"), os.O_WRONLY|os.O_APPEND, 0644)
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
	itsOk.Store(true)

	timeStart := time.Now()
	var timeSpent time.Duration

	if err := os.WriteFile(filepath.Join(musicDir, "song_names.txt"), nil, 0644); err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		itsOk.Store(false)
		return
	}

	wg := &sync.WaitGroup{}

	dirs, err := os.ReadDir(musicDir)
	if err != nil {
		log.Printf("все говно, переделывай!\n%s", err)
		itsOk.Store(false)
		return
	}

	for _, dir := range dirs {
		if dir.IsDir() && strings.HasPrefix(dir.Name(), "downloaded_music_") {
			wg.Add(1)
			go readSongNamesFromDirectory(dir.Name(), wg)
		}
	}

	wg.Wait()

	if itsOk.Load() {
		log.Print("ну ок, да")
	}

	timeSpent = time.Since(timeStart)
	log.Printf("время работы: %v", timeSpent)
}
