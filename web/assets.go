package webassets

import "embed"

// Files contains the self-contained browser application.
//
//go:embed index.html styles.css app.js
var Files embed.FS
