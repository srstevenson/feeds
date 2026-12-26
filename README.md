# rssopen

rssopen shows you links from RSS and Atom feeds, oldest first. Add as many as
you like to a queue, then open them in your default browser. rssopen remembers
the links you open or dismiss.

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

Run `rssopen` to go through unseen links one at a time. The date beside the feed
name is the publication date. If the feed supplies only an update date, rssopen
labels it `updated`. Press a letter at the prompt. There's no need to press
Enter. If you pipe choices into rssopen, put each one on a separate line.

```text
[3/24] The Go Blog (2026-02-10)
Go 1.26 is released

Queued: 2 | Videos: 1 | Known duration: 14:32
[a]dd  [s]kip  [d]ismiss  [o]pen queue  [q]uit >
```

- `a` adds the link to the queue without opening it.
- `s` skips the link until the next run.
- `d` marks the link as seen immediately, without opening it.
- `o` opens the queued links and exits. The link at the prompt stays unseen.
- `q` quits and discards the queue. Dismissed links stay dismissed.

In terminals that support OSC 8 hyperlinks, click the title to visit the link.
Redirected output includes the URL on a separate line.

Once you add a link, you can press `o` at any prompt. If you reach the end with
links in the queue, rssopen asks whether to open them or quit. It waits a second
between browser launches and marks each queued link as seen only if it opens
successfully.

rssopen shows durations when the feed supplies them and adds them up for the
queue. YouTube feeds usually omit video lengths.

If a feed cannot be fetched or a URL fails to open, rssopen reports the error on
stderr and continues. It exits with status 1 if every enabled feed fails to load
or every attempt to open a URL fails.

## History

`rssopen history` lists URLs in the order you opened or dismissed them. rssopen
stores this history in `~/.local/state/rssopen/seen`. If `$XDG_STATE_HOME` is
set, it uses `$XDG_STATE_HOME/rssopen/seen` instead.

`rssopen prune` removes URLs from history that no longer appear in any enabled
feed. If a removed URL reappears, rssopen treats it as unseen. Pruning leaves
history unchanged if any feed fails to load or no links are found.

While you're building or opening a queue, you can run `rssopen history` but
can't start another queue or run `rssopen prune`.
