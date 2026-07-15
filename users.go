package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/google/uuid"
	"golang.org/x/term"
)

var (
	ErrPasswordsNotMatch = errors.New("Sorry, passwords do not match")
	ErrUserExists        = errors.New("A user with that username already exists")
	ErrUserNotFound      = errors.New("User not found")
)

type User struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Salt     string `json:"salt"`
}

func loadUsersFromFile() (map[string]User, map[string]string, error) {
	f, err := os.ReadFile(USER_FILE)
	if err != nil {
		return nil, nil, err
	}

	var users map[string]User
	err = json.Unmarshal(f, &users)
	if err != nil {
		return nil, nil, err
	}

	usernameIndex := map[string]string{}
	for uuid, u := range users {
		usernameIndex[u.Username] = uuid
	}

	return users, usernameIndex, nil
}

func saveUsersFile(users map[string]User) error {
	data, err := json.MarshalIndent(users, "", "  ")
	if err != nil {
		return err
	}

	err = os.WriteFile(USER_FILE, data, 0644)
	if err != nil {
		return err
	}

	return nil
}

func addUser(username string) error {
	if len(getUserUuid(username)) > 0 {
		return ErrUserExists
	}

	// generate a new user and add it to the
	// global user array
	uuid := uuid.New().String()
	users[uuid] = User{Username: username}
	usernameIndex[username] = uuid

	// set password for new user
	err := changePassword(username)
	if err != nil {
		if err == ErrPasswordsNotMatch {
			// if the passwords to not match
			// remove user from maps
			delete(users, uuid)
			delete(usernameIndex, username)
		}
		return err
	}

	fmt.Printf("New user added: %s\n", username)

	return nil
}

func delUser(username string) error {
	uuid := getUserUuid(username)

	if len(uuid) == 0 {
		return ErrUserNotFound
	}

	delete(users, uuid)
	delete(usernameIndex, username)

	fmt.Printf("User %s(%s) deleted", username, uuid)

	return nil
}

func getUserUuid(username string) string {
	if uuid, ok := usernameIndex[username]; ok {
		return uuid
	}
	return ""
}

func makeSalt() ([]byte, error) {
	salt := make([]byte, 16)

	_, err := rand.Read(salt)
	if err != nil {
		return nil, err
	}

	return salt, nil
}

func saltPassword(password string, salt []byte) []byte {
	return append(salt, []byte(password)...)
}

func hashPassword(password string, salt []byte) [32]byte {
	return sha256.Sum256(saltPassword(password, salt))
}

func base64Encode(b []byte) string {
	return base64.StdEncoding.EncodeToString(b[:])
}

func base64Decode(s string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(s)
}

func validatePassword(username, password string) (string, error) {
	uuid := getUserUuid(username)
	if len(uuid) == 0 {
		return "", ErrUserNotFound
	}
	user := users[uuid]

	// load salt and hashed password
	salt, err := base64Decode(users[uuid].Salt)
	if err != nil {
		return "", err
	}

	// hashedPassword neeeds to be of size 32 for the comparsion to be possible
	var hashedPassword [32]byte
	decodedHashedPassword, err := base64Decode(user.Password)
	if err != nil {
		return "", err
	}
	copy(hashedPassword[:], decodedHashedPassword)

	if hashedPassword == hashPassword(password, salt) {
		return uuid, nil
	} else {
		return "", ErrPasswordsNotMatch
	}
}

func changePassword(username string) error {
	uuid := getUserUuid(username)
	if len(uuid) == 0 {
		return ErrUserNotFound
	}

	fmt.Print("New password: ")
	newPassword, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return err
	}

	fmt.Print("Retype new password: ")
	retypeNewPassword, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return err
	}

	if string(newPassword) != string(retypeNewPassword) {
		return ErrPasswordsNotMatch
	}

	salt, err := makeSalt()
	if err != nil {
		return err
	}

	user := users[uuid]
	hashedPassword := hashPassword(string(newPassword), salt)
	user.Password = base64Encode(hashedPassword[:])
	user.Salt = base64Encode(salt)
	users[uuid] = user

	fmt.Printf("Updated password for user with username: %s\n", username)
	return nil
}
