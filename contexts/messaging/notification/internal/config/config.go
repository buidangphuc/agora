package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
)

type Notification struct {
	ShopAddr     string `env:"UPSTREAM_SHOP_ADDR"`
	IdentityAddr string `env:"UPSTREAM_IDENTITY_ADDR"`

	LowStockThreshold int32 `env:"LOW_STOCK_THRESHOLD" default:"5"`

	ListingTopic         string `env:"LISTING_EVENTS_TOPIC" default:"listing.events"`
	ListingDLQTopic      string `env:"LISTING_EVENTS_DLQ_TOPIC" default:"listing.events.dlq"`
	ListingConsumerGroup string `env:"NOTIFICATION_LISTING_CONSUMER_GROUP" default:"notification.listing"`
	ChatTopic            string `env:"CHAT_EVENTS_TOPIC" default:"chat.events"`
	ChatDLQTopic         string `env:"CHAT_EVENTS_DLQ_TOPIC" default:"chat.events.dlq"`
	ChatConsumerGroup    string `env:"NOTIFICATION_CHAT_CONSUMER_GROUP" default:"notification.chat"`
	OrderTopic           string `env:"ORDER_EVENTS_TOPIC" default:"order.events"`
	OrderDLQTopic        string `env:"ORDER_EVENTS_DLQ_TOPIC" default:"order.events.dlq"`
	OrderConsumerGroup   string `env:"NOTIFICATION_ORDER_CONSUMER_GROUP" default:"notification.order"`
	ParcelTopic          string `env:"LOGISTICS_EVENTS_TOPIC" default:"logistics.events"`
	ParcelDLQTopic       string `env:"LOGISTICS_EVENTS_DLQ_TOPIC" default:"logistics.events.notification.dlq"`
	ParcelConsumerGroup  string `env:"NOTIFICATION_PARCEL_CONSUMER_GROUP" default:"notification.parcel"`
	PaymentTopic         string `env:"PAYMENT_EVENTS_TOPIC" default:"payment.events"`
	PaymentDLQTopic      string `env:"PAYMENT_EVENTS_DLQ_TOPIC" default:"payment.events.notification.dlq"`
	PaymentConsumerGroup string `env:"NOTIFICATION_PAYMENT_CONSUMER_GROUP" default:"notification.payment"`

	IdentityTopic        string `env:"IDENTITY_EVENTS_TOPIC" default:"identity.events"`
	ErasureConsumerGroup string `env:"KAFKA_ERASURE_CONSUMER_GROUP" default:"notification.erasure"`
	MailConsumerGroup    string `env:"KAFKA_ACCOUNT_MAIL_CONSUMER_GROUP" default:"notification.account-mail"`

	BuyerAppURL string `env:"BUYER_APP_URL" default:"http://localhost:3000"`
}

func (n Notification) ResolveFor(rt sdkconfig.Runtime) error {
	u, err := url.Parse(n.BuyerAppURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("BUYER_APP_URL must be an absolute http or https address without a query or fragment")
	}
	if rt.IsStrict() && u.Scheme != "https" {
		return errors.New("BUYER_APP_URL must be an https address when ENV is staging or prod")
	}
	return nil
}

func (n Notification) Validate() error {
	var errs []error
	if n.ShopAddr == "" {
		errs = append(errs, errors.New("UPSTREAM_SHOP_ADDR is required"))
	}
	if n.IdentityAddr == "" {
		errs = append(errs, errors.New("UPSTREAM_IDENTITY_ADDR is required"))
	}
	return errors.Join(errs...)
}

type Settings struct {
	sdkconfig.Runtime
	sdkconfig.GRPC
	Postgres     sdkconfig.Postgres
	Kafka        sdkconfig.Kafka
	LogKeyFP     sdkconfig.LogKeyFP
	OTel         sdkconfig.OTel
	MockData     sdkconfig.MockData
	Notification Notification
}

func Load() (Settings, error) {
	if raw, ok := os.LookupEnv("LOW_STOCK_THRESHOLD"); ok && raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 32); err != nil || v < 0 {
			return Settings{}, fmt.Errorf("invalid LOW_STOCK_THRESHOLD %q: want integer in [0, 2147483647]", raw)
		}
	}
	return sdkconfig.Load[Settings]()
}
