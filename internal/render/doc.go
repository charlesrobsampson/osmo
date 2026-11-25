// Package render decides how a word is drawn in each read mode.
//
// Pivot puts the pivot letter on a fixed column, highlighted, and PivotLines adds
// guide marks above and below it; Center centers the plain word. Widths are in
// terminal cells (go-runewidth, ambiguous width counted as narrow). A zero Style
// gives plain text with no escape codes, which is the path for terminals without color.
package render
