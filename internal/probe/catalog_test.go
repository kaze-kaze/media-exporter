package probe

import (
	"reflect"
	"testing"
)

func TestSelect(t *testing.T) {
	catalog := []Probe{
		{ID: "global", Groups: []string{"global"}},
		{ID: "regional", Groups: []string{"japan"}},
		{ID: "ai", Groups: []string{"ai"}},
	}
	tests := []struct {
		name      string
		selection string
		detected  string
		want      []string
	}{
		{name: "auto", selection: "auto", detected: "japan", want: []string{"global", "regional"}},
		{name: "auto without regional group", selection: "auto", detected: "global", want: []string{"global"}},
		{name: "manual region", selection: "japan", want: []string{"global", "regional"}},
		{name: "global only", selection: "global", want: []string{"global"}},
		{name: "AI with detected region", selection: "ai", detected: "japan", want: []string{"global", "regional", "ai"}},
		{name: "AI without regional group", selection: "ai", detected: "global", want: []string{"global", "ai"}},
		{name: "all", selection: "all", want: []string{"global", "regional", "ai"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selected := Select(catalog, tt.selection, tt.detected)
			got := make([]string, 0, len(selected))
			for _, item := range selected {
				got = append(got, item.ID)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Select() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestViuRegion(t *testing.T) {
	if got := viuRegion("https://www.viu.com/ott/sg/en-us"); got != "sg" {
		t.Fatalf("viuRegion() = %q, want sg", got)
	}
	if got := viuRegion("https://www.viu.com/ott/no-service/"); got != "" {
		t.Fatalf("viuRegion() = %q, want empty", got)
	}
}

func TestCatalogContainsApprovedProbes(t *testing.T) {
	want := []string{
		"dazn", "paramount_plus",
		"philo", "sling_tv", "cbc_gem",
		"channel_4", "france_tv", "canal_plus",
		"hoy_tv",
		"kktv", "myvideo", "friday_video",
		"nhk_plus", "tver", "dmm_tv", "fod",
		"kbs_domestic",
		"bilibili_sea",
		"ten_play", "nine_now",
	}
	catalog := Catalog()
	if len(catalog) != 43 {
		t.Fatalf("Catalog() contains %d probes, want 43", len(catalog))
	}
	seen := make(map[string]bool, len(catalog))
	for _, item := range catalog {
		if seen[item.ID] {
			t.Fatalf("duplicate probe ID %q", item.ID)
		}
		if len(item.Groups) != 1 {
			t.Errorf("probe %q has %d groups, want exactly one", item.ID, len(item.Groups))
		}
		seen[item.ID] = true
	}
	for _, id := range want {
		if !seen[id] {
			t.Errorf("approved probe %q is missing", id)
		}
	}
}
