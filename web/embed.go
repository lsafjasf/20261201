package web

import "embed"

// Files contains the native HTML, CSS and JavaScript served by the application.
//
//go:embed index.html app.js styles.css
var Files embed.FS
