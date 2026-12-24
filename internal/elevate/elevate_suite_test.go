package elevate_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestElevate(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "internal/elevate suite")
}
