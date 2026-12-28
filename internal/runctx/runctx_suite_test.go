package runctx_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestRunCtx(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "runctx suite")
}
