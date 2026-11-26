// Package keys holds keymaps and presets, rebinding, clash detection and hold
// detection.
//
// A feature declares its Action constants and default bindings in its own file
// and registers them from init (see tree.go). Home is built from the registered
// features, so adding one changes no existing file. Register does not stop a
// clash: the first feature by name keeps the key, and TestNoFeatureClashes
// fails.
package keys
