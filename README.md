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

Adding the same URL again leaves the file unchanged. If the URL appears only
in commented-out lines, rssopen reports that the feed is disabled.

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
It shows the channel name instead of the playlist title, "Videos".

Run `rssopen` or `rssopen open` to open the ten oldest unseen links across
all feeds:

```sh
rssopen
```

In terminals that support OSC 8 hyperlinks, `open` and `preview` show the feed
title followed by the clickable article title. If the feed has no title, only
the article title appears.

Use `--plain` to print URLs instead. rssopen also prints URLs when you pipe or
redirect the output, when `TERM=dumb` or when an article has no title.

rssopen waits a second between browser launches. To open fewer or more links
at a time, use `--limit`:

```sh
rssopen --limit 5
```

To see which links rssopen would open without opening them or marking them as
seen:

```sh
rssopen preview --limit 5
```

If a feed cannot be fetched or a URL fails to open, rssopen reports the error on
stderr and continues. It only marks URLs as seen if they open successfully.
`open` and `preview` exit with status 1 if every enabled feed fails to load.
`open` also exits with status 1 if every attempt to open a URL fails.

## History

`rssopen history` prints URLs in the order rssopen opened them. It stores
history in `$XDG_STATE_HOME/rssopen/seen` or, by default,
`~/.local/state/rssopen/seen`.

Only one `open` or `prune` command can run at a time. You can still use
`preview` and `history` while either command runs.

`rssopen prune` removes URLs from history that no longer appear in any enabled
feed. If a removed URL reappears, rssopen will open it again. Pruning leaves
history unchanged if any feed fails to load or no links are found.
