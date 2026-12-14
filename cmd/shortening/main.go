package main

import (
	"os"

	shorteningv1 "github.com/AdventurerAmer/shortner/cmd/shortening/v1"
)

func main() {
	os.Exit(shorteningv1.Run())
}
