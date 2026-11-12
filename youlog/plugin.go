package youlog

import (
	"context"
	"fmt"
	"github.com/allentom/harukap/config"
	hlog "github.com/allentom/harukap/plugins/youlog"
	"github.com/mitchellh/mapstructure"
	"github.com/rs/xid"
	"time"
)

type YouLogPluginConfig struct {
	Instance    string `json:"instance"`
	Application string `json:"application"`
	Engines     []interface{}
}
type Plugin struct {
	Logger *hlog.LogClient
	Config *YouLogPluginConfig
}

func (p *Plugin) OnInit(configProvider *config.Provider) error {
	p.Logger = &hlog.LogClient{}
	if p.Config == nil {
		p.Config = &YouLogPluginConfig{
			Application: configProvider.Manager.GetString("log.youlog.application"),
			Instance:    configProvider.Manager.GetString("log.youlog.instance"),
		}
	}
	if len(p.Config.Instance) == 0 {
		p.Config.Instance = fmt.Sprintf("%s_%s", p.Config.Application, xid.New().String())
	}
	p.Logger.Init(p.Config.Application, p.Config.Instance)
	// add engine
	if p.Config.Engines == nil {
		rawEngineConfig := configProvider.Manager.GetStringMap("log.youlog.engine")
		for _, engine := range rawEngineConfig {
			engineConfig := engine.(map[string]interface{})
			switch engineConfig["type"].(string) {
			case "logrus":
				logConf := &hlog.LogrusEngineConfig{}
				err := mapstructure.Decode(engineConfig, &logConf)
				if err != nil {
					return err
				}
				err = p.Logger.AddEngine(logConf)
				if err != nil {
					return err
				}
			case "youlogservice":
				logConf := &YouLogServiceEngineConfig{}
				err := mapstructure.Decode(engineConfig, &logConf)
				if err != nil {
					return err
				}
				// polaris 专有引擎由 toolkit 直接装配，不经过 harukap 的 AddEngine。
				p.Logger.Engines = append(p.Logger.Engines, &YouLogEngine{Config: logConf})
			case "fluentd":
				logConf := &hlog.FluentdEngineConfig{}
				err := mapstructure.Decode(engineConfig, &logConf)
				if err != nil {
					return err
				}
				err = p.Logger.AddEngine(logConf)
				if err != nil {
					return err
				}
			}
		}
	} else {
		for _, engine := range p.Config.Engines {
			err := p.Logger.AddEngine(engine)
			if err != nil {
				return err
			}
		}
	}

	timeout, _ := context.WithTimeout(context.Background(), 10*time.Second)
	err := p.Logger.InitEngines(timeout)
	if err != nil {
		return err
	}
	return nil
}

// NewScope 实现 harukap.LoggerPlugin 接口。
func (p *Plugin) NewScope(name string) *hlog.Scope {
	return p.Logger.NewScope(name)
}

// Application 实现 harukap.LoggerPlugin 接口。
func (p *Plugin) Application() string {
	return p.Logger.Application
}

// Instance 实现 harukap.LoggerPlugin 接口。
func (p *Plugin) Instance() string {
	return p.Logger.Instance
}
