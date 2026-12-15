# Idle CPU and the search index

Measured on macOS, arm64, against the restored library session. CPU is the change in `ps` `cputime` over a short window, as a percent of one core. A lifetime `%cpu` of 0.0 is not that number. Heap profiles are `runtime/pprof` in-use space after `runtime.GC`, written when `LENS_HEAP` is set. `heapMarked` is what survived the last GC. On this machine a Go heap page is 8 KB, so `pagesInUse` times 8192 is the heap the runtime is holding.

## What was on CPU

Lens 0.4.6, left in front with no typing, was not parked. Samples put the GC scan first, then `parseClassDefFormat2` and `parseCoverageFormat2`, then the GPU frame. Activity Monitor moved from about 10% of a core to bursts over 50%. Between bursts the main thread was blocked in AppKit `nextEvent`.

That parse was once per `Shape`. The fix parses Coverage and ClassDef when a font's lookup is loaded and reuses them. It is on [gogpu/gg#581](https://github.com/gogpu/gg/pull/581). The same branch reuses stencil buffers instead of creating and destroying them for every filled path, and it draws each glyph atlas page.

After that build, two quiet stretches of the same process were still not idle:

| Window | Mean | Median | Max | Longest stretch at or under 1% |
| --- | --- | --- | --- | --- |
| 360s | 13.3% | 5.5% | 102.5% | 8s |
| 120s | 19.3% | 11.4% | 128.4% | not separately recorded |

Samples taken while the process was between bursts were in `nextEvent`. A sample of a paint showed `renderFrameGPU` and glyph masks. A sample taken while the app was in use also showed `lstat` and `getdirentries`.

## What held the heap

`vmmap` showed hundreds of 4 MB regions. Those are the kernel's split of Go's 64 MB heap arenas, not hundreds of separate caches. The glyph atlas, the 64 MB layer cache, and the 64 MB picture cache are too small to be the retained heap.

One process, attached and not forced through a fresh GC:

| Counter | Bytes |
| --- | --- |
| `heapLive` | 1.75 GB |
| `heapMarked` | 1.03 GB |
| `pagesInUse` | 1.93 GB |

`heapLive` was ahead of `heapMarked` because the process had allocated since the last collection and, once idle, allocated nothing further. The live set is the marked figure. Footprint sat around 2.5–3.1 GB.

A second launch of the same binary, profiled after GC at about 26s, logged 1,349,672,960 bytes in use. `pprof` in-use space was 1037 MB. 96% was `index.(*Index).Sync` building records:

| Allocation | In-use | What it was |
| --- | --- | --- |
| `weighted` | 354 MB | a Go map of term counts per note |
| `strings.Builder.WriteString` | 235 MB | note bodies kept on the record |
| `reindexLocked` | 174 MB | the posting lists |
| `utf8.AppendRune` | 110 MB | the term strings those lists use |
| `NewPixmap` | 15 MB | the window |

The postings and the term strings are the index. The per-note maps and the stored bodies were a second copy.

## What changed in the index

The record no longer stores the note text. A search snippet rereads the file. After each reindex the per-note map is folded into a slice of pairs, so the next save still has counts and the map can be collected. `TestSearchSurvivesReindex` checks that a second reindex still finds the note that was not edited.

The same library, profiled again while the first walk was still running, logged 807,174,144 bytes in use. `pprof` was 629 MB, and the retained body copy was 18 MB. After that walk had been quiet, and without a successful forced GC:

| Counter | Before | After |
| --- | --- | --- |
| Survived last GC | 1.03 GB | 549 MB |
| Heap pages held | 1.93 GB | 1.09 GB |
| Footprint | 1967 MB at ~30s, later 2.5–3.1 GB | 1431 MB after the walk, peak 1896 MB |

The early profile is a floor, because the walker had not finished. The marked set is the settled comparison.

## What the spikes were

On that second launch the main thread was in `nextEvent` for 20,547 of 20,741 samples in a 25s `sample` taken about three minutes after start. The on-CPU work was the index walk:

| Samples at the top of the stack | Call |
| --- | --- |
| 1,643 | `getdirentries` |
| 452 | map insert of a term |
| 425 | `open` |
| 185 | `lstat` |
| 169 | `strings.ToLower` |
| 141 | `reindexLocked` |

The stack was `kickIndex` → `Index.Sync`. A paint was a handful of GPU samples. The first walk is the cost of building search. A later spike was the same walk again: `fswatch` reported only the project root, and Lens listed the whole tree to find the file.

`TreeBatch.Paths` now carries the paths the system named. It is empty when events were dropped. That change is [ironpark/fswatch#1](https://github.com/ironpark/fswatch/pull/1). Until it is tagged, `go.mod` replaces `github.com/ironpark/fswatch` with `github.com/Pairti-Pty-Ltd/fswatch` `v0.4.3-0.20261215014750-ee88d32f490d` (v0.4.2 plus the path field). The pull-request branch is current upstream, which renamed `Options.Rescan`, so the app does not build against that branch.

A watch event for a file rereads that file. A directory event lists that directory. A full walk runs at launch, when a project root appears, and when events were lost. The full walk sleeps about three times as long as it just spent, between directories and every 16 files, so it stays near a quarter of a core. Search is incomplete until the walk finishes.

## Tests

`TestTouchUpdatesOneNoteAndLeavesTheOther` and `TestTouchDropsAMissingNote` check that one path updates or drops without removing the other note. `TestSyncPacedYieldsBetweenDirectories` checks that the paced walk still indexes and does yield. `TestIndexRunTouchesNamedPaths` checks that a named file does not schedule a walk of the other project. `TestSearchSurvivesReindex` checks the folded term counts.

## Not measured

CPU after this index change, on a rebuilt app, over a quiet minute. The launch walk should be a lower, longer bump. That was not sampled. The settled heap numbers above were read without a forced collection: the debugger could not call `runtime.GC` because no goroutine was selected.
