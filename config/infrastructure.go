package config

type Infrastructure struct {
	Postgres   Postgres   `koanf:"postgres"`
	Cassandra  Cassandra  `koanf:"cassandra"`
	ClickHouse ClickHouse `koanf:"clickhouse"`
	Redis      Redis      `koanf:"redis"`
	Nats       Nats       `koanf:"nats"`
}

type Postgres struct {
	AuthURL   string `koanf:"authURL" validate:"required,url"`
	NotifyURL string `koanf:"notifyURL" validate:"required,url"`
}

type Cassandra struct {
	URL string `koanf:"URL" validate:"required,url"`
}

type ClickHouse struct {
	URL string `koanf:"URL" validate:"required,url"`
}

type Redis struct {
	URL string `koanf:"URL" validate:"required,url"`
}

type Nats struct {
	URL string `koanf:"URL" validate:"required,url"`
}
