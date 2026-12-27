package when_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestWhen(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "when suite")
}
