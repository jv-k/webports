// Command wordmark writes the README's wordmark as an SVG on stdout.
// scripts/screenshots.sh turns it into img/wordmark-dark.png and
// img/wordmark-light.png. Pass "light" for the darker stops that read on a
// white page.
//
//	go run ./cmd/wordmark [dark | light] > wordmark.svg
package main

import (
	"fmt"
	"os"

	"github.com/jv-k/webports/internal/brand"
)

// main writes the dark variant unless the first argument is "light".
func main() {
	dark := !(len(os.Args) > 1 && os.Args[1] == "light")
	fmt.Print(brand.SVG(dark))
}
