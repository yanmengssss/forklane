package export

import (
	_ "embed"
	"strings"
)

//go:embed player_template.html
var playerTemplate string

//go:embed player.js
var playerScript string

// renderHTML fills the reference cinema template with one project's frozen data.
func renderHTML(story, media, config []byte) []byte {
	replacer := strings.NewReplacer(
		"__FORKLANE_STORY__", string(story),
		"__FORKLANE_MEDIA__", string(media),
		"__FORKLANE_CONFIG__", string(config),
		"__FORKLANE_PLAYER__", playerScript,
	)
	return []byte(replacer.Replace(playerTemplate))
}
