package main

import (
	"os"

	authv1 "github.com/AdventurerAmer/shortner/cmd/auth/v1"
)

func main() {
	os.Exit(authv1.Run())
}
