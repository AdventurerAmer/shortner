package main

import (
	"os"

	workerv1 "github.com/AdventurerAmer/shortner/cmd/worker/v1"
)

func main() {
	os.Exit(workerv1.Run())
}
