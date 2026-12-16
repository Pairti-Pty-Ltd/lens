# Report builder

Status: proposal. Date: 2026-12-15.

The report organiser is its own pane. The centre pane is the reading of the open report. Pages are whole notes, dragged in from any project in the library and dragged into order.

## Decision

The organiser answers one question: which notes are in this report, and in what order.

The file tree already shows the library. The centre already shows the reading. The right-hand panel already shows the table of contents. The organiser does not repeat any of that. A row is the note's file name, once.

## What is there today

A report is an ordered list of notes in one project, saved in that project's `.pairti-reports.json`. Refer Assure's open report is `report-1`, "Refer Assure - Office Admin Manual", starting:

- `doc/user-manual/back-office/index.md`
- `doc/user-manual/back-office/01-sign-in-and-roles.md`
- `doc/user-manual/back-office/02-how-a-brokerage-joins.md`

The left pane has two tabs, Files and History. There is no Reports tab. Each project that has reports shows a **Reports** folder pinned at the top of that project in the Files tree, with its own icon. Under it is one row per report, with a report icon, and a **+ New report** row. A project with no reports shows no Reports folder. **New report** is on the project's right-click menu.

Choosing a report opens it as a tab in the centre. The tab has no file behind it and is read-only. Its reading is the report's notes joined in order. The organiser shows beside the file tree while that tab is the active tab. Right-click **Add to report** appends the selected note to the open report. A note already in the report is not added again. Export reads the same list, in order, and the PDF preview is the exported PDF.

The browser workspace keeps its Reports tab, which lists the library's publications and their saved order.

## Layout

The file tree is on the left when that pane is open. The organiser is the next column. The centre is the reading. The right-hand panel stays, and its contents follow the reading.

```
Files                          Organiser                         Reading                              Contents
refer-assure                   Refer Assure - Office Admin       Part A: Setting up                   Part A: Setting up
  doc                            Manual                            Sign in and who does what            Sign in and who does what
    back-office                  refer-assure
      01-sign-in-and-roles.md    01-sign-in-and-roles              Open Refer Assure and complete
      02-how-a-brokerage-joins   02-how-a-brokerage-joins            your organisation sign-in.
      03-the-brokerages-page     03-the-brokerages-page
pairti-lense                     04-pause-resume-retire-…
```

![Report builder. The file tree, the organiser, the reading, and the contents.](report-builder-wireframe.png)

A row shows the file name, cut near 40 characters. It does not show the folder, the heading, or the paragraph. `04-pause-resume-retire-reinstate.md` is the long case.

With the file tree closed, the organiser is the left column and the reading takes the rest. The contents panel does not move.

The organiser shows the open report only. The other manuals (Broker, Partner) are a switch on the report name, not a second copy of their page lists.

The reports are in the Files tree, so the file tree and the organiser are on screen together:

```
Files
refer-assure
  Reports
    Refer Assure - Office Admin Manual
    Broker
    Partner
    + New report
  doc
    back-office
pairti-lense
```

The Reports folder and its rows are not files. They are left out of rename and move on disk, Copy Path, Reveal in Finder, Move to Bin, Delete, drag-to-move, the file watcher, the search index and Git history. A tree search keeps them visible.

The organiser shows exactly while the report's tab is the active tab. Choosing another tab hides it. Choosing the report tab again shows it. Closing the report tab hides it. A note opened from the tree while the report tab is active opens in a tab beside it. Report tabs are not kept between sessions; reopen a report from its Reports folder.

Files and History stay as they are.

## Gestures

Click a report in the Reports folder to open its tab and the organiser. Click **+ New report**, or right-click a project and choose **New report**, to add a report and open it. Right-click a report row for **Rename**, **Delete report** and **Export…**.

Drag a note from the file tree onto the organiser. The Files tree stays showing while you drag. It inserts at the row under the pointer, or at the end if the drop is below the last row. The same note from the same project is refused a second time. A report row does not drag.

Drag a row inside the organiser to move it. Rows have no arrows; dragging is the reorder. Each row has a remove control on its centre line. Right-click **Up** and **Down** still move one slot. Right-click **Add to report**, **Remove**, and the report rename and delete stay.

The reading is not a drop target. Dropping there would not say where the note sits in the order.

## Reading

The centre pane is the notes of the open report, in order, in the formatted reading already used for one note. For the office manual, opened on the first section, the reading is:

```
Part A: Setting up
Sign in and who does what
Open Refer Assure and complete your organisation sign-in.
```

Changing the order or the membership redraws that reading and rebuilds the table of contents from the joined headings. A contents entry still scrolls the reading.

The reading is not an editor. Changing a sentence is done in that note's own document. Choosing a row in the organiser scrolls the reading to that note. It does not replace the report with the source.

PDF and Word export keep the saved order. The exported PDF preview stays the preview of that export.

## Where a note may come from

A report still belongs to one project, in that project's `.pairti-reports.json`. The menu bar's Reports menu works on the project of the open report, the current note, or the project last chosen in the file tree.

A note may come from any project in the library. A note in the owning project stays a path relative to that project, so the office-manual list above is unchanged. A note from another project is stored with that project's root and the path within it. The row label is still the file name.

A missing file stays in the list and shows as missing in the reading. Removing it is explicit.

## Out of scope

- A report that does not belong to a project.
- A row that is a passage or a heading inside a note, rather than the whole note.
- Editing the joined reading in place.
- Replacing the export or the PDF preview.
- Dragging a report row onto the file tree to move the file on disk.

## Acceptance

- Opening the office-admin report shows the organiser between the file tree and the reading, and the reading starts at "Part A: Setting up".
- The organiser rows are file names. The paragraph "Open Refer Assure and complete your organisation sign-in." appears in the reading and not again in the organiser.
- Dragging `02-how-a-brokerage-joins.md` above `01-sign-in-and-roles.md` reorders the saved list, the reading, and the contents.
- Dragging a note from `pairti-lense` into the Refer Assure report adds it. Dragging `01-sign-in-and-roles.md` in a second time does not duplicate it.
- With the file tree closed, the organiser is the left column and the contents panel is unchanged.
- Export still follows `.pairti-reports.json` order.
