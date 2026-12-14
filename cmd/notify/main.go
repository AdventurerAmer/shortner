package main

import (
	"embed"
	"html/template"
	"os"

	notifyv1 "github.com/AdventurerAmer/shortner/cmd/notify/v1"
)

//go:embed templates/*.html
var templatesFS embed.FS

func main() {
	templates := template.Must(template.ParseFS(templatesFS, "templates/*.html"))
	os.Exit(notifyv1.Run(templates))
}
