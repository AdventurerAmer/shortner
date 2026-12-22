package urlmapping

import (
	"testing"

	urlmappingdb "github.com/AdventurerAmer/shortner/internal/db/urlmapping"
	"github.com/AdventurerAmer/shortner/internal/platform/testkit"
)

var cassandraURL string

func TestMain(m *testing.M) {
	testkit.Main(m, func(k *testkit.Kit) {
		cassandraURL = k.Cassandra(urlmappingdb.Migrations)
	})
}
