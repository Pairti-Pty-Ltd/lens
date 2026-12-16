# Search index in the application cache

Status: proposal. Date: 2026-12-16.

Search keeps working across the open projects, and the index stops living in the process. Each project gets its own SQLite file under the application cache. The notes stay the Markdown files on disk.

## Decision

The writer still asks one question: which note matches this passage?

The palette already answers it. The open row is the title, one shortened path, and one snippet. A closed row is the title. Nothing new is drawn. The file tree, the mentions rail, and the note itself stay where they are.

For the query `assay coverage`, with the long orchard note selected and the plate map closed:

```
assay coverage
Orchard survey coverage and the seasonal planting review
grove/…/west-orchard.md
the cohort calls we will not repeat

Plate map
```

`grove/notes/orchard-survey-coverage-and-the-seasonal-planting-review-for-the-west-orchard.md` is the long path. It is cut in the middle, as it is today. The score is not shown. The second note's snippet is not shown until that row is selected.

## What is there today

One process holds one index for every open project (`internal/index.Index`). A launch walks each project, skips a note whose mtime and size are unchanged, and on any change rebuilds the posting lists for every note. The note text is not kept. Snippets reread the file. Wiki backlinks live in the same index and feed the mentions rail.

On the profiled library, what survived a collection was about 549 MB, almost all of it the term dictionary and the posting lists. The Go heap does not return that to the system promptly. Search in the palette asks for 8 hits.

The browser build uses the same index in memory. This proposal does not change that build.

## Where the files go

One SQLite file per project root, outside the project:

`~/Library/Caches/pairti-lense/index/<id>.sqlite`

`<id>` is the hex SHA-256 of the cleaned absolute root. The guides cache already uses `~/Library/Caches/pairti-lense/`. The index is a sibling directory, not a file inside a project, and not next to `library.json`.

macOS may delete Caches. A missing or unreadable file is rebuilt from the Markdown. That is one full walk of that project, which is what a launch does today, and then only changed notes are written.

Closing a project closes its database and leaves the file. The next open does not reread a note whose mtime and size match the stored row.

Removing a project from the library does not delete the file. Orphan files are left for a later cleanup.

## Search and backlinks

A query runs against each open project's file and the top hits are merged in Go. The palette still receives 8. Ranking is per project: a word that is common in one project no longer changes the score of a note in another. A note that contains every term still ranks above a partial match. The last word of the query is still a prefix once it is two characters.

The mentions rail still lists who links to the open note. Those rows are ordinary tables in the same file, not part of the full-text index. The snippet still comes from rereading the note.

A save updates that note's row. It does not rebuild the other projects, or the other notes in the same project.

## Out of scope

- A database file inside the project, or one database for the whole library.
- An SQL attachment layer that presents several files as one index.
- The browser library. It keeps the in-memory index.
- Deleting cache files for projects that have left the library.
- A new search pane, a score, or a second copy of the path or the snippet.
