// Package render decides how a word is drawn in each read mode.
//
// Ticker lays a few words either side of the current one on a line, with the
// current word on the pivot column, and Scroll turns that vertical: one word per
// row, the current word on a fixed row and every word's pivot on the pivot
// column. Without color the current word is wrapped in [ ] in both.
//
// Pivot puts the pivot letter on a fixed column, highlighted, and PivotLines adds
// guide marks above and below it; Center centers the plain word. Widths are in
// terminal cells (go-runewidth, ambiguous width counted as narrow). A zero Style
// gives plain text with no escape codes, which is the path for terminals without color.
package render
