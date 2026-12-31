package core

import (
	"reflect"
	"testing"
)

func TestArgBuilders(t *testing.T) {
	t.Parallel()
	flags := []string{"--json", "--no-banner", "--non-interactive", "--no-pager", "--no-color"}
	tests := []struct {
		name string
		got  []string
		want []string
	}{
		{"list projects", ListProjectsArgs(), append([]string{"projects", "--all"}, flags...)},
		{"open", OpenProjectArgs(`C:\Projects\My Game`), append([]string{"open", `C:\Projects\My Game`}, flags...)},
		{"pin", SetPinnedArgs(`C:\Projects\A`, true), append([]string{"projects", "pin", `C:\Projects\A`}, flags...)},
		{"unpin", SetPinnedArgs(`C:\Projects\A`, false), append([]string{"projects", "unpin", `C:\Projects\A`}, flags...)},
		{"remove", RemoveProjectArgs(`C:\Projects\Old`), append([]string{"projects", "remove", `C:\Projects\Old`, "--force"}, flags...)},
		{"add", AddProjectArgs(`C:\Projects\New`), append([]string{"projects", "add", `C:\Projects\New`}, flags...)},
		{"close", CloseProjectArgs(`C:\Projects\Run`), append([]string{"close", `C:\Projects\Run`}, flags...)},
		{"editors", ListEditorsArgs(), append([]string{"editors", "-i"}, flags...)},
		{"running editors", ListRunningEditorsArgs(), append([]string{"editors", "running"}, flags...)},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if !reflect.DeepEqual(tt.got, tt.want) {
				t.Fatalf("args = %#v, want %#v", tt.got, tt.want)
			}
		})
	}
}

func TestArgBuildersReturnFreshSlices(t *testing.T) {
	t.Parallel()
	first := ListProjectsArgs()
	first[0] = "mutated"
	second := ListProjectsArgs()
	if second[0] != "projects" {
		t.Fatalf("ListProjectsArgs returned shared slice: %#v", second)
	}
	one := SetPinnedArgs("p", true)
	one[1] = "mutated"
	two := SetPinnedArgs("p", false)
	if two[1] != "unpin" {
		t.Fatalf("SetPinnedArgs returned shared slice: %#v", two)
	}
}
