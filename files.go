package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/simonhull/audiometa"
)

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
			fmt.Printf("не удалось переименовать файл %s\n%s", fileName, err)
		}
	} else if newFileName != fileName && strings.EqualFold(newFileName, fileName) {
		if err := os.Rename(
			filepath.Join(musicDir, dirName, fileName),
			filepath.Join(musicDir, dirName, "temp"),
		); err != nil {
			fmt.Printf("не удалось переименовать файл %s\n%s", fileName, err)
			return
		}
		if err := os.Rename(
			filepath.Join(musicDir, dirName, "temp"),
			filepath.Join(musicDir, dirName, newFileName),
		); err != nil {
			fmt.Printf("не удалось переименовать файл %s\n%s", fileName, err)
		}
	}
}

func normalizeMetadata(musicDir, dirName, fileName string) error {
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

func changeMetadata(musicDir, dirName, fileName string, mSearch, mChange *MetadataTags, flag bool) error {
	path := filepath.Join(musicDir, dirName, fileName)

	return audiometa.Write(path, func(f *audiometa.File) error {
		// checks
		if mSearch.AlbumArtist != nil && *mSearch.AlbumArtist != f.Tags.AlbumArtist {
			return nil
		}
		if mSearch.Artist != nil && *mSearch.Artist != f.Tags.Artist {
			return nil
		}
		if mSearch.Title != nil && *mSearch.Title != f.Tags.Title {
			return nil
		}
		if mSearch.Album != nil && *mSearch.Album != f.Tags.Album {
			return nil
		}
		if mSearch.TrackTotal != nil && *mSearch.TrackTotal != f.Tags.TrackTotal {
			return nil
		}
		if mSearch.TrackNumber != nil && *mSearch.TrackNumber != f.Tags.TrackNumber {
			return nil
		}
		if mSearch.Year != nil && *mSearch.Year != f.Tags.Year {
			return nil
		}

		if flag {
			fmt.Printf("-----------------------------------\nAlbumArtist: %s\nArtist: %s\nTitle: %s\nAlbum: %s\nTrackTotal: %d\nTrackNumber: %d\nYear: %d\n", f.Tags.AlbumArtist, f.Tags.Artist, f.Tags.Title, f.Tags.Album, f.Tags.TrackTotal, f.Tags.TrackNumber, f.Tags.Year)
			return nil
		}

		// changes
		if mChange.AlbumArtist != nil && *mChange.AlbumArtist != f.Tags.AlbumArtist {
			f.Tags.AlbumArtist = *mChange.AlbumArtist
		}
		if mChange.Artist != nil && *mChange.Artist != f.Tags.Artist {
			f.Tags.Artist = *mChange.Artist
		}
		if mChange.Title != nil && *mChange.Title != f.Tags.Title {
			f.Tags.Title = *mChange.Title
		}
		if mChange.Album != nil && *mChange.Album != f.Tags.Album {
			f.Tags.Album = *mChange.Album
		}
		if mChange.TrackTotal != nil && *mChange.TrackTotal != f.Tags.TrackTotal {
			f.Tags.TrackTotal = *mChange.TrackTotal
		}
		if mChange.TrackNumber != nil && *mChange.TrackNumber != f.Tags.TrackNumber {
			f.Tags.TrackNumber = *mChange.TrackNumber
		}
		if mChange.Year != nil && *mChange.Year != f.Tags.Year {
			f.Tags.Year = *mChange.Year
		}
		if mChange.Artwork != nil {
			return f.ReplaceArtwork(audiometa.Artwork{
				Data: *mChange.Artwork,
				Type: audiometa.ArtworkFrontCover,
			})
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
