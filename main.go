// MCGA parses what you copy and keeps a searchable clipboard history.
package main

import (
	"log"

	"github.com/jimyag/mcga/internal/app"
)

// version is set by builds other than mygo's, which tells the app its own.
var version string

func main() {
	if err := app.Run(version); err != nil {
		log.Fatal(err)
	}
}
