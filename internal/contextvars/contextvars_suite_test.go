package contextvars_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestContextVars(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "contextvars suite")
}
