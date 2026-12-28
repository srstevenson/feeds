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
	"sync"
	"sync/atomic"
	"testing"
	"time"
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
	writeFile(t, filepath.Join(dir, "vi"), editor, 0700)
	if err := editFeeds(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VISUAL", "")
	if err := editFeeds(); err == nil {
		t.Fatal("expected missing editor to fail")
	}
	t.Setenv("EDITOR", "vi")
	if err := editFeeds(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", "")
	if err := editFeeds(); err != nil {
		t.Fatal(err)
	}
	const feed = "https://example.org/feed\n"
	data, err := os.ReadFile(filepath.Join(dir, "feeds", "feeds"))
	if err != nil || string(data) != strings.Repeat(feed, 3) {
		t.Fatalf("feeds: %q, %v", data, err)
	}
}

func runCLI(t *testing.T, args ...string) string {
	t.Helper()
	return runWithInput(t, "", args...)
}

func runWithInput(t *testing.T, input string, args ...string) string {
	t.Helper()
	var out, stderr strings.Builder
	if code := cli(args, strings.NewReader(input), &out, &stderr); code != 0 {
		t.Fatalf("feeds %v: exit %d: %s", args, code, stderr.String())
	}
	return out.String()
}

func TestUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--open=false"},
		{"preview"}, {"queue"}, {"open"},
		{"--limit", "1"}, {"--plain"},
		{"add"},
		{"history", "feeds"},
		{"feeds"},
		{"open", "feeds"},
		{"edit", "feeds"},
		{"add", "https://example.org/feed", "feeds"},
		{"prune", "feeds"},
		{"prune", "--limit", "1"},
		{"history", "--plain"},
	} {
		if code := cli(args, nil, io.Discard, io.Discard); code != 2 {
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
	path := filepath.Join(dir, "feeds", "feeds")
	if data, err := os.ReadFile(path); err != nil || string(data) != source+"\n" {
		t.Fatalf("default feeds: %q, %v", data, err)
	}
	const active = "https://example.org/active"
	const original = "# comment\n# " + disabled + "\n# " + active + "\n" + active
	writeFile(t, path, original, 0600)
	runCLI(t, "add", active)
	for _, invalid := range []string{disabled, "bad", source + "\n" + source} {
		if cli([]string{"add", invalid}, nil, io.Discard, io.Discard) != 1 {
			t.Errorf("accepted %q", invalid)
		}
	}
	runCLI(t, "add", source)
	if data, err := os.ReadFile(path); err != nil || string(data) != original+"\n"+source+"\n" {
		t.Fatalf("feeds: %q, %v", data, err)
	}
}

func writeFile(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func TestRedirectedOutput(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	out, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuietly(out)
	if useHyperlinks(out) {
		t.Fatal("redirected output should use plain URLs")
	}
}

func stubBrowser(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("FAIL", "")
	t.Setenv("PATH", dir)
	t.Setenv("LOG", filepath.Join(dir, "attempts"))
	for _, opener := range []string{"open", "xdg-open"} {
		writeFile(t, filepath.Join(dir, opener), `#!/bin/sh
echo "$1" >> "$LOG"
[ "$1" != "$FAIL" ]
`, 0700)
	}
}

func TestRun(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	stubBrowser(t, dir)
	const retry = "https://example.org/retry"
	const post = "https://example.org/post"
	writeFile(t, filepath.Join(dir, "feeds", "feeds"), serveFeed(t, `<feed>
		<entry><title>Retry</title><link href="`+retry+`"/></entry>
		<entry><link href="`+post+`"/></entry>
	</feed>`), 0600)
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
	var stderr strings.Builder
	if code := cli(nil, strings.NewReader("a\na\no\n"), io.Discard, &stderr); code != 0 || !strings.Contains(stderr.String(), retry) {
		t.Fatalf("open: exit %d, stderr: %s", code, stderr.String())
	}
	check("attempts", retry+"\n"+post+"\n")
	check("state/feeds/seen", post+"\n")

	t.Setenv("FAIL", "")
	if got := runCLI(t); !strings.Contains(got, retry) || strings.Contains(got, post) {
		t.Errorf("remaining links: %q", got)
	}
	check("attempts", retry+"\n"+post+"\n")
	check("state/feeds/seen", post+"\n")

	writeFile(t, filepath.Join(dir, "state", "feeds", "seen"), post, 0600)
	runWithInput(t, "a\no\n")
	const attempts = retry + "\n" + post + "\n" + retry + "\n"
	check("attempts", attempts)
	check("state/feeds/seen", post+"\n"+retry+"\n")

	if got := runCLI(t, "history"); got != post+"\n"+retry+"\n" {
		t.Fatalf("history: %q", got)
	}
	runCLI(t)
	check("attempts", attempts)

	t.Setenv("FAIL", retry)
	writeFile(t, filepath.Join(dir, "state", "feeds", "seen"), post+"\n", 0600)
	if code := cli(nil, strings.NewReader("a\no\n"), io.Discard, io.Discard); code != 1 {
		t.Errorf("all browser attempts failed: exit %d, want 1", code)
	}
	check("state/feeds/seen", post+"\n")
}

func TestHistoryLock(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	writeFile(t, filepath.Join(dir, "feeds", "feeds"), "", 0600)
	lock, err := lockHistory()
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuietly(lock)
	for _, args := range [][]string{nil, {"prune"}} {
		var stderr strings.Builder
		if cli(args, nil, io.Discard, &stderr) != 1 || !strings.Contains(stderr.String(), "history is in use") {
			t.Errorf("%v did not report a busy history: %s", args, stderr.String())
		}
	}
	runCLI(t, "history")
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	const first = "https://example.org/first"
	const second = "https://example.org/second"
	const history = second + "\nhttps://example.org/gone\n" + first + "\n"
	a := serveFeed(t, `<feed><entry><link href="`+first+`"/></entry></feed>`)
	b := serveFeed(t, `<feed><entry><link href="`+second+`"/></entry></feed>`)
	writeFile(t, filepath.Join(dir, "feeds", "seen"), history, 0600)
	for _, feeds := range []string{
		a + "\n" + serveFeed(t, `<broken>`),
		a + "\n" + serveFeed(t, `<feed xml:base="%zz"/>`),
		"# " + a,
	} {
		writeFile(t, filepath.Join(dir, "feeds", "feeds"), feeds, 0600)
		if cli([]string{"prune"}, nil, io.Discard, io.Discard) != 1 {
			t.Errorf("prune succeeded for %q", feeds)
		}
		if got := runCLI(t, "history"); got != history {
			t.Fatalf("history changed: %q", got)
		}
	}
	writeFile(t, filepath.Join(dir, "feeds", "feeds"), a+"\n"+b, 0600)
	runCLI(t, "prune")
	if got := runCLI(t, "history"); got != second+"\n"+first+"\n" {
		t.Fatalf("history: %q", got)
	}
}

func checkLinks(t *testing.T, entries []entry, want ...string) {
	t.Helper()
	var got []string
	for _, e := range entries {
		got = append(got, e.link)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestOldestUnseen(t *testing.T) {
	at := func(day int) time.Time { return time.Date(2026, time.January, day, 0, 0, 0, 0, time.UTC) }
	// The second duplicate is older. Equal dates retain feed order.
	entries := []entry{
		{link: "seven", date: at(7)}, {link: "duplicate", date: at(5), title: "Newer"},
		{link: "first", date: at(4)}, {link: "six", date: at(6)},
		{link: "seen", date: at(1)}, {link: "two", date: at(2)},
		{link: "second", date: at(4)}, {link: "duplicate", date: at(3), title: "Older"},
	}
	got := oldestUnseen(entries, []byte("seen\n"))
	checkLinks(t, got, "two", "duplicate", "first", "second", "six", "seven")
	if got[1].title != "Older" {
		t.Errorf("duplicate title: %q", got[1].title)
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
	entries, _, err := fetchFeeds(rss + "\n" + atom)
	if err != nil {
		t.Fatal(err)
	}
	checkLinks(t, oldestUnseen(entries, nil),
		"https://example.org/first", "https://example.org/middle", "https://example.org/last")
}

func TestBrokenFeed(t *testing.T) {
	broken := serveFeed(t, `<feed><entry>`)
	valid := serveFeed(t, `<feed><entry><link href="https://example.org/post"/></entry></feed>`)
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	path := filepath.Join(dir, "feeds", "feeds")
	writeFile(t, path, broken, 0600)
	if code := cli(nil, nil, io.Discard, io.Discard); code != 1 {
		t.Errorf("all feeds broken: exit %d, want 1", code)
	}
	writeFile(t, path, broken+"\n"+serveFeed(t, `<feed/>`), 0600)
	runCLI(t)
	writeFile(t, path, broken+"\n"+valid, 0600)
	var out, stderr strings.Builder
	if code := cli(nil, strings.NewReader("q\n"), &out, &stderr); code != 0 || !strings.Contains(stderr.String(), broken) {
		t.Fatalf("feeds: exit %d, stderr: %s", code, stderr.String())
	}
	if got := out.String(); !strings.Contains(got, "[1/1]") || !strings.Contains(got, "https://example.org/post\n") {
		t.Errorf("expected only the post from the valid feed, got %q", got)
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
	entries, err := fetch(feed)
	if err != nil {
		t.Fatal(err)
	}
	checkLinks(t, entries, "https://example.org/post", "http://example.org/other")
}

func TestArticlePrompt(t *testing.T) {
	const link = "https://example.org/post"
	const hyperlink = "\x1b]8;;" + link + "\x1b\\News & updates\x1b]8;;\x1b\\"
	const want = " The Blog\n\x1b[1m" + hyperlink + "\x1b[22m\n"
	for _, body := range []string{
		`<rss><channel><title>The Blog</title><item><title><![CDATA[News & updates]]></title><link>` + link + `</link></item></channel></rss>`,
		`<feed><title> The&#x9c;Blog </title><entry><title> News&#10;&amp;&#x9c;updates </title><link href="` + link + `"/></entry></feed>`,
		`<RDF><channel><title>The Blog</title></channel><item><title>News &amp; updates</title><link>` + link + `</link></item></RDF>`,
	} {
		entries, err := fetch(serveFeed(t, body))
		if err != nil || len(entries) != 1 {
			t.Fatalf("fetch: %v, %v", entries, err)
		}
		var prompt strings.Builder
		entries[0].writePrompt(&prompt, terminalStyle)
		if got := prompt.String(); got != want {
			t.Errorf("prompt: got %q, want %q", got, want)
		}
	}
}

func TestFetchFeedsConcurrently(t *testing.T) {
	var active atomic.Int32
	ready := make(chan struct{})
	release := sync.OnceFunc(func() { close(ready) })
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := active.Add(1)
		defer active.Add(-1)
		if n > feedWorkers {
			t.Errorf("%d concurrent requests, limit is %d", n, feedWorkers)
		}
		if n == feedWorkers {
			release()
		}
		select {
		case <-ready:
		case <-time.After(5 * time.Second):
			t.Error("timed out waiting for concurrent requests")
			release()
			return
		}
		_, _ = fmt.Fprintf(w, "<rss><channel><item><link>%s</link></item></channel></rss>", r.URL.Path)
	}))
	defer server.Close()

	var sources []string
	for i := range 2 * feedWorkers {
		sources = append(sources, fmt.Sprintf("%s/%d", server.URL, i))
	}
	entries, loaded, err := fetchFeeds(strings.Join(sources, "\n"))
	if err != nil || loaded != len(sources) {
		t.Fatalf("loaded %d feeds: %v", loaded, err)
	}
	checkLinks(t, entries, sources...)
}

func TestFetch(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`<rss xml:base="https://example.org/"><channel xml:base="posts/">
			<item><link>one</link></item></channel></rss>`, "https://example.org/posts/one"},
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

func TestYouTubeFeedTitle(t *testing.T) {
	const uploads = `<yt:playlistId>UULFabcdefghijklmnopqrstuv</yt:playlistId>`
	const author = `<author><name>Computerphile</name></author>`
	for _, tc := range []struct{ metadata, want string }{
		{uploads + author, "Computerphile"},
		{uploads, "Videos"},
		{uploads + `<author><name>  </name></author>`, "Videos"},
		{`<yt:playlistId>PL123</yt:playlistId>` + author, "Videos"},
		{author, "Videos"},
	} {
		body := `<feed xmlns="http://www.w3.org/2005/Atom" xmlns:yt="http://www.youtube.com/xml/schemas/2015">
			<title>Videos</title>` + tc.metadata + `
			<entry><link href="https://example.org/video"/></entry></feed>`
		entries, err := fetch(serveFeed(t, body))
		if err != nil || len(entries) != 1 {
			t.Fatalf("fetch: %v, %v", entries, err)
		}
		if got := entries[0].feedTitle; got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.metadata, got, tc.want)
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
