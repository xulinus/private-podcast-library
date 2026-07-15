package main

import (
	"flag"
)

func getArgs() map[string]any {
	noIndex := flag.Bool("no-index", false, "Set flag to skip indexing on startup")
	noHttp := flag.Bool("no-http", false, "Set flag to not run http-server")
	noMenu := flag.Bool("no-menu", false, "Set flag to disable in program menu")
	user := flag.String("user", "", "Set user to take action for")
	addUser := flag.Bool("add-user", false, "Add new user to database")
	delUser := flag.Bool("del-user", false, "Delete user --user from the database")
	changePassword := flag.Bool("change-password", false, "Change password for --user")

	flag.Parse()

	return map[string]any{
		"no-index":        *noIndex,
		"no-http":         *noHttp,
		"no-menu":         *noMenu,
		"user":            *user,
		"add-user":        *addUser,
		"del-user":        *delUser,
		"change-password": *changePassword,
	}
}
