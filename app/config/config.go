package config

import (
	"os"
	"strings"

	"github.com/spf13/viper"
)

type Config struct {
	Debug  bool
	Server struct {
		Address string
	}
	Context struct {
		Timeout int
	}
	Database struct {
		Host string
		Port string
		User string
		Pass string
		Name string
	}
	JWT struct {
		Secret  string
		Expired int
	} `mapstructure:"jwt"`
}

func GetConfig() Config {
	viper.SetConfigName("config")
	viper.SetConfigType("json")
	viper.AddConfigPath("./app/config")
	viper.AddConfigPath("../app/config")
	viper.AddConfigPath(".")
	if appPath := os.Getenv("APP_PATH"); appPath != "" {
		viper.AddConfigPath(appPath + "/app/config")
	}

	// Any setting can be overridden by an env var, e.g. JWT_SECRET or DATABASE_PASS,
	// so secrets never have to live in config.json.
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()

	err := viper.ReadInConfig()
	if err != nil {
		panic(err)
	}

	var c Config
	if err := viper.Unmarshal(&c); err != nil {
		panic(err)
	}
	return c
}
