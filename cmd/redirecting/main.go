package main

import (
	"os"

	redirectingv1 "github.com/AdventurerAmer/shortner/cmd/redirecting/v1"
)

func main() {
	os.Exit(redirectingv1.Run())
}
