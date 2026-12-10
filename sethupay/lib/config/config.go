package config

import (
	"fmt"
	"os"

	"github.com/spf13/viper"
)

const (
	defaultConfigFileName = ".sethu.json"
)

type Secret struct {
	KeyID     string `json:"keyID,omitempty"`
	KeySecret string `json:"keySecret,omitempty"`
}
type Config struct {
	InProduction bool   `json:"inProduction,omitempty"`
	AppRoot      string `json:"appRoot,omitempty"`
	HugoRoot     string `json:"hugoRoot,omitempty"`
	AppHost      string `json:"appHost,omitempty"`
	AppPort      int    `json:"appPort,omitempty"`
	RazorPay     struct {
		Test Secret `json:"test,omitempty"`
		Live Secret `json:"live,omitempty"`
	} `json:"razorPay,omitempty"`
	Db struct {
		User                 string `json:"user,omitempty"`
		Passwd               string `json:"passwd,omitempty"`
		Net                  string `json:"net,omitempty"`
		Addr                 string `json:"addr,omitempty"`
		DBName               string `json:"dbName,omitempty"`
		ParseTime            bool   `json:"parseTime,omitempty"`
		Loc                  string `json:"loc,omitempty"`
		AllowNativePasswords bool   `json:"allowNativePasswords,omitempty"`
	} `json:"db,omitempty"`
	Security struct {
		CSRFKey string `json:"csrfKey,omitempty"`
	} `json:"security,omitempty"`
	Session struct {
		Name              string `json:"name,omitempty"`
		Path              string `json:"path,omitempty"`
		Domain            string `json:"domain,omitempty"`
		MaxAgeHours       int    `json:"maxAgeHours,omitempty"`
		AuthenticationKey string `json:"authenticationKey,omitempty"`
		EncryptionKey     string `json:"encryptionKey,omitempty"`
	} `json:"session,omitempty"`
	SMTP struct {
		Server   string `json:"server,omitempty"`
		Port     int    `json:"port,omitempty"`
		User     string `json:"user,omitempty"`
		Password string `json:"password,omitempty"`
	} `json:"smtp,omitempty"`
	// Frontend lets a separately hosted website (for example a new
	// CMS-driven sethu.in) use this service as a headless API. All fields
	// are optional: when they are empty the service behaves exactly as
	// before (same-origin only, thank-you page rendered by this service).
	Frontend struct {
		// AllowedOrigins are extra origins allowed to call /sethupay/order
		// from the browser, e.g. ["https://sethu.in", "https://www.sethu.in"].
		AllowedOrigins []string `json:"allowedOrigins,omitempty"`
		// SuccessURL and FailureURL, when set, make /sethupay/paid redirect
		// the donor to pages on the frontend instead of rendering HTML here.
		// The query string carries status, order_id, project and amount.
		SuccessURL string `json:"successURL,omitempty"`
		FailureURL string `json:"failureURL,omitempty"`
	} `json:"frontend,omitempty"`
}

var (
	c      = Config{}
	loaded bool
)

func Configuration(configFileName ...string) (*Config, error) {

	if !loaded {

		var cfName string
		switch len(configFileName) {
		case 0:
			dirname, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			cfName = fmt.Sprintf("%s/%s", dirname, defaultConfigFileName)
		case 1:
			cfName = configFileName[0]
		default:
			return nil, fmt.Errorf("incorrect arguments for configuration file name")
		}

		viper.SetConfigFile(cfName)
		if err := viper.ReadInConfig(); err != nil {
			return nil, err
		}

		if err := viper.Unmarshal(&c); err != nil {
			return nil, err
		}
		loaded = true
	}

	return &c, nil
}
