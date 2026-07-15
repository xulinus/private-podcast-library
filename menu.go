package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
)

var menuItems = []string{
	"Terminate program",
	"Index shelf",
	"Add user",
	"Delete user",
	"Change password",
}

func menu() {
	for {
		cmd := exec.Command("clear")
		cmd.Stdout = os.Stdout
		err := cmd.Run()
		if err != nil {
			log.Fatal(err)
		}

		if !args["no-http"].(bool) {
			fmt.Println("HTTP server running on port:", HTTP_PORT)
			fmt.Println("Root URL: ", ROOT_URL)
			fmt.Println()
		}

		var choice int
		printMenu()
		fmt.Println()

		err = errors.New("")
		for err != nil {
			fmt.Print("Select option: ")
			_, err = fmt.Scan(&choice)
			if err != nil {
				fmt.Println("Incorrect option")
			}
			fmt.Println()
		}

		// terminate the program
		if choice == 0 {
			break
		}

		// do the menu stuff
		menuChoice(choice)

		fmt.Print("\nPress [ENTER] to proceed.")
		fmt.Scanln()
	}
}

func printMenu() {
	for i, item := range menuItems {
		if i > 0 {
			fmt.Printf("%d. %s\n", i, item)
		}
	}

	fmt.Printf("0. %s\n", menuItems[0])
}

func menuChoice(choice int) {
	// choice 0 is handled outside of the function

	if choice == 1 {
		catalogue := os.DirFS(CATALOGUE_PATH)
		shelf := os.DirFS(SHELF_PATH)
		indexShelf(catalogue, shelf)
	}

	if choice >= 2 && choice <= 4 {
		var err error

		var username string
		fmt.Print("Username: ")
		fmt.Scanln(&username)

		if choice == 2 {
			err = addUser(username)
		}

		if choice == 3 {
			err = delUser(username)
		}

		if choice == 4 {
			err = changePassword(username)
		}

		if err != nil {
			if err == ErrPasswordsNotMatch || err == ErrUserNotFound || err == ErrUserExists {
				fmt.Println(err)
			} else {
				log.Println(err)
			}
		}

		// only save the file if no errors
		if err == nil {
			err = saveUsersFile(users)
			if err != nil {
				log.Println(err)
			}
		}
	}
}
