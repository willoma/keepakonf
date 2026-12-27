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
	It("silently ignores a non-matching directive", func() {
		Expect(
			runKeepakonfWithExitCode(0, withConfig(
				"keepakonf.yaml", "",
				"a.yaml", "- type: file\n  path: .x\n  content: hi\n  when: {confdir: /nonexistent/definitely}\n",
			)),
		).To(HaveField("Out.Contents()", BeEquivalentTo("everything conforms\n")))
	})

	It("never applies a non-matching directive", func() {
		session := runKeepakonfWithExitCode(0, withConfig(
			"keepakonf.yaml", "",
			"a.yaml", "- type: file\n  path: .x\n  content: hi\n  when: {confdir: /nonexistent/definitely}\n",
		), "-a")

		Expect(filepath.Join(envValue(session, "HOME"), ".x")).NotTo(BeAnExistingFile())
	})

	It("runs a matching directive", func() {
		session := runKeepakonfWithExitCode(0, func(root string) {
			writeConfig(root,
				"keepakonf.yaml", "",
				"a.yaml", fmt.Sprintf(
					"- type: file\n  path: .x\n  content: hi\n  when: {confdir: %q}\n",
					filepath.Join(root, "keepakonf"),
				),
			)
		}, "-a")

		Expect(os.ReadFile(filepath.Join(envValue(session, "HOME"), ".x"))).To(Equal([]byte("hi")))
	})

	It("matches context values case-insensitively", func() {
		session := runKeepakonfWithExitCode(0, func(root string) {
			writeConfig(root,
				"keepakonf.yaml", "",
				"a.yaml", fmt.Sprintf(
					"- type: file\n  path: .x\n  content: hi\n  when: {confdir: %q}\n",
					strings.ToUpper(filepath.Join(root, "keepakonf")),
				),
			)
		}, "-a")

		Expect(os.ReadFile(filepath.Join(envValue(session, "HOME"), ".x"))).To(Equal([]byte("hi")))
	})

	It("runs a directive when any alternative matches", func() {
		session := runKeepakonfWithExitCode(0, func(root string) {
			writeConfig(root,
				"keepakonf.yaml", "",
				"a.yaml", fmt.Sprintf(
					"- type: file\n  path: .x\n  content: hi\n  when: [{confdir: /nope}, {confdir: %q}]\n",
					filepath.Join(root, "keepakonf"),
				),
			)
		}, "-a")

		Expect(os.ReadFile(filepath.Join(envValue(session, "HOME"), ".x"))).To(Equal([]byte("hi")))
	})

	It("skips a directive when its group condition fails", func() {
		session := runKeepakonfWithExitCode(0, func(root string) {
			writeConfig(root,
				"keepakonf.yaml", "",
				"a.yaml", fmt.Sprintf(
					"when: {confdir: /nonexistent}\ndirectives:\n- type: file\n  path: .x\n  content: hi\n  when: {confdir: %q}\n",
					filepath.Join(root, "keepakonf"),
				),
			)
		}, "-a")

		Expect(filepath.Join(envValue(session, "HOME"), ".x")).NotTo(BeAnExistingFile())
	})

	Context("when a directive is skipped", func() {
		config := withConfig(
			"keepakonf.yaml", "",
			"a.yaml", fileGroup(".y", "yo")+"\n- type: file\n  path: .s\n  content: x\n  when: {confdir: /nonexistent}\n",
		)

		It("hides it at normal verbosity", func() {
			Expect(
				runKeepakonfWithExitCode(1, config),
			).To(HaveField("Out.Contents()", And(
				ContainSubstring(".y: missing"),
				Not(ContainSubstring("skipped")),
			)))
		})

		It("lists it under -v", func() {
			Expect(
				runKeepakonfWithExitCode(1, config, "-v"),
			).To(HaveField("Out.Contents()", And(
				ContainSubstring(".s: skipped"),
				ContainSubstring(".y: missing"),
			)))
		})
	})
})
