# Conformance

onerender is written for Go from the specifications. It is judged by an internal conformance suite, a language-neutral set of cases with Chrome-derived expectations that the reference .NET library ([onerender-csharp](https://github.com/recursive-ai-oss/onerender-csharp)) is judged by too. Measured against RecursiveAI.OneRender 1.7.0, the reference passes 3,248 of the suite's cases and onerender passes 3,245 of those. The other 3 are recorded deviations, none a failure: the table lists, per suite, the cases the reference passes, how many of them onerender passes, and onerender's deviations on them. Cases the reference does not pass are not counted.

| Suite | Reference passes | onerender passes them | onerender deviations on them |
|---|--:|--:|--:|
| accessibility | 16 | 16 | 0 |
| animation | 97 | 97 | 0 |
| builder | 72 | 72 | 0 |
| displaylist | 46 | 46 | 0 |
| events | 87 | 87 | 0 |
| flex | 80 | 80 | 0 |
| fonts | 5 | 5 | 0 |
| forms | 157 | 156 | 1 |
| grid | 70 | 70 | 0 |
| hit | 37 | 37 | 0 |
| interaction | 44 | 44 | 0 |
| layout | 291 | 291 | 0 |
| mutation | 28 | 28 | 0 |
| paged | 392 | 392 | 0 |
| paint | 86 | 86 | 0 |
| pdf | 111 | 111 | 0 |
| raster | 887 | 885 | 2 |
| safety | 276 | 276 | 0 |
| style | 199 | 199 | 0 |
| tables | 172 | 172 | 0 |
| text | 95 | 95 | 0 |
| **Total** | **3248** | **3245** | **3** |

The 3 are rare layouts and one pseudo-element: balanced multi-column fill (1), absolutely positioned boxes in a right-to-left block inside the columns of a `vertical-rl` multi-column container (1), and the `::selection` background of a placeholder (1).

## Where onerender differs from Chrome on purpose

The suite's expectations come from Chrome. Where a specification is clear, the web-platform tests agree with it and Chrome does otherwise, onerender follows the specification:

- A flex item with `visibility: collapse` takes no room on the main axis and leaves its line the cross size it had with it (CSS Flexbox 1 sections 4.4 and 9.4). Chrome treats such an item as hidden: it keeps its place.
