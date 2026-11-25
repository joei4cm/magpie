package library

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// madeNameFor is the name the library makes of a folder whose own name it
// can't hold: "skill-" and eight of the name's hash. Spelled out here so
// the file builds against a tree without madeName.
func madeNameFor(folder string) string {
	h := sha256.Sum256([]byte(folder))
	return "skill-" + hex.EncodeToString(h[:4])
}

// rentju on Discord (#7698): a skill whose name is in another script was
// nowhere. The name of the folder it is in is no name the library can
// take, so it was left out of the list of the skills the agents have of
// their own, and a folder of the library's own by such a name was never
// brought in. It is listed now, under the name it has where it is, and
// can be brought into the library, where it goes by a name the library
// can take: the one its SKILL.md gives, made fit, or one made of the
// folder's own name.
func TestSkillNamedInAnotherScriptIsFound(t *testing.T) {
	h := sandbox(t)
	claude := filepath.Join(h, ".claude/skills")
	// the folder and the SKILL.md name it in another script: the library
	// makes a name of the folder's own
	skill(t, filepath.Join(claude, "头脑风暴"), "头脑风暴", "头脑风暴")
	// the folder names it in another script, the SKILL.md in ASCII: it
	// goes by that name
	skill(t, filepath.Join(claude, "点子"), "ideas", "Ideas")

	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range v.FoundSkills {
		names = append(names, f.Name)
	}
	if !slices.Equal(names, []string{"头脑风暴", "点子"}) {
		t.Fatalf("found: %v", names)
	}

	// bringing one in: the library takes it under a name it can hold, its
	// folder goes by that name, and its SKILL.md is named as the library
	// names it, so an agent takes it for the skill it is
	ok(t)(ImportSkills([]string{"头脑风暴"}))
	want := madeNameFor("头脑风暴")
	if !nameRe.MatchString(want) {
		t.Fatalf("%q is no name the library can hold", want)
	}
	l, _ := load()
	s := l.skill(want)
	if s == nil {
		t.Fatalf("the library has no %s: %+v", want, l.Skills)
	}
	if s.Called != "头脑风暴" {
		t.Errorf("the name its SKILL.md gave is lost: %+v", s)
	}
	if _, err := os.Stat(filepath.Join(skillDir(want), "SKILL.md")); err != nil {
		t.Errorf("the skill's folder: %v", err)
	}
	if got := read(t, filepath.Join(skillDir(want), "SKILL.md")); !strings.Contains(got, "name: "+want) {
		t.Errorf("the SKILL.md is not named as the library names it: %q", got)
	}
	// the agent has it again, under the name the library knows it by
	if _, err := os.Stat(filepath.Join(claude, want, "SKILL.md")); err != nil {
		t.Errorf("Claude Code's folder: %v", err)
	}

	// Removing an imported skill puts the user's original file back.
	ok(t)(RemoveSkill(want))
	if got := read(t, filepath.Join(claude, "头脑风暴", "SKILL.md")); !strings.Contains(got, "name: 头脑风暴") {
		t.Errorf("the restored skill lost its original name: %q", got)
	}

	// the other one goes by the name its SKILL.md gives
	ok(t)(ImportSkills([]string{"点子"}))
	l, _ = load()
	if s := l.skill("ideas"); s == nil {
		t.Fatalf("the library has no ideas: %+v", l.Skills)
	}
	if _, err := os.Stat(filepath.Join(skillDir("ideas"), "SKILL.md")); err != nil {
		t.Errorf("the skill's folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(claude, "点子")); !os.IsNotExist(err) {
		t.Error("the folder kept the name the library can't hold")
	}
}

// A folder of the library's own by a name it can't hold is brought in as
// any other is, under a name it can: the one its SKILL.md gives, made
// fit, or one made of the folder's own name. Its SKILL.md is named as
// the library names it, so an agent takes it for the skill it is.
func TestSkillFolderNamedInAnotherScriptIsAdopted(t *testing.T) {
	sandbox(t)
	skill(t, filepath.Join(skillsDir(), "头脑风暴"), "头脑风暴", "头脑风暴")

	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := madeNameFor("头脑风暴")
	if len(v.Skills) != 1 || v.Skills[0].Name != want {
		t.Fatalf("the library's skills: %+v", v.Skills)
	}
	if _, err := os.Stat(filepath.Join(skillDir(want), "SKILL.md")); err != nil {
		t.Errorf("the skill's folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(skillsDir(), "头脑风暴")); !os.IsNotExist(err) {
		t.Error("the folder kept the name the library can't hold")
	}
	if got := read(t, filepath.Join(skillDir(want), "SKILL.md")); !strings.Contains(got, "name: "+want) {
		t.Errorf("the SKILL.md is not named as the library names it: %q", got)
	}
}

// A skill kept in ~/.agents/skills whose name is in another script can be
// handed over: the library takes it under a name it can hold, the folder
// moves into the library's own, and its SKILL.md is named as the library
// names it, so an agent takes it for the skill it is.
func TestHandOverNamedInAnotherScript(t *testing.T) {
	h := sandbox(t)
	noGoose(t, h)
	shared := filepath.Join(h, ".agents/skills")
	skill(t, filepath.Join(shared, "头脑风暴"), "头脑风暴", "头脑风暴")

	want := madeNameFor("头脑风暴")
	ok(t)(HandOverSkills([]string{"头脑风暴"}))
	if _, err := os.Lstat(filepath.Join(shared, "头脑风暴")); !os.IsNotExist(err) {
		t.Fatalf("still in ~/.agents/skills: %v", err)
	}
	l, _ := load()
	if s := l.skill(want); s == nil {
		t.Fatalf("the library has no %s: %+v", want, l.Skills)
	}
	lib := skillDir(want)
	if linked(lib) || !realFolder(lib) {
		t.Fatal("the library's isn't a folder of its own")
	}
	if read(t, filepath.Join(lib, "scripts/run.sh")) != "echo hi\n" {
		t.Fatal("its files didn't come along")
	}
	if got := read(t, filepath.Join(lib, "SKILL.md")); !strings.Contains(got, "name: "+want) {
		t.Errorf("the SKILL.md is not named as the library names it: %q", got)
	}
}

// A skill in a repository whose folder is named in another script is
// listed and can be added: it goes by a name the library can hold, and
// its SKILL.md is named as the library names it.
func TestSkillInAnotherScriptFromRepository(t *testing.T) {
	sandbox(t)
	fakeSkillRepo(t, map[string]string{
		"README.md":            "# skills\n",
		"skills/头脑风暴/SKILL.md": "---\nname: 头脑风暴\ndescription: 头脑风暴\n---\n\n# 头脑风暴\n",
	})

	p, err := ProbeSkills("https://github.com/example/skills")
	if err != nil {
		t.Fatal(err)
	}
	want := madeNameFor("头脑风暴")
	if len(p.Candidates) != 1 || p.Candidates[0].Name != want {
		t.Fatalf("candidates: %+v", p.Candidates)
	}
	if !nameRe.MatchString(p.Candidates[0].Name) {
		t.Errorf("%q is no name the library can hold", p.Candidates[0].Name)
	}
	ok(t)(InstallSkills("https://github.com/example/skills", []string{p.Candidates[0].Path}, nil))
	l, _ := load()
	if s := l.skill(want); s == nil {
		t.Fatalf("the library has no %s: %+v", want, l.Skills)
	}
	if got := read(t, filepath.Join(skillDir(want), "SKILL.md")); !strings.Contains(got, "name: "+want) {
		t.Errorf("the SKILL.md is not named as the library names it: %q", got)
	}
}
