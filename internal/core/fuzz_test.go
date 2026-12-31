package core

import "testing"

func FuzzParseProjects(f *testing.F) {
	seeds := []string{
		"",
		"null",
		"{bad",
		`{"success":true,"data":{"items":[]}}`,
		`{"success":true,"data":{"items":[{"title":"A","path":"/p","version":"6000","lastModified":null,"isFavorite":true,"missing":false},{"title":null,"path":null,"lastModified":123}]}}`,
		`{"success":true,"data":null}`,
		`{"success":false,"errors":[{"code":"E","message":"M"}]}`,
		`{"SUCCESS":true,"DATA":{"ITEMS":[{"TITLE":"X","PATH":"/x"}]}}`,
		`{"success":true,"data":{"items":[null,{"title":"A"}]}}`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		projects, err := ParseProjects(data)
		if err != nil {
			return
		}
		for _, p := range projects {
			_ = p.DisplayTitle()
		}
	})
}

func FuzzParseRunningEditors(f *testing.F) {
	seeds := []string{
		"",
		"null",
		"{bad",
		`{"success":true,"data":{"items":[]}}`,
		`{"success":true,"data":{"items":[{"projectPath":"/a","project":"/b","path":"/c","version":"6000","state":"running","pid":1234}]}}`,
		`{"success":true,"data":{"instances":[{"projectPath":"/a","pid":3000000000}]}}`,
		`{"success":true,"data":{"items":null,"instances":[{"projectPath":"/a","pid":"12"}]}}`,
		`{"success":true,"data":[]}`,
		`{"success":false,"errors":[{"code":"E","message":"M"}]}`,
		`{"success":true,"data":{"items":[null,5,"x",[],{"path":"/p","pid":-1}]}}`,
	}
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		running, err := ParseRunningEditors(data)
		if err != nil {
			return
		}
		for _, r := range running {
			if r.PID != nil {
				_ = *r.PID
			}
		}
	})
}
