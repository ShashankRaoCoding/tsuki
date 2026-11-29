package main

import (
	"embed"
	"fmt"
	"github.com/ShashankRaoCoding/kumo"
	"github.com/ShashankRaoCoding/tsuki/globals/net"
	"github.com/ShashankRaoCoding/tsuki/globals/fs"
	"log"
	_ "github.com/ShashankRaoCoding/tsuki/handlerfuncs"
	"path/filepath"
)

//go:embed static
var FS embed.FS

func init() {
	fs.FS = FS
}

func main() {
	var err error

	// create kumo
	dbPath := fmt.Sprintf("%s/.tsuki.db", filepath.Dir(fs.BINARYPATH))
	s, err := kumo.New(
		kumo.WithDBPath(dbPath),
	)
	if err != nil {
		log.Println(err.Error())
	}

	// start kumo
	log.Println(s.Listener.Addr())

	s.Paths = net.PATHS

	s.Start()

}
