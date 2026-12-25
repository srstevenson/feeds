# rssopen

rssopen opens links from RSS and Atom feeds in your default browser, oldest
first. It keeps a record of the URLs it has opened so you don't get the same
articles each time you run it.

## Installation

Building rssopen requires Go 1.24 or later. To install it from the root of the
repository:

```sh
go install .
```

rssopen uses `open` on macOS and `xdg-open` on other platforms to open URLs in
your browser.

## Usage

Create `~/.config/rssopen/feeds` containing one feed URL per line. For example:

```text
https://go.dev/blog/feed.atom
https://xkcd.com/rss.xml
@Computerphile
```

For YouTube channels you can use either the channel URL or the handle, including
the leading `@`. rssopen uses the channel's feed of long-form videos, excluding
Shorts.

To open the ten oldest unseen links across all feeds:

```sh
rssopen
```

rssopen prints each URL to stdout before opening it, leaving a second between
links. To open fewer or more links at a time, use `--limit`:

```sh
rssopen --limit 5
```

To see which links rssopen would open without opening them or marking them as
seen:

```sh
rssopen --limit 5 --open=false
```

You can also supply the path to a different feeds file:

```sh
rssopen --limit 3 feeds.txt
```

rssopen records the URLs it has opened in `~/.local/state/rssopen/seen`. It uses
the same record whichever feeds file you supply.

If a feed cannot be fetched or a URL fails to open, rssopen reports the error on
stderr and continues. URLs which failed to open are not marked as seen.
