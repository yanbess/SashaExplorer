# Changelog

All notable changes to this project are written here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org).

## [Unreleased]

### Added

- Folders that no longer exist are forgotten everywhere: their tabs close in
  all groups, and they leave the sidebar, the history, the back and forward
  lists, and the remembered views. Folders on a drive or share that cannot be
  reached are kept.
- Tab groups in the sidebar: each shows its own tabs and split, General always
  exists, tabs move between groups by drag or from their menu, and groups can
  be reordered.
- Sidebar sections that fold and can be moved by their titles.
- Windows icons for programs' projects and for file types without a drawing.
- Selecting files by drawing a rectangle, with Ctrl and Shift, and scrolling at
  the edges.
- A setting that pins the sidebar folders to the Quick access of Windows, so
  the open and save dialogs of other programs show them.
- PDFs show their first page as a thumbnail, drawn by Windows itself, even
  when no PDF reader adds thumbnails to Explorer.
- Tiles in the icons and gallery views carry a small badge with the file type
  in their top right corner.

### Changed

- The preview panel shows a frame of a video instead of playing it. Its size
  and length come from the media details.

### Fixed

- Pictures and videos opened while they were still being written or synced by
  OneDrive kept their icon until the program restarted. Their thumbnails are
  now asked for again over a few minutes and show up when they come.

## [0.1.0] - 2026-11-13

The first public release of the file manager for fans of Cyberpunk: Edgerunners.

### Added

- Tabs with pins, two panes side by side, and tabs dragged between them.
- Details, icons, and gallery views, kept per folder, with sorting and folder
  sizes.
- A preview panel for pictures, videos, audio, text, and media details.
- Search in subfolders, a filter, and an address bar that takes typed paths.
- Copy, move, delete, and the Recycle Bin through Windows, with undo and redo.
- Dragging items to and from other programs.
- Settings in a window of their own: light, dark, or system theme; remembering
  the window's size, position, and maximized state; hidden files; Explorer
  integration; and saved thumbnails.
- A terminal button with every terminal found on the computer, a default
  terminal, and terminals added by hand.
- A daily check for new releases on GitHub, which can be turned off.
- A folder already open in a tab is shown there instead of opening twice.
- The Recent list folds to the bottom of the sidebar, as in VS Code, and its
  top edge changes its height. Splitters go back to their first size on a
  double click.
- Any terminal can be deleted from the list, after a question.

[Unreleased]: https://github.com/yanbess/SashaExplorer/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/yanbess/SashaExplorer/releases/tag/v0.1.0
