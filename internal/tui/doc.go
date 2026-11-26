// Package tui is the Bubble Tea model and its panes: reader, tree, stats, keys, peek
// and search list.
//
// Adding a feature: the feature owns one file here and one in internal/keys.
// In internal/keys it registers its actions and default bindings. Here it calls
// register from init with the pieces it needs, all optional: the handlers for
// its actions, a key handler that sees keys before the keymap, a modal check, a
// side column, a reader body, a status heading or line, and a sync step run
// after every message. Render, key, status and Update only walk the registered
// features in name order, so a feature that has to run before another must be
// named to sort before it. State goes in a new Model field, or for a feature
// that should not touch model.go in Model.ext through ext and setExt. Add the
// feature's keys to its own README section; TestREADMEListsEveryBinding fails
// when a bound key is missing there.
package tui
