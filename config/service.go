package config

type Services struct {
	AuthURL        string `koanf:"authURL" validate:"required,url"`
	ShorteningURL  string `koanf:"shorteningURL" validate:"required,url"`
	RedirectingURL string `koanf:"redirectingURL" validate:"required,url"`
	AnalyticsURL   string `koanf:"analyticsURL" validate:"required,url"`
	NotifyURL      string `koanf:"notifyURL" validate:"required,url"`
	ClicksURL      string `koanf:"clicksURL" validate:"required,url"`
}
