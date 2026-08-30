package probe

import "slices"

func Catalog() []Probe {
	probes := make([]Probe, 0, 48)
	probes = append(probes, globalProbes()...)
	probes = append(probes, northAmericaProbes()...)
	probes = append(probes, europeProbes()...)
	probes = append(probes, japanProbes()...)
	probes = append(probes, koreaProbes()...)
	probes = append(probes, hongKongProbes()...)
	probes = append(probes, taiwanProbes()...)
	probes = append(probes, southeastAsiaProbes()...)
	probes = append(probes, oceaniaProbes()...)
	probes = append(probes, aiProbes()...)
	return probes
}

func Select(catalog []Probe, selection, detectedGroup string) []Probe {
	wanted := map[string]bool{}
	switch selection {
	case "all":
		for _, p := range catalog {
			wanted[p.ID] = true
		}
	case "ai":
		addGroup(catalog, wanted, "global")
		if detectedGroup != "" && detectedGroup != "global" {
			addGroup(catalog, wanted, detectedGroup)
		}
		addGroup(catalog, wanted, "ai")
	case "global":
		addGroup(catalog, wanted, "global")
	case "auto":
		addGroup(catalog, wanted, "global")
		if detectedGroup != "" && detectedGroup != "global" {
			addGroup(catalog, wanted, detectedGroup)
		}
	default:
		addGroup(catalog, wanted, "global")
		addGroup(catalog, wanted, selection)
	}

	selected := make([]Probe, 0, len(wanted))
	for _, p := range catalog {
		if wanted[p.ID] {
			selected = append(selected, p)
		}
	}
	return selected
}

func addGroup(catalog []Probe, wanted map[string]bool, group string) {
	for _, p := range catalog {
		if slices.Contains(p.Groups, group) {
			wanted[p.ID] = true
		}
	}
}
