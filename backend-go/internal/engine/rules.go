package engine

import (
	"fmt"
	"slices"
	"strings"

	"myseat/internal/model"
)

// EvaluateRules counts all free seats in seatMap, skips front rows, finds
// physically contiguous FREE seat runs meeting minAdjacent (and bestsellerOnly),
// and formats a concise summary.
func EvaluateRules(seatMap *model.NormalizedSeatMap, rules model.SeatRules) (freeCount int, blocks []model.MatchedBlock, summary string) {
	blocks = []model.MatchedBlock{}
	if seatMap == nil {
		return 0, blocks, FormatMatchSummary(0, blocks)
	}

	rules = rules.Normalize()

	for _, row := range seatMap.Rows {
		for _, cell := range row.Cells {
			if cell.State == model.SeatFree {
				freeCount++
			}
		}

		if row.ScreenRowIndex < rules.SkipFrontRows || len(row.Cells) == 0 {
			continue
		}

		cells := sortedCells(row.Cells)

		var run []model.SeatCell
		flushRun := func() {
			if len(run) < rules.MinAdjacent {
				run = nil
				return
			}
			hasBestseller := false
			seats := make([]string, len(run))
			for i, c := range run {
				seats[i] = c.DisplayNumber
				if c.IsBestseller {
					hasBestseller = true
				}
			}
			if rules.BestsellerOnly && !hasBestseller {
				run = nil
				return
			}
			firstDisplay := run[0].DisplayNumber
			lastDisplay := run[len(run)-1].DisplayNumber
			blocks = append(blocks, model.MatchedBlock{
				Key:           fmt.Sprintf("%s|%s|%s-%s", row.AreaLabel, row.RowLabel, firstDisplay, lastDisplay),
				AreaLabel:     row.AreaLabel,
				RowLabel:      row.RowLabel,
				Seats:         seats,
				SeatCount:     len(run),
				HasBestseller: hasBestseller,
				Price:         row.Price,
			})
			run = nil
		}

		for _, cell := range cells {
			if cell.State != model.SeatFree {
				flushRun()
				continue
			}
			if len(run) > 0 && cell.ColumnIndex != run[len(run)-1].ColumnIndex+1 {
				flushRun()
			}
			run = append(run, cell)
		}
		flushRun()
	}

	return freeCount, blocks, FormatMatchSummary(freeCount, blocks)
}

func sortedCells(cells []model.SeatCell) []model.SeatCell {
	if len(cells) <= 1 {
		return cells
	}
	alreadySorted := true
	for i := 1; i < len(cells); i++ {
		if cells[i].ColumnIndex < cells[i-1].ColumnIndex {
			alreadySorted = false
			break
		}
	}
	if alreadySorted {
		return cells
	}
	cp := make([]model.SeatCell, len(cells))
	copy(cp, cells)
	slices.SortFunc(cp, func(a, b model.SeatCell) int {
		return a.ColumnIndex - b.ColumnIndex
	})
	return cp
}

// FormatMatchSummary formats the match status line for WatchDTO.
func FormatMatchSummary(freeCount int, blocks []model.MatchedBlock) string {
	if freeCount == 0 {
		return "Sold out"
	}
	if len(blocks) == 0 {
		return fmt.Sprintf("%d free · No matching blocks", freeCount)
	}
	return fmt.Sprintf("%d free · Match: %s", freeCount, FormatBlocksShort(blocks))
}

// FormatBlocksShort formats up to 3 matched blocks for lock-screen notifications and summaries.
func FormatBlocksShort(blocks []model.MatchedBlock) string {
	if len(blocks) == 0 {
		return ""
	}
	const maxPreview = 3
	limit := min(len(blocks), maxPreview)
	parts := make([]string, 0, limit)
	for i := 0; i < limit; i++ {
		b := blocks[i]
		seatRange := ""
		if len(b.Seats) == 1 {
			seatRange = b.Seats[0]
		} else if len(b.Seats) > 1 {
			seatRange = b.Seats[0] + "-" + b.Seats[len(b.Seats)-1]
		}
		parts = append(parts, fmt.Sprintf("Row %s (%s)", b.RowLabel, seatRange))
	}
	out := strings.Join(parts, ", ")
	if len(blocks) > maxPreview {
		out += fmt.Sprintf(" +%d more", len(blocks)-maxPreview)
	}
	return out
}
