# rssopen

rssopen shows you links from RSS and Atom feeds, oldest first. Choose which
ones to open in your default browser as you go. rssopen remembers the links
you open or dismiss.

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

## Building a reading queue

Run `rssopen` or `rssopen queue` to go through unseen links one at a time.
Type a letter and press Enter at each prompt:

```text
[3/24] The Go Blog
Go 1.26 is released
https://go.dev/blog/go1.26

Queued: 2 | Videos: 1 | Known duration: 14:32
[a]dd  [s]kip  [d]ismiss  [o]pen queue  [q]uit >
```

- `a` adds the link to the queue without opening it.
- `s` skips the link until the next run.
- `d` marks the link as seen immediately, without opening it.
- `o` opens the queued links and exits. The link at the prompt stays unseen.
- `q` quits and discards the queue. Dismissed links stay dismissed.

When you reach the last link or fill the queue, rssopen asks whether to open
it or quit. The queue holds ten links by default. Use `rssopen --limit 5` to
queue up to five. Skipped and dismissed links don't count towards the limit.

rssopen shows durations when the feed supplies them and adds them up for the
queue. YouTube feeds usually omit video lengths.

## Opening and previewing links

Run `rssopen open` to open the ten oldest unseen links across all enabled
feeds without prompting.

rssopen waits a second between browser launches. It marks a URL as seen only if
it opens successfully. To change the number of links opened at a time, use
`--limit`:

```sh
rssopen open --limit 5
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
stderr and continues. `queue`, `open` and `preview` exit with status 1 if every
feed fails to load. `queue` and `open` also exit with status 1 if every attempt
to open a URL fails.

## History

`rssopen history` lists URLs in the order you opened or dismissed them.
rssopen stores this history in `~/.local/state/rssopen/seen`. If
`$XDG_STATE_HOME` is set, it uses `$XDG_STATE_HOME/rssopen/seen` instead.

`rssopen prune` removes URLs from history that no longer appear in any enabled
feed. If a removed URL reappears, rssopen treats it as unseen. Pruning leaves
history unchanged if any feed fails to load or no links are found.

Only one `queue`, `open` or `prune` command can run at a time. You can still
use `preview` and `history` while any of them runs.
