package main

import (
	"embed"
	"fmt"
	"os"

	"github.com/Arjunsharmahehe/recv/internal/receive"
)

//go:embed LICENSE THIRD_PARTY_LICENSES
var licenses embed.FS

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--licenses" {
		for _, name := range []string{"LICENSE", "THIRD_PARTY_LICENSES"} {
			data, _ := licenses.ReadFile(name)
			fmt.Println(string(data))
		}
		return
	}
	receive.Run()
}
