package e2e_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Loading when conditions", func() {
	Context("when a group condition names an unknown var", func() {
		It("exits 2, naming the file, group and var", func() {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(
					"keepakonf.yaml", "",
					"a.yaml", "when: {hostnam: x}\ndirectives: []",
				)),
			).To(HaveField("Err.Contents()", And(
				ContainSubstring("a.yaml"),
				ContainSubstring("group 'a'"),
				ContainSubstring("unknown context var 'hostnam'"),
			)))
		})
	})

	Context("when a directive condition names an unknown var", func() {
		It("exits 2, naming the directive index and var", func() {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(
					"keepakonf.yaml", "",
					"a.yaml", "- type: file\n  path: .x\n  content: hi\n  when: {hostnam: x}",
				)),
			).To(HaveField("Err.Contents()", And(
				ContainSubstring("directive #0"),
				ContainSubstring("unknown context var 'hostnam'"),
			)))
		})
	})

	DescribeTable("when a condition is malformed",
		func(content, expected string) {
			Expect(
				runKeepakonfWithExitCode(2, withConfig(
					"keepakonf.yaml", "",
					"a.yaml", content,
				)),
			).To(HaveField("Err.Contents()", ContainSubstring(expected)))
		},
		Entry("rejects a scalar group condition",
			"when: hostname\ndirectives: []",
			"'when' must be a map or a list of maps"),
		Entry("rejects a list of non-map alternatives",
			"- type: file\n  path: .x\n  content: hi\n  when: [hostname]",
			"'when' alternatives must be maps"),
		Entry("rejects a non-string value",
			"- type: file\n  path: .x\n  content: hi\n  when: {hostname: [1]}",
			"'when' values for 'hostname' must be strings"),
	)
})

var _ = Describe("Checking conditional directives", func() {
	It("silently ignores a non-matching directive and never applies it", func() {
		root := GinkgoT().TempDir()
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", "- type: file\n  path: .x\n  content: hi\n  when: {confdir: /nonexistent/definitely}\n",
		)

		session := runKeepakonfIn(root, 0)
		Expect(session).To(HaveField("Out.Contents()", BeEquivalentTo("everything conforms\n")))

		runKeepakonfIn(root, 0, "-a")
		Expect(filepath.Join(root, ".x")).NotTo(BeAnExistingFile())
	})

	It("runs a matching directive", func() {
		root := GinkgoT().TempDir()
		dir := filepath.Join(root, "keepakonf")
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", fmt.Sprintf("- type: file\n  path: .x\n  content: hi\n  when: {confdir: %q}\n", dir),
		)

		runKeepakonfIn(root, 0, "-a")
		Expect(os.ReadFile(filepath.Join(root, ".x"))).To(Equal([]byte("hi")))
	})

	It("matches context values case-insensitively", func() {
		root := GinkgoT().TempDir()
		dir := filepath.Join(root, "keepakonf")
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", fmt.Sprintf("- type: file\n  path: .x\n  content: hi\n  when: {confdir: %q}\n", strings.ToUpper(dir)),
		)

		runKeepakonfIn(root, 0, "-a")
		Expect(os.ReadFile(filepath.Join(root, ".x"))).To(Equal([]byte("hi")))
	})

	It("runs a directive when any alternative matches", func() {
		root := GinkgoT().TempDir()
		dir := filepath.Join(root, "keepakonf")
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", fmt.Sprintf("- type: file\n  path: .x\n  content: hi\n  when: [{confdir: /nope}, {confdir: %q}]\n", dir),
		)

		runKeepakonfIn(root, 0, "-a")
		Expect(os.ReadFile(filepath.Join(root, ".x"))).To(Equal([]byte("hi")))
	})

	It("skips a directive when its group condition fails", func() {
		root := GinkgoT().TempDir()
		dir := filepath.Join(root, "keepakonf")
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", fmt.Sprintf(
				"when: {confdir: /nonexistent}\ndirectives:\n- type: file\n  path: .x\n  content: hi\n  when: {confdir: %q}\n",
				dir,
			),
		)

		runKeepakonfIn(root, 0, "-a")
		Expect(filepath.Join(root, ".x")).NotTo(BeAnExistingFile())
	})

	It("lists skipped directives under -v only", func() {
		root := GinkgoT().TempDir()
		writeConfig(root,
			"keepakonf.yaml", "",
			"a.yaml", fileGroup(".y", "yo")+"\n- type: file\n  path: .s\n  content: x\n  when: {confdir: /nonexistent}\n",
		)

		session := runKeepakonfIn(root, 1)
		Expect(session.Out.Contents()).NotTo(ContainSubstring("skipped"))

		session = runKeepakonfIn(root, 1, "-v")
		Expect(session).To(HaveField("Out.Contents()", And(
			ContainSubstring(".s: skipped"),
			ContainSubstring(".y: missing"),
		)))
	})
})
