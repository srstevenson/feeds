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

type promptStyle struct {
	hyperlinks       bool
	bold, dim, reset string
}

var terminalStyle = promptStyle{hyperlinks: true, bold: "\x1b[1m", dim: "\x1b[2m", reset: "\x1b[22m"}

func (s promptStyle) shortcut(action string) string {
	return "[" + s.bold + action[:1] + s.reset + "]" + action[1:]
}

func (e entry) writePrompt(prompt *strings.Builder, style promptStyle, summary string) {
	if feed := cleanTitle(e.feedTitle); feed != "" {
		fmt.Fprintf(prompt, " %s", feed)
	}
	if !e.date.IsZero() {
		date := e.date.Format(time.DateOnly)
		if e.updatedOnly {
			date = "updated " + date
		}
		fmt.Fprintf(prompt, " %s(%s)%s", style.dim, date, style.reset)
	}
	if summary != "" {
		fmt.Fprintf(prompt, "%s | %s%s", style.dim, summary, style.reset)
	}
	prompt.WriteByte('\n')
	title := cleanTitle(e.title)
	linked := style.hyperlinks && title != ""
	if linked {
		title = style.bold + e.hyperlink(title) + style.reset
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

func queueSummary(total, videos, seconds int) string {
	var counts []string
	add := func(n int, label string) {
		if n == 0 {
			return
		}
		if n != 1 {
			label += "s"
		}
		counts = append(counts, fmt.Sprintf("%d %s", n, label))
	}
	add(total-videos, "article")
	add(videos, "video")
	summary := "Queued: " + strings.Join(counts, ", ")
	if seconds > 0 {
		summary += " (" + clock(seconds) + " known)"
	}
	return summary
}

func buildQueue(entries []entry, in io.Reader, out io.Writer, markSeen func(string) error) ([]entry, error) {
	readAction := actionReader(in, out)
	var style promptStyle
	if useHyperlinks(out) {
		style = terminalStyle
	}
	review := style.shortcut("add") + "  " + style.shortcut("skip") + "  " + style.shortcut("dismiss") + "  "
	open := style.shortcut("open queue") + "  "
	quit := style.shortcut("quit") + " > "
	var queue []entry
	var videos, seconds int
	var summary string
	for i := 0; ; {
		var prompt strings.Builder
		reviewing := i < len(entries)
		if reviewing {
			fmt.Fprintf(&prompt, "\n%s[%d/%d]%s", style.dim, i+1, len(entries), style.reset)
			entries[i].writePrompt(&prompt, style, summary)
		} else if len(queue) > 0 {
			fmt.Fprintf(&prompt, "\n%s%s%s\n", style.dim, summary, style.reset)
		} else {
			return nil, nil
		}
		if _, err := io.WriteString(out, prompt.String()); err != nil {
			return nil, err
		}
		choices := ""
		if reviewing {
			choices = review
		}
		if len(queue) > 0 {
			choices += open
		}
		action, err := readAction(choices + quit)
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
			summary = queueSummary(len(queue), videos, seconds)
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
