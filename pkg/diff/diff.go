package diff

import (
	"strings"

	"github.com/hexops/gotextdiff"
	"github.com/hexops/gotextdiff/myers"
	"github.com/hexops/gotextdiff/span"
)

type Hunk struct {
	OldStart int    `json:"old_start"`
	OldLines int    `json:"old_lines"`
	NewStart int    `json:"new_start"`
	NewLines int    `json:"new_lines"`
	Lines    []Line `json:"lines"`
}

type Line struct {
	Op      string `json:"op"`
	Content string `json:"content"`
}

type Result struct {
	Hunks     []Hunk `json:"hunks"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
}

func Compute(oldContent, newContent string) Result {
	edits := myers.ComputeEdits(span.URIFromPath("old.md"), oldContent, newContent)
	unified := gotextdiff.ToUnified("old.md", "new.md", oldContent, edits)

	result := Result{}

	for _, hunk := range unified.Hunks {
		h := Hunk{
			OldStart: hunk.FromLine,
			NewStart: hunk.ToLine,
		}

		for _, line := range hunk.Lines {
			l := Line{
				Content: strings.TrimSuffix(line.Content, "\n"),
			}
			switch line.Kind {
			case gotextdiff.Equal:
				l.Op = "equal"
				h.OldLines++
				h.NewLines++
			case gotextdiff.Delete:
				l.Op = "delete"
				h.OldLines++
				result.Deletions++
			case gotextdiff.Insert:
				l.Op = "insert"
				h.NewLines++
				result.Additions++
			}
			h.Lines = append(h.Lines, l)
		}

		result.Hunks = append(result.Hunks, h)
	}

	return result
}
