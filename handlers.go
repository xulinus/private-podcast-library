package main

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/template"
	"time"

	"github.com/gorilla/mux"
)

type CatalogueCard struct {
	Author  string `xml:"channel>managingEditor"`
	Title   string `xml:"channel>title"`
	Artwork string `xml:"channel>image>url"`
}

type BookCatalogueTemplate struct {
	Author  string
	Title   string
	Link    string
	Artwork string
	Id      int
}

func makeHttpServer() *http.Server {
	if len(ROOT_URL) == 0 {
		log.Fatal("ROOT_URL not set")
	}

	r := mux.NewRouter().StrictSlash(true)

	// serve css and js files
	for _, fileType := range []string{"css", "js"} {
		r.PathPrefix("/" + fileType + "/").
			Handler(http.StripPrefix("/"+fileType, nonListFileServer(http.FileServer(http.Dir("resources/"+fileType+"/")))))
	}

	BASE_PATH := "/{uuid}/"

	r.HandleFunc("/", serveLoginHandler)
	r.HandleFunc("/logout", logout)
	r.HandleFunc("/cookie", cookiePolicy)
	r.HandleFunc(BASE_PATH, requireValidUser(serveCatalogueHandler))
	r.HandleFunc(BASE_PATH+"{book}"+"/", requireValidUser(serveBookHandler))
	r.HandleFunc(BASE_PATH+"{book}/{filename:.+mp3}", requireValidUser(serveMP3Handler))
	r.HandleFunc(
		BASE_PATH+"{book}/{filename:.+\\.(?i)(?:jpg|jpeg|png|gif|webp|svg|bmp|tiff)}",
		requireValidUser(serveImageHandler),
	)

	return &http.Server{
		Addr:    ":" + HTTP_PORT,
		Handler: r,
	}
}

func shutdownHttpServer(srv *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("server shutdown error: %v", err)
	}
}

func serveLoginHandler(w http.ResponseWriter, r *http.Request) {
	// if we have a uuid cookie set, treat the user as logged in
	cookie, err := r.Cookie("uuid")
	if err != nil && !errors.Is(err, http.ErrNoCookie) {
		log.Println("serveLoginHandler, r.Cookie: ", err)
		return
	} else if !errors.Is(err, http.ErrNoCookie) {
		if len(cookie.Value) > 0 {
			url := fmt.Sprintf("%s/%s/", ROOT_URL, cookie.Value)
			http.Redirect(w, r, url, http.StatusFound)
			return
		}
	}

	// tracks if there is an error logging in
	data := struct {
		LoginError bool
	}{
		LoginError: false,
	}

	if r.Method == "POST" {
		err := r.ParseForm()
		if err != nil {
			log.Println("serveLoginHandler, ParseForm: ", err)
			return
		}

		user := r.PostFormValue("user")
		pass := r.PostFormValue("pass")
		uuid, err := validatePassword(user, pass)
		if err != nil {
			if err == ErrUserNotFound || err == ErrPasswordsNotMatch {
				data.LoginError = true
			} else {
				log.Println("serveLoginHandler, validatePassword: ", err)
				return
			}
		}

		// i.e. the user validated
		if len(uuid) > 0 {
			cookie := http.Cookie{
				Name:     "uuid",
				Value:    uuid,
				MaxAge:   0,
				Secure:   true,
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
			}

			// set the cookie and redirect the use to the logged in page
			http.SetCookie(w, &cookie)
			url := fmt.Sprintf("%s/%s/", ROOT_URL, cookie.Value)
			http.Redirect(w, r, url, http.StatusFound)

		}
	}

	templ := template.Must(template.ParseFiles("templates/login.html"))
	err = templ.Execute(w, data)
	if err != nil {
		log.Println("serveLoginHandler, execute template: ", err)
		return
	}
}

func serveCatalogueHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	uuid := vars["uuid"]

	// check if the user cookie is set and if we have the
	// the same uuid in the url, otherwise send user to login page
	logoutUrl := fmt.Sprintf("%s/logout", ROOT_URL)
	cookie, err := r.Cookie("uuid")
	if err != nil && !errors.Is(err, http.ErrNoCookie) {
		log.Println("serveCatalogueHandler, r.Cookie: ", err)
		return
	} else if errors.Is(err, http.ErrNoCookie) {
		http.Redirect(w, r, logoutUrl, http.StatusFound)
		return
	}

	// if we havea cookie
	if !errors.Is(err, http.ErrNoCookie) {
		if cookie.Value != uuid {
			http.Redirect(w, r, logoutUrl, http.StatusFound)
			return
		}
	}

	catalogue := os.DirFS(CATALOGUE_PATH)
	booksInCatalogue, err := fs.ReadDir(catalogue, ".")
	if err != nil {
		log.Println("serveCatalogueHandler, read catalogue: ", err)
		return
	}

	data := struct {
		Books     []BookCatalogueTemplate
		SiteTitle string
	}{}

	data.SiteTitle = SITE_TITLE

	for i, book := range booksInCatalogue {
		catalogueCard, err := getCatlCatalogueCard(book.Name())
		if err != nil {
			log.Println("serveCatalogueHandler, get catalogue card: ", err)
		}

		link := makePodcastLink(uuid, book.Name())
		artworkLink := insertUuidInUrl(catalogueCard.Artwork, uuid)
		artworkLink = insertRootUrlInUrl(artworkLink)

		d := BookCatalogueTemplate{
			Author:  catalogueCard.Author,
			Title:   catalogueCard.Title,
			Link:    link,
			Artwork: artworkLink,
			Id:      i,
		}
		data.Books = append(data.Books, d)
	}

	// sort books alphabetically by title
	slices.SortFunc(data.Books, func(a, b BookCatalogueTemplate) int {
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})

	templ := template.Must(template.ParseFiles("templates/catalogue.html"))
	err = templ.Execute(w, data)
	if err != nil {
		log.Println("serveCatalogueHandler, execute template: ", err)
		return
	}
}

func getCatlCatalogueCard(book string) (CatalogueCard, error) {
	f, err := os.ReadFile(fmt.Sprintf("%s/%s/feed.rss", CATALOGUE_PATH, book))
	if err != nil {
		return CatalogueCard{}, err
	}

	var catalogueCard CatalogueCard
	err = xml.Unmarshal(f, &catalogueCard)
	if err != nil {
		return CatalogueCard{}, nil
	}

	// remove parentheses that is in the managingEditor field in the rss feed
	catalogueCard.Author = strings.Replace(catalogueCard.Author, "(", "", -1)
	catalogueCard.Author = strings.Replace(catalogueCard.Author, ")", "", -1)
	catalogueCard.Author = strings.TrimSpace(catalogueCard.Author)

	return catalogueCard, nil
}

func insertUuidInUrl(url, uuid string) string {
	return strings.Replace(url, "{{.UUID}}", uuid, -1)
}

func insertRootUrlInUrl(url string) string {
	return strings.Replace(url, "{{.ROOT_URL}}", ROOT_URL, -1)
}

func makePodcastLink(uuid, book string) string {
	// remove protocol if it exists
	url := strings.Replace(ROOT_URL, "http://", "", -1)
	url = strings.Replace(url, "https://", "", -1)

	return fmt.Sprintf("%s/%s/%s/", url, uuid, book)
}

func serveBookHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	book := vars["book"]
	uuid := vars["uuid"]

	bookFeedFilePath := fmt.Sprintf("%s/%s/feed.rss", CATALOGUE_PATH, book)
	if _, err := os.Stat(bookFeedFilePath); os.IsNotExist(err) {
		http.Error(w, "Book not found", http.StatusNotFound)
		return
	}

	data := struct {
		UUID     string
		FilePath string
		ROOT_URL string
	}{
		UUID:     uuid,
		FilePath: uuid + "/" + book,
		ROOT_URL: ROOT_URL,
	}

	feedTmpl := template.Must(template.ParseFiles(bookFeedFilePath))

	w.Header().Set("content-type", "application/rss+xml")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	feedTmpl.Execute(w, data)
}

func cookiePolicy(w http.ResponseWriter, r *http.Request) {
	f, err := os.ReadFile("resources/cookies.txt")
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		log.Println("cookiePolicy, readFile: ", err)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=86400")

	_, err = w.Write(f)
	if err != nil {
		log.Println("cookiePolicy, write: ", err)
		return
	}
}

func logout(w http.ResponseWriter, r *http.Request) {
	// creat an unset cookie (i.e. MaxAge -1)
	cookie := http.Cookie{
		Name:   "uuid",
		Value:  "uuid",
		MaxAge: -1,
	}

	http.SetCookie(w, &cookie)
	http.Redirect(w, r, ROOT_URL, http.StatusFound)
}

func serveMP3Handler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	book := vars["book"]
	filename := vars["filename"]

	filePath := filepath.Join(SHELF_PATH, book, filename)

	// Check if the requested file is an mp3
	if !strings.HasSuffix(strings.ToLower(filename), ".mp3") {
		http.Error(w, "Only MP3 files are supported", http.StatusBadRequest)
		return
	}

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "audio/mpeg")
	w.Header().Set("Accept-Ranges", "bytes")

	http.ServeFile(w, r, filePath)
}

func serveImageHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	book := vars["book"]
	filename := vars["filename"]

	filePath := filepath.Join(CATALOGUE_PATH, book, filename)

	ext := strings.ToLower(filepath.Ext(filename))

	contentTypes := map[string]string{
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".png":  "image/png",
		".gif":  "image/gif",
		".webp": "image/webp",
		".svg":  "image/svg+xml",
		".bmp":  "image/bmp",
		".tiff": "image/tiff",
	}

	// check if supported image type is requested
	contentType, ok := contentTypes[ext]
	if !ok {
		http.Error(w, "Unsupported image type", http.StatusUnsupportedMediaType)
		return
	}

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", contentType)

	http.ServeFile(w, r, filePath)
}

// check if a uuid for an existing user has been provided
func requireValidUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uuid := mux.Vars(r)["uuid"]

		if _, ok := users[uuid]; !ok {
			http.Redirect(w, r, ROOT_URL, http.StatusFound)
			return
		}

		next(w, r)
	}
}

func nonListFileServer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}

		next.ServeHTTP(w, r)
	})
}
