package main

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

var bindingLocationRE = regexp.MustCompile(`\bBINDING_LOCATION_[A-Z_]+\b`)

var knownBindingLocations = map[string]struct{}{
	"BINDING_LOCATION_UNSPECIFIED": {},
	"BINDING_LOCATION_QUERY":       {},
	"BINDING_LOCATION_URI":         {},
	"BINDING_LOCATION_JSON":        {},
	"BINDING_LOCATION_FORM":        {},
	"BINDING_LOCATION_HEADER":      {},
}

const githubAPIRepoLinkPrefix = "https://api.github.com/repos/" + "go-sphere/"

func TestContentDocsDoNotUseGitHubAPIRepoLinks(t *testing.T) {
	walkMarkdown(t, "content", func(path, text string) {
		if strings.Contains(text, githubAPIRepoLinkPrefix) {
			t.Errorf("%s contains a GitHub API repository link", path)
		}
	})
}

// staleAPIPatterns are spellings of APIs that were removed or whose use is now
// wrong at the current sphere / plugin HEAD. Only the upgrading guide may name
// them, because it tells readers what to replace them with.
var staleAPIPatterns = []string{
	"WithLoggerInit",                                 // removed from sphere/core/boot
	"return httpx.ParseError(",                       // custom parsers must fall back to httpz.ParseError
	"default `httpx.ParseError` fallback",            // same
	"Default: `github.com/go-sphere/httpx;NewError`", // protoc-gen-sphere-errors default changed
	"unset oneof location falls back",                // oneofs no longer inherit default_location
	"well-known scalar wrappers",                     // WKT fields cannot bind to QUERY/URI/HEADER
}

func TestContentDocsDoNotUseStaleAPIs(t *testing.T) {
	walkMarkdown(t, "content", func(path, text string) {
		if filepath.Base(path) == "upgrading.md" {
			return
		}
		for _, pattern := range staleAPIPatterns {
			if strings.Contains(text, pattern) {
				t.Errorf("%s references stale API %q", path, pattern)
			}
		}
	})
}

func TestContentDocsUseKnownBindingLocations(t *testing.T) {
	walkMarkdown(t, "content", func(path, text string) {
		for _, token := range bindingLocationRE.FindAllString(text, -1) {
			if _, ok := knownBindingLocations[token]; !ok {
				t.Errorf("%s uses unknown binding enum %s", path, token)
			}
		}
	})
}

func TestContentDocsInternalLinksResolve(t *testing.T) {
	pages := make(map[string]map[string]struct{})
	docs := make(map[string]string)

	walkMarkdown(t, filepath.Join("content", "docs"), func(filePath, text string) {
		slashed := filepath.ToSlash(filePath)
		pages[slashed] = headingAnchors(text)
		docs[slashed] = text
	})

	if len(docs) == 0 {
		t.Fatal("no markdown pages were found under content/docs")
	}

	var checked int
	for filePath, text := range docs {
		for _, link := range markdownLinks(text) {
			u, err := url.Parse(link.target)
			if err != nil {
				t.Errorf("%s:%d invalid link %q: %v", filePath, link.line, link.target, err)
				continue
			}
			if u.Scheme != "" || strings.HasPrefix(link.target, "//") {
				continue
			}
			checked++

			targetFile := filePath
			if u.Path != "" {
				resolved, ok := resolveDocsMarkdownPath(filePath, u.Path, pages)
				if !ok {
					t.Errorf("%s:%d broken internal link %q", filePath, link.line, link.target)
					continue
				}
				targetFile = resolved
			}

			if u.Fragment != "" {
				anchors := pages[targetFile]
				if _, ok := anchors[u.Fragment]; !ok {
					t.Errorf("%s:%d broken heading anchor %q in %s", filePath, link.line, link.target, targetFile)
				}
			}
		}
	}

	if checked == 0 {
		t.Fatal("no internal markdown links were found under content/docs")
	}
}

func TestContentDocsProtoExamplesCompile(t *testing.T) {
	protoc, err := exec.LookPath("protoc")
	if err != nil {
		t.Skip("protoc is not installed")
	}

	fixtureDir := writeProtoFixtures(t)
	snippetDir := t.TempDir()
	type snippetCase struct {
		name      string
		sourceDoc string
		line      int
		protoFile string
	}

	var cases []snippetCase
	walkMarkdown(t, "content", func(filePath, text string) {
		for _, block := range protobufBlocks(text) {
			if !isCompleteProtoExample(block.source) {
				continue
			}

			idx := len(cases) + 1
			protoFile := filepath.Join(snippetDir, fmt.Sprintf("snippet_%03d.proto", idx))
			if err := os.WriteFile(protoFile, []byte(block.source), 0o644); err != nil {
				t.Fatalf("write %s: %v", protoFile, err)
			}

			cases = append(cases, snippetCase{
				name:      fmt.Sprintf("%s#%d", filepath.ToSlash(filePath), block.line),
				sourceDoc: filePath,
				line:      block.line,
				protoFile: protoFile,
			})
		}
	})

	if len(cases) == 0 {
		t.Fatal("no complete protobuf examples were found")
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			outFile := filepath.Join(t.TempDir(), "snippet.pb")
			cmd := exec.Command(
				protoc,
				"--proto_path="+snippetDir,
				"--proto_path="+fixtureDir,
				"--descriptor_set_out="+outFile,
				tc.protoFile,
			)
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Errorf("%s:%d proto example does not compile:\n%s", tc.sourceDoc, tc.line, strings.TrimSpace(string(output)))
			}
		})
	}
}

type markdownLink struct {
	line   int
	target string
}

var (
	inlineCodeRE   = regexp.MustCompile("`[^`]*`")
	markdownLinkRE = regexp.MustCompile(`(!?)\[[^\]]*\]\(([^)]+)\)`)
	headingLineRE  = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*#*\s*$`)
	mdLinkTextRE   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
)

func forEachMarkdownBodyLine(text string, fn func(lineNum int, line string)) {
	inFence := false
	inFrontMatter := false

	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if i == 0 && trimmed == "---" {
			inFrontMatter = true
			continue
		}
		if inFrontMatter {
			if trimmed == "---" {
				inFrontMatter = false
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		fn(i+1, line)
	}
}

func markdownLinks(text string) []markdownLink {
	var links []markdownLink
	forEachMarkdownBodyLine(text, func(lineNum int, line string) {
		cleaned := inlineCodeRE.ReplaceAllString(line, "")
		for _, m := range markdownLinkRE.FindAllStringSubmatch(cleaned, -1) {
			if m[1] == "!" {
				continue
			}
			target := strings.TrimSpace(m[2])
			if fields := strings.Fields(target); len(fields) > 0 {
				target = fields[0]
			}
			target = strings.Trim(target, "<>")
			if target != "" {
				links = append(links, markdownLink{line: lineNum, target: target})
			}
		}
	})
	return links
}

func resolveDocsMarkdownPath(fromFile, rawPath string, pages map[string]map[string]struct{}) (string, bool) {
	cleaned := strings.TrimSuffix(rawPath, "/")
	cleaned = strings.TrimSuffix(cleaned, ".md")

	var base string
	if strings.HasPrefix(cleaned, "/") {
		base = path.Clean("content" + cleaned)
	} else {
		base = path.Clean(path.Join(path.Dir(filepath.ToSlash(fromFile)), cleaned))
	}
	if base != "content/docs" && !strings.HasPrefix(base, "content/docs/") {
		return "", false
	}

	for _, candidate := range []string{
		base + ".md",
		base + "/_index.md",
		base + "/index.md",
	} {
		if _, ok := pages[candidate]; ok {
			return candidate, true
		}
	}
	return "", false
}

func headingAnchors(text string) map[string]struct{} {
	anchors := make(map[string]struct{})
	seen := make(map[string]int)
	forEachMarkdownBodyLine(text, func(_ int, line string) {
		m := headingLineRE.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			return
		}
		slug := goldmarkHeadingSlug(m[1])
		if slug == "" {
			return
		}
		if count := seen[slug]; count > 0 {
			anchors[fmt.Sprintf("%s-%d", slug, count)] = struct{}{}
		} else {
			anchors[slug] = struct{}{}
		}
		seen[slug]++
	})
	return anchors
}

func goldmarkHeadingSlug(heading string) string {
	s := mdLinkTextRE.ReplaceAllString(heading, "$1")
	s = strings.ReplaceAll(s, "`", "")
	s = strings.ToLower(s)

	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case r == ' ' || r == '-':
			b.WriteByte('-')
		}
	}
	return b.String()
}

type protobufBlock struct {
	line   int
	source string
}

func walkMarkdown(t *testing.T, root string, fn func(path, text string)) {
	t.Helper()

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fn(path, string(content))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func protobufBlocks(text string) []protobufBlock {
	var blocks []protobufBlock
	var block strings.Builder
	var startLine int
	inProto := false

	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			fence := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
			if inProto {
				blocks = append(blocks, protobufBlock{line: startLine, source: block.String()})
				block.Reset()
				inProto = false
				continue
			}

			inProto = fence == "proto" || fence == "protobuf"
			startLine = i + 1
			continue
		}

		if inProto {
			block.WriteString(line)
			block.WriteByte('\n')
		}
	}

	return blocks
}

func isCompleteProtoExample(source string) bool {
	return strings.Contains(source, `syntax = "proto3";`) && strings.Contains(source, "package ")
}

func writeProtoFixtures(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	fixtures := map[string]string{
		"buf/validate/validate.proto": `syntax = "proto3";

package buf.validate;

import "google/protobuf/descriptor.proto";

message FieldConstraints {
  bool required = 1;
  Int64Rules int64 = 2;
  Int32Rules int32 = 3;
}

message Int64Rules {
  int64 gt = 1;
}

message Int32Rules {
  int32 gt = 1;
}

extend google.protobuf.FieldOptions {
  FieldConstraints field = 1159;
}
`,
		"google/api/annotations.proto": `syntax = "proto3";

package google.api;

import "google/protobuf/descriptor.proto";

message HttpRule {
  string get = 2;
  string put = 3;
  string post = 4;
  string delete = 5;
  string patch = 6;
  string body = 7;
  repeated HttpRule additional_bindings = 11;
  string response_body = 12;
}

extend google.protobuf.MethodOptions {
  HttpRule http = 72295728;
}
`,
		"shared/v1/user.proto": `syntax = "proto3";

package shared.v1;

message User {
  int64 id = 1;
  string name = 2;
  string email = 3;
  int32 age = 4;
}
`,
		"sphere/binding/binding.proto": `syntax = "proto3";

package sphere.binding;

import "google/protobuf/descriptor.proto";

enum BindingLocation {
  BINDING_LOCATION_UNSPECIFIED = 0;
  BINDING_LOCATION_QUERY = 1;
  BINDING_LOCATION_URI = 2;
  BINDING_LOCATION_JSON = 3;
  BINDING_LOCATION_FORM = 4;
  BINDING_LOCATION_HEADER = 5;
}

extend google.protobuf.MessageOptions {
  optional BindingLocation default_location = 136655300;
  repeated string default_auto_tags = 136655301;
}

extend google.protobuf.OneofOptions {
  optional BindingLocation default_oneof_location = 136655310;
  repeated string default_oneof_auto_tags = 136655311;
}

extend google.protobuf.FieldOptions {
  optional BindingLocation location = 136655320;
  repeated string tags = 136655321;
  repeated string auto_tags = 136655322;
}
`,
		"sphere/errors/errors.proto": `syntax = "proto3";

package sphere.errors;

import "google/protobuf/descriptor.proto";

message Error {
  int32 status = 1;
  string reason = 2;
  string message = 3;
}

extend google.protobuf.EnumOptions {
  int32 default_status = 18534200;
}

extend google.protobuf.EnumValueOptions {
  Error options = 18534210;
}
`,
		"sphere/options/options.proto": `syntax = "proto3";

package sphere.options;

import "google/protobuf/descriptor.proto";

message KeyValuePair {
  string key = 1;
  oneof value {
    bool flag = 2;
    string text = 3;
    int64 number = 4;
  }
  map<string, string> extra = 5;
}

extend google.protobuf.MethodOptions {
  repeated KeyValuePair options = 501319300;
}
`,
		"sphere/protent/protent.proto": `syntax = "proto3";

package sphere.protent;

import "google/protobuf/descriptor.proto";

message Table {
  string name = 1;
  repeated Index indexes = 2;
  repeated Check checks = 3;
}

message Check {
  string name = 1;
  string expr = 2;
}

message Index {
  repeated string fields = 1;
  string name = 3;
  repeated string desc = 4;
  string where = 6;
}

enum AutoTime {
  AUTO_TIME_UNSPECIFIED = 0;
  AUTO_TIME_CREATE = 1;
  AUTO_TIME_UPDATE = 2;
}

enum OnDelete {
  ON_DELETE_UNSPECIFIED = 0;
  ON_DELETE_RESTRICT = 1;
  ON_DELETE_CASCADE = 2;
  ON_DELETE_SET_NULL = 3;
}

message Column {
  bool unique = 3;
  bool sensitive = 5;
  bool required = 6;
  bool text = 8;
  AutoTime auto_time = 11;
  string references = 13;
  string collation = 15;
  OnDelete on_delete = 17;
}

extend google.protobuf.MessageOptions {
  Table table = 136655400;
}

extend google.protobuf.FieldOptions {
  Column column = 136655410;
}
`,
	}

	for path, content := range fixtures {
		fullPath := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatalf("create fixture dir for %s: %v", path, err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
			t.Fatalf("write fixture %s: %v", path, err)
		}
	}

	return root
}
