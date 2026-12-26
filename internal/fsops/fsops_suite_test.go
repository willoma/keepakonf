package fsops_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestFSops(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "fsops suite")
}
