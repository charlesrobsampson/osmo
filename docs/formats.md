# What each format gives

osmo reads one kind of thing, a `doc.Document`: words in order, with sentences,
paragraphs, a tree of headings and blocks shown whole. Each format fills in as much
of that as it has.

| | Plain text | Markdown | JSON, JSONC | EPUB book | Conversation |
|---|---|---|---|---|---|
| Chosen by | any other name | `.md`, `.markdown` | `.json`, `.jsonc`; no extension when it parses | `.epub`; any file that starts like a book | `--follow`, or turn markers |
| Headings | none | `#` levels | keys, array items | table of contents, then the chapters' own | one per turn |
| Nesting | none | by level | by depth, to level 6 | by the table of contents, to level 6 | turns are level 1 |
| Tables, code, images | no | blocks | no | blocks | no |
| Title and author | no | no | no | `Document.Title`, `Author` | no |
| Comments | no | no | read as text | no | no |
| Remarks (`Note`) | no | no | when it is not valid JSON | when parts of the book were skipped | no |
| Limits | 64 MiB | 64 MiB | 64 MiB | 64 MiB file; 256 MiB unpacked and 20,000 files, settable by a host | 64 MiB |

## Markdown inline HTML

Inline HTML that Markdown allows (`<br>`, `<kbd>`, `<b>`, `<sub>` and the like,
and comments) is read as before: `<br>` is a space, the others give their text.
Any other inline tag, such as `<request>` or `</id>`, is text and its angle
brackets are kept as a word's own characters. HTML blocks (a `<div>` on its own
lines) are still left out.

## EPUB

- **Reads with** `archive/zip` and `encoding/xml` only. Chapter markup is read as
  XML that knows the usual HTML entities and forgives what is not well formed.
- **Order and tree.** Chapters follow the spine. Titles and nesting come from
  `toc.ncx`, else the `nav` document, else the headings in the chapters, else one
  section per spine item titled by its `<title>` or file name. An entry that points
  at an `id` inside a file splits that file there. A chapter's own headings nest
  below its entry; one that repeats the entry's title is the entry, not a second
  heading. A chapter the contents does not list reads under the entry before it.
- **Text.** Paragraphs, list items, quotes, line breaks and footnote links read as
  text. Emphasis and other inline markup is dropped. `head`, `script`, `style` and
  `svg` text is skipped.
- **Blocks.** A table, a `pre` (or a `code` standing alone) and an `img` (or an
  `image` in an svg cover page) are blocks. A spine item that is a picture is an
  image block too; any other spine item that is not text is skipped.
- **Pictures** are unpacked on demand, never while the book is read, and only to a
  place the host chooses. osmo puts them under `cache/epub` in its state directory,
  named by hashes, 32 MiB at most each.
- **Skipped, never fatal.** A missing or unreadable file, an image that is not in
  the book or is remote, a table of contents entry for a file that is not in the
  spine, and markup that stops making sense are counted in `Note`.
- **Refused.** A book that unpacks past the limits, an archive entry whose name
  would leave its folder (`../x`, `/x`), and a book with encrypted content (DRM;
  scrambled fonts do not count).
- **Not read:** media overlays, fixed layouts and landmarks.
