package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func serveFeed(t *testing.T, body string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestEditFeeds(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("PATH", dir)
	t.Setenv("VISUAL", "vi --wait")
	t.Setenv("EDITOR", "missing")
	const editor = `#!/bin/sh
if [ "$1" = --wait ]; then shift; fi
[ "$#" = 1 ] && [ -f "$1" ] || exit 1
echo https://example.org/feed >> "$1"
`
	if err := os.WriteFile(filepath.Join(dir, "vi"), []byte(editor), 0700); err != nil {
		t.Fatal(err)
	}
	if err := editFeeds(""); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VISUAL", "")
	if err := editFeeds(""); err == nil {
		t.Fatal("expected missing editor to fail")
	}
	t.Setenv("EDITOR", "vi")
	custom := filepath.Join(dir, "my feeds")
	if err := editFeeds(custom); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", "")
	if err := editFeeds(custom); err != nil {
		t.Fatal(err)
	}
	const feed = "https://example.org/feed\n"
	for path, want := range map[string]string{filepath.Join(dir, "rssopen", "feeds"): feed, custom: feed + feed} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Errorf("reading %s: got %q, %v, want %q", path, data, err, want)
		}
	}
}

func runCLI(t *testing.T, args ...string) string {
	t.Helper()
	var out, stderr strings.Builder
	if code := cli(args, &out, &stderr); code != 0 {
		t.Fatalf("rssopen %v: exit %d: %s", args, code, stderr.String())
	}
	return out.String()
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--open=false"},
		{"preview", "--limit", "0"},
		{"add"},
		{"history", "feeds"},
		{"edit", "a", "b"},
		{"prune", "--limit", "1"},
	} {
		if code := cli(args, io.Discard, io.Discard); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}

func TestAdd(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	const source = "https://example.org/feed"
	const disabled = "https://example.org/disabled"
	runCLI(t, "add", source)
	runCLI(t, "add", source)
	path := filepath.Join(dir, "rssopen", "feeds")
	if data, err := os.ReadFile(path); err != nil || string(data) != source+"\n" {
		t.Fatalf("default feeds: %q, %v", data, err)
	}
	custom := filepath.Join(dir, "custom")
	const original = "# comment\n# " + disabled
	if err := os.WriteFile(custom, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{disabled, "bad", source + "\n" + source} {
		if cli([]string{"add", invalid, custom}, io.Discard, io.Discard) != 1 {
			t.Errorf("accepted %q", invalid)
		}
	}
	runCLI(t, "add", source, custom)
	if data, err := os.ReadFile(custom); err != nil || string(data) != original+"\n"+source+"\n" {
		t.Fatalf("custom feeds: %q, %v", data, err)
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	t.Setenv("PATH", dir)
	t.Setenv("LOG", filepath.Join(dir, "attempts"))
	if err := os.Mkdir(filepath.Join(dir, "rssopen"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, opener := range []string{"open", "xdg-open"} {
		write(opener, `#!/bin/sh
echo "$1" >> "$LOG"
[ "$1" != "$FAIL" ]
`)
	}
	const retry = "https://example.org/retry"
	const post = "https://example.org/post"
	write("rssopen/feeds", serveFeed(t, `<feed><entry><link href="`+retry+`"/></entry></feed>`))
	write("custom", serveFeed(t, `<feed>
		<entry><link href="`+retry+`"/></entry>
		<entry><link href="`+post+`"/></entry>
	</feed>`))
	custom := filepath.Join(dir, "custom")
	check := func(name, want string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if got := string(data); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
	if got := runCLI(t, "history"); got != "" {
		t.Fatalf("empty history: %q", got)
	}
	t.Setenv("FAIL", retry)
	runCLI(t, "open", custom)
	check("attempts", retry+"\n"+post+"\n")
	check("state/rssopen/seen", post+"\n")

	t.Setenv("FAIL", "")
	got := runCLI(t, "preview", "--limit", "1", custom)
	if got != retry+"\n" {
		t.Errorf("print-only output: got %q, want %q", got, retry+"\n")
	}
	check("attempts", retry+"\n"+post+"\n")
	check("state/rssopen/seen", post+"\n")

	runCLI(t)
	const attempts = retry + "\n" + post + "\n" + retry + "\n"
	check("attempts", attempts)
	check("state/rssopen/seen", post+"\n"+retry+"\n")

	if got := runCLI(t, "history"); got != post+"\n"+retry+"\n" {
		t.Fatalf("history: %q", got)
	}
	runCLI(t, custom)
	check("attempts", attempts)
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	const first = "https://example.org/first"
	const second = "https://example.org/second"
	const history = second + "\nhttps://example.org/gone\n" + first + "\n"
	custom := filepath.Join(dir, "custom")
	runCLI(t, "add", serveFeed(t, `<feed><entry><link href="`+first+`"/></entry></feed>`))
	runCLI(t, "add", serveFeed(t, `<feed><entry><link href="`+second+`"/></entry></feed>`), custom)
	if err := os.WriteFile(filepath.Join(dir, "rssopen", "seen"), []byte(history), 0600); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "bad")
	runCLI(t, "add", serveFeed(t, `<broken>`), bad)
	for _, args := range [][]string{{"prune", custom, bad}, {"prune", os.DevNull}} {
		if cli(args, io.Discard, io.Discard) != 1 {
			t.Errorf("%v succeeded", args)
		}
		if got := runCLI(t, "history"); got != history {
			t.Fatalf("history changed: %q", got)
		}
	}
	runCLI(t, "prune", filepath.Join(dir, "rssopen", "feeds"), custom)
	if got := runCLI(t, "history"); got != second+"\n"+first+"\n" {
		t.Fatalf("combined history: %q", got)
	}
	runCLI(t, "prune")
	if got := runCLI(t, "history"); got != first+"\n" {
		t.Fatalf("default history: %q", got)
	}
}

func TestOldestUnseen(t *testing.T) {
	feed := func(posts string) string {
		var b strings.Builder
		b.WriteString(`<feed xml:base="https://example.org/">`)
		for _, post := range strings.Fields(posts) {
			day, path, _ := strings.Cut(post, ":")
			fmt.Fprintf(&b, `<entry><published>2026-01-%sT00:00:00Z</published><link href="%s"/></entry>`, day, path)
		}
		b.WriteString("</feed>")
		return serveFeed(t, b.String())
	}
	// The duplicate is older in the second feed. Equal dates retain feed order.
	feeds := feed("07:overflow 05:duplicate 04:first 06:six") + "\n" +
		feed("01:seen 02:two 04:second 03:duplicate")
	got := oldestUnseen(feeds, map[string]bool{"https://example.org/seen": true}, 5)
	const base = "https://example.org/"
	want := []string{
		base + "two", base + "duplicate", base + "first", base + "second", base + "six",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFeedDates(t *testing.T) {
	rss := serveFeed(t, `<rss><channel><item>
		<link>https://example.org/middle</link><pubDate>Fri, 02 Jan 2026 12:00:00 GMT</pubDate>
	</item></channel></rss>`)
	atom := serveFeed(t, `<feed xml:base="https://example.org/">
		<entry><link href="last"/><published>invalid</published><updated>2026-01-03T00:00:00Z</updated></entry>
		<entry><link href="first"/><published>2026-01-01T00:00:00Z</published><updated>2026-01-04T00:00:00Z</updated></entry>
	</feed>`)
	got := oldestUnseen(rss+"\n"+atom, nil, defaultLimit)
	want := []string{"https://example.org/first", "https://example.org/middle", "https://example.org/last"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestBrokenFeed(t *testing.T) {
	broken := serveFeed(t, `<feed><entry>`)
	valid := serveFeed(t, `<feed><entry><link href="https://example.org/post"/></entry></feed>`)
	got := oldestUnseen(broken+"\n"+valid, nil, defaultLimit)
	if !slices.Equal(got, []string{"https://example.org/post"}) {
		t.Errorf("expected only the post from the valid feed, got %v", got)
	}
}

func TestFeedLinks(t *testing.T) {
	feed := serveFeed(t, `<feed xml:base="https://example.org/">
		<entry>
			<link rel="self" href="feed"/>
			<link rel="enclosure" href="audio"/>
			<link rel="alternate" href="post"/>
		</entry>
		<entry><link href="file:///tmp/post"/></entry>
		<entry><link href="ftp://example.org/file"/></entry>
		<entry><link href="http://example.org/other"/></entry>
	</feed>`)
	got := oldestUnseen(feed, nil, defaultLimit)
	want := []string{"https://example.org/post", "http://example.org/other"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFetch(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`<feed xmlns="http://www.w3.org/2005/Atom" xml:base="https://example.org/posts/">
			<entry xml:base="2026/"><link xml:base="jan/" href="one"/></entry>
		</feed>`, "https://example.org/posts/2026/jan/one"},
		{`<?xml version="1.0" encoding="ISO-8859-1"?><rss><channel><item><link>https://example.org/caf` + "\xe9" + `</link></item></channel></rss>`, "https://example.org/caf%C3%A9"},
	} {
		entries, err := fetch(serveFeed(t, tc.body))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].link != tc.want {
			t.Errorf("got %v, want %s", entries, tc.want)
		}
	}
}

func TestYouTube(t *testing.T) {
	const id = "UCabcdefghijklmnopqrstuv"
	const channel = "https://www.youtube.com/channel/" + id
	got, err := feedURL(channel + "/videos?view=0")
	if err != nil || got != "https://www.youtube.com/feeds/videos.xml?playlist_id=UULFabcdefghijklmnopqrstuv" {
		t.Errorf("feedURL: %q, %v", got, err)
	}
	page := `<link rel="canonical" href="/other"><link href='` + channel + `' media="all"
		rel = 'canonical'>`
	if got := canonicalChannel([]byte(page)); got != id {
		t.Errorf("canonicalChannel: got %q, want %q", got, id)
	}
}
