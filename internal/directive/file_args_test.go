package directive_test

import (
	"io/fs"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"go.yaml.in/yaml/v4"

	"github.com/willoma/keepakonf/internal/directive"
)

var _ = Describe("Resolving file payloads, modes and defaults", func() {
	Context("when arguments come from defaults", func() {
		It("fills a missing content from the resolver", func() {
			parsed, err := parseFileAt("", "path: .x\n", mapResolver{
				"content": scalarNode("shared"),
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(parsed.Kind).To(HaveField("Content", Equal([]byte("shared"))))
		})

		It("fills source and mode from the resolver", func() {
			dir := GinkgoT().TempDir()
			Expect(os.Mkdir(filepath.Join(dir, "files"), 0o755)).To(Succeed())
			Expect(os.WriteFile(filepath.Join(dir, "files", "payload"), []byte("payload"), 0o644)).To(Succeed())

			parsed, err := parseFileAt(dir, "path: .x\n", mapResolver{
				"source": scalarNode("files/payload"),
				"mode":   scalarNode("600"),
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(parsed.Kind).To(And(
				HaveField("Content", Equal([]byte("payload"))),
				HaveField("Mode", HaveValue(Equal(fs.FileMode(0o600)))),
			))
		})

		It("fills user and group from the resolver", func() {
			group := primaryGroupName()

			parsed, err := parseFileAt("", "path: /etc/x\ncontent: x\n", mapResolver{
				"user":  scalarNode("root"),
				"group": scalarNode(group),
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(parsed.Kind).To(HaveField("Target", Equal(directive.SystemTarget{
				Path:  "/etc/x",
				Owner: uidGIDOwner(0, uint32(os.Getegid())),
			})))
		})

		It("keeps the directive's own key over the resolver", func() {
			parsed, err := parseFileAt("", "path: .x\ncontent: own\n", mapResolver{
				"content": scalarNode("shared"),
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(parsed.Kind).To(HaveField("Content", Equal([]byte("own"))))
		})

		It("rejects a non-scalar default, naming the argument", func() {
			_, err := parseFileAt("", "path: .x\n", mapResolver{
				"content": {Kind: yaml.MappingNode, Tag: "!!map"},
			})
			Expect(err).To(MatchError(ContainSubstring("'content' must be a scalar")))
		})
	})

	Context("when a source is declared", func() {
		It("reads the payload from the config directory", func() {
			dir := GinkgoT().TempDir()
			Expect(os.Mkdir(filepath.Join(dir, "files"), 0o755)).To(Succeed())
			Expect(os.WriteFile(filepath.Join(dir, "files", "gitconfig"), []byte("payload"), 0o644)).To(Succeed())

			Expect(
				parseFileAt(dir, "path: x\nsource: files/gitconfig\n", nil),
			).To(HaveField("Kind.Content", Equal([]byte("payload"))))
		})

		DescribeTable("when the source path is invalid",
			func(source, expected string) {
				dir := GinkgoT().TempDir()

				_, err := parseFileAt(dir, "path: x\nsource: "+source+"\n", nil)
				Expect(err).To(MatchError(ContainSubstring(expected)))
			},
			Entry("rejects an absolute path", "/etc/passwd", "relative"),
			Entry("rejects a tilde path", "~/x", "~"),
			Entry("rejects a bare tilde", "'~'", "~"),
			Entry("rejects an escape", "../x", "escapes"),
			Entry("rejects a .. past the config dir", "files/../../x", "escapes"),
			Entry("rejects an empty path", "''", "empty"),
			Entry("rejects a missing file", "missing.txt", "cannot read source"),
		)

		DescribeTable("when the source is not a string",
			func(source string) {
				_, err := parseFileAt("", "path: x\nsource: "+source+"\n", nil)
				Expect(err).To(MatchError(ContainSubstring("'source' must be a string")))
			},
			Entry("rejects a number", "42"),
			Entry("rejects a list", "[files/payload]"),
			Entry("rejects a map", "{a: b}"),
		)

		It("rejects content and source together", func() {
			_, err := parseFileAt("", "path: x\ncontent: y\nsource: p\n", nil)
			Expect(err).To(MatchError(ContainSubstring("mutually exclusive")))
		})
	})

	Context("when a mode is declared", func() {
		DescribeTable("when the mode is valid octal digits",
			func(mode string, expected fs.FileMode) {
				Expect(
					parseFile("path: x\ncontent: y\nmode: \"" + mode + "\"\n"),
				).To(HaveField("Kind.Mode", HaveValue(Equal(expected))))
			},
			Entry("parses '600'", "600", fs.FileMode(0o600)),
			Entry("parses '0644'", "0644", fs.FileMode(0o644)),
			Entry("parses '000'", "000", fs.FileMode(0o000)),
			Entry("parses trimmed digits", " 600 ", fs.FileMode(0o600)),
		)

		DescribeTable("when the mode is invalid",
			func(mode, expected string) {
				_, err := parseFile("path: x\ncontent: y\nmode: " + mode + "\n")
				Expect(err).To(MatchError(ContainSubstring(expected)))
			},
			Entry("rejects non-octal digits", `"888"`, "'mode'"),
			Entry("rejects out-of-range digits", `"1000"`, "'mode'"),
			Entry("rejects symbolic modes", `"u+rw"`, "'mode'"),
			Entry("rejects an empty string", `""`, "'mode'"),
			Entry("rejects trailing junk", `"600x"`, "'mode'"),
			Entry("rejects a number", "600", "string"),
			Entry("rejects a 0o-prefixed number", "0o600", "string"),
			Entry("rejects a boolean", "true", "string"),
		)
	})
})
