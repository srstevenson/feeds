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

## Adding and editing feeds

rssopen stores your subscriptions in `~/.config/rssopen/feeds`, one URL per
line. If `$XDG_CONFIG_HOME` is set, it uses `$XDG_CONFIG_HOME/rssopen/feeds`
instead.

To add a feed, run:

```sh
rssopen add https://go.dev/blog/feed.atom
```

Adding the same URL again leaves the file unchanged.

To edit the file directly, run `rssopen edit`. It uses `$VISUAL`, falling back
to `$EDITOR` and finally `vi`. Both `add` and `edit` create the feeds file if it
doesn't exist.

To disable a feed without removing it, put `#` at the start of its line. In this
example, the Go blog and Computerphile are enabled and xkcd is disabled:

```text
https://go.dev/blog/feed.atom
# https://xkcd.com/rss.xml
https://www.youtube.com/@Computerphile
```

If you add the xkcd URL again, rssopen reports that the feed is disabled. To
enable it, run `rssopen edit` and remove the `#`.

For YouTube channel URLs like Computerphile's, rssopen opens long-form videos
and skips Shorts.

## Opening and previewing links

Run `rssopen` or `rssopen open` to open the ten oldest unseen links across all
enabled feeds:

```sh
rssopen
```

rssopen waits a second between browser launches. It marks a URL as seen only if
it opens successfully. To change the number of links opened at a time, use
`--limit`:

```sh
rssopen --limit 5
```

`rssopen preview` lists the links that would open without marking them as seen.
It also accepts `--limit`:

```sh
rssopen preview --limit 5
```

In terminals that support OSC 8 hyperlinks, `open` and `preview` show the feed
title followed by the clickable article title. For YouTube channels, the feed
title is the channel name rather than the playlist title, "Videos". If a feed
has no title, only the article title appears.

Use `--plain` to print URLs instead. rssopen also prints URLs when you pipe or
redirect the output, when `TERM=dumb` or when an article has no title.

If a feed cannot be fetched or a URL fails to open, rssopen reports the error on
stderr and continues. `open` and `preview` exit with status 1 if every enabled
feed fails to load. `open` also exits with status 1 if every attempt to open a
URL fails.

## History

`rssopen history` prints URLs in the order rssopen opened them. rssopen stores
this history in `~/.local/state/rssopen/seen`. If `$XDG_STATE_HOME` is set, it
uses `$XDG_STATE_HOME/rssopen/seen` instead.

`rssopen prune` removes URLs from history that no longer appear in any enabled
feed. If a removed URL reappears, rssopen will open it again. Pruning leaves
history unchanged if any feed fails to load or no links are found.

Only one `open` or `prune` command can run at a time. You can still use
`preview` and `history` while either command runs.
