package main

import (
	"os"

	analyticsv1 "github.com/AdventurerAmer/shortner/cmd/analytics/v1"
)

func main() {
	os.Exit(analyticsv1.Run())
}
