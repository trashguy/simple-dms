package ui

import (
	"fmt"

	"github.com/trashguy/simple-dms/internal/service"
)

func convertDiff(result *service.DiffResult) *DiffViewData {
	data := &DiffViewData{
		Additions: result.Diff.Additions,
		Deletions: result.Diff.Deletions,
	}

	for _, hunk := range result.Diff.Hunks {
		vm := DiffHunkVM{
			Header: fmt.Sprintf("@@ -%d,%d +%d,%d @@", hunk.OldStart, hunk.OldLines, hunk.NewStart, hunk.NewLines),
		}

		oldLine := hunk.OldStart
		newLine := hunk.NewStart

		for _, line := range hunk.Lines {
			dlvm := DiffLineVM{
				Op:      line.Op,
				Content: line.Content,
			}

			switch line.Op {
			case "equal":
				oldNum := oldLine
				newNum := newLine
				dlvm.OldLineNum = &oldNum
				dlvm.NewLineNum = &newNum
				oldLine++
				newLine++
			case "delete":
				oldNum := oldLine
				dlvm.OldLineNum = &oldNum
				oldLine++
			case "insert":
				newNum := newLine
				dlvm.NewLineNum = &newNum
				newLine++
			}

			vm.Lines = append(vm.Lines, dlvm)
		}

		data.Hunks = append(data.Hunks, vm)
	}

	return data
}
