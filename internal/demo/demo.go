// Package demo holds one set of messages that says far too much, and the same
// messages rewritten.
package demo

import "embed"

// Files holds careless.json and discreet.json.
//
//go:embed careless.json discreet.json
var Files embed.FS
