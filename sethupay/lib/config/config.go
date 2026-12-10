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

// FrontendTarget holds the pages a frontend wants donors sent to after
// payment. The query string carries status, order_id, project and amount.
type FrontendTarget struct {
	SuccessURL string `json:"successURL,omitempty"`
	FailureURL string `json:"failureURL,omitempty"`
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
	// Frontend lets separately hosted websites (for example a new
	// CMS-driven sethu.in and its staging copy) use this service as a
	// headless API, alongside the current site. All fields are optional:
	// when they are empty the service behaves exactly as before.
	Frontend struct {
		// AllowedOrigins are extra origins allowed to call /sethupay/order
		// from the browser, e.g. ["https://sethu.in", "https://staging.sethu.in"].
		AllowedOrigins []string `json:"allowedOrigins,omitempty"`
		// Targets maps a frontend name to its result pages. A frontend opts
		// in by adding ?frontend=<name> to the Razorpay callback_url it
		// passes to Checkout; /sethupay/paid then redirects the donor to
		// that frontend's page instead of rendering HTML here. Callbacks
		// without the parameter (the current site) work exactly as before.
		Targets map[string]FrontendTarget `json:"targets,omitempty"`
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
