# Changelog

All notable changes to this module are documented here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the module follows [Semantic Versioning](https://semver.org/).

## Unreleased

### Changed
- A style change that only recolours a block (text colour and fill, background, outline and text decoration colours) or changes its opacity no longer lays anything out or shapes text: the fragments stand and the next paint reads the new style. Text that is laid out again for another reason is shaped from memory up to 16 KiB per text. Shaping, segmenting and run building reuse the layout's buffers, so a frame that restyles a block of 1,000 emoji allocates nothing at steady state.

### Added
- `Page.InputColor`: the colour a still-open colour picker shows now. It sets the value and fires `input` only (not when the colour is unchanged); `ChooseColor` stays the commit that fires `change` too.
- `WheelInput.HostConsumed`: the host took a wheel turn for itself (Ctrl+wheel as zoom, say); the `wheel` event still reaches the page's listeners with its deltas, but nothing scrolls.
- `BorderShades(color)`: the light and dark shades `groove`, `ridge`, `inset` and `outset` borders are drawn with, as browsers draw them, for backends that draw borders themselves. `raster` and `pdf` use it; they used the border colour as the light shade and two thirds of it as the dark one.
- `::spelling-error` applies `color` and `text-shadow` to the marked glyphs; the decoration it draws takes `text-decoration-thickness`.
- A video's playback speed list rises above the element as far as the top of the viewport and takes the pointer there; the audio list is unchanged.
- Find in page: `Page.FindText` (`FindOptions`: case, whole word, backwards, no wrap), `FindNext`, `FindPrevious`, `FindCount`, `FindActive`, `FindMatches` (texts and boxes) and `ClearFind`. A match runs across inline elements but not blocks or line breaks, and covers text-control values. The matches are highlighted through `::search-text` (the active one through `::search-text:current`; the user-agent colours are yellow and orange with black text, author rules apply), the active match is selected and scrolled into view, and text in closed `details` and `hidden=until-found` content is revealed: `beforematch` fires at each until-found ancestor, outermost first, and the page asks the host to open the `details` and remove `hidden` through `Page.SetAttributeEditor`.
- Modal dialogs: `ShowModal` makes the rest of the page inert (no hits, focus or selection outside it; the `inert` attribute is honoured everywhere), moves focus into the dialog and `CloseDialog`, `CloseModal` and Escape (`cancel`, then `close`, as a task after the input) return focus to what had it, with the related targets of `blur` and `focus`; `DialogReturnValue` and `method=dialog` forms. A press on the backdrop focuses the dialog.
- Popovers (`auto`, `hint`, `manual`): `popovertarget` and `popovertargetaction`, light dismiss on a press and release outside (after the release's mouse events, before the click), Escape, nested popovers, `beforetoggle` (cancelable) and `toggle` with `OldState` and `NewState`, the latter fired at the next `Page.Frame` as a task of its own.
- `resize` (CSS UI 4): scroll containers with `resize` other than `none` (a `textarea` has `both`) show a handle in the corner, at the lower left of a right-to-left box, which a pointer drag moves; the size is an author-style override that relayouts like an author's width and height. `Page.IsOverResizeHandle` tells the host where to show a resize cursor.
- `formdata`: a submission no `submit` listener canceled fires `formdata` with the entry list, which listeners append to (`FormData`), and then reaches the host through `Page.SetSubmitHandler` (`FormSubmission`). Entries keep the line breaks of the values.
- `:autofill` and `:-webkit-autofill` with the user-agent autofill look: `Page.SetAutofilled` marks a control the host filled in, and an edit by the user clears the mark. `Page.NavigateToFragment` makes `:target` follow the fragment.
- `render.Options.Charset` (the encoding of the html and css strings, certain like a transport charset; default UTF-8) and `render.Options.Language` (the document language where the root has no `lang`, as a Content-Language header gives it; also the PDF's language). `Page.LoadDocumentContext` loads with a context: once it is done the `Resolver`, `DocumentResolver` and `ImageSource` are no longer asked, so the render functions' `Context` variants stop while resources load. `Page.PaginateContext` and layout do the same.
- A document cut at `MaxPages` is reported: `Paginate` notes a `DiagLimitExceeded` diagnostic, which `render.Pages` hands to `Options.Diagnose`.
- Visited links: generated `::before` and `::after` boxes, the caret colour and SVG `fill` and `stroke` follow the visited colours. A pseudo-element's own `:visited` rules are not applied.
- Meters without a native look (`appearance: none`) paint their bar and value in vertical writing modes.
- Colour glyphs: COLR version 0 layers and version 1 paint graphs (gradients with extend modes, sweeps, transforms, composite modes, clip boxes, the foreground colour, the palette `font-palette` chooses), sbix and CBDT bitmap strikes and OpenType-SVG glyphs draw in their own colours in `raster`, with text shadows as the glyph's silhouette (`RunData.Shadow`), and in `pdf` as images with the text kept as ActualText. A colour glyph is subject to opacity, transforms, clips, decorations and selection as an outline one is. `FontFace.Cache` carries a drawer's decoded glyphs.
- Emoji presentation (UTS #51): U+FE0F and U+FE0E, characters that default to emoji presentation, and `font-variant-emoji` (`Style.FontEmoji`) choose between a colour and a text face; sequences (flags, keycaps, skin tones, ZWJ families, tag flags) stay in one face. Default-ignorable characters a font maps take no advance and draw nothing.
- Host fonts: `ColorEmojiFont` names the installed colour emoji font, asked once on the first emoji; `LanguageFallback` gets the language of the text; `SystemFontFiles` and `SystemFontFile` pick a face of a collection; installed fonts, and `local()` sources, load up to 512 MiB.
- `@starting-style` (CSS Transitions 2): an element with no before-change style, one that is new or was not rendered, starts its transitions from its starting style. A new element transitions at load time too.
- Transitions of `content-visibility` and `overlay` with `transition-behavior: allow-discrete`, and other properties transition beside a `display` transition, so a box fades out before it leaves.
- Scroll-driven animations (Scroll-driven Animations 1): `animation-timeline` with `scroll()`, `view()` and named timelines (`scroll-timeline`, `view-timeline`, `timeline-scope`), `animation-range` with the view timeline's named ranges, and view timeline insets. The animations follow the page's scroll offsets, not the clock, and fire their events.
- Same-document view transitions: `Page.StartViewTransition`, `ViewTransition`, `ViewTransitionOptions`, `ViewTransitionState` and the errors `ErrViewTransitionDuplicateName` and `ErrViewTransitionSkipped`. Names, classes and types, the user-agent animations and rules for the `::view-transition` pseudo-elements are read; the pseudo-elements answer `Page.ResolvedValue`.
- View transitions paint: the `::view-transition` tree (groups, image pairs, old and new images, `plus-lighter`) is composed into the display list from the page's old and new paint, and the style sheets' `::view-transition-*` rules, `:active-view-transition` and `:active-view-transition-type()` come from the cascade.
- The top layer: `Page.ShowPopover`, `HidePopover`, `TogglePopover`, `ShowModal`, `CloseModal`, `TopLayer` and `InTopLayer`. Popovers and modal dialogs match `:popover-open` and `:modal`, compute `overlay: auto`, transition with `allow-discrete` and paint above the page in the order they entered.
- Form controls: `<input type=date|time|datetime-local|month|week>` with editable fields (digits, month names, the arrow keys step a field, Tab moves between fields, Backspace clears), min, max and step in `Validity`, and a calendar or time list in the top layer that the keyboard and the pointer operate; `<input type=color>` with a swatch face and a palette and hex-entry popup; `<input type=file>` whose files come from a host-supplied `FileChooser` (`Page.SetFileChooser`, `FileRequest`, `File`, `Page.Files`, `Page.SetFiles`); and `<datalist>` suggestions for text-like and number inputs. Each fires `input` and `change`, takes focus, and reports through `Page.State` (`ElementState.Files`, `Open`). `Page.SetToday` sets the date the calendar opens on, and `Page.ChooseColor` takes the colour a host's own picker returned. Open pickers and suggestion lists take keys as native popups do (the press does not reach the page, arrows in a calendar change the value with `input` and the choice fires `change` on release); a colour input accepts any opaque CSS colour as its value; a file input is 18.92em wide whatever it shows; the picker button is a Tab stop after the last field.
- `contenteditable` editing hosts (`true`, `plaintext-only`, `false` islands, inherited as the HTML Standard says). A host takes focus; clicks, double and triple clicks, drags and Shift+clicks place the caret and select; arrows, Home, End, word moves and line moves (keeping the x position) move it, with Shift to extend. Typing, Backspace and Delete across element boundaries, Enter (a paragraph, or a line break in `plaintext-only`), Shift+Enter, Ctrl+B, Ctrl+I and Ctrl+U, cut, copy, paste of plain text through the host clipboard, undo and redo, and input-method composition all edit the document through an `onehtml` editor and reach the page as a change set, so restyle and relayout stay incremental. `beforeinput` is cancelable and carries `Event.TargetRanges`; `input` follows the change. New: `Page.EditingHost`, `Page.Editable`, `Page.FocusedHost`, `Page.Document`, `Page.DeleteBackward`, `Page.DeleteForward`, `Page.InsertParagraph`, `Page.InsertLineBreak`, `Page.ToggleFormat`, `Page.MoveCaret`, `Format`, `StaticRange`, `Event.TargetRanges` and `Composition.Node`. `Page.InsertText`, `Undo`, `Redo`, `Cut`, `Paste`, `SelectAll`, `CaretRect`, `CaretVisible`, the composition calls and `Page.SetSelection` work on the focused host. The accessibility facts report `Editable`, `EditingHost`, `HasCaret`, `CaretOffset` and the selection anchor. Selected document text is highlighted over the whole line box in Chrome's selection blue with white glyphs, or in the `background-color` and `color` of a `::selection` rule.
- `::backdrop` of popovers and modal dialogs: a fixed box that fills the viewport, styled by the cascade, painted under its element, answering clicks as its element (none for a popover, which the user-agent rules give `pointer-events: none`), and kept with its element while an `overlay` transition runs so it fades out together with the dialog. `PseudoBackdrop`; `Page.ResolvedValue(id, "::backdrop", name)` reads it.
- `PaintOptions.ScrollPatch`: a list painted with it keeps the content of the viewport and of every scroll container inside a transform scope that holds the scroll offset, rounded to a whole device pixel. `Page.PatchAnimations` then follows a scroll, with the scroll-driven animations it moves, by replacing those matrices and the animated items, with no layout and no new paint. A container that shows a scrollbar, a sticky box, a fixed or local background, a canvas background image or a positioned box filed under another stacking context still asks for a paint when it scrolls. An element that animates opacity keeps its group while it runs, so the value can pass through 1.
- `::file-selector-button` rules (padding, border, background, margin and font) apply to the button of a file input.
- Starting styles of pseudo-elements: a `::before`, `::after` or `::backdrop` that is new transitions from its `@starting-style` rules.
- `:placeholder-shown`, `:valid`, `:invalid`, `:in-range`, `:out-of-range`, `:user-valid` and `:user-invalid` follow what the user has typed, not the markup's value.
- `video` and `audio` elements. The page owns the element: layout (a video is as large as its poster until the host reports a frame, then as large as the frame; 300 by 150 with neither; `audio` with `controls` is 300 by 54, without it has no box), the poster and the current frame with `object-fit` and `object-position`, the built-in controls (play, time, timeline, volume with its slider, mute, full screen and the overflow menu with playback speed and picture in picture, as the host offers them; a pill for audio, dark under a dark colour scheme), pointer and keyboard use of them, focus, and the media events in the HTML Standard's order. The host decodes and plays: `Page.SetMediaHost` takes a `MediaHost` (`CanPlayType`, `Open`) that returns a `MediaPlayer`, and reports back through the request's `MediaSink` (`Metadata`, `Ready`, `Time`, `Seeked`, `Buffered`, `Frame`, `Ended`, `Failed`, `Stalled`, `FullscreenChanged`, `PictureInPictureChanged`). `Page.MediaElement` returns the script-free `MediaElement` (`Play`, `Pause`, `Load`, `SetCurrentTime`, `SetVolume`, `SetMuted`, `SetPlaybackRate`, the state getters). Optional host interfaces: `MediaFullscreenHost`, `MediaPictureInPictureHost`, `MediaMenuHost`. A new frame of the same size reports `ChangePatch` and `Page.PatchMedia` damages only the video's image item, with no layout. `Page.MediaControls` and `Page.PerformMediaControl` list and operate the controls for assistive technology. The page matches `:playing`, `:paused`, `:seeking`, `:buffering`, `:stalled`, `:muted` and `:volume-locked` from the element state.
- Clipboard events carry data: `copy`, `cut` and `paste` are `ClipboardEvent`s with `Event.ClipboardData`, a `DataTransfer`. A `paste` listener reads every format and file the clipboard holds (read-only); a `copy` or `cut` listener that sets data and cancels the event replaces what is copied, and a cut that was taken over deletes nothing. A clipboard that also implements `DataClipboard` carries formats and files; a text-only one gets `text/plain`.
- `DataTransfer` (formats, files, `EffectAllowed`, `DropEffect`; read/write, read-only and protected modes as the HTML Standard defines them) and the drag event types.
- Host-started drags: `Page.BeginExternalDrag`, `MoveExternalDrag`, `DropExternalDrag`, `CancelDrag`, `IsExternalDrag` and `DragOperation` run the HTML drag-and-drop model for a drag from another application: `dragenter`, `dragover` (repeated every 350 ms of host time), `dragleave` and `drop`, with the data readable only on `drop`. An uncanceled drop of text goes into a text control or editing host (`insertFromDrop`) and files into a file input.
- Media features from the host: `Options.Media` and `Page.SetMedia` (`MediaFeatures`: color scheme, reduced motion, transparency and data, contrast, forced colors, hover, pointer, colour depth) restyle in place and equal a page made with the same features; `Page.MatchMedia` returns a `MediaWatch` that reports flips.
- Forced colors mode end to end: `MediaFeatures.ForcedColors` forces the colours of elements whose `forced-color-adjust` is `auto` to system colours (and drops shadows and background images, as CSS Color Adjust 1 says), and native controls, the select popup, the validation bubble, text selection and scrollbars draw with them. `MediaFeatures.SystemColors` replaces system colours by keyword, with or without forced colors; the forced emulation palettes fill the rest. `Style.ForcedColorAdjust`, `Style.AppRegion`.
- `Page.GetAppRegion(x, y)`: the `app-region` (`drag`, `no-drag`, `none`; `-webkit-app-region` too) of the topmost region at a viewport point, for window dragging.
- Spell checking of editable text: set `Page.SetSpellingHost` and the page asks the host (`SpellingHost.RequestCheck`) to check one paragraph at a time (a block of a `contenteditable` host, a line of a `textarea`, the value of a text `input`) with its language and the words to look at, and takes the answer, now or later, through `Page.CompleteSpellCheck`. The `spellcheck` attribute and its inheritance decide what is checked; an edit asks again only for the paragraphs whose text changed and keeps the marks outside the changed part meanwhile; the word the caret is in while typing stays unmarked until the caret leaves it. Misspellings are drawn as the user agent's red squiggle, or as the author's `::spelling-error` `background-color` and `text-decoration-*`. `Page.Misspellings`, `MisspellingAt`, `SpellingSuggestions` and `ReplaceMisspelling` serve a context menu: the replacement goes through the editing path as an undoable `insertReplacementText` edit. `Page.InvalidateSpelling` checks everything again after a dictionary change. Without a host nothing is requested, kept or drawn.
- `Page.DragCaret`: the caret rectangle a drag in progress shows over a text control or editing host, where the dragged text would land.
- Changed: the first update of an external drag (`BeginExternalDrag`, or a move that enters a new element) fires `dragenter` and `dragleave` only; `dragover` follows with the next update, as Chrome does.
- `Page.UsedUserSelect` answers the used `user-select` of an element; a drag that starts in a `contain` element stays in it and one that reaches an `all` element takes it whole.
- Validation: `SetCustomValidity` (`ValidityCustomError`), `ValidationMessage` (Chrome's English texts), `CheckValidity`, `ReportValidity` and the validation bubble (`Page.Bubble`, painted in the top layer). A failed submit shows it under the first invalid control, and it goes at the next focus change, edit or key.
- `Page.TextControlOffset` (the caret offset of a point in a text control), `Page.SetNavigationStart` (the sequential focus navigation starting point; a press sets it too) and `Page.ReloadFrames` (frames ask the document resolver again).
- `Page.SetVisitedURLs`: the host names the addresses it has visited; links to them (resolved against the base URL) match `:visited` and take only its colours, as CSS Selectors 4 section 8.2 allows. Computed-style queries still report the unvisited style, and a change restyles only the links that changed.
- Accessibility facts of live regions: `Node.Live`, `LiveRoot`, `LiveAtomic`, `LiveRelevant` and `Busy` (`aria-live`, the live roles, `aria-atomic`, `aria-relevant`, `aria-busy`).
- Scroll buttons and markers (CSS Overflow 5): `::scroll-button()` boxes scroll their container by a page when activated and match `:enabled` or `:disabled` by what the scroll position allows; `::scroll-marker` and `::scroll-marker-group` boxes (also `::column::scroll-marker`) are generated, laid out, painted and activated, and `:target-current` follows the scroll position. A group that is out of flow is sized by its markers.
- A `meter` with `appearance: none` draws its bar and value with the user-agent gradients of each region, or with the background and radius an author gives `::-webkit-meter-bar` and the `::-webkit-meter-*-value` parts; the bar's height takes the author's.

### Changed
- A meter's native bar is half as thick as its content box, rounded, and centred.
- A frame of transform and opacity animation writes both values into the element's style in place, with no style made or parsed.
- A scroll-driven or clock-driven animation of only transform and opacity restyles its element from the numeric tracks, without parsing and mixing value text.
- A read-only date or time input is no longer a Tab stop.
- A click on a control inside a `label` is that control's own: the label no longer forwards it to the control it labels. Page Up and Page Down in a textarea move the caret by a page. A form reset closes an open picker and keeps custom validity messages.

### Fixed
- `font-variant-caps: unicase` sets capitals, digits and the sharp s as small capitals and leaves lowercase letters as they are, when the font has no `unic` glyphs (it set the lowercase letters small before).
- In forced colors mode a link is `LinkText` (`VisitedText` when visited), and what inherits its colour follows, even under an author `a { color: inherit }`.
- `zoom` scales the built-in sizes of range, select, file, date, time, datetime-local and number inputs, and the parts of a slider and a file button, as it scales the lengths an author writes (they stayed at their unzoomed size).
- Shift+Tab in a page whose only tab stop is the focused control leaves the page instead of coming back to the same control.
- A click in the padding of a text control lands in the line nearest to it.
- A word replaced inside one text node of an editing host keeps the bold or italic around it.
- A textarea scrolls to keep its caret in view, vertically and horizontally, and a single-line text input scrolls horizontally: the caret, the painted text, hit testing, caret-from-point and selection all follow the offset (the offset was recorded but never applied). The caret rectangle moves the least that brings it inside the padding box; a press in a textarea scrolls nothing.
- A range input whose `list` names a datalist keeps room for tick marks (22px high) even when the datalist is empty.
- Date and time inputs use the monospace family by default, as Chrome does, and their picker button is the font size plus four pixels (the clock a little larger), so they size like Chrome's at other font sizes than 16px.
- A file input sits on the baseline of its label, and a colour input on the bottom of its swatch, so a line holding one is as high as the control.
- A textarea's room for a scrollbar is 15 device pixels whatever the zoom.

## 1.5.0 - 2026-12-09

A release of shadow-tree rendering and a broad round of conformance work on grid, fragmentation, text, writing modes, generated content, tables, forms and paint: 19,339 of 20,928 cases of the public web-platform layout and rendering tests pass on our full run (1.4.0: 18,780). This release requires onehtml 1.6.0.

### Added
- Shadow trees render: the box tree is built over the flat tree, so a host shows its declarative shadow root and a slot shows the nodes assigned to it, with `:host`, `::slotted()` and `::part()` styling. Events cross shadow boundaries as the DOM Standard says: a listener outside a shadow tree sees the host as the target, a host listener runs at target, and an event that is not composed stops at the shadow root. Hit testing and the accessibility facts follow the flat tree. A document with shadow roots is loaded afresh by `Page.Update`.
- Names are tree-scoped: an `@keyframes` or `@font-face` rule in a shadow tree's style sheet defines its name for that tree, and a reference finds it in the tree its declaration came from, then outwards. `@position-try` in a shadow sheet counts when the document is checked for anchor positioning. Animated values of inherited properties (`color`, `list-style-type`, `visibility` and a few more) reach the descendants that inherit them.
- `::before` and `::after` that are list items get their own `::marker`, styled with `::before::marker` and `::after::marker`; `attr()` there reads the originating element. Pseudo-elements also gain `::placeholder`, slider parts, `::scroll-button()` boxes laid out as siblings after their element (`PseudoScrollButtonBlockStart`, `PseudoScrollButtonInlineStart`, `PseudoScrollButtonInlineEnd`, `PseudoScrollButtonBlockEnd`), scroll marker groups that contain their size, and `::first-line` opacity.
- Block step sizing (CSS Rhythmic Sizing): `block-step-size`, `block-step-insert`, `block-step-align` and `block-step-round`. New: `BlockStep`, `Style.BlockStep`, and the values `BlockStepMargin`, `BlockStepPadding`, `BlockStepContent`, `BlockStepAuto`, `BlockStepCenter`, `BlockStepStart`, `BlockStepEnd`, `BlockStepUp`, `BlockStepDown` and `BlockStepNearest`.
- Ruby: base and annotation containers (`DisplayRubyBase`, `DisplayRubyBaseContainer`, `DisplayRubyTextContainer`), annotation levels, inlinized children, white space between ruby elements, `display`-defined annotations, auto-hiding, annotations that are improperly contained, line breaks beside brackets, `ruby-overhang: spaces` (`Style.RubyOverhangSpaces`), and annotations that overhang spaces.
- Text: `word-break: auto-phrase` (`WordBreakAutoPhrase`), `vertical-align: center` through `baseline-shift` (`VerticalAlignCenter`), the `baseline-shift` longhand with `center`, `bottom`, `top` and line-height percentages, `text-underline-position` sides in vertical text (`DecorationSpec.UnderSide`), `text-decoration-inset` from content and with `calc()` and font units, a continuous wave decoration, and skip-ink in upright text. `system-ui` follows the language, and language-specific forms apply to Latin text.
- Inline SVG text draws with the page's fonts: `Page.SVGFonts` and `raster.SVGFontSource` let a rasterizer take the font files the page read.
- Motion paths and transforms: `offset-path` with `url()` follows the outline of the SVG shape it names, open `shape()` paths, ray sides from an edge, `calc()` scale factors, the third `transform-origin` value (`Style.TransformOriginZ`), and percentages in `scale`. `will-change` creates the stacking contexts and containing blocks of the properties it names (`Style.WillChangeZ`).
- Masking and shapes: `clip` on SVG containers and view boxes, the `view-box` keyword (`ClipShape.ViewBox`), the `mask` shorthand with longhands, `mask-clip: no-clip` (`BgLayer.NoClip`), SVG mask regions, clip references across SVG documents, `path()` interpolation, `polygon()` rounding with `calc()` radii, and `calc()` that folds `sin`, `cos`, `tan`, `sqrt`, `pow`, `hypot` and `abs` of constants. Outlines follow shapes with a true offset distance, and shaped outlines can be double.
- `contain-intrinsic-width` is honoured by size containment in grid (`Style.ContainIntrinsicWSet`).
- Forms and UI: `appearance: base` controls, auto outlines that follow `accent-color`, outlines on table columns, and `lh` in `line-height`.

### Changed
- onehtml 1.6.0 is required (shadow trees, chained pseudo-elements, tree-scoped keyframes, the shadow-tree selectors, and infinite flex factors in `calc()`).
- Inline elements on the first line of a block with a `::first-line` style resolve `em`, `ex` and `ch` lengths against the first line's font.
- Quirks-mode line breaks in spans keep the line height. Letter spacing falls between characters only, hanging spaces stay out of scroll overflow, and the spacing after the last glyph of a line does not count when fitting it.
- Replaced content clips to its rounded content edge; `border-area` clips follow border styles and shapes. Markers take their symbol size, line height and image extent from the marker font and count in the first line; wrapping applies to outside markers by default.
- A column container whose lines are pushed to a later fragment keeps its last fragment's height; a clean break is preferred to a cut through overflow within a flex line.

### Fixed
- Grid: baseline groups join boxes of another writing mode (`justify-self: baseline`, `align-content` baselines, subgrid items sharing their parent's baselines), a vertical grid baseline-aligns horizontal boxes, a stretched table keeps its `min-width` and `max-width`, and a fixed-height grid with one auto row gives orthogonal items that room. Grid lanes: last baselines come from the right item or lane, nested subgrids ask for the half gap facing their sibling track, boxes of another writing mode in fixed-size row lanes take the width they need, and a lanes container's baseline skips a first item that has none.
- Fragmentation: forced breaks inside boxes with a set height, margins kept between column flex items, a forced break at the start of a column breaks nothing, tall floats past the end of the flow, cloned edges, fieldset legends, table rows in visual order, `wrap-reverse` flex lines following the screen, `break-*: avoid` on flex line starts and table cell edges, and grid alignment across columns. Flex containers push lines held by unbreakable content.
- Multi-column: a row that a forced break starts is not balanced, rows around spanners, a nested container with no height of its own fills in order, the first baseline comes from the first column that opens with a line, and stale relative offsets of kept fragments are cleared in column strips.
- Positioning: root element `position`, inline containing blocks across atomic inlines, columns and boxes split by a block, replaced blocks beside floats keep the float-free room, and relative table cells. Anchor positioning: nested fixed anchors, inline anchors split around blocks, areas past the containing block and 3D anchor boxes.
- Writing modes: bevelled borders and background edges, right-to-left vertical box edges, `sideways-lr` column backgrounds and `vertical-lr` middle alignment, combined text on the alphabetic baseline, bidi override in anonymous blocks, vertical scrollbar room, orthogonal block contexts and cell alignment, physical `text-shadow` offsets, empty inline-blocks in vertical lines, and no `autospace` around upright characters.
- Text: `letter-spacing` before breaks, at line ends and after markers, `hanging-punctuation` with forced breaks and justification, `keep-all` giving way to ideograph cuts, the ellipsis following the line's resolved direction, and line clamp that counts the trimmed end and trims the last line shown in nested blocks.
- Tables: a collapsing table positions its backgrounds inside the half borders and paints collapsed cell borders in a positioned row or group, a row colour fills a cell that spans rows, a top-aligned cell keeps its bar inside its height, percentage heights under auto-height table parts are auto, a block-level table has the baseline of its first row, and anonymous table objects take percentage sizes.
- Generated content: language quotes use the parent's language, images and gradients work as `content` on `img`, the root and generated boxes, a positioned `::before` keeps its written `display`, and `display: contents` text and SVG lay out.
- Paint: `isolation` is not a backdrop root, escaped quotes in a quoted `url()` are undone, `image-orientation` inherits into generated boxes, exact vector slice edges, and texture-aligned reduction when scaling images down.
- Forms: a one-row multiple `select` keeps its row height, and only author text in a `select` is skipped.
- 3D: a block inside an inline child of a `preserve-3d` box does not join the 3D context; an invalid `transform` computes to `none`, and `perspective` reaches only its element's own children.

## 1.4.0 - 2026-12-08

A release of conformance work on overflow, flexbox, grid, anchor positioning and writing modes, with no API change: 18,780 of 20,928 cases of the public web-platform layout and rendering tests pass on our full run (1.3.0: 18,583). This release requires onehtml 1.5.0.

### Added
- `text-wrap: balance` works on the lines a line clamp keeps, reaches blocks inside a clamp container that keeps them whole, and counts the lines of words broken at overflow; floats are clipped at a limited content edge.
- `continue: discard` in a multi-column container drops the columns that overflow it.
- `overflow-clip-margin` applies to column pieces: with `content-box` the last piece of a cut box ends above its bottom edges. Negative offsets, scroller rules and scrollable overflow follow the specification.
- Text overflow: ellipsis strings collapse and take bidi order, the ellipsis of a right-to-left line sits against the kept text, atomic inlines hide, anonymous blocks use their container's value, and the first line's colour applies.
- Grid: orthogonal items contribute their min-content size to rows, and the columns are sized again once the rows are known; `justify-self: baseline` aligns boxes of the other writing mode by the central baseline of their first line, in groups by block direction. Grid lanes align boxes of the other writing mode by their baselines within a lane.
- Flexbox: alignment follows the writing mode, `flow-start` and `flow-end` positions, separate first and last baseline groups, the baseline of a multi-line column container, and island items in right-to-left columns.
- Anchor positioning: nested `position-try-fallbacks` and the remaining `@position-try` cases; position options lay out in the logical frame of vertical containing blocks.
- Writing modes: logical border shorthands in any order, `ch` that measures along the column for upright text, `vertical-align: middle` in vertical lines from the central baseline, and generated content of the root element that takes the principal writing mode from the body.

### Changed
- onehtml 1.5.0 is required (it carries the writing mode and text orientation the cascade passes to `ch`, and the `font-synthesis` fixes).
- Content of a scroll container whose end margins are negative scrolls as far as the specification says; hidden boxes draw no scrollbars.

### Fixed
- A panic when vertical text was painted in an orthogonal grid item. Mapped fragments keep their glyph runs when the source is freed.
- Flexbox: an invalid unitless `flex-basis` and negative flex factors are ignored as the specification says, percentages that are indefinite resolve against content, a column item's height derived from its aspect ratio is definite (a canvas without attributes has no ratio under size containment), orthogonal items, items that are tables, room for scrollbars, the paint order of items, control heights, and `justify-content: right` off the left-right axis (it acts as end only along the inline axis) are corrected.
- Grid: fit-content limits survive on spanning items, spanning flexible tracks need no minimum, stretched replaced items resolve per axis, percentage heights resolve against known row areas, a blank text makes no item, and subgrids of lanes containers share their parent's tracks without stretching text widths and round stacked text widths up. The lane baseline pass runs after stacking.
- Percentage maxima no longer compress a replaced box of another writing mode, and a box of another writing mode in an absolutely positioned context takes a percentage block size from its containing block.
- An empty child's margin stays inside a box only between a start and an end border or padding; `vertical-align` works in orthogonal cells; size-contained parents of orthogonal boxes size correctly.
- Direction controls: a non-wrapping run before them loses its break only when it should.

## 1.3.0 - 2026-12-08

A release of new CSS features and further conformance work: 18,583 of 20,928 cases of the public web-platform layout and rendering tests pass on our full run (1.2.0: 17,487). This release requires onehtml 1.4.0.

### Added
- CSS anchor positioning: `anchor-name`, `anchor-scope`, `position-anchor`, `anchor()` and `anchor-size()` in insets, margins and sizes, `position-area`, `position-try-fallbacks` with `@position-try` rules and the try tactics, `position-try-order`, `position-visibility`, `anchor-center` alignment (`AlignAnchorCenter`), the implicit anchor of `::before` and `::after`, anchors under transforms, and scroll-safe alignment in a root or scroll container.
- Nested documents are interactive. `Page.HitTest` enters the document an iframe, object or embed shows (`HitResult.Document` and `HitResult.Frame` say where the result lives); `Pointer`, `Wheel`, key input and text input go to the nested document under the pointer or holding focus, whose listeners see the events and whose scrollers move first, with wheel scrolling chaining to the embedder; focus moves into a frame by a press, by `Focus` on the frame element or by Tab, and back out at either end (`Page.Focused` names the frame element while focus is inside). New: `Page.FrameDocument`, `Page.Embedder`, `Page.ClientToRoot`.
- The `zoom` of an iframe, object or embed scales the document it shows. `ScrollIntoView` in a nested document scrolls the frame into view in its embedder too.
- Colour fonts and font variants: `font-palette` with `@font-palette-values` (base palette, `override-colors`) over COLR version 0 layers and CPAL palettes; `font-variant-alternates` with `@font-feature-values`; `font-language-override`; and synthesised subscripts and superscripts for the characters a font has no form of (`font-variant-position`, switched off by `font-synthesis-position: none`). A host drawing display-list glyph runs itself reads colour layers through `FontFace.ColorLayers` and `FontFace.PaletteColor`, and outlines at the run's variation instance through `FontFace.OutlineFont`.
- `text-decoration-thickness: from-font` uses the thickness the font recommends, scaled by `size-adjust`.
- Writing modes: absolutely positioned boxes, vertical tables (collapsed borders on page edges, vertical cell alignment), upright text as strong left-to-right, `text-combine-upright` cells that keep their spaces and take no line break inside, vertical form controls (sliders and progress bars follow the inline axis, controls sit on the left edge in sideways `vertical-lr` lines), boxes of another flow beside floats, and `ch` and `line-height` that follow upright text.
- Text decoration and emphasis: `text-decoration-inset`, percentages and `calc()` of the font size in decoration thickness and offset, a decoration that follows its decorating box, emphasis marks that stand upright in vertical lines, `text-emphasis-position: auto`, and marks that sit outside the leaded inline box and reach as far as a ruby annotation. `-webkit-text-fill-color` paints glyphs and marker shapes.
- `margin-trim` on block, flex, grid and multi-column containers, and `text-box-trim` on inline boxes, floats and in columns. New: `MarginTrim` (with `MarginTrimBlockStart`, `MarginTrimBlockEnd`, `MarginTrimInlineStart`, `MarginTrimInlineEnd`) and `Style.MarginTrim`.
- Line clamping on `max-lines` and `continue` (`ContinueNormal`, `ContinueDiscard`, `ContinueCollapse`, `ContinueWebkitLegacy`; `Style.Continue`, `Style.Clamp`, `Style.LineClampAuto`): `auto` and line-count clamp points, the block overflow ellipsis laid out in the line, and clamping through nested blocks.
- Self-alignment: `justify-self` and `align-self` place absolutely positioned boxes with static positions, shrink auto-width blocks (also in right-to-left containers) and stretch block-level controls and flex items under `normal`; `safe` overflow falls back to the far start edge; `align-content` makes block containers formatting contexts.
- Grid lanes: subgrid contributions, ratio-derived minimum widths, height limits on row lanes, gap decorations (lane gutters, per-lane gaps, spanner breaks), and reversed lanes in right-to-left containers.
- Fragmentation: flex row items break at their own places, grid boxes keep their offset from the area across breaks, and gap decorations follow breaks (a gap that ends at a break carries no rule). Multi-column rows made by `column-wrap` break between rows only when the column is full.
- Masking, gradients, shadows and `border-image`: boxless body backgrounds, `border-image` `space` and `round` tiling and order, shadows on table rows, `oklab` as the default interpolation space, corner-keyword shapes, backdrops under opacity, infinite gradient stops, and `clip-path` and margin-box clips that curve like the border edge.
- SVG filters on boxes: `filter: url(#id)` runs the SVG filter element over any box, with Filter Effects units for the filter region (new display-list operation `FilterSVG`). `cross-fade()` backgrounds (`BgImage.Fade`, `CrossFade`). `backdrop-filter` reads beneath the element, composites over the backdrop and runs under the element's own filter; `clip-path`, `mask` and `backdrop-filter` form backdrop roots.
- `shape()` and path commands: smooth and arc commands, control points and font units.
- Lists and counters: reversed counters, predefined counter styles from their rules, `symbols()`, CJK numbering as longhands, `display: run-in`, inline `flow-root` list items that keep their marker, and counters up to 2^56.


### Fixed
- Variable fonts draw their outlines at the instance a run selects (`font-weight`, `font-stretch`, `font-style`, `font-variation-settings`) in the raster, PDF and emphasis-mark paths, not only the default design; `@font-face` rules without a weight, stretch or style take them from the font's axes. In PDF, variable instances and colour layers are written as outlines.
- An `@font-face` rule may name the empty string as its family; an italic request on an upright face leans by 14 degrees; text set in a font of size zero keeps the margins around it apart.
- A root element wider than the viewport in a right-to-left document sits against the right edge instead of the left.
- Navigating a frame to an address with a fragment honours the target's `scroll-snap-align` in the block axis and the container's `scroll-padding`, and `scroll-padding` and `scroll-margin` in `em`, `rem`, `ex` and `ch` resolve to lengths.
- A nested document keeps its scroll position while the embedder scrolls: its viewport is the content box rounded to device pixels, not a size that changed with the embedder's scroll offset.
- A gap at a column break carries no rule, and gutters between column flex items follow items a break moved.
- Static positions follow relatively positioned inline boxes and the block container's direction; positioned boxes inside hidden floats and closed inlines stay under their inline boxes.
- Justified ellipsis lines spread over the spaces they keep; a hanging closing ellipsis takes no room; a soft hyphen before an ellipsis is shown.
- First-line backgrounds before a block inside an inline.
- Rows of a wrapped multi-column container that do not fit their outer column end it like page rows.


### Changed
- Requires `recursiveai.org/go/onehtml` v1.4.0. The page reads `line-clamp` from its longhands, tells the default sheet's `counter-reset` from the author's, and keeps inherited border colours.

## 1.2.0 - 2026-12-08

More conformance work and a few new features: 17,487 of 20,928 cases of the public web-platform layout and rendering tests pass on our full run (1.1.0: 15,564). This release requires onehtml 1.3.0.

### Added
- Nested documents: an `iframe`, `object` or `embed` shows an HTML document, laid out as a page of its own in the element's content box. The host supplies documents through the new `Options.Documents` field, a `DocumentResolver` (`func(address string) (html string, ok bool)`) that receives the absolute address; `srcdoc` and `data:` documents need no resolver, and nesting depth, frame count and document size are bounded. The library still never fetches.
- The `zoom` property: the effective zoom scales used lengths, natural image sizes, SVG user units, gap decorations and container queries, and computed values stay unzoomed.
- Gap decorations (`column-rule-*`, `row-rule-*`, `rule-break`, `rule-inset`, `rule-visibility-items`, `rule-overlap`) in grid, flex and multi-column containers, across writing modes and fragments.
- Grid lanes: placement, alignment, baselines, subgrids, absolutely positioned items, `auto-fit` collapse and the other repeat rules.
- Container queries and container units, `calc-size()` and `fit-content()` sizing with length-percentages.
- CSS Shapes for floats: `shape-outside`, `shape-margin` and `shape-image-threshold`.
- Initial letters (`initial-letter`): indentation, clearance, floats, cap-height alignment, vertical centring, tabs and decorations.
- Paged media: print without scrollbars, page backgrounds, `page-orientation`, margin box sizing, page names, and media queries that see the page area; fixed boxes repeat on every page and positioned boxes work in vertical pages.
- Multi-column fragmentation: floats pushed to the next column stack there, flex items and static positions across columns, breaks after floats before clearing boxes, and table captions in columns.
- The default `<details>` summary, with its disclosure marker inside the first line.
- Ruby annotations made of inline-level boxes, bidi isolate edges that keep their level, and full-width text transforms.

### Fixed
- A collapsible space that ends a block is removed before shaping, so it no longer kerns with the last letter and narrows the word.
- `text-indent` in intrinsic widths, beside floats and when negative; positioned roots as containing blocks; size-contained list boxes and selects.
- Clearance and margins: clearance below floats, margins that collapse through nested wrappers in columns, and far-side margins beside floats.
- Bidi splits of inline boxes, `content-visibility`, size containment of scroll gutters and grids, and the position of outside list markers.
- Grid: subgrids measured by the tracks they span, orthogonal subgrids, items clamped to shared tracks, and spanning items that raise only the tracks they reach.
- Text decorations ignore a descendant's `vertical-align`, and pages keep the styles chosen by their media after pagination.
- Table borders and backgrounds stay on the grid across caption-only pieces.

### Changed
- Requires `recursiveai.org/go/onehtml` v1.3.0.

## 1.1.0 - 2026-12-07

This release is mostly conformance work: about two thousand more cases of the public web-platform layout and rendering tests now pass than at 1.0.0 (13,572 to 15,564 of 20,928 on our full run), with no change to the public API beyond the additions below.

### Added
- Multi-column layout: `column-height` and `column-wrap` (rows of columns), forced breaks beyond the column count, spanners with collapsing margins, absolutely positioned boxes placed in the columns of their containing block, overflow columns, and flex containers, grid containers, table cells and floats that break across columns.
- Text: `text-wrap-style: balance`, `word-space-transform`, `hyphenate-character`, `hanging-punctuation`, `text-autospace` across neighbouring inline boxes, `word-break: manual` and `break-all` prefixes, `tab-size` in `ch` and `ex`, visible control characters, `text-overflow` strings, loose line breaking around small kana, `justify-all`, and `match-parent` alignment.
- Vertical writing modes: orthogonal boxes sized from their container and scroller limits, central baselines for mixed fonts and inline blocks, positioned and grid items of the other mode, and body propagation of the root writing mode (stopped by containment).
- Layout containment, size containment on replaced boxes, and inline boxes that ignore containment.
- Grid: subgrids in both axes, inherited line names, opposite-direction subgrids, subgrid tracks past the parent's, independent formatting contexts, and `max-content` tracks that keep their text on one line.
- Sizing: `stretch` for width, height and their limits, aspect-ratio in absolutely positioned boxes, content keywords on boxes with a ratio, and canvas as a replaced element when the host runs scripts.
- SVG and images: natural size and ratio of SVG images by width, height and viewBox, bounded rendering of oversized vector images, `transform-box: view-box`, and keyframes of unregistered custom properties.
- `::first-letter` takes the punctuation and spaces around the letter as the specification lists them.

### Fixed
- Non-ASCII HTML without a `<meta charset>` was read as windows-1252, so `render.HTML`, `render.PNG`, `render.PDF` and `accessibility.FromHTML` turned `é` into `Ã©`. A Go string is UTF-8, so these functions now parse it as UTF-8 whatever the document declares, and their documentation says so.
- PDF text extraction: a line whose characters come from more than one font (a check mark or an emoji among Latin text) wrote the whole line as the replacement text of every font run, so extraction returned it two or three times. Each run now carries only its own part of the text, which the display list also reports as the run's source text.
- Layout: flex items' automatic minimum in `max-content`, percentage heights in intrinsic widths and table cells, quirks-mode viewport fill and strut, stretch beside floats, margin absorption by floats, clearance on replaced boxes, `text-indent` widths, and orthogonal boxes laid out again when an ancestor changes their size limit.
- `letter-spacing` applies after every character again, as browsers do, with cursive letters and preserved breaks exempt; cursive letters join across elements of other styles.
- Fragmentation paint: square corners and no shadow at cuts, lone dashed sides, a column break never falls inside a border, and a shadow clip is pushed only for boxes with outer shadows.
- Gradient colour stops written as `calc()` in `em` use the element's font size.

### Changed
- Continuous integration builds, vets and tests on Linux for pushes and pull requests, with `-short`.

## 1.0.1 - 2026-12-07

### Fixed
- `pdf`: the root of the page tree now records its page count. Files written by `render.PDF` and `pdf.Writer` had `/Count 0` there, which PDF tools reject as an invalid page count (ISO 32000-1 section 7.7.3.2). Tests re-open every shape of file, empty, one page and many, and check `/Type`, `/Kids`, `/Parent` and `/Count` on each node.
- The font modules `fonts/noto`, `fonts/cjk` and `fonts/emoji` required `recursiveai.org/go/onerender v0.0.0`, so `go get` of them failed. They now require a released version of the engine, with a complete `go.sum`, and install from the module proxy.

### Changed
- Documentation: the README names the font modules' install lines, sizes and contents exactly.

## 1.0.0 - 2026-12-06

First release. onerender is a pure-Go HTML and CSS layout and rendering engine with zero third-party dependencies: no cgo, no browser, and only the standard library and the sibling modules onehtml, onefont, oneimage and onepdf.

### Added
- `onerender`: style resolution on onehtml's cascade, plus a Go `Tree`/`Builder` front end that needs no HTML. Retained, incremental layout of block and inline flow, floats, positioning, flex, grid (with subgrid), tables, multi-column, ruby, vertical writing modes and paged media. Change sets restyle and relayout only what changed, and the result equals a full recompute.
- Display list with stable item IDs, damage regions, and in-place patching of transform and opacity; hit testing; DOM-standard events with capture, target and bubble phases; focus; scrolling and scroll snap; text selection and editing.
- Form controls with Chrome's current default look: text-like inputs, `textarea`, buttons, checkbox, radio, `select`, range, `progress`, `meter` and `fieldset`.
- CSS transitions and animations (including motion path and registered custom properties), timed by the host.
- `onerender/render`: HTML and CSS to an image, a PNG or paginated images in one call.
- `onerender/raster`: CPU rasterizer for the display list.
- `onerender/pdf`: tagged PDF output with `@page` rules, margin boxes, page counters, links, destinations, bookmarks, XMP, and PDF/UA-1 and PDF/A-2a claims, from one call (`render.PDF`) or the low-level `pdf.Writer`, which links no fonts.
- `onerender/accessibility`: laid-out page facts for accessibility checkers.
- `onerender/defaultfonts` (Liberation, Carlito, Caladea, Noto Sans Symbols 2), and the opt-in font modules `fonts/noto`, `fonts/cjk` and `fonts/emoji`.
- Limits on box, line, text, float, layout-work, page and raster sizes, reported as errors matching `ErrLimit`; deterministic output on every platform.

### Not included
- JavaScript, networking, GPU drawing, date, time and colour pickers, the file input, `datalist`, CSS footnotes, scroll-driven animations, view transitions, `@starting-style`, MathML, `contenteditable`, video, audio and `<canvas>`.
