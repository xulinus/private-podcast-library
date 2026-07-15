package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

var (
	SHELF_PATH     = os.Getenv("SHELF_PATH")
	CATALOGUE_PATH = os.Getenv("CATALOGUE_PATH")
	ROOT_URL       = os.Getenv("ROOT_URL")
	HTTP_PORT      = os.Getenv("HTTP_PORT")
	UUID_NAMESPACE = "c139a8df-f55a-4170-a2e9-90920777500e"
	USER_FILE      = os.Getenv("USER_FILE")
	users          map[string]User
	usernameIndex  map[string]string
	args           map[string]any
	SITE_TITLE     = os.Getenv("SITE_TITLE")
)

func init() {
	if len(SHELF_PATH) == 0 {
		SHELF_PATH = "library/shelf"
	}
	if len(CATALOGUE_PATH) == 0 {
		CATALOGUE_PATH = "library/catalogue"
	}
	if len(HTTP_PORT) == 0 {
		HTTP_PORT = "80"
	}
	if len(USER_FILE) == 0 {
		USER_FILE = "users.json"
	}
	if len(SITE_TITLE) == 0 {
		SITE_TITLE = "Podcast Library"
	}

	args = getArgs()

	if !args["no-index"].(bool) {
		catalogue := os.DirFS(CATALOGUE_PATH)
		shelf := os.DirFS(SHELF_PATH)
		indexShelf(catalogue, shelf)
	}

	var err error
	users, usernameIndex, err = loadUsersFromFile()
	if err != nil {
		log.Panic(fmt.Errorf("Failed to load users file: ", err))
	}
}

func main() {
	if len(args["user"].(string)) > 0 {
		var err error
		username := args["user"].(string)

		if args["change-password"].(bool) {
			err = changePassword(username)
		}

		if args["del-user"].(bool) {
			err = delUser(username)
		}

		if err != nil {
			if err == ErrPasswordsNotMatch || err == ErrUserNotFound {
				fmt.Println(err)
			} else {
				log.Println(err)
			}
		}

		if err == nil {
			err = saveUsersFile(users)
			if err != nil {
				log.Println(err)
			}
		}
	}

	if args["add-user"].(bool) {
		fmt.Println("Adding new user")

		var username string
		fmt.Print("Username: ")
		_, err := fmt.Scanln(&username)
		if err != nil {
			log.Println(err)
			return
		}

		err = addUser(username)
		if err != nil {
			log.Println(err)
			return
		}

		err = saveUsersFile(users)
		if err != nil {
			log.Println(err)
			return
		}

	}

	var wg sync.WaitGroup
	errCh := make(chan error, 2)
	httpServer := makeHttpServer()

	if !args["no-http"].(bool) {
		wg.Add(1)
		go func() {
			log.Printf("HTTP server listening on port: %s\nRoot url: %s", HTTP_PORT, ROOT_URL)
			defer wg.Done()
			err := httpServer.ListenAndServe()
			if err != nil && err != http.ErrServerClosed {
				errCh <- fmt.Errorf("Http server: %w", err)
			}
		}()
	}

	if !args["no-menu"].(bool) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			menu()
			if !args["no-http"].(bool) {
				shutdownHttpServer(httpServer)
			}
		}()
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Fatal(err)
	case <-done:
	case sig := <-sigCh:
		log.Printf("received %s, shutting down", sig)
		if !args["no-http"].(bool) {
			shutdownHttpServer(httpServer)
		}
	}
}
