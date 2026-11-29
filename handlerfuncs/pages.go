package handlerfuncs

import (
	"github.com/ShashankRaoCoding/kumo"
	"github.com/ShashankRaoCoding/tsuki/globals"
	"net/http"
)

func init() {
	// index
	globals.PATHS["/"] = indexHandler
	globals.PATHS["/index"] = indexHandler
	globals.PATHS["/index.html"] = indexHandler
}

func indexHandler(w http.ResponseWriter, r *http.Request) {
	// serve the index.html file
	kumo.ServeFromEmbed(w, r, globals.FS, "static/pages/index.html", nil)
}
