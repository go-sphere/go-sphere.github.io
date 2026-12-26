package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		target := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func newRepo(t *testing.T, root, name string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(root, name)
	writeFiles(t, dir, files)
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "docs"},
	} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

func readBody(t *testing.T, file string) (frontMatter, body string) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	frontMatter, body, ok := strings.Cut(strings.TrimPrefix(string(data), "---\n"), "---\n\n")
	if !ok {
		t.Fatalf("%s has no front matter:\n%s", file, data)
	}
	return frontMatter, body
}

func TestRun(t *testing.T) {
	root, content := t.TempDir(), t.TempDir()
	newRepo(t, root, "demo", map[string]string{
		"README.md": "# The demo library\n\n" +
			"[guide](docs/USER_GUIDE.md#start) [pkg](./pkg) [code](main.go) [dir](cmd) [top](#top)\n" +
			"[site](https://go-sphere.github.io/docs/guides) [other](https://example.com/a)\n" +
			"`[not](a-link)` ![shot](docs/images/a.png)\n" +
			"<img src=\"docs/images/a.png\">\n\n" +
			"```sh\n# not a title\n[x](nowhere)\n```\n",
		"docs/USER_GUIDE.md": "# Guide\n\n[back](../README.md) [root](/main.go)\n",
		"docs/old/notes.md":  "# Left out\n",
		"docs/images/a.png":  "png",
		"pkg/README.md":      "# pkg\n",
		"main.go":            "package main\n",
		"cmd/x.go":           "package main\n",
	})
	newRepo(t, root, "theme", map[string]string{
		"README.md":                "# theme\n",
		"site/docs/_index.md":      "---\ntitle: Docs\n---\n",
		"site/docs/writing/ico.md": "---\ntitle: Icons\n---\n\n[a](/docs/writing#b)\n",
	})
	writeFiles(t, content, map[string]string{
		"docs/_index.md":    "---\ntitle: By hand\n---\n",
		"dropped/_index.md": "---\n" + marker + "\n---\n",
	})
	repos := []repo{
		{name: "demo", menu: "libraries", pages: []string{"pkg/README.md"}, skip: "docs/old"},
		{name: "theme", menu: "toolchains", hugo: "site/docs"},
	}
	// The second run replaces what the first one wrote.
	for range 2 {
		if err := run(root, content, repos); err != nil {
			t.Fatal(err)
		}
	}

	frontMatter, body := readBody(t, filepath.Join(content, "demo", "_index.md"))
	for _, want := range []string{
		"title: \"The demo library\"\n", "linkTitle: demo\n", "parent: libraries\n", "lastmod: 2",
		"editURL: https://github.com/go-sphere/demo/edit/master/README.md\n",
	} {
		if !strings.Contains(frontMatter, want) {
			t.Errorf("front matter has no %q:\n%s", want, frontMatter)
		}
	}
	wantBody := "[guide](/demo/user-guide/#start) [pkg](/demo/pkg/) " +
		"[code](https://github.com/go-sphere/demo/blob/master/main.go) " +
		"[dir](https://github.com/go-sphere/demo/tree/master/cmd) [top](#top)\n" +
		"[site](/docs/guides) [other](https://example.com/a)\n" +
		"`[not](a-link)` ![shot](/demo/images/a.png)\n" +
		"<img src=\"/demo/images/a.png\">\n\n" +
		"```sh\n# not a title\n[x](nowhere)\n```\n"
	if body != wantBody {
		t.Errorf("README.md became\n%s\nwant\n%s", body, wantBody)
	}

	_, body = readBody(t, filepath.Join(content, "demo", "user-guide.md"))
	if want := "[back](/demo/) [root](https://github.com/go-sphere/demo/blob/master/main.go)\n"; body != want {
		t.Errorf("docs/USER_GUIDE.md became\n%s\nwant\n%s", body, want)
	}
	_, body = readBody(t, filepath.Join(content, "theme", "writing", "ico.md"))
	if want := "[a](/theme/writing#b)\n"; body != want {
		t.Errorf("the page of the theme became\n%s\nwant\n%s", body, want)
	}

	for file, want := range map[string]bool{
		"docs/_index.md":    true,
		"demo/images/a.png": true,
		"demo/pkg.md":       true,
		"demo/old/notes.md": false,
		"dropped/_index.md": false,
	} {
		if _, err := os.Stat(filepath.Join(content, file)); (err == nil) != want {
			t.Errorf("%s exists: %t, want %t", file, err == nil, want)
		}
	}
}

func TestRunLeavesContentOnError(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"broken link":        {"README.md": "# demo\n\n[gone](docs/gone.md)\n"},
		"outside repository": {"README.md": "# demo\n\n[up](../other/README.md)\n"},
		"no title":           {"README.md": "text\n"},
		"same page":          {"README.md": "# demo\n", "docs/README.md": "# demo\n"},
	} {
		t.Run(name, func(t *testing.T) {
			root, content := t.TempDir(), t.TempDir()
			newRepo(t, root, "demo", files)
			old := filepath.Join(content, "demo", "_index.md")
			writeFiles(t, content, map[string]string{"demo/_index.md": "---\n" + marker + "\n---\n"})
			if err := run(root, content, []repo{{name: "demo", menu: "libraries"}}); err == nil {
				t.Fatal("no error")
			}
			if _, err := os.Stat(old); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestRunKeepsPagesWrittenByHand(t *testing.T) {
	root, content := t.TempDir(), t.TempDir()
	newRepo(t, root, "docs", map[string]string{"README.md": "# docs\n"})
	writeFiles(t, content, map[string]string{"docs/_index.md": "---\ntitle: By hand\n---\n"})
	if err := run(root, content, []repo{{name: "docs", menu: "libraries"}}); err == nil {
		t.Fatal("no error")
	}
	if _, err := os.Stat(filepath.Join(content, "docs", "_index.md")); err != nil {
		t.Error(err)
	}
}
