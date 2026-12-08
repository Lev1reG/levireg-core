package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Lev1reG/levireg-core/internal/auth"
)

const contentPath = "/api/v1/content"

type contentResp struct {
	Hero struct {
		Phrases     []string `json:"phrases"`
		Description string   `json:"description"`
	} `json:"hero"`
	WorkExperiences []struct {
		ID             string  `json:"id"`
		Company        string  `json:"company"`
		Position       string  `json:"position"`
		Link           *string `json:"link"`
		EmploymentType string  `json:"employment_type"`
	} `json:"work_experiences"`
	Education []struct{ University string } `json:"education"`
	Projects  []struct {
		Title        string   `json:"title"`
		Link         *string  `json:"link"`
		Technologies []string `json:"technologies"`
	} `json:"projects"`
	Journey []struct{ Title string } `json:"journey"`
}

func TestContentAggregateIsPublicAndSeeded(t *testing.T) {
	e := newEnv(t)
	r := e.do("GET", contentPath, "", nil)
	want(t, r, 200, "ok")
	var c contentResp
	if err := json.Unmarshal(r.Data, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Hero.Phrases) != 5 || c.Hero.Phrases[0] != "Software Engineer" || c.Hero.Description == "" {
		t.Fatalf("hero = %+v", c.Hero)
	}
	if len(c.WorkExperiences) != 6 || c.WorkExperiences[0].Company != "ArachnoVa" || c.WorkExperiences[5].EmploymentType != "Part-Time" || c.WorkExperiences[0].ID == "" {
		t.Fatalf("work = %+v", c.WorkExperiences)
	}
	if len(c.Education) != 1 || c.Education[0].University != "Universitas Gadjah Mada" {
		t.Fatalf("education = %+v", c.Education)
	}
	if len(c.Projects) != 9 || c.Projects[0].Title != "Legal Kreatif" || c.Projects[8].Title != "LaLoChain" ||
		c.Projects[2].Link != nil || len(c.Projects[0].Technologies) != 5 {
		t.Fatalf("projects = %+v", c.Projects)
	}
	if len(c.Journey) != 1 || c.Journey[0].Title != "Launched Personal Website" {
		t.Fatalf("journey = %+v", c.Journey)
	}
}

func TestContentCollections(t *testing.T) {
	e := newEnv(t)
	for path, n := range map[string]int{"work-experiences": 6, "education": 1, "projects": 9, "journey": 1} {
		r := e.do("GET", contentPath+"/"+path, "", nil)
		want(t, r, 200, "ok")
		var items []map[string]any
		if err := json.Unmarshal(r.Data, &items); err != nil || len(items) != n {
			t.Fatalf("%s: %d items (%v), want %d", path, len(items), err, n)
		}
		if strings.Contains(string(r.Raw), `"meta"`) {
			t.Fatalf("%s must not be paginated", path)
		}
	}
}

func TestReplaceHero(t *testing.T) {
	e := newEnv(t)
	var phrases []string
	var desc string
	if err := e.pool.QueryRow(context.Background(), "SELECT phrases, description FROM content.hero").Scan(&phrases, &desc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // other tests expect the seeded Hero
		_, _ = e.pool.Exec(context.Background(), "UPDATE content.hero SET phrases = $1, description = $2", phrases, desc)
	})
	e.seed("alice", auth.RoleMember, true)
	e.seed("root", auth.RoleSuperadmin, true)
	path := contentPath + "/hero"
	member, root := e.token("alice"), e.token("root")
	body := map[string]any{"phrases": []string{" One ", "Two"}, "description": "  New text "}

	want(t, e.do("PUT", path, "", body), 401, "unauthorized")
	want(t, e.do("PUT", path, member, body), 403, "forbidden")

	for name, b := range map[string]map[string]any{
		"empty description": {"phrases": []string{"a"}, "description": " "},
		"no phrases":        {"phrases": []string{}, "description": "d"},
		"blank phrase":      {"phrases": []string{"a", " "}, "description": "d"},
		"null phrases":      {"description": "d"},
	} {
		r := e.do("PUT", path, root, b)
		if r.Status != 422 || r.Code != "validation_failed" || len(r.Errors) == 0 {
			t.Fatalf("%s: got %d %q %v", name, r.Status, r.Code, r.Errors)
		}
	}

	r := e.do("PUT", path, root, body)
	want(t, r, 200, "ok")
	r = e.do("GET", contentPath, "", nil)
	var c contentResp
	_ = json.Unmarshal(r.Data, &c)
	if len(c.Hero.Phrases) != 2 || c.Hero.Phrases[0] != "One" || c.Hero.Description != "New text" {
		t.Fatalf("hero = %+v", c.Hero)
	}
}
