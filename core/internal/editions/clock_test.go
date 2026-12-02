package editions

import (
	"testing"

	"github.com/mide-clp/half-life/core/internal/clocktest"
)

func TestNoClockInEditions(t *testing.T) { clocktest.Check(t, ".") }

func TestNoClockInReader(t *testing.T) { clocktest.Check(t, "../model") }

func TestNoClockInPublish(t *testing.T) { clocktest.Check(t, "../publish") }
