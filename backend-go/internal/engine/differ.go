package engine

import "myseat/internal/model"

// DiffNewBlocks returns blocks in current whose Key was not present in lastAlertedKeys,
// alongside all keys currently open in current.
func DiffNewBlocks(current []model.MatchedBlock, lastAlertedKeys []string) (newBlocks []model.MatchedBlock, currentKeys []string) {
	seen := make(map[string]struct{}, len(lastAlertedKeys))
	for _, k := range lastAlertedKeys {
		seen[k] = struct{}{}
	}

	newBlocks = []model.MatchedBlock{}
	currentKeys = make([]string, 0, len(current))
	for _, b := range current {
		currentKeys = append(currentKeys, b.Key)
		if _, ok := seen[b.Key]; !ok {
			newBlocks = append(newBlocks, b)
		}
	}
	return newBlocks, currentKeys
}

// CollectFreeSeatKeys returns canonical SeatKey entries for all FREE seats in seatMap.
func CollectFreeSeatKeys(seatMap *model.NormalizedSeatMap) []string {
	if seatMap == nil {
		return []string{}
	}
	keys := make([]string, 0)
	for _, row := range seatMap.Rows {
		for _, cell := range row.Cells {
			if cell.State == model.SeatFree {
				keys = append(keys, model.SeatKey(row.AreaLabel, row.RowLabel, cell.DisplayNumber))
			}
		}
	}
	return keys
}

// DiffNewlyUnblockedBlocks returns matched blocks containing at least one seat that
// transitioned from non-free (not in knownFreeKeys) to free (in currentFreeKeys),
// the newly unblocked seat keys within those blocks, and the updated notified seat keys
// (preserving previously notified seats that are still free).
func DiffNewlyUnblockedBlocks(
	blocks []model.MatchedBlock,
	currentFreeKeys, knownFreeKeys, prevNotifiedKeys []string,
) (alertBlocks []model.MatchedBlock, newlyUnblockedInAlertBlocks []string, updatedNotifiedKeys []string) {
	knownSet := make(map[string]struct{}, len(knownFreeKeys))
	for _, k := range knownFreeKeys {
		knownSet[k] = struct{}{}
	}

	currentSet := make(map[string]struct{}, len(currentFreeKeys))
	newlyUnblockedSet := make(map[string]struct{})
	for _, k := range currentFreeKeys {
		currentSet[k] = struct{}{}
		if _, wasKnown := knownSet[k]; !wasKnown {
			newlyUnblockedSet[k] = struct{}{}
		}
	}

	alertBlocks = []model.MatchedBlock{}
	newlyUnblockedInAlertBlocks = []string{}
	addedInAlerts := make(map[string]struct{})

	for _, b := range blocks {
		hasNew := false
		for _, seat := range b.Seats {
			sk := model.SeatKey(b.AreaLabel, b.RowLabel, seat)
			if _, isNew := newlyUnblockedSet[sk]; isNew {
				hasNew = true
				if _, seen := addedInAlerts[sk]; !seen {
					addedInAlerts[sk] = struct{}{}
					newlyUnblockedInAlertBlocks = append(newlyUnblockedInAlertBlocks, sk)
				}
			}
		}
		if hasNew {
			alertBlocks = append(alertBlocks, b)
		}
	}

	updatedNotifiedKeys = []string{}
	seenNotified := make(map[string]struct{}, len(prevNotifiedKeys)+len(newlyUnblockedInAlertBlocks))
	for _, k := range prevNotifiedKeys {
		if _, stillFree := currentSet[k]; stillFree {
			if _, seen := seenNotified[k]; !seen {
				seenNotified[k] = struct{}{}
				updatedNotifiedKeys = append(updatedNotifiedKeys, k)
			}
		}
	}
	for _, k := range newlyUnblockedInAlertBlocks {
		if _, seen := seenNotified[k]; !seen {
			seenNotified[k] = struct{}{}
			updatedNotifiedKeys = append(updatedNotifiedKeys, k)
		}
	}

	return alertBlocks, newlyUnblockedInAlertBlocks, updatedNotifiedKeys
}
