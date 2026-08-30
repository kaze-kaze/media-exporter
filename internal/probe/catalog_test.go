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
		{name: "manual region", selection: "japan", want: []string{"global", "regional"}},
		{name: "AI only", selection: "ai", want: []string{"ai"}},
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
