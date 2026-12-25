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

To add a feed:

```sh
rssopen add https://go.dev/blog/feed.atom
```

Adding the same URL again leaves the file unchanged. If the URL is commented
out, rssopen reports that the feed is disabled.

Run `rssopen edit` to edit `~/.config/rssopen/feeds`. If `$XDG_CONFIG_HOME` is
set, rssopen uses `$XDG_CONFIG_HOME/rssopen/feeds` instead. It creates the file
if needed. The editor defaults to `$VISUAL`, falling back to `$EDITOR` and
finally `vi`.

Enter one feed URL per line. To disable a feed, put `#` at the start of its
line:

```text
https://go.dev/blog/feed.atom
# https://xkcd.com/rss.xml
https://www.youtube.com/@Computerphile
```

For YouTube channels, rssopen opens long-form videos and skips Shorts.

Run `rssopen` or `rssopen open` to open the ten oldest unseen links across
all feeds:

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
rssopen preview --limit 5
```

You can also supply the path to a different feeds file:

```sh
rssopen add https://xkcd.com/rss.xml feeds.txt
rssopen edit feeds.txt
rssopen open --limit 3 feeds.txt
```

If a feed cannot be fetched or a URL fails to open, rssopen reports the error on
stderr and continues. URLs which failed to open are not marked as seen.

## History

`rssopen history` prints URLs in the order rssopen opened them. All feeds files
share the same history, stored in `$XDG_STATE_HOME/rssopen/seen` or, by default,
`~/.local/state/rssopen/seen`.

`rssopen prune` removes URLs from history that no longer appear in any enabled
feed. If a removed URL reappears, rssopen will open it again. Pruning leaves
history unchanged if any feed fails to load or no links are found.

With no arguments, `prune` checks only the default feeds file. If you use
several files, list them all, including the default file if you use it:

```sh
rssopen prune ~/.config/rssopen/feeds feeds.txt
```
