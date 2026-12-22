package analytics

import (
	"testing"

	analyicsdb "github.com/AdventurerAmer/shortner/internal/db/analytics"
	"github.com/AdventurerAmer/shortner/internal/platform/testkit"
)

var clickhouseURL string

func TestMain(m *testing.M) {
	testkit.Main(m, func(k *testkit.Kit) {
		clickhouseURL = k.Clickhouse("analytics", analyicsdb.Migrations)
	})
}
