package main

import (
	"cmp"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

type mediaContent struct {
	Medium   string `xml:"medium,attr"`
	Type     string `xml:"type,attr"`
	Duration string `xml:"duration,attr"`
}

func (it item) mediaInfo(host string) (bool, int) {
	video := strings.HasPrefix(it.Enclosure.Type, "video/")
	switch host {
	case "youtube.com", "www.youtube.com", "m.youtube.com", "youtu.be":
		video = true
	}
	for _, media := range []mediaContent{it.Media, it.Group.Media} {
		if media.Medium == "video" || strings.HasPrefix(media.Type, "video/") {
			video = true
		}
	}
	return video, parseDuration(cmp.Or(it.Media.Duration, it.Group.Media.Duration, it.Duration))
}

// Feeds supply durations in seconds, MM:SS or HH:MM:SS.
func parseDuration(value string) int {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	parts := strings.SplitN(value, ":", 4)
	if len(parts) > 3 {
		return 0
	}
	seconds := 0
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 32)
		if err != nil || (i > 0 && n >= 60) {
			return 0
		}
		seconds = seconds*60 + int(n)
	}
	return seconds
}

func clock(seconds int) string {
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func (e entry) writePrompt(prompt *strings.Builder, hyperlinks bool) {
	if feed := cleanTitle(e.feedTitle); feed != "" {
		fmt.Fprintf(prompt, " %s", feed)
	}
	if !e.date.IsZero() {
		date := e.date.Format(time.DateOnly)
		if e.updatedOnly {
			date = "updated " + date
		}
		fmt.Fprintf(prompt, " (%s)", date)
	}
	prompt.WriteByte('\n')
	title := cleanTitle(e.title)
	linked := hyperlinks && title != ""
	if linked {
		title = e.hyperlink(title)
	}
	if e.seconds > 0 {
		title = strings.TrimSpace(title + " (" + clock(e.seconds) + ")")
	}
	if title != "" {
		fmt.Fprintln(prompt, title)
	}
	if !linked {
		fmt.Fprintln(prompt, e.link)
	}
}

func buildQueue(entries []entry, in io.Reader, out io.Writer, markSeen func(string) error) ([]entry, error) {
	readAction := actionReader(in, out)
	hyperlinks := useHyperlinks(out)
	var queue []entry
	var videos, seconds int
	for i := 0; ; {
		var prompt strings.Builder
		reviewing := i < len(entries)
		if reviewing {
			fmt.Fprintf(&prompt, "\n[%d/%d]", i+1, len(entries))
			entries[i].writePrompt(&prompt, hyperlinks)
		} else if len(queue) == 0 {
			return nil, nil
		}
		if len(queue) > 0 {
			fmt.Fprintf(&prompt, "\nQueued: %d | Videos: %d", len(queue), videos)
			if seconds > 0 {
				fmt.Fprintf(&prompt, " | Known duration: %s", clock(seconds))
			}
			prompt.WriteString("\n")
		}
		if _, err := io.WriteString(out, prompt.String()); err != nil {
			return nil, err
		}
		choices := ""
		if reviewing {
			choices = "[a]dd  [s]kip  [d]ismiss  "
		}
		if len(queue) > 0 {
			choices += "[o]pen queue  "
		}
		action, err := readAction(choices + "[q]uit > ")
		if err != nil {
			return nil, err
		}
		if action == "q" {
			return nil, nil
		}
		if action == "o" && len(queue) > 0 {
			return queue, nil
		}
		if !reviewing {
			continue
		}
		e := entries[i]
		switch action {
		case "a":
			queue = append(queue, e)
			if e.video {
				videos++
			}
			seconds += e.seconds
		case "d":
			if err := markSeen(e.link); err != nil {
				return nil, err
			}
		case "s":
		default:
			continue
		}
		i++
	}
}
