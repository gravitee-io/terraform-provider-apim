package utils

import (
	"os"
	"strings"
	"testing"
)

type ApimVersion int

const (
	ApimUnknown ApimVersion = iota
	ApimMaster
	ApimV4_9
	ApimV4_10
	ApimV4_11
	ApimV4_12
	ApimV4_14
)

func (v ApimVersion) String() string {
	switch v {
	case ApimMaster:
		return "master"
	case ApimV4_9:
		return "4.9"
	case ApimV4_10:
		return "4.10"
	case ApimV4_11:
		return "4.11"
	case ApimV4_12:
		return "4.12"
	case ApimV4_14:
		return "4.14"
	case ApimUnknown:
		fallthrough
	default:
		return "unknown"
	}
}

func ParseApimVersion(s string) ApimVersion {
	switch {
	case strings.HasPrefix(s, "master"):
		return ApimMaster
	case strings.HasPrefix(s, "4.9"):
		return ApimV4_9
	case strings.HasPrefix(s, "4.10"):
		return ApimV4_10
	case strings.HasPrefix(s, "4.11"):
		return ApimV4_11
	case strings.HasPrefix(s, "4.12"):
		return ApimV4_12
	case strings.HasPrefix(s, "4.14"):
		return ApimV4_14
	default:
		return ApimUnknown
	}
}

func SkipFor(t *testing.T, version ...ApimVersion) {
	imageTag := os.Getenv("APIM_IMAGE_TAG")
	if shouldSkipFor(imageTag, version...) {
		t.Skip("Skipping test for image tag '" + imageTag + "' as it contains unsupported content")
	}
}

func shouldSkipFor(tag string, version ...ApimVersion) bool {
	for _, v := range version {
		if ParseApimVersion(tag) == v {
			return true
		}
	}
	return false
}
