// tsuki is a local web app for your own data. So far: notes.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/ShashankRaoCoding/kumo"
	"github.com/ShashankRaoCoding/tsuki/store"
	"github.com/ShashankRaoCoding/tsuki/ui"
)

func main() {
	log.SetFlags(0)
	if err := serve(); err != nil {
		log.Fatal("tsuki: ", err)
	}
}

func serve() error {
	path := flag.String("db", "", "database file (default: $TSUKI_DB, else tsuki.db in your user config folder)")
	addr := flag.String("addr", "127.0.0.1:8407", "listen address (use 127.0.0.1:0 for any free port)")
	open := flag.Bool("open", true, "open tsuki in a browser")
	flag.Parse()
	if flag.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flag.Arg(0))
	}

	file, err := dbPath(*path)
	if err != nil {
		return err
	}
	st, err := store.Open(file)
	if err != nil {
		return err
	}
	defer st.Close()

	s, err := kumo.New(*addr)
	if err != nil {
		return err
	}
	u, err := ui.New(st, s.Logger)
	if err != nil {
		return err
	}
	u.Routes(s)

	s.Logger.Printf("tsuki: data in %s, open %s", file, s.URL())
	if *open {
		openURL(s.URL())
	}
	return s.Start()
}

// dbPath is where the data lives. The default is outside any project folder,
// so your data can't be committed by accident.
func dbPath(asked string) (string, error) {
	if asked == "" {
		asked = os.Getenv("TSUKI_DB")
	}
	if asked != "" {
		return asked, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "tsuki")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "tsuki.db"), nil
}

func openURL(u string) {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", u)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		c = exec.Command("xdg-open", u)
	}
	_ = c.Start()
}
