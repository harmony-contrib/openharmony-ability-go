package services

// StatusMenuGroups preserves top-level separators as native menu groups.
func StatusMenuGroups(items []MenuItem) [][]MenuItem {
	var groups [][]MenuItem
	var group []MenuItem
	for _, item := range items {
		if item.Separator {
			if len(group) != 0 {
				groups = append(groups, group)
				group = nil
			}
			continue
		}
		group = append(group, item)
	}
	if len(group) != 0 {
		groups = append(groups, group)
	}
	return groups
}
