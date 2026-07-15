package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dhowden/tag"
	"github.com/google/uuid"
	"github.com/gorilla/feeds"
)

var (
	ErrTitleNotFound   = errors.New("Could not find </title> in input")
	ErrArtworkNotFound = errors.New("Could not find artwork in mp3 meta data")
)

// go through the shelf and add any new books
// to the catalogue
func indexShelf(catalogue, shelf fs.FS) error {
	log.Println("Checking for new books on shelf...")

	booksInCatalogue, err := fs.ReadDir(catalogue, ".")
	if err != nil {
		return err
	}

	booksOnShelf, err := fs.ReadDir(shelf, ".")
	if err != nil {
		return err
	}

	for _, book := range booksOnShelf {
		if !book.IsDir() {
			continue
		}

		// check if there is a card for the book in the catalogue
		if !slices.ContainsFunc(booksInCatalogue, func(card fs.DirEntry) bool {
			return card.Name() == book.Name()
		}) {
			log.Println("Found new book: " + book.Name())
			log.Println("Creating book card...")
			err := makeCardForBook(book.Name())
			if err != nil {
				return err
			}
			log.Println("Created card for book: " + book.Name())
		}
	}

	log.Println("Shelf indexing done")

	return nil
}

func makeCardForBook(book string) error {
	chapters, err := fs.ReadDir(os.DirFS(SHELF_PATH), book)
	if err != nil {
		return err
	}

	// we assume that we can get all necessary parameters for the
	// book from the first chapter
	feed, err := getBookFeed(book, chapters[0].Name())
	if err != nil {
		return err
	}

	artwork, err := getArtworkFromMp3(book, chapters[0].Name())
	if err != nil {
		return err
	}

	// the url is a template from which a real url
	// will be generated when the feed is served
	url := "{{.ROOT_URL}}/{{.UUID}}/"

	feed.Image = &feeds.Image{
		Url:   url + book + "/artwork." + artwork.Ext,
		Title: feed.Title + " artwork",
		Link:  url,
	}

	// adds all the chapters as podcast episodes
	for i := len(chapters) - 1; i >= 0; i-- {
		item, err := getChapterItem(book, chapters[i].Name(), i)
		if err != nil {
			return err
		}
		feed.Add(&item)
	}

	rss, err := feed.ToRss()
	if err != nil {
		return err
	}

	rss, err = insertItunesBlock(rss)
	if err != nil {
		return err
	}

	// create the catalogue entry
	catalogueEntryPath := fmt.Sprintf("%s/%s", CATALOGUE_PATH, book)
	os.Mkdir(catalogueEntryPath, 0755)

	err = os.WriteFile(catalogueEntryPath+"/feed.rss", []byte(rss), 0644)
	if err != nil {
		return err
	}

	err = os.WriteFile(catalogueEntryPath+"/artwork."+artwork.Ext, artwork.Data, 0644)
	if err != nil {
		return err
	}

	return nil
}

func getBookFeed(book, firstChapter string) (*feeds.Feed, error) {
	filePath := filepath.Join(SHELF_PATH, book, firstChapter)

	m, err := extractMp3MetaData(filePath)
	if err != nil {
		return nil, err
	}

	feed := &feeds.Feed{
		Title:       m.Album(),
		Link:        &feeds.Link{Href: "{{.ROOT_URL}}"},
		Description: m.Album(),
		Author:      &feeds.Author{Name: m.Artist()},
		Created:     makeRSSDate(m.Year(), 0, 0),
	}

	return feed, nil
}

func getChapterItem(book, chapter string, i int) (feeds.Item, error) {
	filePath := filepath.Join(SHELF_PATH, book, chapter)

	m, err := extractMp3MetaData(filePath)
	if err != nil {
		return feeds.Item{}, err
	}

	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return feeds.Item{}, nil
	}

	episodeSlug := strings.ReplaceAll(fmt.Sprintf("%s%s", m.Artist(), m.Title()), " ", "")

	// we are converting i that comes from the index of the chapters loop
	// to be able to create a unique creation time for each ep
	// without that sorting may get borked in certain players
	minutes := i / 60
	seconds := i % 60

	item := feeds.Item{
		Title: m.Title(),
		Enclosure: &feeds.Enclosure{
			Url:    "{{.ROOT_URL}}/{{.FilePath}}/" + chapter,
			Length: fmt.Sprintf("%d", fileInfo.Size()),
			Type:   "audio/mpeg",
		},
		Author:      &feeds.Author{Name: m.Artist()},
		Description: m.Album(),
		Id:          makeEpisodeGUID(episodeSlug),
		IsPermaLink: "false",
		Created:     makeRSSDate(m.Year(), minutes, seconds),
	}

	return item, nil
}

func insertItunesBlock(xml string) (string, error) {
	const titleClose = "</title>"
	const insertion = "</title>\n    <itunes:block>yes</itunes:block>"

	idx := strings.Index(xml, titleClose)
	if idx == -1 {
		return "", ErrTitleNotFound
	}

	return xml[:idx] + insertion + xml[idx+len(titleClose):], nil
}

func extractMp3MetaData(filePath string) (tag.Metadata, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	m, err := tag.ReadFrom(f)
	if err != nil {
		return nil, err
	}

	return m, nil
}

func getArtworkFromMp3(book, chapter string) (*tag.Picture, error) {
	filePath := filepath.Join(SHELF_PATH, book, chapter)

	m, err := extractMp3MetaData(filePath)
	if err != nil {
		return nil, err
	}

	if m.Picture() == nil {
		return nil, ErrArtworkNotFound
	}

	return m.Picture(), nil
}

func makeEpisodeGUID(episodeSlug string) string {
	namespace := uuid.MustParse(UUID_NAMESPACE)

	return "urn:uuid:" + uuid.NewSHA1(namespace, []byte(episodeSlug)).String()
}

func makeRSSDate(year, minutes, seconds int) time.Time {
	return time.Date(
		year,
		time.Now().Month(),
		time.Now().Day(),
		time.Now().Hour(),
		minutes,
		seconds,
		time.Now().Nanosecond(),
		time.UTC,
	)
}
